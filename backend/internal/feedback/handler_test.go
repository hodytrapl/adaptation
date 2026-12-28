package feedback

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"task-manager/internal/authz"

	"github.com/go-chi/chi/v5"
)

// fakeStore — in-memory реализация Store.
// Позволяет тестировать service+handler без Postgres/Docker.
type fakeStore struct {
	mu        sync.Mutex
	nextID    int64
	items     map[int64]*Feedback
	users     map[int64]*UserForAssign
	notified  map[int64]bool
	createErr error
}

var superClaims = &authz.Claims{UserID: 1, Role: "super-admin", Scopes: []string{"*:*"}}
var adminClaims = &authz.Claims{UserID: 2, Role: "admin", Scopes: []string{"feedback:admin"}}
var moderatorClaims = &authz.Claims{UserID: 3, Role: "moderator", Scopes: []string{"feedback:read", "feedback:write"}}
var moderator2Claims = &authz.Claims{UserID: 4, Role: "moderator", Scopes: []string{"feedback:read", "feedback:write"}}

type noopVerifier struct {
	claims *authz.Claims
}

func (v noopVerifier) VerifyAccess(string) (*authz.Claims, error) {
	if v.claims == nil {
		return nil, authz.ErrInvalidToken
	}
	return v.claims, nil
}

func setupRouterWithClaims(t *testing.T, claims *authz.Claims) (http.Handler, *fakeStore) {
	t.Helper()
	store := newFakeStore()
	svc := NewService(store, nil)
	verifier := noopVerifier{claims: claims}
	h := NewHandler(svc, verifier)
	root := chi.NewRouter()
	root.Mount("/api/v1/feedback", h.Router())
	return root, store
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		nextID: 1,
		items:  make(map[int64]*Feedback),
		users: map[int64]*UserForAssign{
			1: {ID: 1, Name: "Главный Администратор", Role: "super-admin"},
			2: {ID: 2, Name: "Админ Тестов", Role: "admin"},
			3: {ID: 3, Name: "Модератор Тестов", Role: "moderator"},
			4: {ID: 4, Name: "Модератор Второй", Role: "moderator"},
		},
		notified: make(map[int64]bool),
	}
}

func (f *fakeStore) Create(_ context.Context, fb *Feedback) (*Feedback, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.createErr != nil {
		return nil, f.createErr
	}
	cp := *fb
	cp.ID = f.nextID
	cp.CreatedAt = time.Now()
	f.nextID++
	f.items[cp.ID] = &cp
	return &cp, nil
}

func (f *fakeStore) GetByID(_ context.Context, id int64) (*Feedback, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	fb, ok := f.items[id]
	if !ok {
		return nil, ErrNotFound
	}
	cp := *fb
	return &cp, nil
}

func (f *fakeStore) List(_ context.Context, flt ListFilter) ([]Feedback, int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	var out []Feedback
	for _, fb := range f.items {
		if flt.StatusID > 0 && fb.StatusID != flt.StatusID {
			continue
		}
		cp := *fb
		out = append(out, cp)
	}
	total := len(out)

	// пагинация — как в реальном store
	limit := flt.Limit
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	offset := flt.Offset
	if offset < 0 {
		offset = 0
	}
	if offset >= len(out) {
		return []Feedback{}, total, nil
	}
	end := offset + limit
	if end > len(out) {
		end = len(out)
	}
	return out[offset:end], total, nil
}

func (f *fakeStore) Update(_ context.Context, fb *Feedback) (*Feedback, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.items[fb.ID]; !ok {
		return nil, ErrNotFound
	}
	cp := *fb
	f.items[fb.ID] = &cp
	return &cp, nil
}

func (f *fakeStore) UpdateStatus(_ context.Context, id, expectedStatusID, newStatusID, actorID int64) (*Feedback, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	fb, ok := f.items[id]
	if !ok {
		return nil, ErrNotFound
	}
	if fb.StatusID != expectedStatusID {
		return nil, ErrConcurrentModification
	}
	cp := *fb
	cp.StatusID = newStatusID
	if newStatusID == StatusResolved || newStatusID == StatusRejected {
		now := time.Now()
		cp.ResolvedAt = &now
		cp.ResolvedBy = &actorID
	}
	f.items[id] = &cp
	return &cp, nil
}

func (f *fakeStore) Delete(_ context.Context, id int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.items[id]; !ok {
		return ErrNotFound
	}
	delete(f.items, id)
	delete(f.notified, id)
	return nil
}

