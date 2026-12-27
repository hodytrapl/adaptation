/* ==========================================================================
   API.JS — репозитории данных (localStorage) + общие справочники
   Экспорт: window.AppApi
   ========================================================================== */
(function (global) {
    'use strict';
    const { readJsonStorage, writeJsonStorage, generateId, formatToday } = global.AppUtils;

    /* ===== Справочник: план этажей (используется на Home + Map) ===== */
    const FLOORS = {
        1: {
            left: [
                { code: '01', name: 'Аудитория - 01', status: 'free', note: 'Компьютерный класс Python / AI' },
                { code: '02', name: 'Аудитория - 02', status: 'busy', note: 'Лекция: Веб-разработка (Frontend)' },
                { code: '03', name: 'Аудитория - 03', status: 'busy', note: 'Графический дизайн и 3D-моделирование' },
                { code: '04', name: 'Аудитория - 04', status: 'free', note: 'Лаборатория кибербезопасности' }
            ],
            large: { code: '05', name: 'Аудитория - 05', status: 'free', note: 'Главный лекционный зал' },
            admin: { code: 'Администрация', name: 'Администрация', status: 'free', note: 'Деканат и приёмная комиссия' }
        },
        2: {
            left: [
                { code: '201', name: 'Аудитория - 201', status: 'free', note: 'Кабинет математики' },
                { code: '202', name: 'Аудитория - 202', status: 'busy', note: 'Английский язык, группа П-21' },
                { code: '203', name: 'Аудитория - 203', status: 'free', note: 'Компьютерные сети' },
                { code: '204', name: 'Аудитория - 204', status: 'busy', note: 'Базы данных, практика' }
            ],
            large: { code: '205', name: 'Аудитория - 205', status: 'free', note: 'Лаборатория робототехники' },
            admin: { code: 'Преподавательская', name: 'Преподавательская', status: 'free', note: 'Комната преподавателей, 2 этаж' }
        },
        3: {
            left: [
                { code: '301', name: 'Аудитория - 301', status: 'free', note: 'Библиотека и читальный зал' },
                { code: '302', name: 'Аудитория - 302', status: 'busy', note: 'Репетиция в актовом зале' },
                { code: '303', name: 'Аудитория - 303', status: 'free', note: 'Студенческий коворкинг' },
                { code: '304', name: 'Аудитория - 304', status: 'free', note: 'Медиастудия' }
            ],
            large: { code: '305', name: 'Аудитория - 305', status: 'busy', note: 'Конференц-зал, собрание студсовета' },
            admin: { code: 'Методический отдел', name: 'Методический отдел', status: 'free', note: 'Учебная часть, 3 этаж' }
        }
    };

    /* ===== Дефолтные отзывы ===== */
    const DEFAULT_REVIEWS = [
        { name: 'Анатолий Ф.', text: 'В аудитории 02 не хватает розеток для ноутбуков на задних рядах.', rating: 4, date: '20.02.2024', status: 'pending' },
        { name: 'Петр Ф.', text: 'Удобно смотреть, свободна ли аудитория, прямо на карте этажа.', rating: 5, date: '18.02.2024', status: 'approved' },
        { name: 'Катя Ф.', text: 'Предлагаю открыть кружок по кибербезопасности по вечерам.', rating: 5, date: '20.02.2024', status: 'new' }
    ];

    const REVIEW_STATUS_LABELS = {
        pending: ['В работе', 'review-badge review-badge--pending'],
        approved: ['Одобрено', 'review-badge review-badge--approved'],
        new: ['Новое', 'review-badge review-badge--new']
    };

    /* ===== Репозиторий отзывов ===== */
    const REVIEWS_KEY = 'topReviews';
    const ReviewRepository = {
        getAll() {
            const data = readJsonStorage(REVIEWS_KEY, null);
            if (Array.isArray(data) && data.length) return data.slice();
            return DEFAULT_REVIEWS.slice();
        },
        saveAll(list) {
            return writeJsonStorage(REVIEWS_KEY, list);
        },
        add(review) {
            const list = this.getAll();
            list.unshift({
                ...review,
                date: review.date || formatToday(),
                status: review.status || 'new'
            });
            this.saveAll(list);
            return list;
        }
    };

    /* ===== Репозиторий преподавателей ===== */
    const TEACHERS_KEY = 'topTeachers';
    const TeacherRepository = {
        getAll() {
            const data = readJsonStorage(TEACHERS_KEY, []);
            return Array.isArray(data) ? data : [];
        },
        saveAll(list) {
            return writeJsonStorage(TEACHERS_KEY, list);
        },
        upsert(teacher) {
            const list = this.getAll();
            if (teacher.id) {
                const i = list.findIndex(t => String(t.id) === String(teacher.id));
                if (i !== -1) {
                    list[i] = { ...list[i], ...teacher, updatedAt: new Date().toISOString() };
                }
            } else {
                list.push({ ...teacher, id: generateId(), createdAt: new Date().toISOString() });
            }
            this.saveAll(list);
            return list;
        },
        remove(id) {
            const list = this.getAll().filter(t => String(t.id) !== String(id));
            this.saveAll(list);
            return list;
        }
    };

    global.AppApi = {
        FLOORS, DEFAULT_REVIEWS, REVIEW_STATUS_LABELS,
        ReviewRepository, TeacherRepository
    };
})(window);