package reviews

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
	items     map[int64]*Review
	createErr error
}

var superClaims = &authz.Claims{UserID: 1, Role: "super-admin", Scopes: []string{"*:*"}}
var adminClaims = &authz.Claims{UserID: 2, Role: "admin", Scopes: []string{"reviews:admin"}}
var moderatorClaims = &authz.Claims{UserID: 3, Role: "moderator", Scopes: []string{"reviews:read", "reviews:write"}}
var feedbackOnlyClaims = &authz.Claims{UserID: 4, Role: "moderator", Scopes: []string{"feedback:write"}}
var clientClaims = &authz.Claims{UserID: 5, Role: "client"}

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
	svc := NewService(store)
	verifier := noopVerifier{claims: claims}
	h := NewHandler(svc, verifier)
	root := chi.NewRouter()
	root.Mount("/api/v1/reviews", h.Router())
	return root, store
}

func newFakeStore() *fakeStore {
	return &fakeStore{nextID: 1, items: make(map[int64]*Review)}
}

func (f *fakeStore) Create(_ context.Context, r *Review) (*Review, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.createErr != nil {
		return nil, f.createErr
	}
	cp := *r
	cp.ID = f.nextID
	cp.CreatedAt = time.Now()
	f.nextID++
	f.items[cp.ID] = &cp
	return &cp, nil
}

func (f *fakeStore) GetByID(_ context.Context, id int64) (*Review, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	r, ok := f.items[id]
	if !ok {
		return nil, ErrNotFound
	}
	cp := *r
	return &cp, nil
}

func (f *fakeStore) List(_ context.Context, flt ListFilter) ([]Review, int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	var out []Review
	for _, r := range f.items {
		if flt.StatusID > 0 && r.StatusID != flt.StatusID {
			continue
		}
		cp := *r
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
		return []Review{}, total, nil
	}
	end := offset + limit
	if end > len(out) {
		end = len(out)
	}
	return out[offset:end], total, nil
}

func (f *fakeStore) Update(_ context.Context, r *Review) (*Review, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.items[r.ID]; !ok {
		return nil, ErrNotFound
	}
	cp := *r
	f.items[r.ID] = &cp
	return &cp, nil
}

