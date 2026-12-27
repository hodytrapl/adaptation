-- =====================================================================
-- 0001_init.up.sql
-- Схема сервиса Task Manager: справочники, пользователи и доменные сущности
-- =====================================================================

BEGIN;

-- ---------------------------------------------------------------------
-- Расширения (нужны для gen_random_uuid(), если PK — uuid)
-- ---------------------------------------------------------------------
CREATE EXTENSION IF NOT EXISTS "pgcrypto";
CREATE EXTENSION IF NOT EXISTS btree_gist;

-- ---------------------------------------------------------------------
-- Справочники (lookup tables)
-- ---------------------------------------------------------------------

-- roles — роли пользователей
CREATE TABLE IF NOT EXISTS roles (
    id          BIGSERIAL    PRIMARY KEY,
    name        VARCHAR(100) NOT NULL UNIQUE,
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT now()
);

-- statuses — статусы отзывов (reviews)
CREATE TABLE IF NOT EXISTS statuses (
    id          BIGSERIAL    PRIMARY KEY,
    name        VARCHAR(100) NOT NULL UNIQUE,
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT now()
);

-- question_categories  — категории частых вопросов (FAQ)
CREATE TABLE IF NOT EXISTS question_categories  (
    id          BIGSERIAL    PRIMARY KEY,
    name        VARCHAR(100) NOT NULL UNIQUE,
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT now()
);

