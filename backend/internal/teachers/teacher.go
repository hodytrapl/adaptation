// Package teachers — модуль «Преподаватели».
package teachers

import (
	"time"
)

// Contacts — контакты преподавателя. Хранятся в JSONB.
// Все поля опциональны; валидация — на уровне тегов.
type Contacts struct {
	Phone       string `json:"phone,omitempty"        validate:"omitempty,max=50"`
	Email       string `json:"email,omitempty"        validate:"omitempty,email,max=200"`
	Telegram    string `json:"telegram,omitempty"     validate:"omitempty,max=100"`
	OfficeHours string `json:"office_hours,omitempty" validate:"omitempty,max=500"`
}

// Teacher — доменная модель. Один-в-один с teachers.
type Teacher struct {
	ID         int64     `json:"id"`
	UserID     *int64    `json:"user_id,omitempty"`
	FullName   string    `json:"full_name"`
	Department string    `json:"department"`
	Position   string    `json:"position"`
	Contacts   Contacts  `json:"contacts"`
	PhotoURL   string    `json:"photo_url,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
}

// CreateTeacherRequest — DTO POST /api/v1/teachers.
type CreateTeacherRequest struct {
	UserID     *int64   `json:"user_id" validate:"omitempty,min=1"`
	FullName   string   `json:"full_name"  validate:"required,max=255"`
	Department string   `json:"department" validate:"required,max=255"`
	Position   string   `json:"position"   validate:"required,max=255"`
	Contacts   Contacts `json:"contacts"`
	PhotoURL   string   `json:"photo_url"  validate:"omitempty,url,max=1000"`
}

// UpdateTeacherRequest — PATCH /api/v1/teachers/{id}.
// Указатели — «не передано» vs «передано пустое».
type UpdateTeacherRequest struct {
	UserID     *int64    `json:"user_id"` // 0 → отвязать
	FullName   *string   `json:"full_name"  validate:"omitempty,max=255"`
	Department *string   `json:"department" validate:"omitempty,max=255"`
	Position   *string   `json:"position"   validate:"omitempty,max=255"`
	Contacts   *Contacts `json:"contacts"`
	PhotoURL   *string   `json:"photo_url"  validate:"omitempty,url,max=1000"`
}

// ListFilter — фильтры для GET /api/v1/teachers.
type ListFilter struct {
	Department string
	Query      string // поиск по full_name (ILIKE)
	Limit      int
	Offset     int
}

type ListResponse struct {
	Items  []Teacher `json:"items"`
	Total  int       `json:"total"`
	Limit  int       `json:"limit"`
	Offset int       `json:"offset"`
}
