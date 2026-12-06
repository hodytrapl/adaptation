package qa

import (
	"context"
	"errors"
	"strings"
	"time"
)

// ErrEmptyText — пустой (или из одних пробелов) текст вопроса, ответа или имени категории.
var ErrEmptyText = errors.New("qa: text must not be empty")

type Service struct {
	store Store
}

func NewService(store Store) *Service {
	return &Service{store: store}
}

// ---- вопросы ----

// Create — senderID приходит из токена (handler), не из тела запроса.
func (s *Service) Create(ctx context.Context, senderID int64, req CreateQARequest) (*QA, error) {
	content := strings.TrimSpace(req.Content)
	if content == "" {
		return nil, ErrEmptyText
	}
	return s.store.Create(ctx, &QA{
		KeyID:    req.KeyID,
		SenderID: senderID,
		Content:  content,
	})
}

// GetMine — свой вопрос с ответом. Чужой → ErrNotFound (не раскрываем существование).
func (s *Service) GetMine(ctx context.Context, id, senderID int64) (*QA, error) {
	return s.store.GetMine(ctx, id, senderID)
}

func (s *Service) ListMine(ctx context.Context, senderID int64, limit, offset int) (*QAPage, error) {
	items, total, err := s.store.ListBySender(ctx, senderID, limit, offset)
	if err != nil {
		return nil, err
	}
	return newQAPage(items, total, limit, offset), nil
}

func (s *Service) AdminList(ctx context.Context, f AdminFilter) (*QAPage, error) {
	items, total, err := s.store.AdminList(ctx, f)
	if err != nil {
		return nil, err
	}
	return newQAPage(items, total, f.Limit, f.Offset), nil
}

// Answer — ответ super-admin'а. Кто ответил, не храним. Ответить можно один раз.
func (s *Service) Answer(ctx context.Context, id int64, answer string) (*QA, error) {
	answer = strings.TrimSpace(answer)
	if answer == "" {
		return nil, ErrEmptyText
	}
	return s.store.Answer(ctx, id, answer, time.Now().UTC())
}

// ---- категории ----

func (s *Service) CreateCategory(ctx context.Context, req CategoryRequest) (*Category, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, ErrEmptyText
	}
	return s.store.CreateCategory(ctx, name)
}

func (s *Service) UpdateCategory(ctx context.Context, id int64, req CategoryRequest) (*Category, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, ErrEmptyText
	}
	return s.store.UpdateCategory(ctx, id, name)
}

func (s *Service) DeleteCategory(ctx context.Context, id int64) error {
	return s.store.DeleteCategory(ctx, id)
}

func (s *Service) ListCategories(ctx context.Context) ([]Category, error) {
	return s.store.ListCategories(ctx)
}

// ---- FAQ ----

// MoveToFAQ — добавить отвеченный вопрос в FAQ или перенести в другую категорию.
func (s *Service) MoveToFAQ(ctx context.Context, questionID, categoryID int64) (*FAQItem, error) {
	return s.store.AddToFAQ(ctx, questionID, categoryID)
}

func (s *Service) RemoveFromFAQ(ctx context.Context, questionID int64) error {
	return s.store.RemoveFromFAQ(ctx, questionID)
}

func (s *Service) ListFAQ(ctx context.Context, f FAQFilter) (*FAQPage, error) {
	items, total, err := s.store.ListFAQ(ctx, f)
	if err != nil {
		return nil, err
	}
	limit, offset := normalizePaging(f.Limit, f.Offset)
	if items == nil {
		items = []FAQItem{} // чтобы JSON был [], а не null
	}
	return &FAQPage{Items: items, Total: total, Limit: limit, Offset: offset}, nil
}

func newQAPage(items []QA, total, limit, offset int) *QAPage {
	limit, offset = normalizePaging(limit, offset)
	if items == nil {
		items = []QA{}
	}
	return &QAPage{Items: items, Total: total, Limit: limit, Offset: offset}
}
