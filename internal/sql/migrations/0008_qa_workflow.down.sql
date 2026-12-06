BEGIN;
DROP INDEX IF EXISTS idx_qa_a_status_created;

ALTER TABLE qa_a
    DROP COLUMN IF EXISTS answer,
    DROP COLUMN IF EXISTS answered_at;

-- упадёт, если уже есть вопросы без автора (sender_id IS NULL)
ALTER TABLE qa_a ALTER COLUMN sender_id SET NOT NULL;
COMMIT;