// Package feedback — модуль «Предложения».
//
// HTTP-слой (handler), бизнес-логика (service), хранение в PostgreSQL (storage).
package feedback

import "time"

// Well-known status IDs — совпадают с 0002_seed_lookup миграцией.
// Если поменяешь порядок в сиде — обнови и здесь, иначе переходы статусов поедут.
const (
	StatusNew        int64 = 1
	StatusInProgress int64 = 2
	StatusResolved   int64 = 3
	StatusRejected   int64 = 4
)

// StatusTransitions — state machine смены статуса.
// Ключ — текущий статус, значение — допустимые следующие.
//
//	new         → in_progress | rejected
//	in_progress → resolved    | rejected
//	resolved / rejected / closed — терминальные
var StatusTransitions = map[int64][]int64{
	StatusNew:        {StatusInProgress, StatusRejected},
	StatusInProgress: {StatusResolved, StatusRejected},
	StatusResolved:   {},
	StatusRejected:   {},
}

// CanTransition проверяет, разрешён ли переход from → to.
func CanTransition(from, to int64) bool {
	if from == to {
		return false // no-op переходы запрещены: пусть клиент не "пишет в пустоту"
	}
	for _, next := range StatusTransitions[from] {
		if next == to {
			return true
		}
	}
	return false
}

// Feedback — доменная модель. Один-в-один с таблицей feedbacks.
type Feedback struct {
	ID          int64      `json:"id"`
	KeyID       int64      `json:"key_id"`
	SenderID    int64      `json:"sender_id"`
	SenderName  string     `json:"sender_name"`
	Title       string     `json:"title"`
	Description string     `json:"description"`
	StatusID    int64      `json:"status_id"`
	CreatedAt   time.Time  `json:"created_at"`
	AssigneeID  *int64     `json:"assignee_id,omitempty"`
	AssignedAt  *time.Time `json:"assigned_at,omitempty"`
	ResolvedAt  *time.Time `json:"resolved_at,omitempty"`
	ResolvedBy  *int64     `json:"resolved_by,omitempty"`
}

// CreateFeedbackRequest — DTO для POST /api/v1/feedback.
//
// TODO: когда появится auth-слой, sender_id надо брать из JWT
// (r.Context() → claims.sub), а из тела запроса удалить.
// Сейчас оставлен в теле, чтобы можно было тестировать до auth.
type CreateFeedbackRequest struct {
	KeyID       int64  `json:"key_id"      validate:"required,min=1"`
	SenderID    int64  `json:"sender_id"   validate:"required,min=1"`
	Title       string `json:"title"       validate:"required,max=500"`
	Description string `json:"description" validate:"max=5000"`
}

// UpdateFeedbackRequest — DTO для PATCH /api/v1/feedback/{id}.
// Указатели, чтобы отличать "поле не передано" от "передано пустое".
type UpdateFeedbackRequest struct {
	Title       *string `json:"title"       validate:"omitempty,max=500"`
	Description *string `json:"description" validate:"omitempty,max=5000"`
}

// ChangeStatusRequest — DTO для POST /api/v1/feedback/{id}/status.
type ChangeStatusRequest struct {
	StatusID int64 `json:"status_id" validate:"required,min=1"`
}

// ListFilter — фильтры для GET /api/v1/feedback.
type ListFilter struct {
	StatusID int64
	SenderID int64
	Limit    int
	Offset   int
}

// ListResponse — обёртка для списочного ответа: items + total + пагинация.
type ListResponse struct {
	Items  []Feedback `json:"items"`
	Total  int        `json:"total"`
	Limit  int        `json:"limit"`
	Offset int        `json:"offset"`
}

type AssignFeedbackRequest struct {
	ModeratorID int64 `json:"moderator_id" validate:"required,min=1"`
}

// ModeratorDTO — минимальная проекция модератора для селекта назначения.
// Не User целиком: фронту нужны только id и name.
type ModeratorDTO struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}