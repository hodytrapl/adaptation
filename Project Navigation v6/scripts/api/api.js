// js/api.js
(function () {
  'use strict';

  // ---- базовый запрос ----
  async function request(path, opts) {
    opts = opts || {};
    var controller = new AbortController();
    var timer = setTimeout(function () { controller.abort(); }, CONFIG.TIMEOUT);

    var headers = { 'Content-Type': 'application/json' };
    var token = localStorage.getItem('access_token');
    if (token) headers['Authorization'] = 'Bearer ' + token;
    if (opts.headers) Object.assign(headers, opts.headers);

    try {
      var res = await fetch(CONFIG.API_BASE_URL + path, {
        method: opts.method || 'GET',
        headers: headers,
        body: opts.body !== undefined ? JSON.stringify(opts.body) : undefined,
        signal: controller.signal,
      });

      if (!res.ok) {
        var payload = null;
        try { payload = await res.json(); } catch (_) {}
        var err = new Error((payload && payload.message) || ('HTTP ' + res.status));
        err.status  = res.status;
        err.code    = payload && payload.code;
        err.details = payload && payload.details;
        throw err;
      }
      if (res.status === 204) return null;
      return await res.json();
    } finally {
      clearTimeout(timer);
    }
  }

  // ---- хелпер для query-строки ----
  function qs(params) {
    var parts = [];
    for (var k in params) {
      if (params[k] !== undefined && params[k] !== null) {
        parts.push(encodeURIComponent(k) + '=' + encodeURIComponent(params[k]));
      }
    }
    return parts.length ? '?' + parts.join('&') : '';
  }

  var QA = ENDPOINTS.qa;
  var REVIEWS = ENDPOINTS.reviews;
  var EVENTS = ENDPOINTS.events;

  // ---- публичное ----
  window.API = {
    request: request,

    // --- QA: публичное ---
    listCategories: function () {
      return request(QA + '/categories');
    },

    listFAQ: function (params) {
      params = params || {};
      return request(QA + '/faq' + qs({
        category_id: params.categoryId,
        limit: params.limit,
        offset: params.offset,
      }));
    },

    // --- QA: пользователь (нужен токен) ---
    createQuestion: function (body) {
      // body: { content, key_id }
      return request(QA, { method: 'POST', body: body });
    },

    listMyQuestions: function (params) {
      params = params || {};
      return request(QA + '/my' + qs({ limit: params.limit, offset: params.offset }));
    },

    getMyQuestion: function (id) {
      return request(QA + '/my/' + id);
    },

    // --- QA: super-admin (qa:manage) ---
    adminListQuestions: function (params) {
      params = params || {};
      return request(QA + '/admin' + qs({
        answered: params.answered,
        limit: params.limit,
        offset: params.offset,
      }));
    },

    answerQuestion: function (id, answer) {
      return request(QA + '/' + id + '/answer', { method: 'POST', body: { answer: answer } });
    },

    moveToFAQ: function (id, categoryId) {
      return request(QA + '/' + id + '/faq', { method: 'POST', body: { category_id: categoryId } });
    },

    removeFromFAQ: function (id) {
      return request(QA + '/' + id + '/faq', { method: 'DELETE' });
    },

    createCategory: function (name) {
      return request(QA + '/categories', { method: 'POST', body: { name: name } });
    },

    updateCategory: function (id, name) {
      return request(QA + '/categories/' + id, { method: 'PUT', body: { name: name } });
    },

    deleteCategory: function (id) {
      return request(QA + '/categories/' + id, { method: 'DELETE' });
    },

    // --- Reviews: публичное ---
    listReviews: function (params) {
      params = params || {};
      return request(REVIEWS + qs({
        status_id: params.statusId,
        sender_id: params.senderId,
        limit:     params.limit,
        offset:    params.offset,
      }));
    },

    createReview: function (body) {
      // body: { key_id, sender_id, title, description }
      return request(REVIEWS, { method: 'POST', body: body });
    },

    // --- Reviews: только feedback:write (нужен токен) ---
    getReview: function (id) {
      return request(REVIEWS + '/' + id);
    },

    updateReview: function (id, body) {
      // body: { title?, description? }
      return request(REVIEWS + '/' + id, { method: 'PATCH', body: body });
    },

    deleteReview: function (id) {
      return request(REVIEWS + '/' + id, { method: 'DELETE' });
    },

    changeReviewStatus: function (id, statusId) {
      return request(REVIEWS + '/' + id + '/status', {
        method: 'POST',
        body:   { status_id: statusId },
      });
    },

    // --- Events: публичное ---
    listEvents: function (params) {
      params = params || {};
      return request(EVENTS + qs({
        from:     params.from,
        to:       params.to,
        upcoming: params.upcoming,
        limit:    params.limit,
        offset:   params.offset,
      }));
    },

    getEvent: function (id) {
      return request(EVENTS + '/' + id);
    },

    // --- Events: мутации (events:write / events:admin) ---
    createEvent: function (body) {
      return request(EVENTS, { method: 'POST', body: body });
    },

    updateEvent: function (id, body) {
      return request(EVENTS + '/' + id, { method: 'PATCH', body: body });
    },

    deleteEvent: function (id) {
      return request(EVENTS + '/' + id, { method: 'DELETE' });
    },
  };

  
})();

