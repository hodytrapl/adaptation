ALTER TABLE reviews
  ADD COLUMN assignee_id  BIGINT REFERENCES users(id) ON DELETE SET NULL,
  ADD COLUMN assigned_at  TIMESTAMPTZ,
  ADD COLUMN resolved_at  TIMESTAMPTZ,
  ADD COLUMN resolved_by  BIGINT REFERENCES users(id) ON DELETE SET NULL,
  ADD COLUMN notified_at TIMESTAMPTZ;

CREATE INDEX idx_reviews_assignee
  ON reviews(assignee_id)
  WHERE assignee_id IS NOT NULL;

CREATE INDEX idx_reviews_resolved_by
  ON reviews(resolved_by)
  WHERE resolved_by IS NOT NULL;

CREATE INDEX idx_reviews_stale_notified
  ON reviews(created_at)
  WHERE status_id = 1 AND notified_at IS NULL;