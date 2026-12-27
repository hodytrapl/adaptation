DROP INDEX IF EXISTS idx_reviews_resolved_by;
DROP INDEX IF EXISTS idx_reviews_assignee;
DROP INDEX IF EXISTS idx_reviews_stale_notified;
ALTER TABLE reviews
  DROP COLUMN IF EXISTS resolved_by,
  DROP COLUMN IF EXISTS resolved_at,
  DROP COLUMN IF EXISTS assigned_at,
  DROP COLUMN IF EXISTS assignee_id,
  DROP COLUMN IF EXISTS notified_at;