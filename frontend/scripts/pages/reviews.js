/* ==========================================================================
   REVIEWS.JS — страница «Отзывы и предложения» (данные из API)
   Требует: scripts/config.js, scripts/api/api.js

   Бэкенд (package reviews):
     GET  /api/v1/reviews  → { items, total, limit, offset }
     POST /api/v1/reviews  → Review

   Модель Review: { id, key_id, sender_id, title, description, status_id, created_at }
   Нет sender_name, нет rating. status 3 = Resolved.
   ========================================================================== */
(function () {
    'use strict';

    const { showToast } = window.AppUI || {};

    const form        = document.getElementById('reviewForm');
    const reviewsList = document.getElementById('reviewsList');
    const totalEl     = document.getElementById('totalReviews');
    const resolvedEl  = document.getElementById('resolvedPercent');

    const PAGE_LIMIT = 100;
    const STATUS_RESOLVED = 3;
    const AVATAR_COLORS = ['#db2777', '#2563eb', '#ea580c', '#16a34a', '#9333ea', '#0891b2', '#dc2626'];

    const STATUS_MAP = {
        1: { label: 'Новое',     cls: 'review-badge--new'      },
        2: { label: 'В работе',  cls: 'review-badge--pending'  },
        3: { label: 'Решено',    cls: 'review-badge--approved' },
        4: { label: 'Отклонено', cls: 'review-badge--rejected' },
    };

    let isLoading = false;

    function escapeHtml(s) {
        return String(s ?? '').replace(/[&<>"']/g, ch => ({
            '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;'
        }[ch]));
    }
    function formatDate(iso) {
        if (!iso) return '';
        const d = new Date(iso);
        if (isNaN(d.getTime())) return String(iso);
        return d.toLocaleDateString('ru-RU');
    }
    function pickColor(seed) {
        const s = String(seed ?? '?');
        let h = 0;
        for (let i = 0; i < s.length; i++) h = (h * 31 + s.charCodeAt(i)) | 0;
        return AVATAR_COLORS[Math.abs(h) % AVATAR_COLORS.length];
    }
    function firstLetter(name) {
        return (String(name || '?').trim().charAt(0) || '?').toUpperCase();
    }

    // Backend: snake_case, без sender_name и rating.
    // title — единственное «имя» в модели, используем как имя автора.
    function normalize(rv) {
        return {
            id:       rv.id,
            name:     rv.title || (rv.sender_id ? `Студент #${rv.sender_id}` : 'Аноним'),
            body:     rv.description || rv.title || '',
            statusId: rv.status_id ?? rv.statusId,
            date:     rv.created_at || rv.createdAt,
        };
    }

    function reviewToNode(raw) {
        const rv = normalize(raw);
        const status = STATUS_MAP[rv.statusId] || { label: 'Новое', cls: 'review-badge--new' };
        const href = 'Otzv.html#allReviews' + (rv.id != null ? '?id=' + encodeURIComponent(rv.id) : '');

        const a = document.createElement('a');
        a.href = href;
        a.className = 'review-item';
        if (rv.id != null) a.dataset.reviewId = String(rv.id);

        a.innerHTML =
            '<div class="review-item__header">' +
                '<div class="review-item__user">' +
                    '<div class="review-item__avatar" style="background-color: ' + pickColor(rv.name) + ';">' +
                        escapeHtml(firstLetter(rv.name)) +
                    '</div>' +
                    '<span class="review-item__name">' + escapeHtml(rv.name) + '</span>' +
                '</div>' +
                '<span class="review-badge ' + escapeHtml(status.cls) + '">' +
                    escapeHtml(status.label) +
                '</span>' +
            '</div>' +
            '<p class="review-item__body">' + escapeHtml(rv.body) + '</p>' +
            '<div class="review-item__time">' + escapeHtml(formatDate(rv.date)) + '</div>';

        return a;
    }

    function renderReviews(items) {
        reviewsList.replaceChildren();

        if (!items.length) {
            const empty = document.createElement('div');
            empty.className = 'empty-reviews';
            const icon = document.createElement('i');
            icon.className = 'fa-regular fa-comment-dots';
            const msg = document.createElement('p');
            msg.textContent = 'Пока отзывов нет. Станьте первым!';
            empty.append(icon, msg);
            reviewsList.appendChild(empty);
            return;
        }

        const frag = document.createDocumentFragment();
        items.forEach(rv => frag.appendChild(reviewToNode(rv)));
        reviewsList.appendChild(frag);
    }

    function updateStats(items) {
        if (totalEl) totalEl.textContent = String(items.length);

        if (resolvedEl) {
            if (!items.length) {
                resolvedEl.textContent = '—';
            } else {
                const resolved = items.filter(r =>
                    (r.status_id ?? r.statusId) === STATUS_RESOLVED
                ).length;
                resolvedEl.textContent = Math.round((resolved / items.length) * 100) + '%';
            }
        }
        // averageRating оставлен как «—» в HTML — рейтинга в модели нет
    }

    async function fetchAllReviews() {
        const all = [];
        let offset = 0;

        while (true) {
            const page = await API.listReviews({ limit: PAGE_LIMIT, offset });
            const items = Array.isArray(page) ? page : (page.items || []);
            all.push(...items);

            if (items.length < PAGE_LIMIT) break;
            if (typeof page.total === 'number' && all.length >= page.total) break;
            offset += items.length;
        }
        return all;
    }

    async function loadReviews() {
        if (isLoading) return;
        isLoading = true;
        try {
            const items = await fetchAllReviews();
            renderReviews(items);
            updateStats(items);
        } catch (err) {
            console.error('[reviews] load error:', err);
            reviewsList.innerHTML = '<div class="empty-reviews"><p>Не удалось загрузить отзывы</p></div>';
        } finally {
            isLoading = false;
        }
    }

    form.addEventListener('submit', async e => {
        e.preventDefault();

        const name = document.getElementById('reviewName').value.trim();
        const text = document.getElementById('reviewText').value.trim();
        if (!name || !text) return;

        const submitBtn = form.querySelector('[type="submit"]');
        if (submitBtn) submitBtn.disabled = true;

        try {
            // sender_id и key_id = 1 — заглушки до auth.
            // 0 не пройдёт validate:"required,min=1" и вернёт 400.
            await API.createReview({
                key_id:      1,
                sender_id:   1,
                title:       name,       // ФИО кладём в title
                description: text,       // текст — в description
            });

            form.reset();
            if (showToast) showToast('Отзыв успешно опубликован!');
            await loadReviews();
        } catch (err) {
            console.error('[reviews] create error:', err);
            if (showToast) showToast('Не удалось отправить отзыв');
        } finally {
            if (submitBtn) submitBtn.disabled = false;
        }
    });

    loadReviews();
})();