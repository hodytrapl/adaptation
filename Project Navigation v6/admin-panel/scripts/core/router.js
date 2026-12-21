(function () {
  const routes = {
    dashboard: { viewId: 'view-dashboard', menuId: 'menu-dashboard', title: 'Дашборд' },
    reviews:   { viewId: 'view-reviews',   menuId: 'menu-reviews',   title: 'Отзывы', scope: 'feedback:read' },
  };

  const state = { current: null };

  function hideAll() {
    Object.values(routes).forEach(rt => {
      const v = document.getElementById(rt.viewId);
      if (v) v.classList.remove('view--active');
      const m = document.getElementById(rt.menuId);
      if (m) m.classList.remove('menu-item--active');
    });
    const forb = document.getElementById('view-forbidden');
    if (forb) forb.remove();
  }

  function navigate(route) {
    const user = window.Auth.getUser();
    if (!user) { window.location.href = 'login.html'; return; }
    if (!routes[route]) route = 'dashboard';
    const r = routes[route];

    if (r.scope && !window.RBAC.hasScope(user.scopes, r.scope)) {
      showForbidden();
      return;
    }

    hideAll();

    const view = document.getElementById(r.viewId);
    if (view) view.classList.add('view--active');
    const menuItem = document.getElementById(r.menuId);
    if (menuItem) menuItem.classList.add('menu-item--active');

    state.current = route;
    document.title = r.title + ' — Колледж';

    if (route === 'reviews' && window.ReviewsUI) window.ReviewsUI.render();
    if (route === 'dashboard' && window.DashboardUI) window.DashboardUI.render();
  }

  function showForbidden() {
    hideAll();
    const main = document.getElementById('app-main');
    let forb = document.getElementById('view-forbidden');
    if (!forb) {
      forb = document.createElement('section');
      forb.id = 'view-forbidden';
      forb.className = 'view';
      forb.innerHTML =
        '<div class="forbidden__box">' +
          '<h1>Нет доступа</h1>' +
          '<p>У вашей учётной записи нет прав на просмотр этого раздела.</p>' +
        '</div>';
      main.appendChild(forb);
    }
    forb.classList.add('view--active');
    state.current = null;
  }

  window.Router = {
    navigate,
    getCurrent: () => state.current,
    routes,
  };
})();