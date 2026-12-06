-- 0009_notifications.down.sql
BEGIN;
DROP TABLE IF EXISTS notifications;

-- вернуть скоуп, который убрал up
UPDATE roles
SET scopes = array_append(scopes, 'users:admin')
WHERE name = 'admin' AND NOT ('users:admin' = ANY(scopes));
COMMIT;
