(function () {
  window.AuthAPI = {
    // Возвращает { ok, session } либо { ok:false, error, code }
    async login(login, password) {
      let pair;
      try {
        pair = await window.Http.post('/auth/login', {
          body: { login, password },
          skipAuth: true,
        });
      } catch (e) {
        if (e.status === 401) return { ok: false, error: 'Неверный логин или пароль', code: 'invalid_credentials' };
        return { ok: false, error: e.message || 'Ошибка входа', code: 'login_failed' };
      }

      // Временно кладём токены, чтобы /me ушёл с Authorization
      window.AuthStore.save({
        access_token: pair.access_token,
        refresh_token: pair.refresh_token,
        user: null,
      });

      let me;
      try {
        me = await window.Http.get('/auth/me');
      } catch (e) {
        window.AuthStore.clear();
        return { ok: false, error: 'Не удалось получить профиль', code: 'me_failed' };
      }

      if (me.role === 'teacher') {
        try { await window.AuthAPI.logout(); } catch (_) {}
        return {
          ok: false,
          error: 'Преподаватели работают через отдельный сайт. Доступ к панели управления запрещён.',
          code: 'teacher_blocked',
        };
      }

      const session = {
        access_token: pair.access_token,
        refresh_token: pair.refresh_token,
        user: {
          id: me.id,
          login: me.login,
          name: me.name,
          role: me.role,
          scopes: me.scopes || [],
        },
      };
      window.AuthStore.save(session);
      return { ok: true, session };
    },

    async logout() {
      const refresh = window.AuthStore.getRefresh();
      try {
        if (refresh) {
          await window.Http.post('/auth/logout', {
            body: { refresh_token: refresh },
            skipAuth: true,
          });
        }
      } catch (_) { /* ignore */ }
      window.AuthStore.clear();
    },

    async me() {
      return window.Http.get('/auth/me');
    },
  };
})();