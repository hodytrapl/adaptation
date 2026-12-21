(function () {
  function roleLabel(role) {
    const map = {
      'super-admin': 'Суперадмин',
      'admin': 'Администрация',
      'moderator': 'Модерация',
      'client': 'Клиент',
      'teacher': 'Преподаватель',
    };
    return map[role] || role;
  }

  function escapeHtml(s) {
    return String(s).replace(/[&<>"']/g, c => ({
      '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;',
    })[c]);
  }

    async function refreshBell() {
    const container = document.getElementById('header-bell');
    if (!container) return;
    const user = window.Auth.getUser();
    if (!user) { container.innerHTML = ''; return; }

    let count = 0;
    let hasBell = false;

    try {
      if (window.RBAC.hasScope(user.scopes, 'feedback:admin')) {
        count = (await window.ReviewsAPI.getOverdue()).length;
        hasBell = true;
      } else if (user.role === 'moderator') {
        count = (await window.ReviewsAPI.getOverdueForModerator(user.id)).length;
        hasBell = true;
      }
    } catch (e) {
      // тихо игнорируем: колокол — не критичный элемент
      hasBell = false;
    }

    if (!hasBell) { container.innerHTML = ''; return; }

    container.innerHTML =
      '<button class="bell-btn' + (count > 0 ? ' bell-btn--active' : '') +
        '" id="btn-bell" aria-label="Уведомления">' +
        '<span class="bell-btn__icon">🔔</span>' +
        (count > 0 ? '<span class="bell-btn__count">' + count + '</span>' : '') +
      '</button>';

    document.getElementById('btn-bell').addEventListener('click', () => {
      if (window.ReviewsUI && window.ReviewsUI.openOverdueModal) {
        window.ReviewsUI.openOverdueModal();
      }
    });
  }

  function renderHeader() {
    const header = document.getElementById('app-header');
    const user = window.Auth.getUser();
    if (!header || !user) return;

    header.innerHTML =
      '<div class="header__left">' +
        '<button class="btn btn--ghost header__burger" id="btn-burger" aria-label="Меню">☰</button>' +
        '<button class="btn btn--ghost" id="btn-dashboard">Дашборд</button>' +
        '<div class="search">' +
          '<input type="text" class="search__input" placeholder="Поиск (скоро)" disabled>' +
        '</div>' +
      '</div>' +
      '<div class="header__center">' +
        '<a class="header__logo" href="#" id="logo-link">Колледж</a>' +
      '</div>' +
      '<div class="header__right">' +
        '<div class="header__bell" id="header-bell"></div>' +
        '<div class="profile">' +
          '<button class="profile__btn" id="btn-profile">' +
            '<span class="profile__name">' + escapeHtml(user.name) + '</span>' +
            '<span class="profile__role">' + escapeHtml(roleLabel(user.role)) + '</span>' +
          '</button>' +
          '<div class="profile__menu" id="profile-menu" hidden>' +
            '<div class="profile__menu-item profile__menu-item--info">' + escapeHtml(user.name) + '</div>' +
            '<div class="profile__menu-item profile__menu-item--info">' + escapeHtml(roleLabel(user.role)) + '</div>' +
            '<button class="profile__menu-item profile__menu-item--danger" id="btn-logout">Выйти</button>' +
          '</div>' +
        '</div>' +
      '</div>';

    document.getElementById('btn-dashboard').addEventListener('click', () => window.Router.navigate('dashboard'));
    document.getElementById('logo-link').addEventListener('click', (e) => {
      e.preventDefault();
      window.Router.navigate('dashboard');
    });
    document.getElementById('btn-burger').addEventListener('click', () => {
      document.body.classList.toggle('aside--open');
    });
    document.getElementById('btn-profile').addEventListener('click', (e) => {
      e.stopPropagation();
      const m = document.getElementById('profile-menu');
      m.hidden = !m.hidden;
    });
    document.addEventListener('click', () => {
      const m = document.getElementById('profile-menu');
      if (m) m.hidden = true;
    });
    document.getElementById('btn-logout').addEventListener('click', () => {
      window.Auth.logout();
      window.location.href = 'login.html';
    });

    refreshBell();
  }

  function renderAside() {
    const aside = document.getElementById('app-aside');
    const user = window.Auth.getUser();
    if (!aside || !user) return;

    const items = [
      { id: 'menu-dashboard', label: 'Дашборд', icon: '🏠', route: 'dashboard' },
    ];

    if (window.RBAC.hasScope(user.scopes, 'feedback:read')) {
      items.push({ id: 'menu-reviews', label: 'Отзывы', icon: '💬', route: 'reviews' });
    }

    aside.innerHTML =
      '<nav class="aside__nav">' +
        '<ul class="aside__list">' +
          items.map(it =>
            '<li>' +
              '<button class="menu-item" id="' + it.id + '" data-route="' + it.route + '">' +
                '<span class="menu-item__icon">' + it.icon + '</span>' +
                '<span class="menu-item__label">' + it.label + '</span>' +
              '</button>' +
            '</li>'
          ).join('') +
        '</ul>' +
      '</nav>';

    aside.querySelectorAll('.menu-item').forEach(btn => {
      btn.addEventListener('click', () => {
        document.body.classList.remove('aside--open');
        window.Router.navigate(btn.getAttribute('data-route'));
      });
    });
  }

  function renderFooter() {
    const footer = document.getElementById('app-footer');
    if (!footer) return;
    footer.innerHTML =
      '<div class="footer__inner">© Колледж, ' + new Date().getFullYear() + ' — Панель управления</div>';
  }

  window.Layout = { renderHeader, renderAside, renderFooter, refreshBell, roleLabel, escapeHtml };
})();