/* ==========================================================================
   UI.JS — DOM-помощники для всех страниц
   Экспорт: window.AppUI + window.showToast (для inline onclick)
   ========================================================================== */
(function (global) {
    'use strict';

    const TOAST_VISIBLE_CLASSES = ['is-visible', 'show', 'toast-msg--visible'];
    let toastTimer = null;

    function ensureToast() {
        let t = document.getElementById('toastNotification') || document.getElementById('toast');
        if (!t) {
            t = document.createElement('div');
            t.id = 'toastNotification';
            t.className = 'toast-msg';
            t.setAttribute('role', 'status');
            t.setAttribute('aria-live', 'polite');
            document.body.appendChild(t);
        }
        return t;
    }

    function showToast(message, options = {}) {
        const toast = ensureToast();
        const duration = options.duration ?? 2400;
        toast.textContent = message;
        TOAST_VISIBLE_CLASSES.forEach(c => toast.classList.add(c));
        clearTimeout(toastTimer);
        toastTimer = setTimeout(() => {
            TOAST_VISIBLE_CLASSES.forEach(c => toast.classList.remove(c));
        }, duration);
    }

    function openModal(idOrEl) {
        const el = typeof idOrEl === 'string' ? document.getElementById(idOrEl) : idOrEl;
        if (!el) return;
        el.classList.add('modal-overlay--active', 'active', 'is-open');
        el.setAttribute('aria-hidden', 'false');
        document.body.style.overflow = 'hidden';
    }

    function closeModal(idOrEl) {
        const el = typeof idOrEl === 'string' ? document.getElementById(idOrEl) : idOrEl;
        if (!el) return;
        el.classList.remove('modal-overlay--active', 'active', 'is-open');
        el.setAttribute('aria-hidden', 'true');
        document.body.style.overflow = '';
    }

    function bindBackdropClose(modalEl, closeFn) {
        if (!modalEl) return;
        modalEl.addEventListener('click', e => {
            if (e.target === modalEl) closeFn();
        });
    }

    function bindEscapeClose(modalEl, closeFn) {
        document.addEventListener('keydown', e => {
            if (e.key !== 'Escape' || !modalEl) return;
            if (['modal-overlay--active', 'active', 'is-open'].some(c => modalEl.classList.contains(c))) {
                closeFn();
            }
        });
    }

    global.showToast = showToast; // для inline onclick
    global.AppUI = { showToast, openModal, closeModal, bindBackdropClose, bindEscapeClose };
})(window);