func (f *fakeStore) FindStale(_ context.Context, threshold time.Duration) ([]Feedback, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	cutoff := time.Now().Add(-threshold)
	var out []Feedback
	for _, fb := range f.items {
		if fb.StatusID == StatusNew && fb.CreatedAt.Before(cutoff) {
			cp := *fb
			out = append(out, cp)
		}
	}
	return out, nil
}

func setupTestRouter(t *testing.T) http.Handler {
	t.Helper()

	svc := NewService(newFakeStore(), nil)
	handler := NewHandler(svc, noopVerifier{})

	// Router() локальный (без префикса), поэтому в тестах монтируем
	// его под тот же префикс, что и в main.
	root := chi.NewRouter()
	root.Mount("/api/v1/feedback", handler.Router())
	return root
}

func doJSON(t *testing.T, router http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer any")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func TestCreateFeedback(t *testing.T) {
	router := setupTestRouter(t)

	tests := []struct {
		name     string
		payload  string
		expected int
	}{
		{
			name:     "success",
			payload:  `{"key_id":1,"sender_id":1,"title":"Test","description":"desc"}`,
			expected: http.StatusCreated,
		},
		{
			name:     "invalid JSON",
			payload:  `{"key_id":1,`,
			expected: http.StatusBadRequest,
		},
		{
			name:     "missing title",
			payload:  `{"key_id":1,"sender_id":1}`,
			expected: http.StatusBadRequest,
		},
		{
			name:     "unknown field",
			payload:  `{"key_id":1,"sender_id":1,"title":"T","bogus":"x"}`,
			expected: http.StatusBadRequest,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := doJSON(t, router, http.MethodPost, "/api/v1/feedback", tt.payload)
			if rec.Code != tt.expected {
				t.Fatalf("expected %d, got %d: %s", tt.expected, rec.Code, rec.Body.String())
			}
			if tt.expected == http.StatusCreated {
				var fb Feedback
				if err := json.NewDecoder(rec.Body).Decode(&fb); err != nil {
					t.Fatalf("decode response: %v", err)
				}
				if fb.ID == 0 {
					t.Errorf("expected non-zero ID in response")
				}
				if fb.StatusID != StatusNew {
					t.Errorf("expected initial status new (%d), got %d", StatusNew, fb.StatusID)
				}
			}
		})
	}
}

