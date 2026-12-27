BEGIN;

-- reviews:write — это модерация. Создание отзыва публичное, scope для него не нужен.
UPDATE roles SET scopes = array_remove(scopes, 'reviews:write')
WHERE name IN ('client', 'teacher');

COMMIT;
