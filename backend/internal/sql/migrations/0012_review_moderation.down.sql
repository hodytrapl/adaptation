BEGIN;

DROP INDEX IF EXISTS idx_reviews_unmoderated;
DROP INDEX IF EXISTS idx_reviews_moderated_by;

ALTER TABLE reviews
  DROP COLUMN IF EXISTS moderated_at,
  DROP COLUMN IF EXISTS moderated_by;

COMMIT;