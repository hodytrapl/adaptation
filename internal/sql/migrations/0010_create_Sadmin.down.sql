BEGIN;

DELETE FROM users
WHERE login = 'superadmin'
  AND data->>'is_system' = 'true';

COMMIT;