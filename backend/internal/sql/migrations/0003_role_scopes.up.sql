-- 0003_role_scopes.up.sql
BEGIN;
-- 1) Скоупы на роли
ALTER TABLE roles
    ADD COLUMN IF NOT EXISTS scopes TEXT[] NOT NULL DEFAULT ARRAY[]::TEXT[];

CREATE INDEX IF NOT EXISTS idx_roles_scopes ON roles USING GIN(scopes);

-- На случай, если scopes осталась от прошлой версии миграции с другим CHECK
DROP TABLE IF EXISTS scopes;

CREATE TABLE scopes (
    name        VARCHAR(100) PRIMARY KEY,
    module      VARCHAR(50)  NOT NULL,
    action      VARCHAR(20)  NOT NULL,
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT now(),
    CONSTRAINT scopes_action_chk CHECK (action IN ('read','write','admin','manage'))
);

CREATE INDEX IF NOT EXISTS idx_scopes_module ON scopes(module);

INSERT INTO scopes (name, module, action) VALUES
    ('feedback:read','feedback','read'),
    ('feedback:write','feedback','write'),
    ('feedback:admin','feedback','admin'),

    ('reviews:read','reviews','read'),
    ('reviews:write','reviews','write'),
    ('reviews:admin','reviews','admin'),

    ('map:read','map','read'),
    ('map:write','map','write'),
    ('map:admin','map','admin'),


    ('teachers:read','teachers','read'),
    ('teachers:write','teachers','write'),
    ('teachers:admin','teachers','admin'),

    ('events:read','events','read'),
    ('events:write','events','write'),
    ('events:admin','events','admin'),

    ('users:read','users','read'),
    ('users:write','users','write'),
    ('users:admin','users','admin'),
    -- qa: только super-admin (через '*:*'): ответы, FAQ, категории
    ('qa:manage','qa','manage')
ON CONFLICT (name) DO NOTHING;

COMMIT;
