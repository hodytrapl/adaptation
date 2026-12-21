/**
 * Логин (MapDrive TOP).
 * Тонкая UI-обёртка: валидация полей, показ ошибок, вызов AuthAPI.login().
 * Пароль нигде не сохраняется; токены пишет только AuthAPI через AuthStore.
 */
(function () {
  'use strict';

  // Куда уходим после успешного входа.
  // Если login.html лежит в подпапке и панель в той же папке — оставьте 'index.html'.
  // Если нужно вернуться на главный сайт — поменяйте на '../Home.html'.
  const REDIRECT_URL = 'index.html';

  document.addEventListener('DOMContentLoaded', () => {
    const AuthStore = window.AuthStore;
    const AuthAPI   = window.AuthAPI;

    // --- 1. Уже авторизован? ------------------------------------------------
    // Важно: проверяем и токен, и user. Сессия с user:null (оборвался /me)
    // авторизованной не считается — чистим и показываем форму.
    if (AuthStore && typeof AuthStore.getSession === 'function') {
      const existing = AuthStore.getSession();
      if (existing && existing.access_token && existing.user) {
        window.location.replace(REDIRECT_URL);
        return;
      }
      if (existing) AuthStore.clear();
    }

    const form          = document.getElementById('loginForm');
    const loginInput    = document.getElementById('login');
    const passwordInput = document.getElementById('password');
    const toggleButton  = document.getElementById('togglePassword');
    const submitButton  = document.getElementById('loginSubmit');
    const errorBox      = document.getElementById('loginError');

    if (!form || !loginInput || !passwordInput || !submitButton || !errorBox) {
      console.error('[login] Не найдены элементы формы');
      return;
    }

    // --- 2. Показать / скрыть пароль ---------------------------------------
    if (toggleButton) {
      toggleButton.addEventListener('click', () => {
        const isHidden = passwordInput.type === 'password';
        passwordInput.type = isHidden ? 'text' : 'password';
        toggleButton.textContent = isHidden ? 'Скрыть' : 'Показать';
        toggleButton.setAttribute('aria-label',
          isHidden ? 'Скрыть пароль' : 'Показать пароль');
        passwordInput.focus();
      });
    }

    // --- 3. Ошибки ----------------------------------------------------------
    function showError(message) {
      errorBox.textContent = message;
      errorBox.hidden = false;
    }
    function hideError() {
      errorBox.textContent = '';
      errorBox.hidden = true;
    }

    // Человекочитаемый текст по коду ответа AuthAPI
    function humanError(result) {
      if (!result) return 'Ошибка входа';
      const raw = result.error || '';
      switch (result.code) {
        case 'invalid_credentials':
          return 'Неверный логин или пароль';
        case 'teacher_blocked':
          return raw || 'Доступ к панели управления запрещён';
        case 'me_failed':
          return raw || 'Не удалось получить профиль';
        case 'login_failed':
          if (/failed to fetch|network|timeout|abort/i.test(raw)) {
            return 'Не удалось подключиться к серверу';
          }
          return raw || 'Ошибка входа';
        default:
          return raw || 'Неверный логин или пароль';
      }
    }

    // --- 4. Отправка --------------------------------------------------------
    form.addEventListener('submit', async (event) => {
      event.preventDefault();
      hideError();

      if (!AuthAPI || typeof AuthAPI.login !== 'function') {
        showError('Ошибка загрузки страницы. Обновите и попробуйте снова.');
        return;
      }

      const login = loginInput.value.trim();
      let   password = passwordInput.value; // не const — обнулим в finally

      if (!login || !password) {
        showError('Введите логин и пароль');
        return;
      }

      submitButton.disabled = true;
      submitButton.textContent = 'Вход…';

      try {
        const result = await AuthAPI.login(login, password);

        if (!result || !result.ok) {
          showError(humanError(result));
          return;
        }

        // AuthAPI уже сохранил полную сессию (access, refresh, user).
        window.location.replace(REDIRECT_URL);

      } catch (err) {
        // В лог — только сообщение, без пароля и без тела запроса
        console.error('[login] error:', err && err.message ? err.message : err);
        showError('Ошибка авторизации. Попробуйте ещё раз');
      } finally {
        // Гигиена: не держим пароль в памяти и в поле после отправки
        password = '';
        passwordInput.value = '';
        submitButton.disabled = false;
        submitButton.textContent = 'Войти';
      }
    });
  });
})();