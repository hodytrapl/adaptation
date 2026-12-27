// Package qa — модуль «Вопрос-ответ» (лёгкая техподдержка + FAQ).
//
// Вопрос задаёт залогиненный пользователь, отвечает только super-admin
// (скоуп qa:manage). Ответ видит только автор вопроса.
// Super-admin может перенести отвеченный вопрос в FAQ (таблица faq) и выбрать
// категорию: тогда вопрос и ответ становятся публичными, без автора.
package qa

import "time"

const (
	defaultLimit = 20
	maxLimit     = 100
)

// normalizePaging приводит limit/offset к допустимым значениям.
// Используется и в storage, и в service, чтобы правила были в одном месте.
func normalizePaging(limit, offset int) (int, int) {
	if limit <= 0 || limit > maxLimit {
		limit = defaultLimit
	}
	if offset < 0 {
		offset = 0
	}
	return limit, offset
}

// QA — вопрос пользователя и ответ на него. Один-в-один с таблицей qa_a.
//
// Answer == nil и AnsweredAt == nil → ответа ещё нет (отдельного статуса нет).
type QA struct {
	ID         int64      `json:"id"`
	KeyID      int64      `json:"key_id"`
	SenderID   int64      `json:"sender_id"`
	Content    string     `json:"content"`
	Answer     *string    `json:"answer"`
	AnsweredAt *time.Time `json:"answered_at"`
	CreatedAt  time.Time  `json:"created_at"`
}

// CreateQARequest — POST /api/v1/qa. Автор берётся из токена, не из тела.
type CreateQARequest struct {
	KeyID   int64  `json:"key_id"  validate:"required,min=1"`
	Content string `json:"content" validate:"required,max=10000"`
}

// AnswerQARequest — POST /api/v1/qa/{id}/answer (super-admin).
type AnswerQARequest struct {
	Answer string `json:"answer" validate:"required,max=10000"`
}

// Category — категория частых вопросов (таблица question_categories).
type Category struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
}

// CategoryRequest — тело POST/PUT для категорий (super-admin).
type CategoryRequest struct {
	Name string `json:"name" validate:"required,max=100"`
}

// FAQItem — частый вопрос: вопрос + ответ + категория. Без sender_id: публичный.
type FAQItem struct {
	ID         int64     `json:"id"`
	QuestionID int64     `json:"question_id"`
	CategoryID int64     `json:"category_id"`
	Content    string    `json:"content"`
	Answer     string    `json:"answer"`
	CreatedAt  time.Time `json:"created_at"`
}

// MoveToFAQRequest — POST /api/v1/qa/{id}/faq (super-admin).
// Повторный вызов с другой категорией «переносит» вопрос.
type MoveToFAQRequest struct {
	CategoryID int64 `json:"category_id" validate:"required,min=1"`
}

// AdminFilter — фильтр списка для super-admin.
// Answered: nil — все, true — только отвеченные, false — только без ответа.
type AdminFilter struct {
	Answered *bool
	Limit    int
	Offset   int
}

// FAQFilter — фильтр публичного списка FAQ.
type FAQFilter struct {
	CategoryID int64
	Limit      int
	Offset     int
}

// QAPage — страница вопросов.
type QAPage struct {
	Items  []QA `json:"items"`
	Total  int  `json:"total"`
	Limit  int  `json:"limit"`
	Offset int  `json:"offset"`
}

// FAQPage — страница частых вопросов.
type FAQPage struct {
	Items  []FAQItem `json:"items"`
	Total  int       `json:"total"`
	Limit  int       `json:"limit"`
	Offset int       `json:"offset"`
}
