window.CONFIG = {
  API_BASE_URL: 'http://localhost:8080',
  API_PREFIX: '/api/v1',
  TIMEOUT: 10000,
};

window.ENDPOINTS = {
  auth:          CONFIG.API_PREFIX + '/auth',
  reviews:       CONFIG.API_PREFIX + '/reviews',
  events:        CONFIG.API_PREFIX + '/events',
  rooms:         CONFIG.API_PREFIX + '/rooms',
  teachers:      CONFIG.API_PREFIX + '/teachers',
  qa:            CONFIG.API_PREFIX + '/qa',
  notifications: CONFIG.API_PREFIX + '/notifications',
  users:         CONFIG.API_PREFIX + '/users',
};

/* 
ПРИМЕР ТОГО КАК ИСПОЛЬЗУЕТСЯ В ДРУГИХ МОДУЛЯХ (api.js, qa.js, events.js):
   ==========================================================================
   EVENTS.JS — методы модуля «Мероприятия»
   Требует: config.js, client.js
   Экспортирует: window.Events.*
   ========================================================================== */
// (function () {
//     'use strict';

//     // 1) Проверяем зависимости — сразу, а не в середине запроса
//     if (!window.ENDPOINTS || !window.ENDPOINTS.events) {
//         console.error('[events.js] ENDPOINTS.events не найден. Подключи config.js.');
//         return;
//     }
//     if (!window.API || typeof window.API.request !== 'function') {
//         console.error('[events.js] API.request не найден. Подключи client.js.');
//         return;
//     }

//     // 2) Локальные ссылки — короче в коде
//     var BASE = window.ENDPOINTS.events;
//     var request = window.API.request;

//     // 3) Публичный интерфейс модуля
//     window.Events = {
//         list: function (params) {
//             params = params || {};
//             var qs = '';
//             // ... собрать query
//             return request(BASE + qs);
//         },
//         get: function (id) {
//             return request(BASE + '/' + id);
//         },
//         create: function (body, token) {
//             return request(BASE, { method: 'POST', body: body, token: token });
//         },
//     };
// })();