(function () {
  function render() {
    const main = document.getElementById('view-dashboard');
    const user = window.Auth.getUser();
    if (!main || !user) return;
    main.innerHTML =
      '<div class="dashboard">' +
        '<h1 class="dashboard__title">Добро пожаловать, ' + window.Layout.escapeHtml(user.name) + '!</h1>' +
        '<p class="dashboard__subtitle">Вы вошли как ' + window.Layout.roleLabel(user.role) + '.</p>' +
        '<p class="dashboard__hint">Выберите раздел в меню слева.</p>' +
      '</div>';
  }
  window.DashboardUI = { render };
})();