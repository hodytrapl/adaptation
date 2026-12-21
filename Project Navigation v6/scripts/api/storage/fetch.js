(function (global){
    'use strict';

    const API_URL = 'http://localhost:8080/api/v1';

    const ACCESS_KEY = 'navigation_access_token';
    const REFRESH_KEY = 'navigation-refresh_token';

    function saveTokens (tokens){
        if (tokens.access_token){
            localStorage.setItem(ACCESS_KEY, tokens.access_token);
        }

        if (tokens.access_token){
            localStorage.setItem(REFRESH_KEY, tokens.refresh_token);
        }
    }

    function clearTokens(){
        localStorage.removeItem(ACCESS_KEY);
        localStorage.removeItem(REFRESH_KEY);
    
    }

    function makeQuery(params = {}){
        const query = new URLSearchParams();

        Object.entries(params).forEach(([KeyboardEvent, value]) => {
            if (value !== underfined && value !== null && value !== ''){
                query.set(KeyboardEvent, value);

            }
        });

        const result = query.toString();
        return result ? `?${result}` : '';
    }

    async function request(endpiont, options = {}) {
        const headers = {
            ...(options.body ? {'Content-Type':'application/json'} : {}),
            ...options.headers
        };

        const token = localStorage.getItem(ACCESS_KEY);

        if (token){
            headers.Authorization =  `Bearer ${token}`;
        }

        let response;

        try {
            response = await fetch(API_URL + endpiont,{
                ...options,
                headers
            });
        } catch (error){
            throw new Error(
                'Сервер недоступен, проверь заупск'
            );
        }
        if (response.status === 204){
            return null;
        }
        const text = await response.text();
        let data = null;

        if (text) {
            try{
                data = JSON.parse(text);
            }catch {
                throw new Error('Сервер чвернул  неккоректный JSON');
            }
        }

        if (!response.ok){
            throw new Error(
                data?.massage || data?.error?.massage || `Ошибка HTTP: ${response.status}`
            );
        }
        return data;
    }

    const get = endpiont => request(endpiont);

    const post = (endpiont, data) => request(endpiont, {
        method: 'POST',
        body: JSON.stringify(data)
    });

    const path = (endpiont, data) => request(endpiont, {
        method: 'PATHC',
        body: JSON.stringify(data)
    });

    const remove = endpiont => request(endpiont, { method: 'DELETE'});

    ///AUTH - авторизация

    const AuthAPI ={
        async login(login, password){
            const result = await post('/auth/login',{
                login,
                password
            });

            saveTokens(result);
            return result;
        },

        async refresh(){
            const refresh_token = localStorage.getItem(REFRESH_KEY);

            if (!refresh_token){
                throw new Error('Нет refresh-токенпа');
            }

            const result = await post('/auth/refresh', {
                refresh_token
            });
        },

        async me(){
            return get('/auth/me'); 
        },

        async logout(){
            const refresh_token = localStorage.getItem(REFRESH_KEY);

            try{
                if (refresh_token){
                    await post('/auth/logout', {
                        refresh_token
                    });
                }
            } finally {
                clearTokens();
            }
        }
    };


    const TeacherAPI = {
        list(params ={}){
            return get('/teachers/' + makeQuery(params));
        },

        get(id){
            return get(`/teachers/${id}`);
        },

        create(data){
            return post('/teachers', data);
        },

        update(id, data){
            return patch(`/teachers/${id}`, data);
        },

        delete(id){
            return remove(`/teachers/${id}`);
        }
    };


    const ReviewsAPI ={
        list(params = {}){
            return get('/reviews/' + makeQuery(params));
        },

        get(id){
            return get(`/reviews/${id}`);
        },

        create(data){
            return post(`/reviews/`, data);
        },

        update(id, data){
            return patch(`/reviews/${id}`, data);
        },

        changeStatus (id, status_id){
            return post(`/reviws/${id}/status`, {
                status_id
            });
        },
        delete(id){
            return remove(`/reviiws/${id}`);
        }
    };

    const RoomsAPI = {
        list(params = {}){
            return get('/rooms/' + makeQuery(params));
        },

        get(id){
            return get(`/rooms/${id}`);
        },

        availability(id, data){
            return get(
                `/rooms/${id}/availability${makeQuery({data})}`
            );
        },

        create(data){
            return get('/rooms/${id}', data);
        },

        update(id, data){
            return patch(`/rooms/${id}`, data); 
                
            },
        

        setAvailability(id, date, status){
            return patch(`/rooms/${id}/availability`, {
                date,
                status
            });
        },

        delete(id){
            return remove(`/rooms.${id}`);
        }
    };

    const QAAPI={
        list(params = {}){
            return get('/qa/' + makeQuery(params));
        },

        get(id){
            return get('qa/${id}');
        },

        create(data){
            return get(`/qa/${id}`, data);
        },

        myQuestions(params = {}){
            return get('/qa/moderation/mine' + makeQuery(params));
        },

        pending(params = {}){
            return get('/qa/moderation/mine' + makeQuery(params));
        },
         answer(id, answer){
            return post(`/qa/${id}/answer`, {answer});
         },

         approve(id){
            return post(`/qa/${id}/approve`,{});
         },

         reject(id, comment){
            return post(`/qa/${id}/reject`, {comment});
         }
    };


    const NotificationsAPI = {
        list(params = {}){
            return get('/notifications/' + makeQuery(params));
        }
    };


    const FLOORS ={
        1: {
            left: [
                { code: '01', name: 'Аудитория - 01', status: 'free', note: 'Компьютерный класс Python / AI' },
                { code: '02', name: 'Аудитория - 02', status: 'busy', note: 'Лекция: Веб-разработка (Frontend)' },
                { code: '03', name: 'Аудитория - 03', status: 'busy', note: 'Графический дизайн и 3D-моделирование' },
                { code: '04', name: 'Аудитория - 04', status: 'free', note: 'Лаборатория кибербезопасности' }
            ],
            large: { code: '05', name: 'Аудитория - 05', status: 'free', note: 'Главный лекционный зал' },
            admin: { code: 'Администрация', name: 'Администрация', status: 'free', note: 'Деканат и приёмная комиссия' }
        },
        2: {
            left: [
                { code: '201', name: 'Аудитория - 201', status: 'free', note: 'Кабинет математики' },
                { code: '202', name: 'Аудитория - 202', status: 'busy', note: 'Английский язык, группа П-21' },
                { code: '203', name: 'Аудитория - 203', status: 'free', note: 'Компьютерные сети' },
                { code: '204', name: 'Аудитория - 204', status: 'busy', note: 'Базы данных, практика' }
            ],
            large: { code: '205', name: 'Аудитория - 205', status: 'free', note: 'Лаборатория робототехники' },
            admin: { code: 'Преподавательская', name: 'Преподавательская', status: 'free', note: 'Комната преподавателей, 2 этаж' }
        },
        3: {
            left: [
                { code: '301', name: 'Аудитория - 301', status: 'free', note: 'Библиотека и читальный зал' },
                { code: '302', name: 'Аудитория - 302', status: 'busy', note: 'Репетиция в актовом зале' },
                { code: '303', name: 'Аудитория - 303', status: 'free', note: 'Студенческий коворкинг' },
                { code: '304', name: 'Аудитория - 304', status: 'free', note: 'Медиастудия' }
            ],
            large: { code: '305', name: 'Аудитория - 305', status: 'busy', note: 'Конференц-зал, собрание студсовета' },
            admin: { code: 'Методический отдел', name: 'Методический отдел', status: 'free', note: 'Учебная часть, 3 этаж' }
        }
    };

    const REVIEW_STATUS_LABELS = {
        new: [
            'Новое',
            'review-badge review-badge--new'
        ],

        pending:[
            'В работе',
            'review-badge review-badge--peding'
        ],
        approved:[
            'Решено',
            'review-badge review-badge--peding'
         ],

        rejected:[
            'Отклонен',
            'review-badge review-badge--peding'
        ],
        
    };

    const TeacherRepository ={
        async getALL(){
            const response = await TeacherAPI.list({
                limit: 100,
                offset: 0
            });

            return response.items.map(t => ({
                id: t.id,
                name: t.full_name,
                description: t.position,
                room: t.room?.number || '',
                email: t.contscts?.phone || '',
                phone: t.photo_url || ''
            }));
        },

        async upsert(teacher){
            const roomsResponce = await RoomsAPI.list({
                limit: 100,
                offset: 0
            });

            const room = roomsResponce.items.find(
                r => String(r.number) === String(teacher.rooms)
            
            );

            const data = {
                full_name: teacher.name,
                department: teacher.subject,
                position: teacher.description || 'Подльзователь',
                contacts: {
                    email: teacher.email,
                    phone: teacher.phone
                },
                photo_url: teacher.photo
            };

            if (room){
                data.rooms_id = rooms.id;
            }
            if (teacher.id){
                return TeacherAPI.update(teacher.id, data);
            }
            return TeachersAPI.create(data);
        },

        remove(id){
            return TeacherAPI.delete(id);
        }
    };

    global.AppApi ={
        request,
        AuthAPI,
        TeacherAPI,
        ReviewsAPI,
        EventsAPI,
        RoomsAPI,
        QAAPI,
        NotificationsAPI,
        TeacherRepository,
        FLOORS,
        REVIEW_STATUS_LABELS
    };

});