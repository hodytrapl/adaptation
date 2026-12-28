package reviews

import (
	"context"
	"errors"
	"fmt"
	"math"
	"task-manager/internal/authz"
)

// ErrInvalidStatusChange — попытка недопустимого перехода статуса.
var ErrInvalidStatusChange = errors.New("reviews: invalid status transition")
var ErrInvalidRating = errors.New("reviews: rating step must be 0.5")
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
}

// Service — бизнес-логика модуля отзывов.
type Service struct {
	store Store
}

func NewService(store Store) *Service {
	return &Service{store: store}
}

func (s *Service) Create(ctx context.Context, senderID int64, req CreateReviewRequest) (*Review, error) {
	if math.Mod(req.Rating*2, 1) != 0 {
		return nil, ErrInvalidRating
	}
	r := &Review{
		KeyID:       req.KeyID,
		SenderID:    senderID,
		Title:       req.Title,
		Rating:      req.Rating,
		Description: req.Description,
		StatusID:    StatusNew,
	}
	created, err := s.store.Create(ctx, r)
	if err != nil {
		return nil, fmt.Errorf("create review: %w", err)
	}
	return created, nil
}

func (s *Service) Get(ctx context.Context, id int64) (*Review, error) {
	return s.store.GetByID(ctx, id)
}

// List — публичный список: только одобренные.
func (s *Service) List(ctx context.Context, f ListFilter) (*ListResponse, error) {
	f.StatusID = StatusResolved
	return s.list(ctx, f)
}

// ListModeration — для модераторов: любой статус, 0 — все.
func (s *Service) ListModeration(ctx context.Context, f ListFilter) (*ListResponse, error) {
	return s.list(ctx, f)
}

func (s *Service) list(ctx context.Context, f ListFilter) (*ListResponse, error) {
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
	if _, err := s.store.Update(ctx, cur); err != nil {
		return nil, err
	}
	return s.store.GetByID(ctx, id)
}

// ChangeStatus — модерация: единственный способ менять статус.
// Права (reviews:write) проверяет middleware.
func (s *Service) ChangeStatus(ctx context.Context, id, newStatusID int64, claims *authz.Claims) (*Review, error) {
	cur, err := s.store.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if !CanTransition(cur.StatusID, newStatusID) {
		return nil, fmt.Errorf("%w: %d -> %d", ErrInvalidStatusChange, cur.StatusID, newStatusID)
	}
	return s.store.UpdateStatus(ctx, id, cur.StatusID, newStatusID, claims.UserID)
}

func (s *Service) Delete(ctx context.Context, id int64) error {
	return s.store.Delete(ctx, id)
}
