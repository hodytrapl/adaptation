package main

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"task-manager/internal/auth"
	"task-manager/internal/config"

	// "task-manager/internal/events"
	"task-manager/internal/feedback"
	"task-manager/internal/middleware"
	"task-manager/internal/notify"
	"task-manager/internal/qa"
	"task-manager/internal/reviews"
	"task-manager/internal/rooms"
	"task-manager/internal/teachers"
	"task-manager/internal/users"

	sqlstore "task-manager/internal/sql"

	"github.com/go-chi/chi/v5"
	chiMiddleware "github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	httpSwagger "github.com/swaggo/http-swagger/v2"

	docs "task-manager/docs"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// Package main Task Manager API.
//
// @title           Task Manager API
// @version         1.0
// @description     API для управления задачами, отзывами, событиями и пользователями.
// @termsOfService  http://swagger.io/terms/
//
// @contact.name   API Support
// @contact.email  support@task-manager.local
//
// @license.name  Apache 2.0
// @license.url   http://www.apache.org/licenses/LICENSE-2.0.html
//
// @host      localhost:8080
// @BasePath  /api/v1
//
// @securityDefinitions.apikey  BearerAuth
// @in                          header
// @name                        Authorization
// @description                 Введите токен в формате: "Bearer {access_token}"
func main() {
	cfg := config.Load()
	if cfg.DatabaseURL == "" {
		log.Fatalf("DATABASE_URL is required")
	}

	// 1) Миграции — до всей инициализации
	if err := sqlstore.RunUp(sqlstore.Config{
		DSN:             cfg.DatabaseURL,
		Timeout:         cfg.MigrateTimeout,
		MigrationsTable: cfg.MigrationsTable,
	}); err != nil {
		log.Fatalf("migrations: %v", err)
	}

	// 2) Пул соединений к базе данных. Один на приложение.
	db, err := sql.Open("pgx", cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("db open: %v", err)
	}
	defer db.Close()

	pingCtx, pingCancel := context.WithTimeout(context.Background(), 5*time.Second)
	if err := db.PingContext(pingCtx); err != nil {
		pingCancel()
		log.Fatalf("db ping: %v", err)
	}
	pingCancel()

	// 3) Корневой контекст приложения — kill switch для фоновых задач сервиса
	//    и для BaseContext (r.Context()). Отменяется ПОСЛЕ Shutdown, через defer.
	appCtx, appCancel := context.WithCancel(context.Background())
	defer appCancel()

	// 4) Контекст сигналов.
	sigCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// 5) инициализации бизнес логики

	//auth
	authStore := auth.NewStore(db)
	authSvc := auth.NewService(authStore, auth.Config{
		JWTSecret:  []byte(cfg.JWTSecret),
		Issuer:     "task-manager",
		AccessTTL:  cfg.AccessTTL,
		RefreshTTL: cfg.RefreshTTL,
	})
	authHandler := auth.NewHandler(authSvc)

	// Notify
	notifyStore := notify.NewStore(db)
	notifySvc := notify.NewService(notifyStore)
	notifyHandler := notify.NewHandler(notifySvc, authSvc)

	feedbackStore := feedback.NewStore(db)
	feedbackSvc := feedback.NewService(feedbackStore, notify.NewFeedbackAdapter(notifySvc))
	feedbackHandler := feedback.NewHandler(feedbackSvc, authSvc)
	// фоновый воркер: раз в час переводит "new" старше 5 дней в "in_progress"
	go feedbackSvc.RunStaleWatcher(appCtx, time.Hour, 5*24*time.Hour)

	//reviews
	reviewsStore := reviews.NewStore(db)
	reviewsSvc := reviews.NewService(reviewsStore, notify.NewReviewsAdapter(notifySvc))
	reviewsHandler := reviews.NewHandler(reviewsSvc, authSvc)
	// фоновый воркер: раз в час переводит "new" старше 5 дней в "in_progress"
	go reviewsSvc.RunStaleWatcher(appCtx, time.Hour, 5*24*time.Hour)

	//events
	// eventsStore := events.NewStore(db)
	// eventsSvc := events.NewService(eventsStore)
	// eventsHandler := events.NewHandler(eventsSvc, authSvc)

	//rooms
	roomsStore := rooms.NewStore(db)
	roomsSvc := rooms.NewService(roomsStore)
	roomsHandler := rooms.NewHandler(roomsSvc, authSvc)

	//teachers
	teachersStore := teachers.NewStore(db)
	teachersSvc := teachers.NewService(teachersStore)
	teachersHandler := teachers.NewHandler(teachersSvc, authSvc)

	//qa
	qaStore := qa.NewStore(db)
	qaSvc := qa.NewService(qaStore)
	qaHandler := qa.NewHandler(qaSvc, authSvc)

	//users
	usersStore := users.NewStore(db)
	usersSvc := users.NewService(usersStore)
	usersHandler := users.NewHandler(usersSvc, authSvc)

	r := buildRouter(
		authHandler, authSvc,
		feedbackHandler,
		reviewsHandler, //eventsHandler,
		roomsHandler, teachersHandler,
		qaHandler, notifyHandler,
		usersHandler,
	)

	srv := &http.Server{
		Addr:    ":" + cfg.Port,
		Handler: r,

		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,

		BaseContext: func(net.Listener) context.Context { return appCtx },
	}

	ln, err := net.Listen("tcp", srv.Addr)
	if err != nil {
		log.Fatalf("listen: %v", err)
	}

	log.Printf("server starting addr=%s db=%s", srv.Addr, redactDSN(cfg.DatabaseURL))

	serverErrCh := make(chan error, 1)
	go func() {
		err := srv.Serve(ln)
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErrCh <- err
			return
		}
		serverErrCh <- nil
	}()

	select {
	case <-sigCtx.Done():
		log.Printf("shutdown signal received")
	case err := <-serverErrCh:
		if err == nil {
			// Сервер сам завершился без ошибки — выходим.
			// appCancel отработает через defer.
			return
		}
		log.Printf("server error: %v", err)
	}

	// 6) КЛАССИЧЕСКИЙ graceful shutdown:
	//    сначала перестаём принимать новые запросы и ждём in-flight,
	//    appCtx ещё жив → requests дорабатывают штатно.
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("graceful shutdown failed: %v", err)
		_ = srv.Close() // добиваем жёстко
	}

	// 7) appCancel() явно не нужен — он defer’нут первым, сработает при return.
	//    Если хочешь явности — можно продублировать: context.WithCancel идемпотентен.
	log.Printf("server stopped")
}

