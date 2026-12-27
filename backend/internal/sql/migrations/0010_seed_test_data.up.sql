-- 0010_seed_test_data.up.sql — тестовые данные для всех таблиц.
-- Все вставки идемпотентны: повторный прогон не задваивает записи.
BEGIN;

-- ============================================================
-- 1. Пользователи
-- ============================================================
INSERT INTO users (login, password, passport, img_photo, name, data, role_id, scopes)
VALUES
    ('admin_test',   '$2a$04$ss2eHkWjC5kwwR4HIGNpw.P5dC3qyWe8SnMZtdmlwPG0Pqb79wMoO', '1111 111111', NULL, 'Админ Тестов',        '{"department":"IT"}'::jsonb,      (SELECT id FROM roles WHERE name='admin'),     ARRAY[]::TEXT[]),
    ('moder_test',   '$2a$04$ss2eHkWjC5kwwR4HIGNpw.P5dC3qyWe8SnMZtdmlwPG0Pqb79wMoO', '2222 222222', NULL, 'Модератор Тестов',    '{"department":"Support"}'::jsonb, (SELECT id FROM roles WHERE name='moderator'), ARRAY[]::TEXT[]),
    ('client_test',  '$2a$04$ss2eHkWjC5kwwR4HIGNpw.P5dC3qyWe8SnMZtdmlwPG0Pqb79wMoO', '3333 333333', NULL, 'Клиент Тестов',       '{"group":"ИС-21"}'::jsonb,        (SELECT id FROM roles WHERE name='client'),    ARRAY[]::TEXT[]),
    ('teacher_test', '$2a$04$ss2eHkWjC5kwwR4HIGNpw.P5dC3qyWe8SnMZtdmlwPG0Pqb79wMoO', '4444 444444', NULL, 'Преподаватель Тестов','{"department":"Math"}'::jsonb,    (SELECT id FROM roles WHERE name='teacher'),   ARRAY[]::TEXT[]),
    ('client_test2', '$2a$04$ss2eHkWjC5kwwR4HIGNpw.P5dC3qyWe8SnMZtdmlwPG0Pqb79wMoO', '5555 555555', NULL, 'Клиент Второй',       '{"group":"ИС-22"}'::jsonb,        (SELECT id FROM roles WHERE name='client'),    ARRAY[]::TEXT[])
ON CONFLICT (login) DO NOTHING;

-- ============================================================
-- 2. Отзывы
--    В схеме: rating NOT NULL, CHECK 1.0..5.0 и шаг 0.5.
--    moderated_by / moderated_at удалены из схемы.
-- ============================================================
INSERT INTO reviews (key_id, sender_id, title, rating, description, status_id)
SELECT v.key_id, u.id, v.title, v.rating, v.description,
       (SELECT id FROM statuses WHERE name = v.status_name)
FROM (VALUES
    (101, 'client_test',  'Первый отзыв', 5.0, 'Отличный колледж, всё нравится',          'resolved'),
    (102, 'client_test',  'Второй отзыв', 4.0, 'Хотелось бы больше практики',             'in_progress'),
    (103, 'client_test2', 'Третий отзыв', 5.0, 'Аудитории чистые, преподаватели вежливые','new')
) AS v(key_id, login, title, rating, description, status_name)
JOIN users u ON u.login = v.login
WHERE NOT EXISTS (
    SELECT 1 FROM reviews r WHERE r.key_id = v.key_id AND r.title = v.title
);

-- ============================================================
-- 3. Мероприятия
-- ============================================================
INSERT INTO events (title, description, date_started, duration, place)
SELECT v.title, v.description, v.date_started, v.duration::interval, v.place
FROM (VALUES
    ('День открытых дверей', 'Приглашаем всех желающих',   now() + INTERVAL '1 day',  '2 hours',   'Актовый зал'),
    ('Хакатон TOP-2026',     '48 часов кодинга и пиццы',   now() + INTERVAL '7 days', '48 hours',  'Коворкинг'),
    ('Лекция по Go',         'Введение в конкурентность',  now() + INTERVAL '2 days', '90 minutes','Аудитория 201')
) AS v(title, description, date_started, duration, place)
WHERE NOT EXISTS (SELECT 1 FROM events e WHERE e.title = v.title);

-- ============================================================
-- 4. Точки на карте
-- ============================================================
INSERT INTO map_build (number, floor, building, coordinates, description)
SELECT v.number, v.floor, v.building, POINT(v.lon, v.lat), v.description
FROM (VALUES
    ('101', 1, 'Корпус А', 55.751, 37.618, 'Аудитория 101'),
    ('102', 1, 'Корпус А', 55.751, 37.619, 'Аудитория 102'),
    ('201', 2, 'Корпус А', 55.752, 37.620, 'Аудитория 201'),
    ('101', 1, 'Корпус Б', 55.753, 37.621, 'Аудитория 101 (Б)'),
    ('301', 3, 'Корпус Б', 55.754, 37.622, 'Аудитория 301')
) AS v(number, floor, building, lat, lon, description)
WHERE NOT EXISTS (
    SELECT 1 FROM map_build m
    WHERE m.number = v.number AND m.building = v.building AND m.floor = v.floor
);

-- ============================================================
-- 5. Доступность аудиторий
-- ============================================================
INSERT INTO room_availability
    (room_id, booking_id, start_at, end_at, status, booked_by, updated_by)
SELECT m.id,
       gen_random_uuid(),
       (v.date::date + v.start_time)::timestamptz,
       (v.date::date + v.start_time + v.duration)::timestamptz,
       v.status,
       (SELECT id FROM users WHERE login = 'admin_test'),
       (SELECT id FROM users WHERE login = 'admin_test')
