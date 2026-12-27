BEGIN;

ALTER TABLE reviews
  ADD COLUMN moderated_by  BIGINT REFERENCES users(id) ON DELETE SET NULL,
  ADD COLUMN moderated_at  TIMESTAMPTZ;

CREATE INDEX idx_reviews_moderated_by
  ON reviews(moderated_by)
  WHERE moderated_by IS NOT NULL;

CREATE INDEX idx_reviews_unmoderated
  ON reviews(created_at DESC)
  WHERE moderated_at IS NULL;

COMMIT;