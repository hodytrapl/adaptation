BEGIN;

-- Ответ на вопрос. Кто именно ответил, не храним (отвечает только super-admin).
ALTER TABLE qa_a
    ADD COLUMN IF NOT EXISTS answer      TEXT,           -- NULL, пока не ответили
    ADD COLUMN IF NOT EXISTS answered_at TIMESTAMPTZ;

-- Вопрос может быть без автора (гость).
ALTER TABLE qa_a ALTER COLUMN sender_id DROP NOT NULL;

-- Выборка вопросов по статусу (new для super-admin)
CREATE INDEX IF NOT EXISTS idx_qa_a_status_created
    ON qa_a(status_id, created_at DESC);

COMMIT;