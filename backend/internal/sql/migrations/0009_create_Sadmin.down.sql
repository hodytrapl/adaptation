BEGIN;

DELETE FROM users WHERE login = 'superadmin';

COMMIT;