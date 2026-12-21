(function () {
  const SESSION_KEY = 'pn_admin_session';

  window.AuthStore = {
    getSession() {
      try { return JSON.parse(localStorage.getItem(SESSION_KEY) || 'null'); }
      catch (e) { return null; }
    },
    save(session) {
      try { localStorage.setItem(SESSION_KEY, JSON.stringify(session)); } catch (e) {}
    },
    clear() {
      try { localStorage.removeItem(SESSION_KEY); } catch (e) {}
    },
    getAccess()  { return (this.getSession() || {}).access_token || null; },
    getRefresh() { return (this.getSession() || {}).refresh_token || null; },
    getUser()    { return (this.getSession() || {}).user || null; },
    setTokens(access, refresh) {
      const s = this.getSession() || {};
      s.access_token = access;
      s.refresh_token = refresh;
      this.save(s);
    },
  };

  // Тонкая обёртка для совместимости с существующими вызовами (Auth.getUser, Auth.logout).
  window.Auth = {
    getSession: () => window.AuthStore.getSession(),
    getUser:    () => window.AuthStore.getUser(),
    logout: async () => {
      const refresh = window.AuthStore.getRefresh();
      window.AuthStore.clear();                 // 1) сначала локально, синхронно
      if (refresh) {
        try {
          await window.Http.post('/auth/logout', { // 2) потом best-effort уведомить сервер
            body: { refresh_token: refresh },
            skipAuth: true,
          });
        } catch (_) { /* сервер недоступен — не важно, локально уже вышли */ }
      }
    },
    requireAuth() {
      if (!window.AuthStore.getSession()) {
        window.location.href = 'login.html';
        return false;
      }
      return true;
    },
  };
})();