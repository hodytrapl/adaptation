BEGIN;

ALTER TABLE feedback
  ADD COLUMN assignee_id  BIGINT REFERENCES users(id) ON DELETE SET NULL,
  ADD COLUMN assigned_at  TIMESTAMPTZ,
  ADD COLUMN resolved_at  TIMESTAMPTZ,
  ADD COLUMN resolved_by  BIGINT REFERENCES users(id) ON DELETE SET NULL,
  ADD COLUMN notified_at  TIMESTAMPTZ;

CREATE INDEX idx_feedback_assignee
  ON feedback(assignee_id)
  WHERE assignee_id IS NOT NULL;

CREATE INDEX idx_feedback_resolved_by
  ON feedback(resolved_by)
  WHERE resolved_by IS NOT NULL;

CREATE INDEX idx_feedback_stale_notified
  ON feedback(status_id, created_at)
  WHERE notified_at IS NULL;

COMMIT;