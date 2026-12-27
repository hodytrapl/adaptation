-- 0002_seed_lookup.down.sql
BEGIN;
DELETE FROM question_categories WHERE name IN ('категория1','категория2');
DELETE FROM statuses   WHERE name IN ('new','in_progress','resolved','rejected');
DELETE FROM roles      WHERE name IN ('admin','super-admin','client','moderator','teacher');
COMMIT;