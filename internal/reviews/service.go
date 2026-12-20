package reviews

import (
	"context"
	"errors"
	"fmt"
	"log"
	"task-manager/internal/authz"
	"time"
)

// ErrInvalidStatusChange — попытка недопустимого перехода статуса.
var ErrInvalidStatusChange = errors.New("reviews: invalid status transition")
var ErrForbidden = errors.New("reviews: forbidden")
var ErrModeratorNotFound = errors.New("reviews: moderator not found")
var ErrConcurrentModification = errors.New("reviews: concurrent modification")
var ErrNotFound = errors.New("reviews: not found")

// Store — контракт хранилища. Service не знает, Postgres это или что-то ещё.
// Это даёт возможность юнит-тестить сервис без БД.
type Store interface {
	Create(ctx context.Context, r *Review) (*Review, error)
	GetByID(ctx context.Context, id int64) (*Review, error)
	List(ctx context.Context, f ListFilter) ([]Review, int, error)
	Update(ctx context.Context, r *Review) (*Review, error)
	UpdateStatus(ctx context.Context, id, statusID, newStatusID, actorID int64) (*Review, error)
	Delete(ctx context.Context, id int64) error
	FindStale(ctx context.Context, threshold time.Duration) ([]Review, error)
	Assign(ctx context.Context, reviewID, moderatorID int64) (*Review, error)
	GetUserForAssign(ctx context.Context, userID int64) (*UserForAssign, error)
	ListModerators(ctx context.Context) ([]ModeratorDTO, error)
	MarkNotified(ctx context.Context, id int64) error
}

// Notifier — уведомления. Может быть nil — тогда уведомления отключены.
// Реализации (email/telegram/log) появятся в internal/notify.
type Notifier interface {
	ReviewCreated(ctx context.Context, r *Review) error
	ReviewStale(ctx context.Context, r *Review) error
}

// Service — бизнес-логика модуля отзывов.
type Service struct {
	store    Store
	notifier Notifier
}

// UserForAssign — минимальная проекция users для проверки назначения.
// Не тянем полный User: нам нужны только id, name, role.
type UserForAssign struct {
	ID   int64
	Name string
	Role string
}

func NewService(store Store, notifier Notifier) *Service {
	return &Service{store: store, notifier: notifier}
}

func (s *Service) Create(ctx context.Context, req CreateReviewRequest) (*Review, error) {
	r := &Review{
		KeyID:       req.KeyID,
		SenderID:    req.SenderID,
		Title:       req.Title,
		Description: req.Description,
		StatusID:    StatusNew,
	}
	created, err := s.store.Create(ctx, r)
	if err != nil {
		return nil, err
	}
	if s.notifier != nil {
		if full, err := s.store.GetByID(ctx, created.ID); err == nil {
			created = full
		}
		s.notifier.ReviewCreated(ctx, created)
	}
	return created, nil
}

func (s *Service) Get(ctx context.Context, id int64) (*Review, error) {
	return s.store.GetByID(ctx, id)
}

func (s *Service) List(ctx context.Context, f ListFilter) (*ListResponse, error) {
	items, total, err := s.store.List(ctx, f)
	if err != nil {
		return nil, err
	}
	limit := f.Limit
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	offset := f.Offset
	if offset < 0 {
		offset = 0
	}
	if items == nil {
		items = []Review{} // чтобы JSON был [], а не null
	}
	return &ListResponse{Items: items, Total: total, Limit: limit, Offset: offset}, nil
}

func (s *Service) Update(ctx context.Context, id int64, req UpdateReviewRequest) (*Review, error) {
	cur, err := s.store.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if req.Title != nil {
		cur.Title = *req.Title
	}
	if req.Description != nil {
		cur.Description = *req.Description
	}
	return s.store.Update(ctx, cur)
}

// ChangeStatus — единственный легальный способ менять статус.
// Проверяет переход по StatusTransitions.
func (s *Service) ChangeStatus(ctx context.Context, id, newStatusID int64, claims *authz.Claims) (*Review, error) {
	cur, err := s.store.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if !CanTransition(cur.StatusID, newStatusID) {
		return nil, fmt.Errorf("%w: %d -> %d", ErrInvalidStatusChange, cur.StatusID, newStatusID)
	}
	if err := authorizeTransition(cur, newStatusID, claims); err != nil {
		return nil, err
	}
	return s.store.UpdateStatus(ctx, id, cur.StatusID, newStatusID, claims.UserID)
}

func authorizeTransition(cur *Review, to int64, c *authz.Claims) error {
	switch cur.StatusID {
	case StatusNew:
		// New → InProgress или New → Rejected: только feedback:admin
		if !c.HasScope("feedback:admin") {
			return ErrForbidden
		}
	case StatusInProgress:
		// InProgress → Resolved/Rejected: назначенный или *:*
		isAssignee := cur.AssigneeID != nil && *cur.AssigneeID == c.UserID
		isSuper := c.HasScope("*:*")
		if !isAssignee && !isSuper {
			return ErrForbidden
		}
	}
	return nil
}

func (s *Service) Delete(ctx context.Context, id int64) error {
	return s.store.Delete(ctx, id)
}

func (s *Service) RunStaleWatcher(ctx context.Context, interval, threshold time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	s.processStale(ctx, threshold)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.processStale(ctx, threshold)
		}
	}
}

func (s *Service) processStale(ctx context.Context, threshold time.Duration) {
	if s.notifier == nil {
		return
	}
	stale, err := s.store.FindStale(ctx, threshold)
	if err != nil {
		log.Printf("stale watcher: find: %v", err)
		return
	}
	for i := range stale {
		r := &stale[i]
		if err := s.notifier.ReviewStale(ctx, r); err != nil {
			log.Printf("stale notify id=%d: %v", r.ID, err)
			continue
		}
		if err := s.store.MarkNotified(ctx, r.ID); err != nil {
			log.Printf("stale mark notified id=%d: %v", r.ID, err)
		}
	}
}

func (s *Service) Assign(ctx context.Context, reviewID, moderatorID, actorID int64) (*Review, error) {
	// 1. Проверяем, что модератор существует и у него нужная роль.
	mod, err := s.store.GetUserForAssign(ctx, moderatorID)
	if err != nil {
		return nil, err
	}
	if mod == nil || mod.Role != "moderator" {
		return nil, ErrModeratorNotFound
	}

	// 2. Проверяем текущий статус (для понятной ошибки).
	cur, err := s.store.GetByID(ctx, reviewID)
	if err != nil {
		return nil, err
	}
	if cur.StatusID != StatusNew {
		return nil, fmt.Errorf("%w: current=%d, want=%d",
			ErrInvalidStatusChange, cur.StatusID, StatusNew)
	}

	// 3. Атомарное назначение (CAS — см. пункт ниже).
	return s.store.Assign(ctx, reviewID, moderatorID)
}

func (s *Service) ListModerators(ctx context.Context) ([]ModeratorDTO, error) {
	return s.store.ListModerators(ctx)
}
