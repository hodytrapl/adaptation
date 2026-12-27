BEGIN;

DROP INDEX IF EXISTS idx_feedback_stale_notified;
DROP INDEX IF EXISTS idx_feedback_resolved_by;
DROP INDEX IF EXISTS idx_feedback_assignee;

ALTER TABLE feedback
  DROP COLUMN IF EXISTS notified_at,
  DROP COLUMN IF EXISTS resolved_by,
  DROP COLUMN IF EXISTS resolved_at,
  DROP COLUMN IF EXISTS assigned_at,
  DROP COLUMN IF EXISTS assignee_id;

COMMIT;