func TestCreateFeedbackStoreError(t *testing.T) {
	store := newFakeStore()
	store.createErr = errors.New("database unavailable")
	svc := NewService(store, nil)
	h := NewHandler(svc, noopVerifier{})

	_, err := svc.Create(context.Background(), CreateFeedbackRequest{
		KeyID: 1, SenderID: 1, Title: "T",
	})
	if err == nil {
		t.Fatal("expected create error")
	}
	if !errors.Is(err, store.createErr) {
		t.Fatalf("expected wrapped store error, got %v", err)
	}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/feedback",
		bytes.NewBufferString(`{"key_id":1,"sender_id":1,"title":"T"}`))
	req.Header.Set("Content-Type", "application/json")
	root := chi.NewRouter()
	root.Mount("/api/v1/feedback", h.Router())
	root.ServeHTTP(rec, req)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("want 500, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestAssignFeedbackRequiresClaims(t *testing.T) {
	store := newFakeStore()
	h := NewHandler(NewService(store, nil), noopVerifier{})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/feedback/1/assign",
		bytes.NewBufferString(`{"moderator_id":3}`))
	req.Header.Set("Content-Type", "application/json")
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", "1")
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))

	h.assign(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("want 401, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestChangeStatus_RBAC(t *testing.T) {
	cases := []struct {
		name          string
		claims        *authz.Claims
		startStatus   int64
		startAssignee *int64 // nil = не назначен
		targetStatus  int64
		wantCode      int
	}{
		// New → InProgress через /status: НЕ через /assign — должно быть запрещено.
		// Ниже — два варианта в зависимости от того, запретил ли ты
		// New → InProgress через /status вообще (см. «важный нюанс»).

		{
			name:         "moderator: New → InProgress forbidden",
			claims:       moderatorClaims,
			startStatus:  StatusNew,
			targetStatus: StatusInProgress,
			wantCode:     http.StatusForbidden,
		},
		{
			name:         "admin: New → InProgress via /status forbidden (use /assign)",
			claims:       adminClaims,
			startStatus:  StatusNew,
			targetStatus: StatusInProgress,
			wantCode:     http.StatusConflict, // ErrInvalidStatusChange
		},

		// New → Rejected: только admin/super-admin.
		{
			name:         "moderator: New → Rejected forbidden",
			claims:       moderatorClaims,
			startStatus:  StatusNew,
			targetStatus: StatusRejected,
			wantCode:     http.StatusForbidden,
		},
		{
			name:         "admin: New → Rejected OK",
			claims:       adminClaims,
			startStatus:  StatusNew,
			targetStatus: StatusRejected,
			wantCode:     http.StatusOK,
		},
		{
			name:         "super-admin: New → Rejected OK",
			claims:       superClaims,
			startStatus:  StatusNew,
			targetStatus: StatusRejected,
			wantCode:     http.StatusOK,
		},

		// InProgress → Resolved: только назначенный или super-admin.
		{
			name:          "assignee moderator: InProgress → Resolved OK",
			claims:        moderatorClaims,
			startStatus:   StatusInProgress,
			startAssignee: ptr(moderatorClaims.UserID),
			targetStatus:  StatusResolved,
			wantCode:      http.StatusOK,
		},
		{
			name:          "other moderator: InProgress → Resolved forbidden",
			claims:        moderator2Claims,
			startStatus:   StatusInProgress,
			startAssignee: ptr(moderatorClaims.UserID),
			targetStatus:  StatusResolved,
			wantCode:      http.StatusForbidden,
		},
		{
			name:          "admin: InProgress → Resolved forbidden (not assignee)",
			claims:        adminClaims,
			startStatus:   StatusInProgress,
			startAssignee: ptr(moderatorClaims.UserID),
			targetStatus:  StatusResolved,
			wantCode:      http.StatusForbidden,
		},
		{
			name:          "super-admin: InProgress → Resolved OK",
			claims:        superClaims,
			startStatus:   StatusInProgress,
			startAssignee: ptr(moderatorClaims.UserID),
			targetStatus:  StatusResolved,
			wantCode:      http.StatusOK,
		},

		// InProgress → Rejected: те же правила.
		{
			name:          "assignee moderator: InProgress → Rejected OK",
			claims:        moderatorClaims,
			startStatus:   StatusInProgress,
			startAssignee: ptr(moderatorClaims.UserID),
			targetStatus:  StatusRejected,
			wantCode:      http.StatusOK,
		},
		{
			name:          "other moderator: InProgress → Rejected forbidden",
			claims:        moderator2Claims,
			startStatus:   StatusInProgress,
			startAssignee: ptr(moderatorClaims.UserID),
			targetStatus:  StatusRejected,
			wantCode:      http.StatusForbidden,
		},

		// Терминальные статусы — 409.
		{
			name:          "Resolved → InProgress invalid",
			claims:        superClaims,
			startStatus:   StatusResolved,
			startAssignee: ptr(moderatorClaims.UserID),
			targetStatus:  StatusInProgress,
			wantCode:      http.StatusConflict,
		},
		{
			name:          "Rejected → InProgress invalid",
			claims:        superClaims,
			startStatus:   StatusRejected,
			startAssignee: ptr(moderatorClaims.UserID),
			targetStatus:  StatusInProgress,
			wantCode:      http.StatusConflict,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			router, store := setupRouterWithClaims(t, tc.claims)

			// Готовим предложение в нужном статусе
			fb := &Feedback{
				KeyID: 1, SenderID: 100, Title: "T", StatusID: tc.startStatus,
			}
			if tc.startAssignee != nil {
				id := *tc.startAssignee
				fb.AssigneeID = &id
				now := time.Now().Add(-time.Hour)
				fb.AssignedAt = &now
			}
			created, err := store.Create(context.Background(), fb)
			if err != nil {
				t.Fatalf("setup: %v", err)
			}

			body := fmt.Sprintf(`{"status_id":%d}`, tc.targetStatus)
			rec := doJSON(t, router, http.MethodPost,
				fmt.Sprintf("/api/v1/feedback/%d/status", created.ID), body)

			if rec.Code != tc.wantCode {
				t.Errorf("want %d, got %d; body=%s", tc.wantCode, rec.Code, rec.Body.String())
			}
		})
	}
}

func ptr[T any](v T) *T { return &v }