-- ---------------------------------------------------------------------
-- users — пользователи
-- ---------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS users (
    id          BIGSERIAL    PRIMARY KEY,
    login       VARCHAR(100) NOT NULL UNIQUE,
    password    VARCHAR(255) NOT NULL,                 -- хранить ХЭШ, не plaintext!
    passport    VARCHAR(50),
    img_photo   TEXT,
    name        VARCHAR(255) NOT NULL,
    data        JSONB        NOT NULL DEFAULT '{}'::jsonb,
    role_id     BIGINT       REFERENCES roles(id) ON DELETE SET NULL,
    scopes      TEXT[]       NOT NULL DEFAULT ARRAY[]::TEXT[],
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_users_role_id   ON users(role_id);
CREATE INDEX IF NOT EXISTS idx_users_scopes    ON users USING GIN(scopes);
CREATE INDEX IF NOT EXISTS idx_users_data_gin  ON users USING GIN(data);

-- ---------------------------------------------------------------------
-- feedback — предложения
-- ---------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS feedback (
    id              BIGSERIAL    PRIMARY KEY,
    key_id          BIGINT       NOT NULL,             -- внешний идентификатор ключа/объекта
    sender_id       BIGINT       NOT NULL REFERENCES users(id)      ON DELETE RESTRICT,
    title           VARCHAR(500) NOT NULL,
    description     TEXT         NOT NULL DEFAULT '',
    status_id       BIGINT       NOT NULL REFERENCES statuses(id)   ON DELETE RESTRICT,
    created_at      TIMESTAMPTZ  NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_feedback_key_id        ON feedback(key_id);
CREATE INDEX IF NOT EXISTS idx_feedback_sender_id     ON feedback(sender_id);
CREATE INDEX IF NOT EXISTS idx_feedback_status_id     ON feedback(status_id);
CREATE INDEX IF NOT EXISTS idx_feedback_created_at    ON feedback(created_at DESC);


-- ---------------------------------------------------------------------
-- reviews — отзывы / обращения
-- ---------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS reviews (
    id              BIGSERIAL    PRIMARY KEY,
    key_id          BIGINT       NOT NULL,             -- внешний идентификатор ключа/объекта
    sender_id       BIGINT       NOT NULL REFERENCES users(id)      ON DELETE RESTRICT,
    title           VARCHAR(500) NOT NULL,
    rating          NUMERIC(2,1) NOT NULL,
    description     TEXT         NOT NULL DEFAULT '',
    status_id       BIGINT       NOT NULL REFERENCES statuses(id)   ON DELETE RESTRICT,
    created_at      TIMESTAMPTZ  NOT NULL DEFAULT now(),

    CONSTRAINT reviews_rating_range CHECK (rating BETWEEN 1.0 AND 5.0),
    CONSTRAINT reviews_rating_step  CHECK ((rating * 2) = FLOOR(rating * 2))
);

CREATE INDEX IF NOT EXISTS idx_reviews_key_id        ON reviews(key_id);
CREATE INDEX IF NOT EXISTS idx_reviews_sender_id     ON reviews(sender_id);
CREATE INDEX IF NOT EXISTS idx_reviews_status_id     ON reviews(status_id);
CREATE INDEX IF NOT EXISTS idx_reviews_rating        ON reviews(rating);
CREATE INDEX IF NOT EXISTS idx_reviews_created_at    ON reviews(created_at DESC);


-- ---------------------------------------------------------------------
-- events — события
-- ---------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS events (
    id            BIGSERIAL    PRIMARY KEY,
    title         VARCHAR(500) NOT NULL,
    description   TEXT         NOT NULL DEFAULT '',
    date_started  TIMESTAMPTZ  NOT NULL,
    duration      INTERVAL     NOT NULL DEFAULT INTERVAL '0',
    place         VARCHAR(500) NOT NULL DEFAULT '',
    created_at    TIMESTAMPTZ  NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_events_date_started ON events(date_started);
CREATE INDEX IF NOT EXISTS idx_events_created_at   ON events(created_at DESC);

-- ---------------------------------------------------------------------
-- map_build — точки на карте (здания/этажи)
-- ---------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS map_build (
    id           BIGSERIAL    PRIMARY KEY,
    number       VARCHAR(50)  NOT NULL,
    floor        INTEGER      NOT NULL DEFAULT 0,
    building     VARCHAR(100) NOT NULL,
    coordinates  POINT        NOT NULL,
    description  TEXT         NOT NULL DEFAULT '',
    created_at   TIMESTAMPTZ  NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_map_build_number   ON map_build(number);
CREATE INDEX IF NOT EXISTS idx_map_build_building ON map_build(building);

-- ---------------------------------------------------------------------
-- qa_a — вопросы/ответы (лёгкая техподдержка).
-- Без темы, статуса и категории: вопрос задаёт залогиненный пользователь,
-- отвечает super-admin (кто именно — не храним). Ответ видит только автор.
-- Состояние «отвечен» = answer IS NOT NULL.
-- ---------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS qa_a (
    id           BIGSERIAL    PRIMARY KEY,
    key_id       BIGINT       NOT NULL,
    sender_id    BIGINT       NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    content      TEXT         NOT NULL,                -- текст вопроса
    answer       TEXT,                                 -- NULL, пока не ответили
    answered_at  TIMESTAMPTZ,
    created_at   TIMESTAMPTZ  NOT NULL DEFAULT now(),
    CONSTRAINT qa_a_answer_consistent CHECK ((answer IS NULL) = (answered_at IS NULL))
);

CREATE INDEX IF NOT EXISTS idx_qa_a_key_id          ON qa_a(key_id);
CREATE INDEX IF NOT EXISTS idx_qa_a_sender_created  ON qa_a(sender_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_qa_a_created_at      ON qa_a(created_at DESC);
-- очередь super-admin'а: вопросы без ответа
CREATE INDEX IF NOT EXISTS idx_qa_a_unanswered      ON qa_a(created_at DESC) WHERE answer IS NULL;

-- ---------------------------------------------------------------------
-- faq — частые вопросы: отвеченный вопрос + его категория.
-- Попадает сюда только по решению super-admin; после этого публичен.
-- ---------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS faq (
    id           BIGSERIAL   PRIMARY KEY,
    question_id  BIGINT      NOT NULL UNIQUE REFERENCES qa_a(id)               ON DELETE CASCADE,
    category_id  BIGINT      NOT NULL        REFERENCES question_categories(id) ON DELETE RESTRICT,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_faq_category_id ON faq(category_id);

-- ---------------------------------------------------------------------
-- responders — связка "исполнитель -> клиент"
-- ---------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS responders (
    id            BIGSERIAL   PRIMARY KEY,
    responder_id  BIGINT      NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    client_id     BIGINT      NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT responders_responder_client_uniq UNIQUE (responder_id, client_id),
    CONSTRAINT responders_no_self CHECK (responder_id <> client_id)
);

CREATE INDEX IF NOT EXISTS idx_responders_responder_id ON responders(responder_id);
CREATE INDEX IF NOT EXISTS idx_responders_client_id    ON responders(client_id);

COMMIT;
