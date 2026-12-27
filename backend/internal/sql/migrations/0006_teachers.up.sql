BEGIN;

CREATE TABLE teachers (
    id          BIGSERIAL    PRIMARY KEY,
    user_id     BIGINT       UNIQUE REFERENCES users(id) ON DELETE SET NULL,

    full_name   VARCHAR(255) NOT NULL,
    department  VARCHAR(255) NOT NULL,
    position    VARCHAR(255) NOT NULL,
    contacts    JSONB        NOT NULL DEFAULT '{}'::jsonb,
    photo_url   TEXT,
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT now()
);

CREATE INDEX idx_teachers_department      ON teachers(department);
CREATE INDEX idx_teachers_full_name_lower ON teachers(lower(full_name));


-- =========================================================
-- Триггер: если teacher.user_id задан → у юзера должна быть role=teacher.
-- FK не умеет смотреть users → roles, поэтому триггер.
-- =========================================================

CREATE FUNCTION check_teacher_user_role() RETURNS TRIGGER AS $$
DECLARE
    r_name TEXT;
BEGIN
    IF NEW.user_id IS NULL THEN
        RETURN NEW;
    END IF;

    SELECT r.name INTO r_name
    FROM users u
    JOIN roles r ON r.id = u.role_id
    WHERE u.id = NEW.user_id;

    IF r_name IS NULL THEN
        RAISE EXCEPTION 'users.id=% not found', NEW.user_id;
    END IF;
    IF r_name <> 'teacher' THEN
        RAISE EXCEPTION 'user % has role %, expected teacher', NEW.user_id, r_name;
    END IF;

    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_teachers_check_user_role
    BEFORE INSERT OR UPDATE OF user_id ON teachers
    FOR EACH ROW EXECUTE FUNCTION check_teacher_user_role();

COMMIT;