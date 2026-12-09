BEGIN;

-- Ответ на вопрос. Кто именно ответил, не храним (отвечает только super-admin).
ALTER TABLE qa_a
    ADD COLUMN IF NOT EXISTS answer      TEXT,
    ADD COLUMN IF NOT EXISTS answered_at TIMESTAMPTZ;

ALTER TABLE qa_a ALTER COLUMN sender_id DROP NOT NULL;


COMMIT; 