FROM (VALUES
    ('101','Корпус А', CURRENT_DATE,                    TIME '09:00', INTERVAL '2 hours', 'free'),
    ('101','Корпус А', CURRENT_DATE + INTERVAL '1 day', TIME '10:00', INTERVAL '2 hours', 'busy'),
    ('102','Корпус А', CURRENT_DATE,                    TIME '12:00', INTERVAL '90 minutes','busy'),
    ('201','Корпус А', CURRENT_DATE,                    TIME '14:00', INTERVAL '1 hour',  'free'),
    ('101','Корпус Б', CURRENT_DATE,                    TIME '11:00', INTERVAL '2 hours', 'free')
) AS v(number, building, date, start_time, duration, status)
JOIN map_build m ON m.number = v.number AND m.building = v.building
WHERE NOT EXISTS (
    SELECT 1 FROM room_availability ra
    WHERE ra.room_id = m.id
      AND ra.start_at = (v.date::date + v.start_time)::timestamptz
);

-- ============================================================
-- 6. Преподаватели
-- ============================================================
INSERT INTO teachers (full_name, department, position, contacts, photo_url, user_id)
SELECT v.full_name, v.department, v.position, v.contacts::jsonb, NULL,
       (SELECT id FROM users WHERE login = NULLIF(v.user_login, ''))
FROM (VALUES
    ('Иванов Иван Иванович',    'Математика',  'Старший преподаватель',
     '{"email":"ivanov@example.com","phone":"+7-900-000-00-01"}', 'teacher_test'),
    ('Петров Пётр Петрович',    'Информатика', 'Доцент',
     '{"email":"petrov@example.com"}', ''),
    ('Сидоров Сидор Сидорович', 'Физика',      'Профессор',
     '{"email":"sidorov@example.com"}', '')
) AS v(full_name, department, position, contacts, user_login)
WHERE NOT EXISTS (SELECT 1 FROM teachers t WHERE t.full_name = v.full_name);

-- ============================================================
-- 7. Вопросы (qa_a)
-- ============================================================
INSERT INTO qa_a (key_id, sender_id, content, answer, answered_at)
SELECT v.key_id, u.id, v.content, v.answer, v.answered_at
FROM (VALUES
    (1, 'client_test',  'Как записаться на курс?',       'Через личный кабинет.',    now() - INTERVAL '1 hour'),
    (1, 'client_test2', 'Где посмотреть расписание?',    'В разделе «Расписание».',  now() - INTERVAL '30 minutes'),
    (1, 'client_test',  'Кто куратор моей группы?',      NULL,                       NULL)
) AS v(key_id, login, content, answer, answered_at)
JOIN users u ON u.login = v.login
WHERE NOT EXISTS (SELECT 1 FROM qa_a q WHERE q.content = v.content);

-- ============================================================
-- 8. FAQ
-- ============================================================
INSERT INTO faq (question_id, category_id)
SELECT q.id, (SELECT id FROM question_categories WHERE name = v.category_name)
FROM (VALUES
    ('Как записаться на курс?',    'категория1'),
    ('Где посмотреть расписание?', 'категория2')
) AS v(question_content, category_name)
JOIN qa_a q ON q.content = v.question_content
WHERE q.answer IS NOT NULL
  AND NOT EXISTS (SELECT 1 FROM faq f WHERE f.question_id = q.id);

-- ============================================================
-- 9. Уведомления
-- ============================================================
INSERT INTO notifications (user_id, kind, payload, read_at)
SELECT u.id, v.kind, v.payload::jsonb, CASE WHEN v.is_read THEN now() ELSE NULL END
FROM (VALUES
    ('client_test',  'welcome',     '{"message":"Добро пожаловать!"}',                 true),
    ('client_test',  'qa_answered', '{"qa_id":1,"message":"На ваш вопрос ответили"}',  false),
    ('teacher_test', 'schedule',    '{"message":"Расписание изменено"}',               false)
) AS v(login, kind, payload, is_read)
JOIN users u ON u.login = v.login
WHERE NOT EXISTS (
    SELECT 1 FROM notifications n
    WHERE n.user_id = u.id AND n.kind = v.kind
);

-- ============================================================
-- 10. Responders
-- ============================================================
INSERT INTO responders (responder_id, client_id)
SELECT t.id, c.id
FROM (VALUES
    ('teacher_test', 'client_test'),
    ('teacher_test', 'client_test2')
) AS v(responder_login, client_login)
JOIN users t ON t.login = v.responder_login
JOIN users c ON c.login = v.client_login
WHERE NOT EXISTS (
    SELECT 1 FROM responders r
    WHERE r.responder_id = t.id AND r.client_id = c.id
);

-- ============================================================
-- 11. Feedback
--     В схеме остались только key_id, sender_id, title,
--     description, status_id, created_at.
-- ============================================================
INSERT INTO feedback (key_id, sender_id, title, description, status_id)
SELECT v.key_id, u.id, v.title, v.description,
       (SELECT id FROM statuses WHERE name = v.status_name)
FROM (VALUES
    (201, 'client_test',  'Предложение по расписанию', 'Хотелось бы больше пар вечером',       'new'),
    (202, 'client_test2', 'Жалоба на шум',             'В аудитории 101 шумно после 18:00',   'in_progress'),
    (203, 'client_test',  'Идея для мероприятия',      'Провести хакатон по Go',               'resolved'),
    (204, 'client_test2', 'Дублирующее обращение',     'Уже писал, но не получил ответа',      'rejected')
) AS v(key_id, login, title, description, status_name)
JOIN users u ON u.login = v.login
WHERE NOT EXISTS (
    SELECT 1 FROM feedback f WHERE f.key_id = v.key_id AND f.title = v.title
);

COMMIT;