(function () {
  const state = {
    filter: 0,
    page: 0,
    limit: 10,
    selected: new Set(),
    list: [],
    total: 0,
    loading: false,
  };

  function getUser() { return window.Auth.getUser(); }

  function escapeHtml(s) {
    return String(s ?? '').replace(/[&<>"']/g, c => ({
      '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;',
    })[c]);
  }

  function truncate(s, n) {
    if (!s) return '';
    return s.length > n ? s.slice(0, n) + '…' : s;
  }

  function formatDate(iso) {
    try {
      const d = new Date(iso);
      const p = n => String(n).padStart(2, '0');
      return p(d.getDate()) + '.' + p(d.getMonth() + 1) + '.' + d.getFullYear() +
             ' ' + p(d.getHours()) + ':' + p(d.getMinutes());
    } catch (e) { return iso || ''; }
  }

  function daysSince(iso) {
    if (!iso) return 0;
    return Math.floor((Date.now() - new Date(iso).getTime()) / (24 * 60 * 60 * 1000));
  }

  function render() {
    const main = document.getElementById('view-reviews');
    if (!main) return;
    state.selected.clear();
    state.page = 0;
    main.innerHTML = buildLayout();
    attachHandlers();
    refreshList();
  }

  function buildLayout() {
    const user = getUser();
    const isAdmin = window.RBAC.hasScope(user.scopes, 'feedback:admin');
    const canWrite = window.RBAC.hasScope(user.scopes, 'feedback:write');

    return (
      '<div class="reviews">' +
        '<div class="reviews__head">' +
          '<h1 class="reviews__title">Отзывы и предложения</h1>' +
          '<div class="reviews__filters">' +
            filterButton(0, 'Все') +
            filterButton(1, 'Новое') +
            filterButton(2, 'В работе') +
            filterButton(3, 'Одобрено') +
            filterButton(4, 'Отклонено') +
          '</div>' +
        '</div>' +
        (canWrite ? (
          '<div class="reviews__toolbar">' +
            '<button class="btn btn--ghost btn--sm" id="select-all">Выбрать все на странице</button>' +
            '<button class="btn btn--ghost btn--sm" id="btn-refresh" title="Обновить">↻</button>' +
          '</div>' +
          '<div class="reviews__bulk" id="reviews-bulk" hidden>' +
            '<span class="reviews__bulk-info" id="bulk-info">Выбрано: 0</span>' +
            '<div class="reviews__bulk-actions">' +
              (isAdmin ? '<button class="btn btn--success btn--sm" data-bulk="assign">Одобрить и назначить</button>' : '') +
              '<button class="btn btn--danger btn--sm" data-bulk="reject">Отклонить выбранные</button>' +
              '<button class="btn btn--ghost btn--sm" data-bulk="clear">Снять выделение</button>' +
            '</div>' +
          '</div>'
        ) : '') +
        '<div class="reviews__hint">' +
          (canWrite ? 'Ctrl + клик — выбрать несколько отзывов' : '') +
        '</div>' +
        '<div class="reviews__list" id="reviews-list"></div>' +
        '<div class="reviews__pagination" id="reviews-pagination"></div>' +
      '</div>'
    );
  }

  function filterButton(value, label) {
    const active = state.filter === value ? 'filter-btn--active' : '';
    return '<button class="filter-btn ' + active + '" data-filter="' + value + '">' + label + '</button>';
  }

  function attachHandlers() {
    const root = document.getElementById('view-reviews');
    if (!root) return;

    root.querySelectorAll('.filter-btn').forEach(btn => {
      btn.addEventListener('click', () => {
        state.filter = parseInt(btn.getAttribute('data-filter'), 10);
        state.page = 0;
        state.selected.clear();
        // перерисуем активную кнопку без полного ребилда (модалка не должна закрываться)
        root.querySelectorAll('.filter-btn').forEach(b => b.classList.remove('filter-btn--active'));
        btn.classList.add('filter-btn--active');
        refreshList();
      });
    });

    const selectAll = document.getElementById('select-all');
    if (selectAll) {
      selectAll.addEventListener('click', () => {
        state.list.forEach(r => state.selected.add(r.id));
        renderListHighlight();
        renderBulkBar();
      });
    }

    const refresh = document.getElementById('btn-refresh');
    if (refresh) refresh.addEventListener('click', () => refreshList());

    const bulk = document.getElementById('reviews-bulk');
    if (bulk) {
      bulk.querySelectorAll('[data-bulk]').forEach(btn => {
        btn.addEventListener('click', async () => {
          const action = btn.getAttribute('data-bulk');
          const ids = Array.from(state.selected);
          if (action === 'clear') {
            state.selected.clear();
            renderListHighlight();
            renderBulkBar();
            return;
          }
          if (!ids.length) return;

          if (action === 'assign') {
            openAssignModal(ids);
            return;
          }

          if (action === 'reject') {
            btn.disabled = true;
            try {
              const userId = getUser().id;
              const res = await window.ReviewsAPI.rejectBulk(ids, userId);
              if (res.ok.length) window.Toast.success('Отклонено: ' + res.ok.length);
              if (res.skipped.length) window.Toast.warn('Пропущено: ' + res.skipped.length);
              state.selected.clear();
              await refreshList();
              await window.Layout.refreshBell();
            } finally { btn.disabled = false; }
          }
        });
      });
    }
  }

  function getListFilter() {
    const user = getUser();
    const f = {
      statusId: state.filter || 0,
      limit: state.limit,
      offset: state.page * state.limit,
    };
    if (user.role === 'moderator') f.assigneeId = user.id;
    return f;
  }

  async function refreshList() {
    if (state.loading) return;
    state.loading = true;
    const listEl = document.getElementById('reviews-list');
    if (listEl) listEl.innerHTML = '<div class="reviews__empty">Загрузка…</div>';

    try {
      const res = await window.ReviewsAPI.list(getListFilter());
      state.list = res.items;
      state.total = res.total;

      // сбрасываем выделение того, что не на этой странице
      const visible = new Set(state.list.map(r => r.id));
      Array.from(state.selected).forEach(id => { if (!visible.has(id)) state.selected.delete(id); });

      renderList();
      renderPagination();
      renderBulkBar();
    } catch (e) {
      if (listEl) listEl.innerHTML =
        '<div class="reviews__empty">Ошибка загрузки: ' + escapeHtml(e.message || 'неизвестная ошибка') + '</div>';
    } finally {
      state.loading = false;
    }
  }

  function renderList() {
    const list = document.getElementById('reviews-list');
    if (!list) return;
    if (!state.list.length) {
      const user = getUser();
      const msg = user.role === 'moderator'
        ? 'У вас пока нет назначенных отзывов в этом разделе.'
        : 'Отзывов по выбранному фильтру нет.';
      list.innerHTML = '<div class="reviews__empty">' + msg + '</div>';
      return;
    }
    list.innerHTML = state.list.map(renderCard).join('');

    list.querySelectorAll('.review-card').forEach(card => {
      card.addEventListener('click', (e) => {
        const id = parseInt(card.getAttribute('data-id'), 10);
        const user = getUser();
        if ((e.ctrlKey || e.metaKey) && window.RBAC.hasScope(user.scopes, 'feedback:write')) {
          e.preventDefault();
          if (state.selected.has(id)) state.selected.delete(id);
          else state.selected.add(id);
          card.classList.toggle('review-card--selected', state.selected.has(id));
          renderBulkBar();
        } else {
          openDetails(id);
        }
      });
    });
  }

  function renderListHighlight() {
    const list = document.getElementById('reviews-list');
    if (!list) return;
    list.querySelectorAll('.review-card').forEach(card => {
      const id = parseInt(card.getAttribute('data-id'), 10);
      card.classList.toggle('review-card--selected', state.selected.has(id));
    });
  }

  function renderCard(r) {
    const selected = state.selected.has(r.id);
    let meta = 'Автор: ' + escapeHtml(r.sender_name || '#' + r.sender_id);
    if (r.assignee_name) meta += ' · Исполнитель: ' + escapeHtml(r.assignee_name);
    return (
      '<article class="review-card' + (selected ? ' review-card--selected' : '') + '" data-id="' + r.id + '">' +
        '<div class="review-card__head">' +
          '<span class="status-badge status-badge--' + r.status_id + '">' +
            (window.ReviewsAPI.STATUS_LABELS[r.status_id] || r.status_id) +
          '</span>' +
          '<span class="review-card__date">' + formatDate(r.created_at) + '</span>' +
        '</div>' +
        '<h2 class="review-card__title">' + escapeHtml(r.title || 'Без названия') + '</h2>' +
        '<div class="review-card__desc">' + escapeHtml(truncate(r.description || '', 200)) + '</div>' +
        '<div class="review-card__author">' + meta + '</div>' +
      '</article>'
    );
  }

  function renderBulkBar() {
    const bulk = document.getElementById('reviews-bulk');
    if (!bulk) return;
    const n = state.selected.size;
    bulk.hidden = n === 0;
    const info = document.getElementById('bulk-info');
    if (info) info.textContent = 'Выбрано: ' + n;
  }

  function renderPagination() {
    const root = document.getElementById('reviews-pagination');
    if (!root) return;
    const totalPages = Math.max(1, Math.ceil(state.total / state.limit));
    if (totalPages <= 1) { root.innerHTML = ''; return; }

    let html = '';
    html += '<button class="btn btn--ghost btn--sm" data-page="' + (state.page - 1) + '"' + (state.page === 0 ? ' disabled' : '') + '>← Назад</button>';
    for (let i = 0; i < totalPages; i++) {
      html += '<button class="btn btn--sm ' + (i === state.page ? 'btn--primary' : 'btn--ghost') + '" data-page="' + i + '">' + (i + 1) + '</button>';
    }
    html += '<button class="btn btn--ghost btn--sm" data-page="' + (state.page + 1) + '"' + (state.page >= totalPages - 1 ? ' disabled' : '') + '>Вперёд →</button>';

    root.innerHTML = html;
    root.querySelectorAll('button[data-page]').forEach(btn => {
      btn.addEventListener('click', () => {
        const p = parseInt(btn.getAttribute('data-page'), 10);
        if (isNaN(p) || p < 0 || p >= totalPages) return;
        state.page = p;
        refreshList();
      });
    });
  }

  async function openDetails(id) {
    let r;
    try {
      r = await window.ReviewsAPI.getById(id);
    } catch (e) {
      window.Toast.error('Не удалось загрузить отзыв');
      return;
    }
    if (!r) return;

    const user = getUser();
    const modalRoot = document.getElementById('modal-root');

    let meta = 'Автор: ' + escapeHtml(r.sender_name || '#' + r.sender_id) + ' · ' + formatDate(r.created_at);
    if (r.assignee_name && r.assigned_at) {
      meta += '<br>Исполнитель: ' + escapeHtml(r.assignee_name) + ' (назначен ' + formatDate(r.assigned_at) + ')';
    }

    modalRoot.innerHTML =
      '<div class="modal-backdrop" id="modal-backdrop">' +
        '<div class="modal" role="dialog" aria-modal="true">' +
          '<div class="modal__head">' +
            '<span class="status-badge status-badge--' + r.status_id + '">' +
              (window.ReviewsAPI.STATUS_LABELS[r.status_id] || r.status_id) +
            '</span>' +
            '<button class="modal__close" id="modal-close" aria-label="Закрыть">×</button>' +
          '</div>' +
          '<h2 class="modal__title">' + escapeHtml(r.title || 'Без названия') + '</h2>' +
          '<div class="modal__meta">' + meta + '</div>' +
          '<div class="modal__body">' + (escapeHtml(r.description || '') || '<em>Описание отсутствует</em>') + '</div>' +
          renderModalActions(r, user) +
        '</div>' +
      '</div>';

    document.getElementById('modal-close').addEventListener('click', closeModal);
    document.getElementById('modal-backdrop').addEventListener('click', (e) => {
      if (e.target.id === 'modal-backdrop') closeModal();
    });

    modalRoot.querySelectorAll('[data-action]').forEach(btn => {
      btn.addEventListener('click', async () => {
        const action = btn.getAttribute('data-action');
        const userId = getUser().id;

        if (action === 'assign') {
          closeModal();
          openAssignModal([r.id]);
          return;
        }

        btn.disabled = true;
        try {
          const res = action === 'approve'
            ? await window.ReviewsAPI.approve(r.id, userId)
            : await window.ReviewsAPI.reject(r.id, userId);
          if (res.ok) {
            window.Toast.success(action === 'approve' ? 'Отзыв одобрен' : 'Отзыв отклонён');
            closeModal();
            await refreshList();
            await window.Layout.refreshBell();
          } else {
            window.Toast.error(res.error === 'forbidden' ? 'Нет прав на это действие' : 'Действие недоступно');
          }
        } finally { btn.disabled = false; }
      });
    });
  }

  function renderModalActions(r, user) {
    const actions = [];
    if (window.RBAC.canAssign(r, user)) {
      actions.push('<button class="btn btn--success" data-action="assign">Одобрить и назначить</button>');
    }
    if (window.RBAC.canApprove(r, user)) {
      actions.push('<button class="btn btn--success" data-action="approve">Одобрено</button>');
    }
    if (window.RBAC.canReject(r, user)) {
      actions.push('<button class="btn btn--danger" data-action="reject">Отклонить</button>');
    }
    if (!actions.length) {
      return '<div class="modal__actions modal__actions--none">Действия недоступны для этого статуса или вашей роли.</div>';
    }
    return '<div class="modal__actions">' + actions.join('') + '</div>';
  }

  async function openAssignModal(ids) {
    const modalRoot = document.getElementById('modal-root');
    modalRoot.innerHTML =
      '<div class="modal-backdrop" id="modal-backdrop">' +
        '<div class="modal" role="dialog" aria-modal="true">' +
          '<div class="modal__head">' +
            '<h2 class="modal__title">Назначить модератора</h2>' +
            '<button class="modal__close" id="modal-close" aria-label="Закрыть">×</button>' +
          '</div>' +
          '<div class="assign-modal__body">' +
            '<div class="reviews__empty">Загрузка списка модераторов…</div>' +
          '</div>' +
        '</div>' +
      '</div>';
    document.getElementById('modal-close').addEventListener('click', closeModal);
    document.getElementById('modal-backdrop').addEventListener('click', (e) => {
      if (e.target.id === 'modal-backdrop') closeModal();
    });

    let moderators = [];
    try {
      moderators = await window.ReviewsAPI.getModerators();
    } catch (e) {
      moderators = [];
    }

    if (!moderators.length) {
      closeModal();
      window.Toast.error('Нет доступных модераторов');
      return;
    }

    const title = ids.length === 1
      ? 'Назначить модератора'
      : 'Назначить модератора для ' + ids.length + ' отзывов';

    modalRoot.innerHTML =
      '<div class="modal-backdrop" id="modal-backdrop">' +
        '<div class="modal" role="dialog" aria-modal="true">' +
          '<div class="modal__head">' +
            '<h2 class="modal__title">' + title + '</h2>' +
            '<button class="modal__close" id="modal-close" aria-label="Закрыть">×</button>' +
          '</div>' +
          '<div class="assign-modal__body">' +
            '<label class="field">' +
              '<span class="field__label">Выберите модератора</span>' +
              '<select class="field__input" id="assign-select">' +
                moderators.map(m => '<option value="' + m.id + '">' + escapeHtml(m.name) + '</option>').join('') +
              '</select>' +
            '</label>' +
          '</div>' +
          '<div class="modal__actions">' +
            '<button class="btn btn--ghost" id="assign-cancel">Отменить</button>' +
            '<button class="btn btn--primary" id="assign-confirm">Назначить</button>' +
          '</div>' +
        '</div>' +
      '</div>';

    document.getElementById('modal-close').addEventListener('click', closeModal);
    document.getElementById('assign-cancel').addEventListener('click', closeModal);
    document.getElementById('modal-backdrop').addEventListener('click', (e) => {
      if (e.target.id === 'modal-backdrop') closeModal();
    });

    document.getElementById('assign-confirm').addEventListener('click', async (e) => {
      const btn = e.currentTarget;
      const sel = document.getElementById('assign-select');
      const modId = parseInt(sel.value, 10);
      const modName = sel.options[sel.selectedIndex].textContent;
      btn.disabled = true;
      try {
        let res;
        if (ids.length === 1) {
          res = await window.ReviewsAPI.assign(ids[0], modId);
          if (res.ok) window.Toast.success('Модератор назначен');
          else window.Toast.error(res.error === 'invalid_transition'
            ? 'Отзыв уже в работе или закрыт'
            : 'Не удалось назначить');
        } else {
          res = await window.ReviewsAPI.assignBulk(ids, modId);
          if (res.ok.length) window.Toast.success('Назначено: ' + res.ok.length);
          if (res.skipped.length) window.Toast.warn('Пропущено: ' + res.skipped.length);
        }
        closeModal();
        state.selected.clear();
        await refreshList();
        await window.Layout.refreshBell();
      } finally { btn.disabled = false; }
    });
  }

  async function openOverdueModal() {
    const user = getUser();
    if (!user) return;

    let overdue = [];
    let subtitle = '';
    let metaFn = null;

    try {
      if (window.RBAC.hasScope(user.scopes, 'feedback:admin')) {
        overdue = await window.ReviewsAPI.getOverdue();
        subtitle = 'Отзывы в статусе «Новое» находятся без рассмотрения более 5 дней';
        metaFn = r => escapeHtml(r.sender_name || '#' + r.sender_id) + ' · ' + daysSince(r.created_at) + ' дн. в ожидании';
      } else if (user.role === 'moderator') {
        overdue = await window.ReviewsAPI.getOverdueForModerator(user.id);
        subtitle = 'Назначенные вам отзывы находятся в работе более 5 дней';
        metaFn = r => escapeHtml(r.sender_name || '#' + r.sender_id) + ' · ' + daysSince(r.assigned_at) + ' дн. в работе';
      } else { return; }
    } catch (e) {
      window.Toast.error('Не удалось получить список просроченных');
      return;
    }

    if (!overdue.length) {
      window.Toast.info('Просроченных отзывов нет');
      return;
    }

    const modalRoot = document.getElementById('modal-root');
    modalRoot.innerHTML =
      '<div class="modal-backdrop" id="modal-backdrop">' +
        '<div class="modal" role="dialog" aria-modal="true">' +
          '<div class="modal__head">' +
            '<h2 class="modal__title">Просроченные отзывы</h2>' +
            '<button class="modal__close" id="modal-close" aria-label="Закрыть">×</button>' +
          '</div>' +
          '<p class="modal__meta">' + subtitle + '</p>' +
          '<div class="overdue-list">' +
            overdue.map(r =>
              '<div class="overdue-item" data-id="' + r.id + '">' +
                '<div class="overdue-item__title">' + escapeHtml(r.title || 'Без названия') + '</div>' +
                '<div class="overdue-item__meta">' + metaFn(r) + '</div>' +
              '</div>'
            ).join('') +
          '</div>' +
        '</div>' +
      '</div>';

    document.getElementById('modal-close').addEventListener('click', closeModal);
    document.getElementById('modal-backdrop').addEventListener('click', (e) => {
      if (e.target.id === 'modal-backdrop') closeModal();
    });
    modalRoot.querySelectorAll('.overdue-item').forEach(item => {
      item.addEventListener('click', () => {
        const id = parseInt(item.getAttribute('data-id'), 10);
        closeModal();
        openDetails(id);
      });
    });
  }

  function closeModal() {
    const m = document.getElementById('modal-root');
    if (m) m.innerHTML = '';
  }

  window.ReviewsUI = { render, openOverdueModal };
})();