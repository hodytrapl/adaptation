/* ==========================================================================
   UTILS.JS — чистые утилиты (без побочных эффектов, без DOM)
   Экспорт: window.AppUtils
   ========================================================================== */
(function (global) {
    'use strict';

    function escapeHtml(value) {
        return String(value ?? '').replace(/[&<>"']/g, ch => ({
            '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;'
        })[ch]);
    }

    function getInitials(name) {
        return String(name || '')
            .trim()
            .split(/\s+/)
            .filter(Boolean)
            .slice(0, 2)
            .map(p => p[0].toLocaleUpperCase('ru-RU'))
            .join('') || 'TOP';
    }

    function isSafeHttpUrl(value) {
        if (!value) return false;
        try {
            const u = new URL(value);
            return u.protocol === 'https:' || u.protocol === 'http:';
        } catch {
            return false;
        }
    }

    function readJsonStorage(key, fallback) {
        try {
            const raw = localStorage.getItem(key);
            const parsed = raw ? JSON.parse(raw) : null;
            return parsed ?? fallback;
        } catch (err) {
            console.error('localStorage read [' + key + ']:', err);
            return fallback;
        }
    }

    function writeJsonStorage(key, value) {
        try {
            localStorage.setItem(key, JSON.stringify(value));
            return true;
        } catch (err) {
            console.error('localStorage write [' + key + ']:', err);
            return false;
        }
    }

    function formatToday() {
        return new Date().toLocaleDateString('ru-RU');
    }

    function generateId() {
        if (global.crypto && typeof global.crypto.randomUUID === 'function') {
            return global.crypto.randomUUID();
        }
        return String(Date.now()) + Math.random().toString(16).slice(2);
    }

    function debounce(fn, delay) {
        let timer = null;
        return function (...args) {
            clearTimeout(timer);
            timer = setTimeout(() => fn.apply(this, args), delay);
        };
    }

    global.AppUtils = {
        escapeHtml, getInitials, isSafeHttpUrl,
        readJsonStorage, writeJsonStorage,
        formatToday, generateId, debounce
    };
})(window);