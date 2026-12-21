

(function () {
  const { API_BASE, REQUEST_TIMEOUT_MS } = window.APP_CONFIG;

  function extractMessage(data, status) {
    if (data && typeof data === 'object') {
      if (data.api_error && typeof data.api_error.message === 'string') return data.api_error.message;
      if (typeof data.message === 'string') return data.message;
      if (typeof data.error === 'string') return data.error;
      if (data.error && typeof data.error === 'object' && typeof data.error.message === 'string') {
        return data.error.message;
      }
    }
    if (typeof data === 'string' && data) return data;
    return `HTTP ${status}`;
  }

  async function fetchWithTimeout(url, options) {
    const controller = new AbortController();
    const timer = setTimeout(() => controller.abort(), REQUEST_TIMEOUT_MS);
    try {
      return await fetch(url, { ...options, signal: controller.signal });
    } finally {
      clearTimeout(timer);
    }
  }

  let refreshPromise = null;
  async function tryRefresh() {
    if (refreshPromise) return refreshPromise;
    const refresh = window.AuthStore.getRefresh();
    if (!refresh) return false;

    refreshPromise = (async () => {
      try {
        const resp = await fetchWithTimeout(API_BASE + '/auth/refresh', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ refresh_token: refresh }),
        });
        if (!resp.ok) return false;
        const pair = await resp.json();
        if (!pair || !pair.access_token) return false;
        window.AuthStore.setTokens(pair.access_token, pair.refresh_token || refresh);
        return true;
      } catch (e) {
        return false;
      } finally {
        refreshPromise = null;
      }
    })();

      return refreshPromise;
  }

  async function request(method, path, opts = {}) {
    const { body, params, skipAuth = false, _retried = false } = opts;

    const url = new URL(API_BASE + path);
    if (params) {
      Object.entries(params).forEach(([k, v]) => {
        if (v !== undefined && v !== null && v !== '') url.searchParams.set(k, v);
      });
    }

    const headers = { 'Content-Type': 'application/json' };
    if (!skipAuth) {
      const token = window.AuthStore.getAccess();
      if (token) headers['Authorization'] = 'Bearer ' + token;
    }

    let resp;
    try {
      resp = await fetchWithTimeout(url.toString(), {
        method,
        headers,
        body: body ? JSON.stringify(body) : undefined,
      });
    } catch (e) {
      const err = new Error('Не удалось соединиться с сервером');
      err.status = 0;
      err.network = true;
      throw err;
    }

    // 401 → пробуем refresh один раз
    if (resp.status === 401 && !skipAuth && !_retried) {
      const refreshed = await tryRefresh();
      if (refreshed) {
        return request(method, path, { body, params, skipAuth, _retried: true });
      }
      window.AuthStore.clear();
      if (!window.location.pathname.endsWith('login.html')) {
        window.location.href = 'login.html';
      }
      const err = new Error('Требуется вход');
      err.status = 401;
      throw err;
    }

    if (resp.status === 204) return null;

    const ct = resp.headers.get('Content-Type') || '';
    const data = ct.includes('json') ? await resp.json() : await resp.text();

    if (!resp.ok) {
      const message =extractMessage(data, resp.status);
      const err = new Error(message);
      err.status = resp.status;
      err.data = data;
      throw err;
    }
    return data;
  }

  window.Http = {
    get:  (p, opts) => request('GET', p, opts),
    post: (p, opts) => request('POST', p, opts),
    patch:(p, opts) => request('PATCH', p, opts),
    del:  (p, opts) => request('DELETE', p, opts),
  };
})();