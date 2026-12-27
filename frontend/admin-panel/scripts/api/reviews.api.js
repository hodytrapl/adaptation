(function () {
  const OVERDUE_MS = 5 * 24 * 60 * 60 * 1000;

  const STATUS = { NEW: 1, IN_PROGRESS: 2, RESOLVED: 3, REJECTED: 4 };
  const STATUS_LABELS = { 1: 'Новое', 2: 'В работе', 3: 'Одобрено', 4: 'Отклонено' };

  function enrich(r) {
    return {
      ...r,
      sender_name: r.sender_name || `Пользователь #${r.sender_id}`,
    };
  }

  function hasScope(scopes, want) {
    if (!Array.isArray(scopes)) return false;
    for (const s of scopes) {
      if (s === want || s === '*:*') return true;
      if (want.endsWith(':read') || want.endsWith(':write')) {
        const idx = want.lastIndexOf(':');
        const module = want.slice(0, idx);
        if (s === module + ':admin') return true;
      }
    }
    return false;
  }

  // Сравнение id без зависимости от типа (number/string)
  function sameUser(a, b) {
    if (a == null || b == null) return false;
    return Number(a) === Number(b);
  }

  async function fetchAllForStatus(statusId) {
    const res = await window.Http.get('/reviews', {
      params: { status_id: statusId || undefined, limit: 1000, offset: 0 },
    });
    return (res.items || []).map(enrich);
  }

  window.ReviewsAPI = {
    STATUS,
    STATUS_LABELS,
    OVERDUE_MS,

    async list(filter = {}) {
      const { statusId = 0, assigneeId = 0, limit = 10, offset = 0 } = filter;
      let items = await fetchAllForStatus(statusId);

      if (assigneeId) {
        items = items.filter(r => sameUser(r.assignee_id, assigneeId));
      }

      items.sort((a, b) => {
        const dt = new Date(b.created_at) - new Date(a.created_at);
        return dt !== 0 ? dt : (b.id - a.id);
      });

      const total = items.length;
      const page = items.slice(offset, offset + limit);
      return { items: page, total, limit, offset };
    },

    async getById(id) {
      const r = await window.Http.get(`/reviews/${id}`);
      return enrich(r);
    },

    async getModerators() {
      try {
        const mods = await window.Http.get('/reviews/moderators');
        if (!Array.isArray(mods)) return [];
        return mods.map(m => ({
          id: m.id,
          name: m.name || `Модератор #${m.id}`,
        }));
      } catch (e) {
        return [];
      }
    },

    async getOverdue() {
      const items = await fetchAllForStatus(STATUS.NEW);
      const now = Date.now();
      return items
        .filter(r => (now - new Date(r.created_at).getTime()) > OVERDUE_MS)
        .sort((a, b) => new Date(a.created_at) - new Date(b.created_at));
    },

    async getOverdueForModerator(moderatorId) {
      const items = await fetchAllForStatus(STATUS.IN_PROGRESS);
      const now = Date.now();
      return items
        .filter(r =>
          sameUser(r.assignee_id, moderatorId) &&
          r.assigned_at &&
          (now - new Date(r.assigned_at).getTime()) > OVERDUE_MS
        )
        .sort((a, b) => new Date(a.assigned_at) - new Date(b.assigned_at));
    },

    async assign(id, moderatorId) {
      try {
        await window.Http.post(`/reviews/${id}/assign`, {
          body: { moderator_id: moderatorId },
        });
        return { ok: true };
      } catch (e) {
        if (e.status === 409) return { ok: false, error: 'invalid_transition' };
        if (e.status === 400) return { ok: false, error: 'invalid_moderator' };
        if (e.status === 403) return { ok: false, error: 'forbidden' };
        return { ok: false, error: e.message || 'assign_failed' };
      }
    },

    async assignBulk(ids, moderatorId) {
      const out = { ok: [], skipped: [] };
      for (const id of ids) {
        const res = await this.assign(id, moderatorId);
        if (res.ok) out.ok.push(id);
        else out.skipped.push({ id, error: res.error });
      }
      return out;
    },

    // InProgress → Resolved. Назначенный модератор или суперадмин.
    async approve(id, userId) {
      const user = window.Auth.getUser();
      if (!user) return { ok: false, error: 'no_user' };

      const r = await window.Http.get(`/reviews/${id}`);
      if (r.status_id !== STATUS.IN_PROGRESS) {
        return { ok: false, error: 'invalid_transition' };
      }

      const isAssignee = sameUser(r.assignee_id, userId);
      const isSuperAdmin = hasScope(user.scopes, '*:*');
      if (!isAssignee && !isSuperAdmin) {
        return { ok: false, error: 'forbidden' };
      }

      try {
        await window.Http.post(`/reviews/${id}/status`, {
          body: { status_id: STATUS.RESOLVED },
        });
        return { ok: true };
      } catch (e) {
        return {
          ok: false,
          error: e.status === 409 ? 'invalid_transition' : (e.message || 'failed'),
        };
      }
    },

    // New → Rejected: только feedback:admin / *:*.
    // InProgress → Rejected: назначенный модератор или *:*.
    async reject(id, userId) {
      const user = window.Auth.getUser();
      if (!user) return { ok: false, error: 'no_user' };
      if (!hasScope(user.scopes, 'feedback:write')) {
        return { ok: false, error: 'forbidden' };
      }

      const r = await window.Http.get(`/reviews/${id}`);
      if (r.status_id !== STATUS.NEW && r.status_id !== STATUS.IN_PROGRESS) {
        return { ok: false, error: 'invalid_transition' };
      }

      if (r.status_id === STATUS.NEW) {
        if (!hasScope(user.scopes, 'feedback:admin')) {
          return { ok: false, error: 'forbidden' };
        }
      } else {
        const isAssignee = sameUser(r.assignee_id, userId);
        const isSuperAdmin = hasScope(user.scopes, '*:*');
        if (!isAssignee && !isSuperAdmin) {
          return { ok: false, error: 'forbidden' };
        }
      }

      try {
        await window.Http.post(`/reviews/${id}/status`, {
          body: { status_id: STATUS.REJECTED },
        });
        return { ok: true };
      } catch (e) {
        return {
          ok: false,
          error: e.status === 409 ? 'invalid_transition' : (e.message || 'failed'),
        };
      }
    },

    async approveBulk(ids, userId) {
      const out = { ok: [], skipped: [] };
      for (const id of ids) {
        const res = await this.approve(id, userId);
        if (res.ok) out.ok.push(id);
        else out.skipped.push({ id, error: res.error });
      }
      return out;
    },

    async rejectBulk(ids, userId) {
      const out = { ok: [], skipped: [] };
      for (const id of ids) {
        const res = await this.reject(id, userId);
        if (res.ok) out.ok.push(id);
        else out.skipped.push({ id, error: res.error });
      }
      return out;
    },
  };
})();