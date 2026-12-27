-- 0010_seed_test_data.down.sql
BEGIN;

DELETE FROM responders
WHERE responder_id IN (SELECT id FROM users WHERE login = 'teacher_test')
   OR client_id    IN (SELECT id FROM users WHERE login IN ('client_test','client_test2'));

DELETE FROM notifications
WHERE user_id IN (SELECT id FROM users
                  WHERE login IN ('client_test','client_test2','teacher_test','admin_test','moder_test'));

DELETE FROM faq
WHERE question_id IN (SELECT id FROM qa_a
                      WHERE content IN ('Как записаться на курс?','Где посмотреть расписание?'));

DELETE FROM qa_a
WHERE content IN ('Как записаться на курс?','Где посмотреть расписание?','Кто куратор моей группы?');

DELETE FROM teachers
WHERE full_name IN ('Иванов Иван Иванович','Петров Пётр Петрович','Сидоров Сидор Сидорович');

DELETE FROM room_availability
WHERE room_id IN (SELECT id FROM map_build
                  WHERE (number, building) IN
                      (('101','Корпус А'),('102','Корпус А'),('201','Корпус А'),('101','Корпус Б')));

DELETE FROM map_build
WHERE (number, building, floor) IN
      (('101','Корпус А',1),('102','Корпус А',1),('201','Корпус А',2),
       ('101','Корпус Б',1),('301','Корпус Б',3));

DELETE FROM events
WHERE title IN ('День открытых дверей','Хакатон TOP-2026','Лекция по Go');

DELETE FROM reviews
WHERE title IN ('Первый отзыв','Второй отзыв','Третий отзыв');

DELETE FROM feedback
WHERE title IN ('Предложение по расписанию',
                'Жалоба на шум',
                'Идея для мероприятия',
                'Дублирующее обращение');

DELETE FROM users
WHERE login IN ('admin_test','moder_test','client_test','teacher_test','client_test2');

COMMIT;