/* ==========================================================================
   EVENTS.JS — страница «Мероприятия» (динамика из API)
   ========================================================================== */
(function () {
    'use strict';
    const { openModal, closeModal, bindBackdropClose, bindEscapeClose } = window.AppUI;

    const filterButtons   = document.querySelectorAll('.filter-btn');
    const searchInput     = document.getElementById('eventSearch');
    const emptyState      = document.getElementById('emptyState');
    const eventCountEl    = document.getElementById('eventCount');
    const eventModal      = document.getElementById('eventModal');
    const eventsGrid      = document.getElementById('eventsGrid');
    const featuredSection = document.querySelector('.featured-event');

    let currentFilter = 'all';
    let allEvents     = [];
    let featuredId    = null;

    /* ---- справочники ---- */
    const MONTHS_SHORT = ['янв','фев','мар','апр','май','июн','июл','авг','сен','окт','ноя','дек'];
    const MONTHS_FULL  = ['января','февраля','марта','апреля','мая','июня',
                          'июля','августа','сентября','октября','ноября','декабря'];

    const CATEGORY_META = {
        education: { label: 'Образование', icon: 'fa-microchip',    visual: 'visual-ai'    },
        sport:     { label: 'Спорт',       icon: 'fa-gamepad',      visual: 'visual-sport' },
        travel:    { label: 'Поездки',     icon: 'fa-mountain-sun', visual: 'visual-travel'},
    };

    /* ---- утилиты ---- */
    function esc(s) {
        return String(s ?? '').replace(/[&<>"']/g, ch => ({
            '&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'
        }[ch]));
    }
    function pad2(n) { return String(n).padStart(2, '0'); }
    function pluralize(n) {
        const m10 = n % 10, m100 = n % 100;
        if (m10 === 1 && m100 !== 11) return 'мероприятие';
        if (m10 >= 2 && m10 <= 4 && (m100 < 12 || m100 > 14)) return 'мероприятия';
        return 'мероприятий';
    }
    function dateShort(iso) {
        const d = new Date(iso);
        return { day: pad2(d.getDate()), month: MONTHS_SHORT[d.getMonth()] };
    }
    function dateFull(iso) {
        const d = new Date(iso);
        return d.getDate() + ' ' + MONTHS_FULL[d.getMonth()];
    }
    function timeStr(iso) {
        const d = new Date(iso);
        return pad2(d.getHours()) + ':' + pad2(d.getMinutes());
    }

    // API не отдаёт категорию — определяем по тексту
    function detectCategory(ev) {
        const text = ((ev.title || '') + ' ' + (ev.description || '')).toLowerCase();
        if (/спорт|футбол|баскет|волейбол|соревнов|турнир|матч|кубок/.test(text)) return 'sport';
        if (/поездк|путешеств|природ|экскурс|выезд|тур|поход/.test(text)) return 'travel';
        return 'education';
    }

    function searchBlob(ev) {
        return ((ev.title || '') + ' ' + (ev.description || '') + ' ' + (ev.place || '')).toLowerCase();
    }

    /* ---- рендер featured ---- */
    function renderFeatured(ev) {
        if (!featuredSection || !ev) return;
        const cat = detectCategory(ev);
        const meta = CATEGORY_META[cat] || CATEGORY_META.education;

        featuredSection.innerHTML =
            '<div class="featured-event__content">' +
                '<span class="featured-event__label">' +
                    '<i class="fa-solid fa-star"></i> МЕРОПРИЯТИЕ АКАДЕМИИ' +
                '</span>' +
                '<h2>' + esc(ev.title) + '</h2>' +
                '<p>' + esc(ev.description || 'Подробности мероприятия академии TOP.') + '</p>' +
                '<div class="featured-event__meta">' +
                    '<span><i class="fa-regular fa-calendar"></i> ' + dateFull(ev.date_started) + '</span>' +
                    '<span><i class="fa-regular fa-clock"></i> ' + timeStr(ev.date_started) + '</span>' +
                    '<span><i class="fa-solid fa-location-dot"></i> ' + esc(ev.place || '—') + '</span>' +
                '</div>' +
            '</div>' +
            '<i class="fa-solid ' + meta.icon + ' featured-event__decoration"></i>';
    }

    /* ---- рендер карточки ---- */
    function eventToCard(ev) {
        const ds   = dateShort(ev.date_started);
        const df   = dateFull(ev.date_started);
        const ts   = timeStr(ev.date_started);
        const cat  = detectCategory(ev);
        const meta = CATEGORY_META[cat];

        const article = document.createElement('article');
        article.className = 'event-card';
        article.dataset.category = cat;
        article.dataset.search = searchBlob(ev);
        article.dataset.eventId = String(ev.id);

        article.innerHTML =
            '<div class="event-card__visual ' + meta.visual + '">' +
                '<div class="event-date">' +
                    '<strong>' + ds.day + '</strong>' +
                    '<span>' + ds.month + '</span>' +
                '</div>' +
                '<i class="fa-solid ' + meta.icon + '"></i>' +
            '</div>' +
            '<div class="event-card__body">' +
                '<span class="event-category">' + esc(meta.label) + '</span>' +
                '<h3>' + esc(ev.title) + '</h3>' +
                '<p class="event-description">' + esc(ev.description || '') + '</p>' +
                '<div class="event-details">' +
                    '<span><i class="fa-regular fa-calendar"></i> ' + df + '</span>' +
                    '<span><i class="fa-regular fa-clock"></i> ' + ts + '</span>' +
                    '<span><i class="fa-solid fa-location-dot"></i> ' + esc(ev.place || '—') + '</span>' +
                '</div>' +
                '<div class="event-card__footer">' +
                    '<span class="event-status">' +
                        '<i class="fa-solid fa-circle-check"></i> Запланировано' +
                    '</span>' +
                    '<button class="btn-details" type="button">Подробнее</button>' +
                '</div>' +
            '</div>';

        article.querySelector('.btn-details').addEventListener('click', (e) => {
            e.stopPropagation();
            openEvent(ev.title, ev.description || '', df, ts, ev.place || '—');
        });

        return article;
    }

    /* ---- фильтрация + счётчик ---- */
    function filterEvents() {
        const searchValue = (searchInput?.value || '').toLowerCase().trim();
        const cards = eventsGrid.querySelectorAll('.event-card');
        let visibleGrid = 0;

        cards.forEach(card => {
            const matchesCat    = currentFilter === 'all' || card.dataset.category === currentFilter;
            const matchesSearch = !searchValue || (card.dataset.search || '').includes(searchValue);
            const visible       = matchesCat && matchesSearch;
            card.style.display  = visible ? 'flex' : 'none';
            if (visible) visibleGrid++;
        });

        // featured тоже уважает фильтр
        let featuredVisible = false;
        if (featuredId !== null) {
            const fev = allEvents.find(e => e.id === featuredId);
            if (fev) {
                const matchesCat    = currentFilter === 'all' || detectCategory(fev) === currentFilter;
                const matchesSearch = !searchValue || searchBlob(fev).includes(searchValue);
                featuredVisible     = matchesCat && matchesSearch;
            }
        }
        if (featuredSection) {
            featuredSection.style.display = featuredVisible ? '' : 'none';
        }

        const total = visibleGrid + (featuredVisible ? 1 : 0);
        emptyState.style.display = total === 0 ? 'block' : 'none';
        eventCountEl.textContent = total + ' ' + pluralize(total);
    }

    /* ---- загрузка и раскладка ---- */
    function renderAll() {
        if (!eventsGrid) return;

        let featured = null;
        let rest     = allEvents.slice();

        if (allEvents.length) {
            const now      = Date.now();
            const upcoming = allEvents.filter(e => new Date(e.date_started).getTime() >= now);
            // ближайшее будущее, иначе — последнее из прошедших
            featured = upcoming.length ? upcoming[0] : allEvents[allEvents.length - 1];
            rest     = allEvents.filter(e => e.id !== featured.id);
        }

        featuredId = featured ? featured.id : null;

        if (featured) {
            renderFeatured(featured);
            if (featuredSection) featuredSection.style.display = '';
        } else if (featuredSection) {
            featuredSection.style.display = 'none';
        }

        eventsGrid.replaceChildren();
        rest.forEach(ev => eventsGrid.appendChild(eventToCard(ev)));

        filterEvents();
    }

    async function loadEvents() {
        try {
            const page  = await API.listEvents({ limit: 50, offset: 0 });
            const items = Array.isArray(page) ? page : (page.items || []);

            items.sort((a, b) => new Date(a.date_started) - new Date(b.date_started));
            allEvents = items;

            renderAll();
        } catch (err) {
            console.warn('[events page] load error:', err && (err.status || err.code), err && err.message);
            // не смогли загрузить — оставляем статический HTML как фолбэк
        }
    }

    /* ---- модалка ---- */
    function openEvent(title, description, date, time, place) {
        document.getElementById('modalTitle').textContent = title;
        document.getElementById('modalDescription').textContent = description;
        document.getElementById('modalDate').textContent = date;
        document.getElementById('modalTime').textContent = time;
        document.getElementById('modalPlace').textContent = place;
        openModal(eventModal);
    }
    function closeEventModal() { closeModal(eventModal); }

    /* ---- listeners ---- */
    filterButtons.forEach(btn => {
        btn.addEventListener('click', () => {
            filterButtons.forEach(b => b.classList.remove('active'));
            btn.classList.add('active');
            currentFilter = btn.dataset.filter;
            filterEvents();
        });
    });
    if (searchInput) searchInput.addEventListener('input', filterEvents);

    if (eventModal) {
        bindBackdropClose(eventModal, closeEventModal);
        bindEscapeClose(eventModal, closeEventModal);
    }

    /* ---- старт ---- */
    loadEvents();

    Object.assign(window, { openEvent, closeModal: closeEventModal });
})();