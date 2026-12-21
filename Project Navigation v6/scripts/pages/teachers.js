/* 
TEACHERS.JS — преподаватели через Go REST API
 */

(function () {
'use strict';

const { showToast, openModal, closeModal } = window.AppUI;
const { TeachersAPI } = window.AppApi;
const { escapeHtml, getInitials, isSafeHttpUrl, debounce } = window.AppUtils;

const teachersGrid = document.getElementById('teachersGrid');
const emptyState = document.getElementById('emptyState');
const searchInput = document.getElementById('searchInput');
const subjectFilter = document.getElementById('subjectFilter');
const teacherModal = document.getElementById('teacherModal');
const teacherForm = document.getElementById('teacherForm');
const formError = document.getElementById('formError');

let teachers = [];
let editingTeacherId = null;
let isSaving = false;

// 
// Загрузка преподавателей с сервера
// 

async function loadTeachers() {
teachersGrid.innerHTML = '<p>Загрузка преподавателей...</p>';

try {
const response = await TeachersAPI.list({
limit: 200,
offset: 0
});

teachers = (response.items || []).map(t => ({
id: t.id,
name: t.full_name,
subject: t.department,
description: t.position,
email: t.contacts?.email || '',
phone: t.contacts?.phone || '',
room: t.room?.number || '',
photo: t.photo_url || ''
}));

refreshPage();

} catch (error) {
teachersGrid.innerHTML = '';
showToast('Ошибка загрузки: ' + error.message);
console.error('Teachers loading error:', error);
}
}

// 
// Фильтр дисциплин
// 

function updateSubjectFilter() {
const selected = subjectFilter.value;

const subjects = [...new Set(
teachers
.map(t => String(t.subject || '').trim())
.filter(Boolean)
)].sort((a, b) => a.localeCompare(b, 'ru'));

subjectFilter.innerHTML =
'<option value="">Все дисциплины</option>';

subjects.forEach(subject => {
const option = document.createElement('option');
option.value = subject;
option.textContent = subject;
subjectFilter.appendChild(option);
});

if (subjects.includes(selected)) {
subjectFilter.value = selected;
}
}

// 
// Карточка преподавателя
// 

function createTeacherCard(teacher) {
const name = escapeHtml(teacher.name || '');
const subject = escapeHtml(teacher.subject || '');
const room = escapeHtml(teacher.room || '');
const email = escapeHtml(teacher.email || '');
const phone = escapeHtml(teacher.phone || '');

const description = escapeHtml(
teacher.description ||
'Информация о преподавателе пока не добавлена.'
);

const photo = isSafeHttpUrl(teacher.photo)
? escapeHtml(teacher.photo)
: '';

const initials = escapeHtml(
getInitials(teacher.name || '')
);

const emailLink = teacher.email
? `<div class="teacher-detail">
<i class="fa-solid fa-envelope"></i>
<a href="mailto:${email}">${email}</a>
</div>`
: '';

const phoneLink = teacher.phone
? `<div class="teacher-detail">
<i class="fa-solid fa-phone"></i>
<a href="tel:${escapeHtml(String(teacher.phone).replace(/[^\d+]/g, ''))}">
</a>

</div>`
: '';

const roomLine = teacher.room
? `<div class="teacher-detail">
<i class="fa-solid fa-door-open"></i>
<span>Кабинет: ${room}</span>
</div>`
: '';

const avatar = photo
? `<div class="teacher-avatar">
<img src="${photo}" alt="Фото: ${name}"
loading="lazy"
onerror="this.parentElement.textContent='${initials}'">
</div>`
: `<div class="teacher-avatar" aria-hidden="true">
${initials}
</div>`;

return `
<article class="teacher-card" data-id="${escapeHtml(teacher.id)}">

<div class="teacher-card__top">
${avatar}

<div class="teacher-main">
<h3 class="teacher-name">${name}</h3>

<div class="teacher-subject">
<i class="fa-solid fa-book-open"></i>
${subject}
</div>
</div>
</div>

<p class="teacher-description">
${description}
</p>

<div class="teacher-details">
${roomLine}
${emailLink}
${phoneLink}
</div>

<div class="teacher-card__actions">

<button type="button"
data-edit-id="${escapeHtml(teacher.id)}">
<i class="fa-solid fa-pen"></i>
Изменить
</button>

<button class="delete-button"
type="button"
data-delete-id="${escapeHtml(teacher.id)}">
<i class="fa-solid fa-trash"></i>
Удалить
</button>

</div>
</article>
`;
}

// 
// Отображение
// 

function renderTeachers() {
const searchText = searchInput.value
.trim()
.toLocaleLowerCase('ru-RU');

const subject = subjectFilter.value;

const filtered = teachers.filter(t => {
const haystack = [
t.name,
t.subject,
t.room,
t.email,
t.phone,
t.description
].join(' ').toLocaleLowerCase('ru-RU');

return (
(!searchText || haystack.includes(searchText)) &&
(!subject || t.subject === subject)
);
});

teachersGrid.innerHTML =
filtered.map(createTeacherCard).join('');

document.getElementById('teacherCount').textContent =
filtered.length;

if (filtered.length === 0) {
emptyState.classList.add('is-visible');

const emptyTitle =
document.getElementById('emptyTitle');

const emptyDesc =
document.getElementById('emptyDescription');

if (teachers.length === 0) {
emptyTitle.textContent =
'Пока нет преподавателей';

emptyDesc.textContent =
'В базе данных пока нет преподавателей.';
} else {
emptyTitle.textContent =
'Ничего не найдено';

emptyDesc.textContent =
'Измени поисковый запрос или дисциплину.';
}

} else {
emptyState.classList.remove('is-visible');
}
}

function refreshPage() {
updateSubjectFilter();
renderTeachers();
}


// Открытие формы


function openTeacherModal() {
editingTeacherId = null;

teacherForm.reset();
formError.classList.remove('is-visible');

document.getElementById('modalTitle').textContent =
'Новый преподаватель';

openModal(teacherModal);

document.getElementById('teacherName').focus();
}

function editTeacher(id) {
const teacher = teachers.find(
t => String(t.id) === String(id)
);

if (!teacher) return;

editingTeacherId = teacher.id;

teacherForm.reset();
formError.classList.remove('is-visible');

document.getElementById('teacherName').value =
teacher.name || '';

document.getElementById('teacherSubject').value =
teacher.subject || '';

document.getElementById('teacherRoom').value =
teacher.room || '';

document.getElementById('teacherEmail').value =
teacher.email || '';

document.getElementById('teacherPhone').value =
teacher.phone || '';

document.getElementById('teacherPhoto').value =
teacher.photo || '';

document.getElementById('teacherDescription').value =
teacher.description || '';

document.getElementById('modalTitle').textContent =
'Редактирование преподавателя';

openModal(teacherModal);

document.getElementById('teacherName').focus();
}

function closeTeacherModal() {
closeModal(teacherModal);

editingTeacherId = null;

formError.classList.remove('is-visible');
}


// Удаление преподавателя


async function deleteTeacher(id) {
const teacher = teachers.find(
t => String(t.id) === String(id)
);

if (!teacher) return;

if (!confirm(
`Удалить преподавателя «${teacher.name}»?`
)) return;

try {
await TeachersAPI.delete(id);

showToast('Преподаватель удалён');

await loadTeachers();

} catch (error) {
showToast('Ошибка удаления: ' + error.message);

console.error(error);
}
}


// Создание и редактирование


teacherForm.addEventListener('submit', async function (e) {
e.preventDefault();

if (isSaving) return;

formError.classList.remove('is-visible');

const fd = new FormData(teacherForm);

const data = {
name: String(fd.get('name') || '').trim(),
subject: String(fd.get('subject') || '').trim(),
room: String(fd.get('room') || '').trim(),
email: String(fd.get('email') || '').trim(),
phone: String(fd.get('phone') || '').trim(),
photo: String(fd.get('photo') || '').trim(),
description: String(fd.get('description') || '').trim()
};

if (!data.name || !data.subject) {
formError.textContent =
'Заполни ФИО и дисциплину.';

formError.classList.add('is-visible');
return;
}

if (data.email &&
!document.getElementById('teacherEmail').checkValidity()) {

formError.textContent =
'Проверь правильность электронной почты.';

formError.classList.add('is-visible');
return;
}

if (data.photo && !isSafeHttpUrl(data.photo)) {
formError.textContent =
'Ссылка на фотографию должна начинаться с http:// или https://.';

formError.classList.add('is-visible');
return;
}

// Формат DTO из Go Backend
const isEditing = editingTeacherId !== null;
const payload = {
full_name: data.name,
department: data.subject,
position: data.description || 'Преподаватель',
contacts: {
email: data.email,
phone: data.phone
},
photo_url: data.photo
};

isSaving = true;

const submitButton =
teacherForm.querySelector('button[type="submit"]');

submitButton.disabled = true;

try {
if (editingTeacherId !== null) {

await TeachersAPI.update(
editingTeacherId,
payload
);

} else {

await TeachersAPI.create(payload);

}

closeTeacherModal();

await loadTeachers();

showToast(
    isEditing
        ? 'Изменения сохранены'
        : 'Преподаватель добавлен'
);

} catch (error) {
formError.textContent =
'Не удалось сохранить: ' + error.message;

formError.classList.add('is-visible');

console.error('Teacher save error:', error);

} finally {
isSaving = false;
submitButton.disabled = false;
}
});

 
// Обработчики событий


searchInput.addEventListener(
'input',
debounce(renderTeachers, 100)
);

subjectFilter.addEventListener(
'change',
renderTeachers
);

teachersGrid.addEventListener('click', function (e) {
const editButton = e.target.closest('[data-edit-id]');
const deleteButton = e.target.closest('[data-delete-id]');

if (editButton) {
editTeacher(editButton.dataset.editId);
}

if (deleteButton) {
deleteTeacher(deleteButton.dataset.deleteId);
}
});

teacherModal.addEventListener('click', function (e) {
if (e.target === teacherModal) {
closeTeacherModal();
}
});

document.addEventListener('keydown', function (e) {
if (
e.key === 'Escape' &&
teacherModal.classList.contains('is-open')
) {
closeTeacherModal();
}
});

// 
// Глобальные функции для HTML-кнопок
// 

window.openTeacherModal = openTeacherModal;
window.closeTeacherModal = closeTeacherModal;

// 
// Запуск страницы
// 

loadTeachers();

})();