func (f *fakeStore) UpdateStatus(_ context.Context, id, expectedStatusID, newStatusID, actorID int64) (*Review, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	r, ok := f.items[id]
	if !ok {
		return nil, ErrNotFound
	}
	if r.StatusID != expectedStatusID {
		return nil, ErrConcurrentModification
	}
	cp := *r
	cp.StatusID = newStatusID
	if newStatusID == StatusResolved || newStatusID == StatusRejected {
		now := time.Now()
		cp.ModeratedAt = &now
		cp.ModeratedBy = &actorID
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
	return nil
}

func setupTestRouter(t *testing.T) http.Handler {
	t.Helper()

	store := newFakeStore()
	svc := NewService(store)
	handler := NewHandler(svc, noopVerifier{claims: clientClaims})

	// Router() локальный (без префикса), поэтому в тестах монтируем
	// его под тот же префикс, что и в main.
	root := chi.NewRouter()
	root.Mount("/api/v1/reviews", handler.Router())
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

func TestCreateReview(t *testing.T) {
	router := setupTestRouter(t)

	tests := []struct {
		name     string
		payload  string
		expected int
	}{
		{
			name:     "success",
			payload:  `{"key_id":1,"rating":4.5,"title":"Test","description":"desc"}`,
			expected: http.StatusCreated,
		},
		{
			name:     "invalid JSON",
			payload:  `{"key_id":1,`,
			expected: http.StatusBadRequest,
		},
		{
			name:     "missing title",
			payload:  `{"key_id":1}`,
			expected: http.StatusBadRequest,
		},
		{
			name:     "missing rating",
			payload:  `{"key_id":1,"title":"T"}`,
			expected: http.StatusBadRequest,
		},
		{
			name:     "rating out of range",
			payload:  `{"key_id":1,"title":"T","rating":6}`,
			expected: http.StatusBadRequest,
		},
		{
			name:     "rating wrong step",
			payload:  `{"key_id":1,"title":"T","rating":4.3}`,
			expected: http.StatusBadRequest,
		},
		{
			name:     "unknown field",
			payload:  `{"key_id":1,"rating":4.5,"title":"T","bogus":"x"}`,
			expected: http.StatusBadRequest,
		},
		{
			name:     "sender id from jwt only",
			payload:  `{"key_id":1,"sender_id":999,"rating":4.5,"title":"T"}`,
			expected: http.StatusBadRequest,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := doJSON(t, router, http.MethodPost, "/api/v1/reviews", tt.payload)
			if rec.Code != tt.expected {
				t.Fatalf("expected %d, got %d: %s", tt.expected, rec.Code, rec.Body.String())
			}
			if tt.expected == http.StatusCreated {
				var r Review
				if err := json.NewDecoder(rec.Body).Decode(&r); err != nil {
					t.Fatalf("decode response: %v", err)
				}
				if r.ID == 0 {
					t.Errorf("expected non-zero ID in response")
				}
				if r.StatusID != StatusNew {
					t.Errorf("expected initial status new (%d), got %d", StatusNew, r.StatusID)
				}
				if r.SenderID != clientClaims.UserID {
					t.Errorf("expected sender_id from JWT (%d), got %d", clientClaims.UserID, r.SenderID)
				}
			}
		})
	}
}

func TestCreateReviewRequiresAuthentication(t *testing.T) {
	svc := NewService(newFakeStore())
	h := NewHandler(svc, noopVerifier{})
	root := chi.NewRouter()
	root.Mount("/api/v1/reviews", h.Router())

	rec := doJSON(t, root, http.MethodPost, "/api/v1/reviews",
		`{"key_id":1,"title":"T","rating":4.5}`)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("want 401, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestCreateReviewStoreError(t *testing.T) {
	store := newFakeStore()
	store.createErr = errors.New("database unavailable")
	svc := NewService(store)

	_, err := svc.Create(context.Background(), clientClaims.UserID, CreateReviewRequest{
		KeyID: 1, Title: "T", Rating: 4.5,
	})
	if err == nil {
		t.Fatal("expected create error")
	}
	if !errors.Is(err, store.createErr) {
		t.Fatalf("expected wrapped store error, got %v", err)
	}

	h := NewHandler(svc, noopVerifier{claims: clientClaims})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/reviews",
		bytes.NewBufferString(`{"key_id":1,"title":"T","rating":4.5}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer any")
	root := chi.NewRouter()
	root.Mount("/api/v1/reviews", h.Router())
	root.ServeHTTP(rec, req)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("want 500, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestUpdateReviewReloadsSenderName(t *testing.T) {
	router, store := setupRouterWithClaims(t, moderatorClaims)
	created, err := store.Create(context.Background(), &Review{
		KeyID: 1, SenderID: 100, SenderName: "Sender", Title: "Old", StatusID: StatusNew,
	})
	if err != nil {
		t.Fatal(err)
	}

	rec := doJSON(t, router, http.MethodPatch,
		fmt.Sprintf("/api/v1/reviews/%d", created.ID),
		`{"title":"New","description":"Updated"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("want 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var got Review
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if got.Title != "New" || got.Description != "Updated" {
		t.Errorf("update fields not applied: %+v", got)
	}
	if got.SenderName != "Sender" {
		t.Errorf("sender_name lost after update: %+v", got)
	}
}

func TestModeration(t *testing.T) {
	cases := []struct {
		name     string
		claims   *authz.Claims
		from, to int64
		want     int
	}{
		{"moderator approves", moderatorClaims, StatusNew, StatusResolved, http.StatusOK},
		{"moderator takes", moderatorClaims, StatusNew, StatusInProgress, http.StatusOK},
		{"admin rejects", adminClaims, StatusInProgress, StatusRejected, http.StatusOK},
		{"super-admin approves", superClaims, StatusNew, StatusResolved, http.StatusOK},
		{"no reviews scope", feedbackOnlyClaims, StatusNew, StatusResolved, http.StatusForbidden},
		{"resolved is final", superClaims, StatusResolved, StatusRejected, http.StatusConflict},
		{"rejected is final", superClaims, StatusRejected, StatusResolved, http.StatusConflict},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			router, store := setupRouterWithClaims(t, tc.claims)
			created, _ := store.Create(context.Background(), &Review{StatusID: tc.from})

			rec := doJSON(t, router, http.MethodPost,
				fmt.Sprintf("/api/v1/reviews/%d/status", created.ID),
				fmt.Sprintf(`{"status_id":%d}`, tc.to))
			if rec.Code != tc.want {
				t.Fatalf("want %d, got %d: %s", tc.want, rec.Code, rec.Body.String())
			}
			if tc.want != http.StatusOK {
				return
			}
			var got Review
			_ = json.NewDecoder(rec.Body).Decode(&got)
			final := tc.to == StatusResolved || tc.to == StatusRejected
			if (got.ModeratedBy != nil) != final || (got.ModeratedAt != nil) != final {
				t.Errorf("moderated fields: final=%v, got %+v", final, got)
			}
		})
	}
}

func TestList(t *testing.T) {
	router, _ := setupRouterWithClaims(t, moderatorClaims)
	for i := 0; i < 3; i++ {
		rec := doJSON(t, router, http.MethodPost, "/api/v1/reviews",
			fmt.Sprintf(`{"key_id":%d,"rating":4.5,"title":"T%d"}`, i+1, i+1))
		if rec.Code != http.StatusCreated {
			t.Fatalf("setup item %d: %d %s", i, rec.Code, rec.Body.String())
		}
	}

	rec := doJSON(t, router, http.MethodGet, "/api/v1/reviews/moderation?limit=2", "")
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

func TestUpdateStatus_ConcurrentModification(t *testing.T) {
	router, store := setupRouterWithClaims(t, superClaims)

	created, _ := store.Create(context.Background(), &Review{
		KeyID: 1, SenderID: 100, Title: "T", StatusID: StatusNew,
	})

	// Первый переход New → Rejected от super-admin — 200
	rec := doJSON(t, router, http.MethodPost,
		fmt.Sprintf("/api/v1/reviews/%d/status", created.ID),
		`{"status_id":4}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("first: want 200, got %d", rec.Code)
	}

	// Второй такой же переход — уже не New, CAS даст 409
	rec = doJSON(t, router, http.MethodPost,
		fmt.Sprintf("/api/v1/reviews/%d/status", created.ID),
		`{"status_id":4}`)
	if rec.Code != http.StatusConflict {
		t.Errorf("second: want 409, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestUpdateStatus_CAS_RealRace(t *testing.T) {
	// Два goroutines одновременно вызывают UpdateStatus с одинаковым expected.
	// Только один получит 200, второй ErrConcurrentModification.
	store := newFakeStore()
	r, _ := store.Create(context.Background(), &Review{StatusID: StatusNew})

	var wg sync.WaitGroup
	var successes, conflicts int32
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := store.UpdateStatus(context.Background(), r.ID, StatusNew, StatusRejected, 1)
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

func TestList_PublicOnlyApproved(t *testing.T) {
	router, store := setupRouterWithClaims(t, nil) // без авторизации
	for _, status := range []int64{StatusNew, StatusInProgress, StatusResolved, StatusRejected} {
		if _, err := store.Create(context.Background(), &Review{StatusID: status}); err != nil {
			t.Fatal(err)
		}
	}

	// даже если клиент просит новые, получает только одобренные
	rec := doJSON(t, router, http.MethodGet, "/api/v1/reviews?status_id=1", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("list: %d %s", rec.Code, rec.Body.String())
	}
	var page ListResponse
	if err := json.NewDecoder(rec.Body).Decode(&page); err != nil {
		t.Fatal(err)
	}
	if page.Total != 1 || len(page.Items) != 1 || page.Items[0].StatusID != StatusResolved {
		t.Errorf("want only approved, got %+v", page)
	}
}