func TestList(t *testing.T) {
	router := setupTestRouter(t)
	for i := 0; i < 3; i++ {
		rec := doJSON(t, router, http.MethodPost, "/api/v1/feedback",
			fmt.Sprintf(`{"key_id":%d,"sender_id":1,"title":"T%d"}`, i+1, i+1))
		if rec.Code != http.StatusCreated {
			t.Fatalf("setup item %d: %d %s", i, rec.Code, rec.Body.String())
		}
	}

	rec := doJSON(t, router, http.MethodGet, "/api/v1/feedback?limit=2", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("list: %d %s", rec.Code, rec.Body.String())
	}
	var page ListResponse
	if err := json.NewDecoder(rec.Body).Decode(&page); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if page.Total != 3 {
		t.Errorf("expected total=3, got %d", page.Total)
	}
	if len(page.Items) != 2 {
		t.Errorf("expected 2 items (limit), got %d", len(page.Items))
	}
}

func TestAssign(t *testing.T) {
	// 1. admin на New → 200, assignee_id установлен
	router, store := setupRouterWithClaims(t, adminClaims)
	created, _ := store.Create(context.Background(), &Feedback{
		KeyID: 1, SenderID: 100, Title: "T", StatusID: StatusNew,
	})

	rec := doJSON(t, router, http.MethodPost,
		fmt.Sprintf("/api/v1/feedback/%d/assign", created.ID),
		`{"moderator_id":3}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("want 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var got Feedback
	_ = json.NewDecoder(rec.Body).Decode(&got)
	if got.AssigneeID == nil || *got.AssigneeID != 3 {
		t.Errorf("assignee not set: %+v", got.AssigneeID)
	}
	if got.StatusID != StatusInProgress {
		t.Errorf("status should be InProgress, got %d", got.StatusID)
	}

	// 2. moderator → 403 (нет feedback:admin на middleware)
	routerM, storeM := setupRouterWithClaims(t, moderatorClaims)
	c2, _ := storeM.Create(context.Background(), &Feedback{
		KeyID: 1, SenderID: 100, Title: "T", StatusID: StatusNew,
	})
	rec = doJSON(t, routerM, http.MethodPost,
		fmt.Sprintf("/api/v1/feedback/%d/assign", c2.ID),
		`{"moderator_id":3}`)
	if rec.Code != http.StatusForbidden {
		t.Errorf("moderator assign: want 403, got %d", rec.Code)
	}

	// 3. admin на несуществующего пользователя → 400 invalid_moderator
	routerA2, storeA2 := setupRouterWithClaims(t, adminClaims)
	c3, _ := storeA2.Create(context.Background(), &Feedback{
		KeyID: 1, SenderID: 100, Title: "T", StatusID: StatusNew,
	})
	rec = doJSON(t, routerA2, http.MethodPost,
		fmt.Sprintf("/api/v1/feedback/%d/assign", c3.ID),
		`{"moderator_id":999}`)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("unknown moderator: want 400, got %d: %s", rec.Code, rec.Body.String())
	}

	// 4. admin на пользователя с ролью admin → 400 (не moderator)
	routerA3, storeA3 := setupRouterWithClaims(t, adminClaims)
	c4, _ := storeA3.Create(context.Background(), &Feedback{
		KeyID: 1, SenderID: 100, Title: "T", StatusID: StatusNew,
	})
	rec = doJSON(t, routerA3, http.MethodPost,
		fmt.Sprintf("/api/v1/feedback/%d/assign", c4.ID),
		`{"moderator_id":2}`) // UserID=2 = admin
	if rec.Code != http.StatusBadRequest {
		t.Errorf("admin as moderator: want 400, got %d: %s", rec.Code, rec.Body.String())
	}

	// 5. повторный assign (уже InProgress) → 409
	routerA4, storeA4 := setupRouterWithClaims(t, adminClaims)
	c5, _ := storeA4.Create(context.Background(), &Feedback{
		KeyID: 1, SenderID: 100, Title: "T", StatusID: StatusInProgress,
	})
	rec = doJSON(t, routerA4, http.MethodPost,
		fmt.Sprintf("/api/v1/feedback/%d/assign", c5.ID),
		`{"moderator_id":3}`)
	if rec.Code != http.StatusConflict {
		t.Errorf("assign InProgress: want 409, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestUpdateStatus_ConcurrentModification(t *testing.T) {
	router, store := setupRouterWithClaims(t, superClaims)

	created, _ := store.Create(context.Background(), &Feedback{
		KeyID: 1, SenderID: 100, Title: "T", StatusID: StatusNew,
	})

	// Первый переход New → Rejected от super-admin — 200
	rec := doJSON(t, router, http.MethodPost,
		fmt.Sprintf("/api/v1/feedback/%d/status", created.ID),
		`{"status_id":4}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("first: want 200, got %d", rec.Code)
	}

	// Второй такой же переход — уже не New, CAS даст 409
	rec = doJSON(t, router, http.MethodPost,
		fmt.Sprintf("/api/v1/feedback/%d/status", created.ID),
		`{"status_id":4}`)
	if rec.Code != http.StatusConflict {
		t.Errorf("second: want 409, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestUpdateStatus_CAS_RealRace(t *testing.T) {
	// Два goroutines одновременно вызывают UpdateStatus с одинаковым expected.
	// Только один получит 200, второй ErrConcurrentModification.
	store := newFakeStore()
	fb, _ := store.Create(context.Background(), &Feedback{StatusID: StatusNew})

	var wg sync.WaitGroup
	var successes, conflicts int32
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := store.UpdateStatus(context.Background(), fb.ID, StatusNew, StatusRejected, 1)
			if err == nil {
				atomic.AddInt32(&successes, 1)
			} else if errors.Is(err, ErrConcurrentModification) {
				atomic.AddInt32(&conflicts, 1)
			}
		}()
	}
	wg.Wait()

	if successes != 1 || conflicts != 1 {
		t.Errorf("want 1 success + 1 conflict, got %d + %d", successes, conflicts)
	}
}

