(function () {
  document.addEventListener('DOMContentLoaded', async () => {
    if (!window.Auth.requireAuth()) return;

    window.Layout.renderHeader();
    window.Layout.renderAside();
    window.Layout.renderFooter();

    const params = new URLSearchParams(window.location.search);
    const route = params.get('route') || 'dashboard';
    window.Router.navigate(route);

    // Фоном обновим колокол, когда UsersCache уже прогрет
    window.Layout.refreshBell();

    document.addEventListener('keydown', (e) => {
      if (e.key === 'Escape') {
        const m = document.getElementById('modal-root');
        if (m && m.innerHTML.trim()) m.innerHTML = '';
        document.body.classList.remove('aside--open');
      }
    });
  });
})();