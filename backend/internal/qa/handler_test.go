package qa

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sort"
	"sync"
	"testing"
	"time"

	"task-manager/internal/authz"
)

// ---- fake store ----

type faqRow struct {
	id, questionID, categoryID int64
	createdAt                  time.Time
}

type fakeStore struct {
	mu                       sync.Mutex
	nextQA, nextCat, nextFAQ int64
	items                    map[int64]*QA
	cats                     map[int64]*Category
	faq                      map[int64]*faqRow // ключ — question_id
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		nextQA: 1, nextCat: 1, nextFAQ: 1,
		items: map[int64]*QA{},
		cats:  map[int64]*Category{},
		faq:   map[int64]*faqRow{},
	}
}

func paginate[T any](in []T, limit, offset int) []T {
	limit, offset = normalizePaging(limit, offset)
	if offset >= len(in) {
		return []T{}
	}
	end := offset + limit
	if end > len(in) {
		end = len(in)
	}
	return in[offset:end]
}

func (f *fakeStore) Create(_ context.Context, q *QA) (*QA, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	cp := *q
	cp.ID = f.nextQA
	cp.CreatedAt = time.Now()
	f.nextQA++
	f.items[cp.ID] = &cp
	out := cp
	return &out, nil
}

func (f *fakeStore) GetMine(_ context.Context, id, senderID int64) (*QA, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	q, ok := f.items[id]
	if !ok || q.SenderID != senderID {
		return nil, ErrNotFound
	}
	cp := *q
	return &cp, nil
}

func (f *fakeStore) collect(pred func(*QA) bool) []QA {
	var out []QA
	for _, q := range f.items {
		if pred(q) {
			out = append(out, *q)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID > out[j].ID })
	return out
}

func (f *fakeStore) ListBySender(_ context.Context, senderID int64, limit, offset int) ([]QA, int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	all := f.collect(func(q *QA) bool { return q.SenderID == senderID })
	return paginate(all, limit, offset), len(all), nil
}

func (f *fakeStore) AdminList(_ context.Context, flt AdminFilter) ([]QA, int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	all := f.collect(func(q *QA) bool {
		if flt.Answered == nil {
			return true
		}
		return (q.Answer != nil) == *flt.Answered
	})
	return paginate(all, flt.Limit, flt.Offset), len(all), nil
}

func (f *fakeStore) Answer(_ context.Context, id int64, answer string, now time.Time) (*QA, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	q, ok := f.items[id]
	if !ok {
		return nil, ErrNotFound
	}
	if q.Answer != nil {
		return nil, ErrAlreadyAnswered
	}
	q.Answer = &answer
	q.AnsweredAt = &now
	cp := *q
	return &cp, nil
}

func (f *fakeStore) nameTaken(name string, exceptID int64) bool {
	for _, c := range f.cats {
		if c.Name == name && c.ID != exceptID {
			return true
		}
	}
	return false
}

func (f *fakeStore) CreateCategory(_ context.Context, name string) (*Category, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.nameTaken(name, 0) {
		return nil, ErrCategoryExists
	}
	c := &Category{ID: f.nextCat, Name: name, CreatedAt: time.Now()}
	f.nextCat++
	f.cats[c.ID] = c
	cp := *c
	return &cp, nil
}

func (f *fakeStore) UpdateCategory(_ context.Context, id int64, name string) (*Category, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	c, ok := f.cats[id]
	if !ok {
		return nil, ErrCategoryNotFound
	}
	if f.nameTaken(name, id) {
		return nil, ErrCategoryExists
	}
	c.Name = name
	cp := *c
	return &cp, nil
}

func (f *fakeStore) DeleteCategory(_ context.Context, id int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.cats[id]; !ok {
		return ErrCategoryNotFound
	}
	for _, row := range f.faq {
		if row.categoryID == id {
			return ErrCategoryInUse
		}
	}
	delete(f.cats, id)
	return nil
}

