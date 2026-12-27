package notify

import (
	"context"

	"task-manager/internal/feedback"
	"task-manager/internal/reviews"
)

// ---- ReviewsAdapter ----

// ReviewsAdapter реализует reviews.Notifier поверх Service.
//
// ReviewCreated — no-op: политика «кому слать» вне scope модуля.
// ReviewStale — адресное уведомление автору отзыва.
type ReviewsAdapter struct{ svc *Service }

func NewReviewsAdapter(svc *Service) *ReviewsAdapter { return &ReviewsAdapter{svc: svc} }

func (a *ReviewsAdapter) ReviewCreated(_ context.Context, _ *reviews.Review) error {
	// no-op: адресат не определён.
	return nil
}

func (a *ReviewsAdapter) ReviewStale(ctx context.Context, rv *reviews.Review) error {
	if rv == nil || rv.SenderID == 0 {
		return nil
	}
	return a.svc.Notify(ctx, rv.SenderID, KindReviewStale, map[string]any{
		"review_id":  rv.ID,
		"title":      rv.Title,
		"created_at": rv.CreatedAt,
	})
}

// ---- FeedbackAdapter ----

// FeedbackAdapter реализует feedback.Notifier поверх Service.
//
// Политика та же, что и в ReviewsAdapter: FeedbackCreated — no-op,
// FeedbackStale — адресное уведомление автору предложения.
type FeedbackAdapter struct{ svc *Service }

func NewFeedbackAdapter(svc *Service) *FeedbackAdapter { return &FeedbackAdapter{svc: svc} }

func (a *FeedbackAdapter) FeedbackCreated(_ context.Context, _ *feedback.Feedback) error {
	// no-op: адресат не определён.
	return nil
}

func (a *FeedbackAdapter) FeedbackStale(ctx context.Context, fb *feedback.Feedback) error {
	if fb == nil || fb.SenderID == 0 {
		return nil
	}
	return a.svc.Notify(ctx, fb.SenderID, KindFeedbackStale, map[string]any{
		"feedback_id": fb.ID,
		"title":       fb.Title,
		"created_at":  fb.CreatedAt,
	})
}

// Compile-time проверки контрактов.
var (
	_ reviews.Notifier  = (*ReviewsAdapter)(nil)
	_ feedback.Notifier = (*FeedbackAdapter)(nil)
)
