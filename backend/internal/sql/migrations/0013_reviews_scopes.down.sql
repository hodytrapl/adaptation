BEGIN;

UPDATE roles SET scopes = array_append(scopes, 'reviews:write')
WHERE name IN ('client', 'teacher') AND NOT ('reviews:write' = ANY(scopes));

COMMIT;