func (f *fakeStore) ListCategories(_ context.Context) ([]Category, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := []Category{}
	for _, c := range f.cats {
		out = append(out, *c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (f *fakeStore) faqItem(row *faqRow) FAQItem {
	q := f.items[row.questionID]
	ans := ""
	if q.Answer != nil {
		ans = *q.Answer
	}
	return FAQItem{
		ID: row.id, QuestionID: row.questionID, CategoryID: row.categoryID,
		Content: q.Content, Answer: ans, CreatedAt: row.createdAt,
	}
}

func (f *fakeStore) AddToFAQ(_ context.Context, questionID, categoryID int64) (*FAQItem, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	q, ok := f.items[questionID]
	if !ok {
		return nil, ErrNotFound
	}
	if q.Answer == nil {
		return nil, ErrNotAnswered
	}
	if _, ok := f.cats[categoryID]; !ok {
		return nil, ErrCategoryNotFound
	}
	row, ok := f.faq[questionID]
	if !ok {
		row = &faqRow{id: f.nextFAQ, questionID: questionID, createdAt: time.Now()}
		f.nextFAQ++
		f.faq[questionID] = row
	}
	row.categoryID = categoryID
	it := f.faqItem(row)
	return &it, nil
}

func (f *fakeStore) RemoveFromFAQ(_ context.Context, questionID int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.faq[questionID]; !ok {
		return ErrNotInFAQ
	}
	delete(f.faq, questionID)
	return nil
}

func (f *fakeStore) ListFAQ(_ context.Context, flt FAQFilter) ([]FAQItem, int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var all []FAQItem
	for _, row := range f.faq {
		if flt.CategoryID > 0 && row.categoryID != flt.CategoryID {
			continue
		}
		all = append(all, f.faqItem(row))
	}
	sort.Slice(all, func(i, j int) bool { return all[i].ID > all[j].ID })
	return paginate(all, flt.Limit, flt.Offset), len(all), nil
}

// ---- fake verifier ----

// fakeVerifier: claims == nil → токен невалиден (гость).
type fakeVerifier struct{ claims *authz.Claims }

func (v *fakeVerifier) VerifyAccess(string) (*authz.Claims, error) {
	if v.claims == nil {
		return nil, authz.ErrInvalidToken
	}
	return v.claims, nil
}

// ---- helpers ----

var (
	userA      = &authz.Claims{UserID: 100, Role: "client", Scopes: []string{}}
	userB      = &authz.Claims{UserID: 200, Role: "client", Scopes: []string{}}
	moderator  = &authz.Claims{UserID: 2, Role: "moderator", Scopes: []string{"feedback:write", "map:write"}}
	superAdmin = &authz.Claims{UserID: 1, Role: "super-admin", Scopes: []string{scopeManage}}
)

// routerFor — роутер поверх общего хранилища с заданной личностью (nil = гость).
func routerFor(store *fakeStore, claims *authz.Claims) http.Handler {
	return NewHandler(NewService(store), &fakeVerifier{claims: claims}).Router()
}

func do(t *testing.T, router http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer any")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func expect(t *testing.T, rec *httptest.ResponseRecorder, code int) {
	t.Helper()
	if rec.Code != code {
		t.Fatalf("expected %d, got %d: %s", code, rec.Code, rec.Body.String())
	}
}

func decodeBody[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.NewDecoder(rec.Body).Decode(&v); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return v
}

// ---- tests ----

func TestCreate_RequiresAuth(t *testing.T) {
	store := newFakeStore()
	rec := do(t, routerFor(store, nil), http.MethodPost, "/", `{"key_id":1,"content":"Q"}`)
	expect(t, rec, http.StatusUnauthorized)
}

func TestCreate(t *testing.T) {
	store := newFakeStore()
	router := routerFor(store, userA)

	rec := do(t, router, http.MethodPost, "/", `{"key_id":1,"content":"Как пройти в 101?"}`)
	expect(t, rec, http.StatusCreated)
	q := decodeBody[QA](t, rec)
	if q.ID == 0 {
		t.Errorf("expected non-zero ID")
	}
	if q.SenderID != userA.UserID {
		t.Errorf("sender_id: want %d (from token), got %d", userA.UserID, q.SenderID)
	}
	if q.Answer != nil || q.AnsweredAt != nil {
		t.Errorf("new question must have no answer")
	}

	bad := []struct{ name, body string }{
		{"invalid JSON", `{"key_id":1,`},
		{"missing content", `{"key_id":1}`},
		{"blank content", `{"key_id":1,"content":"   "}`},
		{"missing key_id", `{"content":"Q"}`},
		{"sender_id в теле запрещён", `{"key_id":1,"content":"Q","sender_id":5}`},
		{"title больше не существует", `{"key_id":1,"content":"Q","title":"T"}`},
		{"tags больше не существуют", `{"key_id":1,"content":"Q","tags":["x"]}`},
	}
	for _, tc := range bad {
		t.Run(tc.name, func(t *testing.T) {
			expect(t, do(t, router, http.MethodPost, "/", tc.body), http.StatusBadRequest)
		})
	}
}

func TestMine_OnlyOwnQuestions(t *testing.T) {
	store := newFakeStore()
	a, b := routerFor(store, userA), routerFor(store, userB)

	expect(t, do(t, a, http.MethodPost, "/", `{"key_id":1,"content":"вопрос A"}`), http.StatusCreated) // id=1
	expect(t, do(t, b, http.MethodPost, "/", `{"key_id":1,"content":"вопрос B"}`), http.StatusCreated) // id=2

	rec := do(t, a, http.MethodGet, "/my", "")
	expect(t, rec, http.StatusOK)
	page := decodeBody[QAPage](t, rec)
	if page.Total != 1 || len(page.Items) != 1 || page.Items[0].ID != 1 {
		t.Errorf("A must see only own question, got %+v", page)
	}

	expect(t, do(t, a, http.MethodGet, "/my/1", ""), http.StatusOK)
	expect(t, do(t, a, http.MethodGet, "/my/2", ""), http.StatusNotFound) // чужой → 404, не 403
	expect(t, do(t, a, http.MethodGet, "/my/abc", ""), http.StatusBadRequest)
	expect(t, do(t, routerFor(store, nil), http.MethodGet, "/my", ""), http.StatusUnauthorized)
}

func TestAnswerFlow(t *testing.T) {
	store := newFakeStore()
	user, admin := routerFor(store, userA), routerFor(store, superAdmin)

	expect(t, do(t, user, http.MethodPost, "/", `{"key_id":1,"content":"Вопрос"}`), http.StatusCreated)

	rec := do(t, admin, http.MethodPost, "/1/answer", `{"answer":"Это ответ"}`)
	expect(t, rec, http.StatusOK)
	q := decodeBody[QA](t, rec)
	if q.Answer == nil || *q.Answer != "Это ответ" || q.AnsweredAt == nil {
		t.Errorf("answer not saved: %+v", q)
	}

	// автор видит ответ
	rec = do(t, user, http.MethodGet, "/my/1", "")
	expect(t, rec, http.StatusOK)
	mine := decodeBody[QA](t, rec)
	if mine.Answer == nil || *mine.Answer != "Это ответ" {
		t.Errorf("author must see the answer, got %+v", mine)
	}

	// чужой пользователь — нет
	expect(t, do(t, routerFor(store, userB), http.MethodGet, "/my/1", ""), http.StatusNotFound)

	// ответить второй раз нельзя
	expect(t, do(t, admin, http.MethodPost, "/1/answer", `{"answer":"Ещё раз"}`), http.StatusConflict)
	// несуществующий вопрос / пустой ответ
	expect(t, do(t, admin, http.MethodPost, "/999/answer", `{"answer":"x"}`), http.StatusNotFound)
	expect(t, do(t, admin, http.MethodPost, "/1/answer", `{"answer":"  "}`), http.StatusBadRequest)
}

func TestScopes(t *testing.T) {
	store := newFakeStore()
	expect(t, do(t, routerFor(store, userA), http.MethodPost, "/", `{"key_id":1,"content":"Q"}`), http.StatusCreated)

	adminOnly := []struct{ method, path, body string }{
		{http.MethodGet, "/admin", ""},
		{http.MethodPost, "/1/answer", `{"answer":"A"}`},
		{http.MethodPost, "/1/faq", `{"category_id":1}`},
		{http.MethodDelete, "/1/faq", ""},
		{http.MethodPost, "/categories", `{"name":"C"}`},
		{http.MethodPut, "/categories/1", `{"name":"C"}`},
		{http.MethodDelete, "/categories/1", ""},
	}
	for _, ep := range adminOnly {
		name := ep.method + " " + ep.path
		t.Run(name+" client", func(t *testing.T) {
			expect(t, do(t, routerFor(store, userA), ep.method, ep.path, ep.body), http.StatusForbidden)
		})
		t.Run(name+" moderator", func(t *testing.T) {
			expect(t, do(t, routerFor(store, moderator), ep.method, ep.path, ep.body), http.StatusForbidden)
		})
		t.Run(name+" guest", func(t *testing.T) {
			expect(t, do(t, routerFor(store, nil), ep.method, ep.path, ep.body), http.StatusUnauthorized)
		})
	}
}

// Super-admin в БД имеет скоуп "*:*". Тест падает, если RequireScope/HasScope
// не понимает wildcard — тогда super-admin не сможет отвечать.
func TestSuperAdminWildcardScope(t *testing.T) {
	store := newFakeStore()
	root := &authz.Claims{UserID: 1, Role: "super-admin", Scopes: []string{"*:*"}}
	expect(t, do(t, routerFor(store, root), http.MethodGet, "/admin", ""), http.StatusOK)
}

func TestAdminList_Filter(t *testing.T) {
	store := newFakeStore()
	user, admin := routerFor(store, userA), routerFor(store, superAdmin)
	expect(t, do(t, user, http.MethodPost, "/", `{"key_id":1,"content":"Q1"}`), http.StatusCreated)
	expect(t, do(t, user, http.MethodPost, "/", `{"key_id":1,"content":"Q2"}`), http.StatusCreated)
	expect(t, do(t, admin, http.MethodPost, "/1/answer", `{"answer":"A"}`), http.StatusOK)

	totals := map[string]int{"": 2, "?answered=true": 1, "?answered=false": 1}
	for query, want := range totals {
		rec := do(t, admin, http.MethodGet, "/admin"+query, "")
		expect(t, rec, http.StatusOK)
		if got := decodeBody[QAPage](t, rec).Total; got != want {
			t.Errorf("/admin%s: want total %d, got %d", query, want, got)
		}
	}
	expect(t, do(t, admin, http.MethodGet, "/admin?answered=maybe", ""), http.StatusBadRequest)
}

func TestCategoriesCRUD(t *testing.T) {
	store := newFakeStore()
	admin, guest := routerFor(store, superAdmin), routerFor(store, nil)

	expect(t, do(t, admin, http.MethodPost, "/categories", `{"name":"категория1"}`), http.StatusCreated)
	expect(t, do(t, admin, http.MethodPost, "/categories", `{"name":"категория1"}`), http.StatusConflict)
	expect(t, do(t, admin, http.MethodPost, "/categories", `{"name":""}`), http.StatusBadRequest)
	expect(t, do(t, admin, http.MethodPost, "/categories", `{"name":"x","description":"d"}`), http.StatusBadRequest) // описания нет

	// список публичный
	rec := do(t, guest, http.MethodGet, "/categories", "")
	expect(t, rec, http.StatusOK)
	if cats := decodeBody[[]Category](t, rec); len(cats) != 1 || cats[0].Name != "категория1" {
		t.Errorf("unexpected categories: %+v", cats)
	}

	rec = do(t, admin, http.MethodPut, "/categories/1", `{"name":"Новое имя"}`)
	expect(t, rec, http.StatusOK)
	if c := decodeBody[Category](t, rec); c.Name != "Новое имя" {
		t.Errorf("rename failed: %+v", c)
	}
	expect(t, do(t, admin, http.MethodPut, "/categories/999", `{"name":"x"}`), http.StatusNotFound)

	expect(t, do(t, admin, http.MethodDelete, "/categories/1", ""), http.StatusNoContent)
	expect(t, do(t, admin, http.MethodDelete, "/categories/1", ""), http.StatusNotFound)
}

func TestFAQ(t *testing.T) {
	store := newFakeStore()
	user, admin, guest := routerFor(store, userA), routerFor(store, superAdmin), routerFor(store, nil)

	expect(t, do(t, admin, http.MethodPost, "/categories", `{"name":"категория1"}`), http.StatusCreated) // id=1
	expect(t, do(t, admin, http.MethodPost, "/categories", `{"name":"категория2"}`), http.StatusCreated) // id=2
	expect(t, do(t, user, http.MethodPost, "/", `{"key_id":1,"content":"Частый вопрос"}`), http.StatusCreated)

	// без ответа в FAQ нельзя
	expect(t, do(t, admin, http.MethodPost, "/1/faq", `{"category_id":1}`), http.StatusConflict)

	expect(t, do(t, admin, http.MethodPost, "/1/answer", `{"answer":"Ответ"}`), http.StatusOK)

	// несуществующие вопрос / категория, категория обязательна
	expect(t, do(t, admin, http.MethodPost, "/999/faq", `{"category_id":1}`), http.StatusNotFound)
	expect(t, do(t, admin, http.MethodPost, "/1/faq", `{"category_id":999}`), http.StatusBadRequest)
	expect(t, do(t, admin, http.MethodPost, "/1/faq", `{}`), http.StatusBadRequest)

	rec := do(t, admin, http.MethodPost, "/1/faq", `{"category_id":1}`)
	expect(t, rec, http.StatusOK)
	if it := decodeBody[FAQItem](t, rec); it.CategoryID != 1 || it.Answer != "Ответ" {
		t.Errorf("unexpected faq item: %+v", it)
	}

	// публичный список: вопрос + ответ, без автора
	rec = do(t, guest, http.MethodGet, "/faq", "")
	expect(t, rec, http.StatusOK)
	raw := decodeBody[map[string]any](t, rec)
	items := raw["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("want 1 faq item, got %d", len(items))
	}
	if _, leaked := items[0].(map[string]any)["sender_id"]; leaked {
		t.Errorf("faq must not expose sender_id")
	}

	// перенос в другую категорию: запись одна, категория новая
	expect(t, do(t, admin, http.MethodPost, "/1/faq", `{"category_id":2}`), http.StatusOK)
	for query, want := range map[string]int{"": 1, "?category_id=1": 0, "?category_id=2": 1} {
		rec = do(t, guest, http.MethodGet, "/faq"+query, "")
		expect(t, rec, http.StatusOK)
		if got := decodeBody[FAQPage](t, rec).Total; got != want {
			t.Errorf("/faq%s: want %d, got %d", query, want, got)
		}
	}
	expect(t, do(t, guest, http.MethodGet, "/faq?category_id=abc", ""), http.StatusBadRequest)

	// категорию с вопросами удалить нельзя
	expect(t, do(t, admin, http.MethodDelete, "/categories/2", ""), http.StatusConflict)

	// убрать из FAQ → повторно 404 → категорию уже можно удалить
	expect(t, do(t, admin, http.MethodDelete, "/1/faq", ""), http.StatusNoContent)
	expect(t, do(t, admin, http.MethodDelete, "/1/faq", ""), http.StatusNotFound)
	expect(t, do(t, admin, http.MethodDelete, "/categories/2", ""), http.StatusNoContent)

	// сам вопрос и ответ остались у автора
	rec = do(t, user, http.MethodGet, "/my/1", "")
	expect(t, rec, http.StatusOK)
	if q := decodeBody[QA](t, rec); q.Answer == nil {
		t.Errorf("removing from FAQ must not remove the answer")
	}
}

// compile-time проверка, что фейк реализует интерфейс.
var _ Store = (*fakeStore)(nil)

