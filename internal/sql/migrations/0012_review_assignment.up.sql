ALTER TABLE reviews
  ADD COLUMN assignee_id  BIGINT REFERENCES users(id) ON DELETE SET NULL,
  ADD COLUMN assigned_at  TIMESTAMPTZ;

CREATE INDEX idx_reviews_assignee
  ON reviews(assignee_id)
  WHERE assignee_id IS NOT NULL;