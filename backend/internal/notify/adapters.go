package notify

import (
	"context"

	"task-manager/internal/feedback"
)

// ---- FeedbackAdapter ----

// FeedbackAdapter реализует feedback.Notifier поверх Service.
//
// Политика: FeedbackCreated — no-op,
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
	_ feedback.Notifier = (*FeedbackAdapter)(nil)
)
