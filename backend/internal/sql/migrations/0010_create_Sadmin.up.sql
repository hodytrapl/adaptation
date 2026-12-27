INSERT INTO users (
    login,
    password,
    passport,
    img_photo,
    name,
    data,
    role_id,
    scopes,
    created_at
) VALUES (
    'superadmin',
    '$2a$04$ss2eHkWjC5kwwR4HIGNpw.P5dC3qyWe8SnMZtdmlwPG0Pqb79wMoO', -- замените на реальный bcrypt/argon2 хэш пароля
    '0000 000000',                                                     -- серия и номер паспорта (или NULL)
    'https://example.com',                      -- ссылка на фото (или NULL)
    'Главный Администратор',
    '{"department": "IT", "is_system": true}'::jsonb,                  -- любые доп. данные в JSON
    (SELECT id FROM roles WHERE name = 'super-admin'),                 -- подтянет ID роли super-admin
    ARRAY['*:*'],                                                      -- персональные права (если бэкенд проверяет их поверх роли)
    now()
)
ON CONFLICT (login) DO UPDATE SET
    role_id = EXCLUDED.role_id,
    scopes  = EXCLUDED.scopes;