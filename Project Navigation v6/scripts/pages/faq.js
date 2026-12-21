/* ==========================================================================
   FAQ.JS — страница «Вопрос-ответ» (данные из API)
   Требует: scripts/config.js, scripts/api/api.js

   Бэкенд (package qa):
     GET /api/v1/qa/categories  → []qa.Category { id, name, created_at }
     GET /api/v1/qa/faq         → qa.FAQPage { items: []qa.FAQItem, total, limit, offset }
       query: category_id, limit (max 100), offset
     qa.FAQItem = { id, question_id, category_id, content, answer, created_at }
   ========================================================================== */
(function () {
    'use strict';

    const listEl      = document.getElementById('faqList');
    const catEl       = document.getElementById('faqCategories');
    const searchInput = document.getElementById('faqSearch');
    const emptyState  = document.getElementById('faqEmpty');

    const PAGE_LIMIT  = 100;          // maxLimit на бэкенде
    let activeCategory = 'all';
    let isLoading      = false;

    // ---- защита от XSS при вставке через innerHTML ----
    function escapeHtml(s) {
        return String(s ?? '').replace(/[&<>"']/g, ch => ({
            '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;'
        }[ch]));
    }

    // ---- рендер карточек FAQ ----
    function renderFAQ(items) {
        if (!items.length) {
            listEl.innerHTML = '';
            return;
        }
        listEl.innerHTML = items.map((it, i) => {
            const num = String(i + 1).padStart(2, '0');
            return `
                <article class="faq-item"
                         data-category="${escapeHtml(it.category_id)}"
                         data-id="${escapeHtml(it.id)}">
                    <button class="faq-question" type="button" aria-expanded="false">
                        <span class="faq-question__text">
                            <span class="faq-question__mark">${num}</span>
                            ${escapeHtml(it.content)}
                        </span>
                        <i class="fa-solid fa-chevron-down faq-chevron"></i>
                    </button>
                    <div class="faq-answer">
                        <div class="faq-answer__inner">
                            <p>${escapeHtml(it.answer)}</p>
                        </div>
                    </div>
                </article>`;
        }).join('');
    }

    // ---- клиентский поиск по уже загруженным вопросам ----
    function applyFilter() {
        const searchValue = searchInput.value.trim().toLowerCase();
        const items = Array.from(listEl.querySelectorAll('.faq-item'));
        let visible = 0;

        items.forEach(item => {
            const qText = item.querySelector('.faq-question').innerText.toLowerCase();
            const aText = item.querySelector('.faq-answer').innerText.toLowerCase();
            const match = !searchValue ||
                qText.includes(searchValue) ||
                aText.includes(searchValue);

            item.style.display = match ? '' : 'none';
            if (match) {
                visible++;
            } else {
                item.classList.remove('is-open');
                item.querySelector('.faq-question').setAttribute('aria-expanded', 'false');
            }
        });

        emptyState.hidden = false; // на случай, если в HTML оставлен атрибут
        emptyState.classList.toggle('is-visible', visible === 0 && !isLoading);
    }

    // ---- загрузка всех страниц FAQ (limit на бэке ≤ 100) ----
    async function fetchAllFAQ(categoryId) {
        const all = [];
        let offset = 0;

        while (true) {
            const params = { limit: PAGE_LIMIT, offset };
            if (categoryId !== undefined) params.categoryId = categoryId;

            const page = await API.listFAQ(params);
            const items = page.items || [];
            all.push(...items);

            if (items.length < PAGE_LIMIT) break;              // последняя страница
            if (typeof page.total === 'number' && all.length >= page.total) break;
            offset += items.length;
        }
        return all;
    }

    // ---- публичная загрузка FAQ (с фильтром категории на сервере) ----
    async function loadFAQ() {
        isLoading = true;
        emptyState.classList.remove('is-visible');

        try {
            const categoryId = activeCategory === 'all'
                ? undefined
                : Number(activeCategory);

            const items = await fetchAllFAQ(categoryId);
            renderFAQ(items);
        } catch (err) {
            console.error('[faq] load error:', err);
            listEl.innerHTML = '';
        } finally {
            isLoading = false;
            applyFilter();
        }
    }

    // ---- загрузка категорий ----
    async function loadCategories() {
        try {
            const cats = await API.listCategories();
            catEl.innerHTML = (cats || []).map(c => `
                <button class="category-button" type="button" data-category="${escapeHtml(c.id)}">
                    <i class="fa-solid fa-tag"></i>
                    ${escapeHtml(c.name)}
                </button>
            `).join('');
        } catch (err) {
            console.error('[faq] categories error:', err);
        }
    }

    // ---- делегирование: аккордеон + переключение категорий ----
    document.addEventListener('click', (e) => {
        const qBtn = e.target.closest('.faq-question');
        if (qBtn) {
            const item = qBtn.closest('.faq-item');
            const wasOpen = item.classList.contains('is-open');

            listEl.querySelectorAll('.faq-item').forEach(other => {
                other.classList.remove('is-open');
                other.querySelector('.faq-question').setAttribute('aria-expanded', 'false');
            });

            if (!wasOpen) {
                item.classList.add('is-open');
                qBtn.setAttribute('aria-expanded', 'true');
            }
            return;
        }

        const catBtn = e.target.closest('.category-button');
        if (catBtn) {
            document.querySelectorAll('.category-button')
                .forEach(b => b.classList.remove('is-active'));
            catBtn.classList.add('is-active');
            activeCategory = catBtn.dataset.category;
            loadFAQ();
        }
    });

    // ---- поиск ----
    searchInput.addEventListener('input', applyFilter);

    // ---- старт ----
    loadCategories();
    loadFAQ();
})();