func buildRouter(
	authHandler *auth.Handler,
	authSvc *auth.Service,
	feedbackHandler *feedback.Handler,
	reviewsHandler *reviews.Handler,
	//eventsHandler *events.Handler,
	roomsHandler *rooms.Handler,
	teachersHandler *teachers.Handler,
	qaHandler *qa.Handler,
	notifyHandler *notify.Handler,
	usersHandler *users.Handler,
) http.Handler {
	r := chi.NewRouter()

	r.Use(cors.Handler(cors.Options{
		AllowedOrigins: []string{
			"http://127.0.0.1:5500",
			"http://localhost:5500",
		},
		AllowedMethods:   []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type"},
		ExposedHeaders:   []string{"Location"},
		AllowCredentials: true,
		MaxAge:           300,
	}))

	// Базовые middleware:
	// ID запроса -> Логирование ->
	// Восстановление после паник ->
	// Таймаут -> Лимит тела (2 МБ)
	r.Use(middleware.RequestIDMiddleware)
	r.Use(middleware.LoggingMiddleware)
	r.Use(chiMiddleware.Recoverer)
	r.Use(middleware.RequestTimeoutMiddleware(60 * time.Second))
	r.Use(middleware.BodyLimitMiddleware(2 << 20))

	r.Get("/swagger/openapi.yaml", func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
		_, _ = w.Write(docs.SwaggerYAML)
	})
	r.Get("/swagger/*", httpSwagger.Handler(
		httpSwagger.URL("/swagger/openapi.yaml"),
	))

	r.Mount("/api/v1/auth", authHandler.Router())

	r.Mount("/api/v1/feedback", feedbackHandler.Router())

	r.Mount("/api/v1/reviews", reviewsHandler.Router())

	// r.Mount("/api/v1/events", eventsHandler.Router())

	r.Mount("/api/v1/rooms", roomsHandler.Router())

	r.Mount("/api/v1/teachers", teachersHandler.Router())

	r.Mount("/api/v1/qa", qaHandler.Router())

	r.Mount("/api/v1/notifications", notifyHandler.Router())

	r.Mount("/api/v1/users", usersHandler.Router())

	r.NotFound(func(w http.ResponseWriter, req *http.Request) {
		middleware.WriteError(w, req, http.StatusNotFound, "not_found", "Route not found",
			map[string]any{"path": req.URL.Path})
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, req *http.Request) {
		middleware.WriteError(w, req, http.StatusMethodNotAllowed, "method_not_allowed",
			"Method not allowed", map[string]any{"method": req.Method, "path": req.URL.Path})
	})

	return r
}

// redactDSN прячет пароль из DSN в логах.
// "postgres://user:secret@host/db" → "postgres://user:***@host/db"
func redactDSN(dsn string) string {
	if i := strings.Index(dsn, "://"); i >= 0 {
		rest := dsn[i+3:]
		if at := strings.Index(rest, "@"); at >= 0 {
			if colon := strings.Index(rest[:at], ":"); colon >= 0 {
				return dsn[:i+3] + rest[:colon] + ":***" + rest[at:]
			}
		}
	}
	return dsn
}
