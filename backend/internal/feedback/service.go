package feedback

import (
	"context"
	"errors"
	"fmt"
	"log"
	"task-manager/internal/authz"
	"time"
)

// ErrInvalidStatusChange — попытка недопустимого перехода статуса.
var ErrInvalidStatusChange = errors.New("feedback: invalid status transition")
var ErrForbidden = errors.New("feedback: forbidden")
var ErrModeratorNotFound = errors.New("feedback: moderator not found")
var ErrConcurrentModification = errors.New("feedback: concurrent modification")
var ErrNotFound = errors.New("feedback: not found")

// Store — контракт хранилища. Service не знает, Postgres это или что-то ещё.
// Это даёт возможность юнит-тестить сервис без БД.
type Store interface {
	Create(ctx context.Context, f *Feedback) (*Feedback, error)
	GetByID(ctx context.Context, id int64) (*Feedback, error)
	List(ctx context.Context, f ListFilter) ([]Feedback, int, error)
	Update(ctx context.Context, f *Feedback) (*Feedback, error)
	UpdateStatus(ctx context.Context, id, statusID, newStatusID, actorID int64) (*Feedback, error)
	Delete(ctx context.Context, id int64) error
	FindStale(ctx context.Context, threshold time.Duration) ([]Feedback, error)
	Assign(ctx context.Context, feedbackID, moderatorID int64) (*Feedback, error)
	GetUserForAssign(ctx context.Context, userID int64) (*UserForAssign, error)
	ListModerators(ctx context.Context) ([]ModeratorDTO, error)
	MarkNotified(ctx context.Context, id int64) error
}

// Notifier — уведомления. Может быть nil — тогда уведомления отключены.
// Реализации (email/telegram/log) появятся в internal/notify.
type Notifier interface {
	FeedbackCreated(ctx context.Context, f *Feedback) error
	FeedbackStale(ctx context.Context, f *Feedback) error
}

// Service — бизнес-логика модуля предложений.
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

func (s *Service) Create(ctx context.Context, req CreateFeedbackRequest) (*Feedback, error) {
	fb := &Feedback{
		KeyID:       req.KeyID,
		SenderID:    req.SenderID,
		Title:       req.Title,
		Description: req.Description,
		StatusID:    StatusNew,
	}
	created, err := s.store.Create(ctx, fb)
	if err != nil {
		return nil, fmt.Errorf("create feedback: %w", err)
	}
	full, err := s.store.GetByID(ctx, created.ID)
	if err != nil {
		return nil, fmt.Errorf("reload after create: %w", err)
	}
	if s.notifier != nil {
		s.notifier.FeedbackCreated(ctx, full)
	}
	return full, nil
}

func (s *Service) Get(ctx context.Context, id int64) (*Feedback, error) {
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
		items = []Feedback{} // чтобы JSON был [], а не null
	}
	return &ListResponse{Items: items, Total: total, Limit: limit, Offset: offset}, nil
}

func (s *Service) Update(ctx context.Context, id int64, req UpdateFeedbackRequest) (*Feedback, error) {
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
	if _, err := s.store.Update(ctx, cur); err != nil {
		return nil, err
	}
	return s.store.GetByID(ctx, id)
}

// ChangeStatus — единственный легальный способ менять статус.
// Проверяет переход по StatusTransitions.
func (s *Service) ChangeStatus(ctx context.Context, id, newStatusID int64, claims *authz.Claims) (*Feedback, error) {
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
	if cur.StatusID == StatusNew && newStatusID == StatusInProgress {
		return nil, ErrInvalidStatusChange // только через /assign
	}
	if _, err := s.store.UpdateStatus(ctx, id, cur.StatusID, newStatusID, claims.UserID); err != nil {
		return nil, err
	}
	return s.store.GetByID(ctx, id)
}

func authorizeTransition(cur *Feedback, to int64, c *authz.Claims) error {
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
		fb := &stale[i]
		if err := s.notifier.FeedbackStale(ctx, fb); err != nil {
			log.Printf("stale notify id=%d: %v", fb.ID, err)
			continue
		}
		if err := s.store.MarkNotified(ctx, fb.ID); err != nil {
			log.Printf("stale mark notified id=%d: %v", fb.ID, err)
		}
	}
}

func (s *Service) Assign(ctx context.Context, feedbackID, moderatorID, actorID int64) (*Feedback, error) {
	// 1. Проверяем, что модератор существует и у него нужная роль.
	mod, err := s.store.GetUserForAssign(ctx, moderatorID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, ErrModeratorNotFound
		}
		return nil, err
	}
	if mod == nil || mod.Role != "moderator" {
		return nil, ErrModeratorNotFound
	}

	// 2. Проверяем текущий статус (для понятной ошибки).
	cur, err := s.store.GetByID(ctx, feedbackID)
	if err != nil {
		return nil, err
	}
	if cur.StatusID != StatusNew {
		return nil, fmt.Errorf("%w: current=%d, want=%d",
			ErrInvalidStatusChange, cur.StatusID, StatusNew)
	}

	if _, err := s.store.Assign(ctx, feedbackID, moderatorID); err != nil {
		return nil, err
	}
	return s.store.GetByID(ctx, feedbackID)
}

func (s *Service) ListModerators(ctx context.Context) ([]ModeratorDTO, error) {
	return s.store.ListModerators(ctx)
}
