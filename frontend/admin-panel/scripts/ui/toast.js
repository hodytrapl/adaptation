(function () {
  function show(message, type) {
    const root = document.getElementById('toast-root');
    if (!root) return;
    const el = document.createElement('div');
    el.className = 'toast toast--' + (type || 'info');
    el.textContent = message;
    root.appendChild(el);
    requestAnimationFrame(() => el.classList.add('toast--visible'));
    setTimeout(() => {
      el.classList.remove('toast--visible');
      setTimeout(() => el.remove(), 250);
    }, 2800);
  }
  window.Toast = {
    info:    m => show(m, 'info'),
    success: m => show(m, 'success'),
    error:   m => show(m, 'error'),
    warn:    m => show(m, 'warn'),
  };
})();