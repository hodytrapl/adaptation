/* ==========================================================================
   HOME.JS — главная страница (корень)
   ========================================================================== */
(function () {
    'use strict';
    const { showToast, openModal, closeModal, bindBackdropClose } = window.AppUI;
    const FLOORS = (window.AppApi && window.AppApi.FLOORS) || {};   

    const EVENT_INFO = {
        'Знания - сила': 'Интеллектуальные игры, задания и соревнования между студентами.',
        'Спорт': 'Командная интеллектуальная игра на логику и скорость мышления.',
        'Поездка': 'Совместная поездка студентов. Сбор у главного входа.'
    };

    const statusLabel = s => s === 'busy' ? 'Занята' : 'Свободна';

    function eventsApiList(params) {
    if (window.Events && typeof window.Events.list === 'function') return window.Events.list(params);
    if (window.API && typeof window.API.listEvents === 'function')  return window.API.listEvents(params);
    return Promise.reject(new Error('events API not loaded'));
}

    const EVENT_MONTHS_SHORT = ['янв','фев','мар','апр','май','июн','июл','авг','сен','окт','ноя','дек'];
    const EVENT_MONTHS_FULL  = ['января','февраля','марта','апреля','мая','июня',
                                'июля','августа','сентября','октября','ноября','декабря'];

    function eventsEsc(s) {
        return String(s ?? '').replace(/[&<>"']/g, ch => ({
            '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;'
        }[ch]));
    }
    function eventsPad2(n) { return String(n).padStart(2, '0'); }
    function eventsTime(iso) {
        const d = new Date(iso);
        return eventsPad2(d.getHours()) + ':' + eventsPad2(d.getMinutes());
    }
    function eventsFullDate(iso) {
        const d = new Date(iso);
        return d.getDate() + ' ' + EVENT_MONTHS_FULL[d.getMonth()] + ', ' + eventsTime(iso);
    }

    function eventToNode(ev) {
        const d = new Date(ev.date_started);
        const day   = eventsPad2(d.getDate());
        const month = EVENT_MONTHS_SHORT[d.getMonth()];
        const time  = eventsTime(ev.date_started);

        // «Тег» — начало описания (или заглушка, если пусто)
        let tag = (ev.description || 'Мероприятие').trim();
        if (tag.length > 40) tag = tag.slice(0, 40) + '…';

        const card = document.createElement('div');
        card.className = 'event-card';
        if (ev.id != null) card.dataset.eventId = String(ev.id);

        card.innerHTML =
            '<div class="event-card__date-box">' +
                '<span class="event-card__day">' + day + '</span>' +
                '<span class="event-card__month">' + month + '</span>' +
            '</div>' +
            '<div class="event-card__thumb event-card__thumb--ai">' +
                '<i class="fa-solid fa-microchip" style="font-size: 24px;"></i>' +
            '</div>' +
            '<div class="event-card__info">' +
                '<h4 class="event-card__name">' + eventsEsc(ev.title) + '</h4>' +
                '<p class="event-card__tag">' + eventsEsc(tag) + '</p>' +
                '<div class="event-card__meta">' +
                    '<span><i class="fa-regular fa-clock"></i> ' + time + '</span>' +
                    '<span><i class="fa-solid fa-location-dot"></i> ' + eventsEsc(ev.place || '—') + '</span>' +
                '</div>' +
            '</div>' +
            '<i class="fa-solid fa-chevron-right event-card__arrow"></i>';

        card.addEventListener('click', () => {
            openEventDetails(ev.title, eventsFullDate(ev.date_started), ev.place || '—');
        });

        return card;
    }

    async function loadHomeEvents() {
        const listEl = document.querySelector('.events-list');
        if (!listEl) return;

        try {
            // только будущие, первые 20; сортировка — на бэкенде
            const page  = await eventsApiList({ upcoming: true, limit: 20, offset: 0 });
            const items = Array.isArray(page) ? page : (page.items || []);

            if (!items.length) {
                listEl.innerHTML =
                    '<p style="text-align:center;padding:24px;color:#888;">Пока нет мероприятий</p>';
                return;
            }

            listEl.replaceChildren();
            items.forEach(ev => listEl.appendChild(eventToNode(ev)));
        } catch (err) {
            console.warn('[home events] load error:', err && (err.code || err.status), err && err.message);
            // оставляем статическую карточку-фолбэк как есть
        }
    }

    /* ===== Отзывы: загрузка с бэкенда и рендер на главную ===== */

    // приоритет: window.Reviews (reviews.js) → API.listReviews (api.js)
    function reviewsApiList(params) {
        if (window.Reviews && typeof window.Reviews.list === 'function') return window.Reviews.list(params);
        if (window.API && typeof window.API.listReviews === 'function')  return window.API.listReviews(params);
        return Promise.reject(new Error('reviews API not loaded'));
    }
    function reviewsApiCreate(body) {
        if (window.Reviews && typeof window.Reviews.create === 'function') return window.Reviews.create(body);
        if (window.API && typeof window.API.createReview === 'function')  return window.API.createReview(body);
        return Promise.reject(new Error('reviews API not loaded'));
    }

    // Совпадает с константами в package reviews
    const REVIEW_STATUS_MAP = {
        1: { label: 'Новое',     cls: 'review-badge--new'      },
        2: { label: 'В работе',  cls: 'review-badge--pending'  },
        3: { label: 'Решено',    cls: 'review-badge--approved' },
        4: { label: 'Отклонено', cls: 'review-badge--rejected' },
    };

    const REVIEW_AVATAR_COLORS = [
        '#db2777', '#2563eb', '#ea580c', '#16a34a', '#9333ea', '#0891b2', '#dc2626'
    ];

    function reviewsEscapeHtml(s) {
        return String(s ?? '').replace(/[&<>"']/g, ch => ({
            '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;'
        }[ch]));
    }
    function reviewsFormatDate(iso) {
        if (!iso) return '';
        const d = new Date(iso);
        if (isNaN(d.getTime())) return String(iso);
        return d.toLocaleDateString('ru-RU');
    }
    function reviewsPickColor(seed) {
        const s = String(seed ?? '?');
        let h = 0;
        for (let i = 0; i < s.length; i++) h = (h * 31 + s.charCodeAt(i)) | 0;
        return REVIEW_AVATAR_COLORS[Math.abs(h) % REVIEW_AVATAR_COLORS.length];
    }
    function reviewsFirstLetter(name) {
        return (String(name || '?').trim().charAt(0) || '?').toUpperCase();
    }

    // Пока нет sender_name на бэке — из sender_id не сделаем «Анатолий Ф.»
    function reviewsDisplayName(rv) {
        if (rv.sender_name) return rv.sender_name;          // если позже добавят join
        return rv.sender_id ? `Студент #${rv.sender_id}` : 'Аноним';
    }

    function reviewToNode(rv) {
        const name   = reviewsDisplayName(rv);
        const body   = rv.description || rv.title || '';    // description — основное тело
        const status = REVIEW_STATUS_MAP[rv.status_id] || { label: 'Новое', cls: 'review-badge--new' };
        const href   = 'pages/Otzv.html#allReviews'
                    + (rv.id != null ? '?id=' + encodeURIComponent(rv.id) : '');

        const a = document.createElement('a');
        a.href = href;
        a.className = 'review-item';
        if (rv.id != null) a.dataset.reviewId = String(rv.id);

        a.innerHTML =
            '<div class="review-item__header">' +
                '<div class="review-item__user">' +
                    '<div class="review-item__avatar" style="background-color: ' +
                        reviewsPickColor(name) + ';">' +
                        reviewsEscapeHtml(reviewsFirstLetter(name)) +
                    '</div>' +
                    '<span class="review-item__name">' + reviewsEscapeHtml(name) + '</span>' +
                '</div>' +
                '<span class="review-badge ' + reviewsEscapeHtml(status.cls) + '">' +
                    reviewsEscapeHtml(status.label) +
                '</span>' +
            '</div>' +
            (rv.title && rv.description
                ? '<div class="review-item__title">' + reviewsEscapeHtml(rv.title) + '</div>'
                : '') +
            '<p class="review-item__body">' + reviewsEscapeHtml(body) + '</p>' +
            '<div class="review-item__time">' + reviewsEscapeHtml(reviewsFormatDate(rv.created_at)) + '</div>';

        return a;
    }

    const HOME_REVIEW_STATUSES = new Set([2, 3]);
    const HOME_REVIEWS_LIMIT  = 3;    // сколько карточек показать
    const HOME_REVIEWS_FETCH  = 20;   // сколько запросить с бэка (запас на фильтрацию)

    async function loadHomeReviews() {
        const listEl =
            document.querySelector('[data-home-reviews]') ||
            document.getElementById('homeReviewsList') ||
            document.querySelector('.reviews-list');
        if (!listEl) return;

        try {
            // бэкенд отдаёт один status_id за запрос — берём «широко» и фильтруем тут
            const page  = await reviewsApiList({ limit: HOME_REVIEWS_FETCH, offset: 0 });
            const all   = Array.isArray(page) ? page : (page.items || []);

            const items = all
                .filter(rv => HOME_REVIEW_STATUSES.has(Number(rv.status_id)))
                .slice(0, HOME_REVIEWS_LIMIT);

            if (!items.length) {
                // нет подходящих — оставляем статический фолбэк, как и раньше
                return;
            }

            listEl.replaceChildren();
            items.forEach(rv => listEl.appendChild(reviewToNode(rv)));
        } catch (err) {
            console.warn('[home reviews] load error:', err && (err.code || err.status), err && err.message);
        }
    }

    const infoModal = document.getElementById('infoModal');
    const feedbackModal = document.getElementById('feedbackModal');

    /* ===== Модалки ===== */
    function openInfoModal(title, body, linkHref, linkLabel) {
        document.getElementById('infoModalTitle').textContent = title;
        document.getElementById('infoModalBody').textContent = body;
        const link = document.getElementById('infoModalLink');
        if (linkHref) {
            link.href = linkHref;
            link.textContent = linkLabel;
            link.classList.remove('is-hidden');
        } else {
            link.classList.add('is-hidden');
        }
        openModal(infoModal);
    }
    function closeInfoModal() { closeModal(infoModal); }
    function openFeedbackModal() { openModal(feedbackModal); }
    function closeFeedbackModal() { closeModal(feedbackModal); }

    /* ===== Инфо-панели ===== */
    function showRoomInfo(name, status, note) {
        openInfoModal(name, 'Статус: ' + status + '\n' + note, 'pages/Map.html', 'Открыть карту колледжа');
    }
    function openEventDetails(title, when, place) {
        const about = EVENT_INFO[title] || 'Подробности мероприятия академии TOP.';
        openInfoModal(title, about + '\n\nКогда: ' + when + '\nГде: ' + place, 'pages/Ivent.html', 'Все мероприятия');
    }
    function openSchedule() {
        openInfoModal(
            'Расписание занятий',
            'Группа П-21, сегодня\n\n09:00–10:30  Веб-разработка · ауд. 02\n10:40–12:10  Базы данных · ауд. 204\n12:30–14:00  Компьютерные сети · ауд. 203\n14:10–15:40  Английский язык · ауд. 202',
            'pages/faq.html', 'Вопросы о расписании'
        );
    }
    function openJournal() {
        openInfoModal(
            'Электронный журнал',
            'Группа П-21 · Анатолий Ф.\n\nВеб-разработка — 5\nБазы данных — 4\nКомпьютерные сети — 5\nАнглийский язык — 4\nМатематика — 5',
            'pages/teachers.html', 'Преподаватели'
        );
    }
    function openContacts() {
        openInfoModal(
            'Контакты куратора',
            'Ирина Сергеевна Ковалева\nКуратор группы П-21\n\nКабинет 112, 1 этаж\nТелефон: +7 (800) 100-00-99\nПочта: curator@top-academy.example',
            'pages/faq.html', 'Частые вопросы'
        );
    }
    function openProfile() {
        openInfoModal(
            'Профиль студента',
            'Анатолий Ф.\nГруппа П-21\nКомпьютерная Академия TOP',
            'pages/Otzv.html', 'Мои отзывы'
        );
    }

    /* ===== Мини-карта ===== */
    function roomMarkup(room, extraClass) {
        const extra = extraClass ? ' ' + extraClass : '';
        return '<div class="room-box' + extra + '" data-code="' + room.code + '">' +
            '<span class="room-box__indicator room-box__indicator--' + room.status + '"></span>' +
            '<span class="room-box__title">' + room.name + '</span>' +
            '</div>';
    }

    function renderFloor(floorNumber) {
        const floor = FLOORS[floorNumber];
        const plan = document.getElementById('floorPlan');
        if (!floor || !plan) return;

        plan.innerHTML =
            '<div class="room-column">' + floor.left.map(roomMarkup).join('') + '</div>' +
            '<div class="floor-hallway" title="Центральный коридор"></div>' +
            '<div class="room-column">' +
                roomMarkup(floor.large, 'room-box--large') +
                roomMarkup(floor.admin, 'room-box--admin') +
            '</div>' +
            '<div class="elevator-column" title="Лифт и лестничный пролет">' +
                '<div class="elevator-column__dot"></div>' +
                '<div class="elevator-column__dot"></div>' +
            '</div>';

        plan.querySelectorAll('.room-box').forEach(box => {
            box.addEventListener('click', () => {
                const room = [...floor.left, floor.large, floor.admin]
                    .find(item => item.code === box.dataset.code);
                if (room) showRoomInfo(room.name, statusLabel(room.status), room.note);
            });
        });
    }

    function switchFloor(button, floorNumber) {
        document.querySelectorAll('.floor-tab').forEach(t => t.classList.remove('floor-tab--active'));
        button.classList.add('floor-tab--active');
        renderFloor(floorNumber);
        showToast('Открыт план: ' + floorNumber + ' этаж');
    }

    /* ===== Обратная связь ===== */
    async function submitFeedback(event) {
        event.preventDefault();
        const name = document.getElementById('feedbackName').value.trim();
        const text = document.getElementById('feedbackText').value.trim();
        if (!name || !text) return;

        try {
            await reviewsApiCreate({
                key_id:      1,                             // TODO: уточнить у бэка — что такое key
                sender_id:   window.API.currentUserId || 1, // TODO: заменить на claims.sub из JWT
                title:       name,                          // ФИО кладём в title (другого поля нет)
                description: text,
            });
        } catch (err) {
            console.error('[home feedback] create error:', err);
            showToast('Не удалось сохранить сообщение');
            return;
        }

        document.getElementById('feedbackForm').reset();
        document.getElementById('feedbackName').value = 'Анатолий Ф. (Группа П-21)';
        closeFeedbackModal();
        showToast('Сообщение отправлено и появится в отзывах');
        loadHomeReviews();
    }
    /* ===== Инициализация ===== */
    bindBackdropClose(infoModal, closeInfoModal);
    bindBackdropClose(feedbackModal, closeFeedbackModal);

    const feedbackForm = document.getElementById('feedbackForm');
    if (feedbackForm) feedbackForm.addEventListener('submit', submitFeedback);

    renderFloor(1);
    loadHomeReviews();
    loadHomeEvents();

    /* Экспорт в window для inline onclick */
    Object.assign(window, {
        openInfoModal, closeInfoModal, openFeedbackModal, closeFeedbackModal,
        showRoomInfo, openEventDetails, openSchedule, openJournal,
        openContacts, openProfile, switchFloor
    });
})();