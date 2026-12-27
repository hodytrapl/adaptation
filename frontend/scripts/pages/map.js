/* ==========================================================================
   MAP.JS — страница «Карта колледжа»
   ========================================================================== */
(function () {
    'use strict';
    const { showToast } = window.AppUI;
    const { FLOORS } = window.AppApi;

    let currentFloor = 1;

    const roomsOf = floor => [...floor.left, floor.large, floor.admin];
    const statusText = s => s === 'busy' ? 'Занята' : 'Свободна';

    function roomBox(room, extraClass) {
        const extra = extraClass ? ' ' + extraClass : '';
        return '<button class="room-box' + extra + '" type="button" data-code="' + room.code + '">' +
            '<span class="room-box__indicator room-box__indicator--' + room.status + '"></span>' +
            '<span class="room-box__title">' + room.name + '</span>' +
            '</button>';
    }

    function renderFloor(floorNumber) {
        currentFloor = floorNumber;
        const floor = FLOORS[floorNumber];
        const rooms = roomsOf(floor);
        const plan = document.getElementById('floorPlan');

        document.querySelectorAll('.floor-tab').forEach(tab => {
            tab.classList.toggle('is-active', Number(tab.dataset.floor) === floorNumber);
        });

        plan.innerHTML =
            '<div class="room-column">' + floor.left.map(r => roomBox(r)).join('') + '</div>' +
            '<div class="floor-hallway" title="Центральный коридор"></div>' +
            '<div class="room-column">' +
                roomBox(floor.large, 'room-box--large') +
                roomBox(floor.admin) +
            '</div>' +
            '<div class="elevator-column" title="Лифт и лестничный пролет"><span></span><span></span></div>';

        document.getElementById('roomsList').innerHTML = rooms.map(r =>
            '<button class="room-row" type="button" data-code="' + r.code + '">' +
                '<span class="room-row__dot room-row__dot--' + r.status + '"></span>' +
                '<span class="room-row__name">' + r.name + '</span>' +
                '<span class="room-row__state">' + statusText(r.status) + '</span>' +
            '</button>'
        ).join('');

        const free = rooms.filter(r => r.status === 'free').length;
        document.getElementById('mapSummary').textContent =
            floorNumber + ' этаж · свободно ' + free + ' · занято ' + (rooms.length - free);

        plan.querySelectorAll('.room-box').forEach(box => {
            box.addEventListener('click', () => selectRoom(box.dataset.code));
        });
        document.querySelectorAll('.room-row').forEach(row => {
            row.addEventListener('click', () => selectRoom(row.dataset.code));
        });

        selectRoom(rooms[0].code, false);
    }

    function selectRoom(code, announce) {
        const room = roomsOf(FLOORS[currentFloor]).find(r => r.code === code);
        if (!room) return;

        document.querySelectorAll('.room-box, .room-row').forEach(item => {
            item.classList.toggle('is-selected', item.dataset.code === code);
        });

        const isBusy = room.status === 'busy';
        document.getElementById('roomEyebrow').textContent = currentFloor + ' этаж';
        document.getElementById('roomTitle').textContent = room.name;
        document.getElementById('roomText').textContent = room.note;

        const status = document.getElementById('roomStatus');
        status.hidden = false;
        status.textContent = statusText(room.status);
        status.className = 'room-card__status ' + (isBusy ? 'is-busy' : 'is-free');

        if (announce !== false) showToast(room.name + ' · ' + statusText(room.status));
    }

    document.getElementById('floorTabs').addEventListener('click', e => {
        const btn = e.target.closest('.floor-tab');
        if (!btn) return;
        const n = Number(btn.dataset.floor);
        renderFloor(n);
        showToast('Открыт план: ' + n + ' этаж');
    });

    renderFloor(1);
})();