func TestResolvedFields(t *testing.T) {
	// 1. Assignee approves — resolved_at/resolved_by заполнены
	router, store := setupRouterWithClaims(t, moderatorClaims)
	id := moderatorClaims.UserID
	now := time.Now()
	created, _ := store.Create(context.Background(), &Feedback{
		KeyID: 1, SenderID: 100, Title: "T",
		StatusID: StatusInProgress, AssigneeID: &id, AssignedAt: &now,
	})

	rec := doJSON(t, router, http.MethodPost,
		fmt.Sprintf("/api/v1/feedback/%d/status", created.ID),
		`{"status_id":3}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("want 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var got Feedback
	_ = json.NewDecoder(rec.Body).Decode(&got)
	if got.ResolvedAt == nil {
		t.Error("resolved_at should be set")
	}
	if got.ResolvedBy == nil || *got.ResolvedBy != moderatorClaims.UserID {
		t.Errorf("resolved_by should be %d, got %v", moderatorClaims.UserID, got.ResolvedBy)
	}

	// 2. Assign — resolved_at остаётся nil
	routerA, storeA := setupRouterWithClaims(t, adminClaims)
	createdA, _ := storeA.Create(context.Background(), &Feedback{
		KeyID: 1, SenderID: 100, Title: "T", StatusID: StatusNew,
	})
	rec = doJSON(t, routerA, http.MethodPost,
		fmt.Sprintf("/api/v1/feedback/%d/assign", createdA.ID),
		`{"moderator_id":3}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("assign: %d", rec.Code)
	}
	var gotA Feedback
	_ = json.NewDecoder(rec.Body).Decode(&gotA)
	if gotA.ResolvedAt != nil {
		t.Errorf("resolved_at should be nil after assign, got %v", gotA.ResolvedAt)
	}
}

func (f *fakeStore) GetUserForAssign(_ context.Context, userID int64) (*UserForAssign, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	u, ok := f.users[userID]
	if !ok {
		return nil, ErrNotFound
	}
	cp := *u
	return &cp, nil
}

func (f *fakeStore) ListModerators(_ context.Context) ([]ModeratorDTO, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []ModeratorDTO
	for _, u := range f.users {
		if u.Role == "moderator" {
			out = append(out, ModeratorDTO{ID: u.ID, Name: u.Name})
		}
	}
	return out, nil
}

func (f *fakeStore) Assign(_ context.Context, feedbackID, moderatorID int64) (*Feedback, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	fb, ok := f.items[feedbackID]
	if !ok {
		return nil, ErrNotFound
	}
	if fb.StatusID != StatusNew {
		return nil, ErrInvalidStatusChange
	}
	cp := *fb
	cp.StatusID = StatusInProgress
	cp.AssigneeID = &moderatorID
	now := time.Now()
	cp.AssignedAt = &now
	f.items[feedbackID] = &cp
	delete(f.notified, feedbackID)
	return &cp, nil
}

func (f *fakeStore) MarkNotified(_ context.Context, id int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.items[id]; !ok {
		return nil
	}
	f.notified[id] = true
	return nil
}
