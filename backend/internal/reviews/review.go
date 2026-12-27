// Package reviews — модуль «Отзывы»: оценка 1.0–5.0 и модерация.
//
// HTTP-слой (handler), бизнес-логика (service), хранение в PostgreSQL (storage).
package reviews

import "time"

// Well-known status IDs — совпадают с 0002_seed_lookup миграцией.
// Если поменяешь порядок в сиде — обнови и здесь, иначе переходы статусов поедут.
const (
	StatusNew        int64 = 1
	StatusInProgress int64 = 2
	StatusResolved   int64 = 3
	StatusRejected   int64 = 4
)

// StatusTransitions — модерация отзыва.
//
//	new         → in_progress | resolved | rejected
//	in_progress → resolved (одобрен) | rejected
//	resolved / rejected — терминальные
var StatusTransitions = map[int64][]int64{
	StatusNew:        {StatusInProgress, StatusResolved, StatusRejected},
	StatusInProgress: {StatusResolved, StatusRejected},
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

// Review — доменная модель. Один-в-один с таблицей reviews.
type Review struct {
	ID          int64      `json:"id"`
	KeyID       int64      `json:"key_id"`
	SenderID    int64      `json:"sender_id"`
	SenderName  string     `json:"sender_name"`
	Title       string     `json:"title"`
	Rating      float64    `json:"rating"`
	Description string     `json:"description"`
	StatusID    int64      `json:"status_id"`
	CreatedAt   time.Time  `json:"created_at"`
	ModeratedBy *int64     `json:"moderated_by,omitempty"`
	ModeratedAt *time.Time `json:"moderated_at,omitempty"`
}

// CreateReviewRequest — DTO для POST /api/v1/reviews.
//
// TODO: когда появится auth-слой, sender_id надо брать из JWT
// (r.Context() → claims.sub), а из тела запроса удалить.
// Сейчас оставлен в теле, чтобы можно было тестировать до auth.
type CreateReviewRequest struct {
	KeyID    int64  `json:"key_id"      validate:"required,min=1"`
	SenderID int64  `json:"sender_id"   validate:"required,min=1"`
	Title    string `json:"title"       validate:"required,max=500"`
	// Rating — от 1.0 до 5.0 с шагом 0.5 (шаг проверяет сервис).
	Rating      float64 `json:"rating"      validate:"required,min=1,max=5"`
	Description string  `json:"description" validate:"max=5000"`
}

// UpdateReviewRequest — DTO для PATCH /api/v1/reviews/{id}.
// Указатели, чтобы отличать "поле не передано" от "передано пустое".
type UpdateReviewRequest struct {
	Title       *string `json:"title"       validate:"omitempty,max=500"`
	Description *string `json:"description" validate:"omitempty,max=5000"`
}

// ChangeStatusRequest — DTO для POST /api/v1/reviews/{id}/status.
type ChangeStatusRequest struct {
	StatusID int64 `json:"status_id" validate:"required,min=1"`
}

// ListFilter — фильтры для GET /api/v1/reviews.
type ListFilter struct {
	StatusID int64
	SenderID int64
	Limit    int
	Offset   int
}

// ListResponse — обёртка для списочного ответа: items + total + пагинация.
type ListResponse struct {
	Items  []Review `json:"items"`
	Total  int      `json:"total"`
	Limit  int      `json:"limit"`
	Offset int      `json:"offset"`
}
