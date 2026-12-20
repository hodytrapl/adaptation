package reviews

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"time"

	"task-manager/internal/authz"
	appMiddleware "task-manager/internal/middleware"

	"github.com/go-chi/chi/v5"
	"github.com/go-playground/validator/v10"
)

type Handler struct {
	svc          *Service
	validate     *validator.Validate
	authVerifier appMiddleware.Verifier
}

func NewHandler(svc *Service, verifier appMiddleware.Verifier) *Handler {
	return &Handler{svc: svc, validate: validator.New(), authVerifier: verifier}
}

func (h *Handler) Router() http.Handler {
	r := chi.NewRouter()
	r.Use(appMiddleware.JSONHeaderMiddleware)

	r.NotFound(func(w http.ResponseWriter, req *http.Request) {
		appMiddleware.WriteError(w, req, http.StatusNotFound, "not_found", "Route not found", nil)
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, req *http.Request) {
		appMiddleware.WriteError(w, req, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed", nil)
	})

	r.Use(appMiddleware.RequestTimeoutMiddleware(2 * time.Second))
	r.Use(appMiddleware.BodyLimitMiddleware(1 << 20))

	// Публичные
	r.Get("/", h.list)
	r.Post("/", h.create)

	// Защищённые: модератор/admin с feedback:write
	r.Group(func(r chi.Router) {
		r.Use(appMiddleware.AuthMiddleware(h.authVerifier))
		r.Use(appMiddleware.RequireScope("feedback:write"))
		r.Get("/{id}", h.get)
		r.Patch("/{id}", h.update)
		r.Delete("/{id}", h.delete)
		r.Post("/{id}/status", h.changeStatus)
	})

	r.Group(func(r chi.Router) {
		r.Use(appMiddleware.AuthMiddleware(h.authVerifier))
		r.Use(appMiddleware.RequireScope("feedback:admin"))
		r.Get("/moderators", h.listModerators)
		r.Post("/{id}/assign", h.assign)
	})

	return r
}

// CreateReview godoc
// @Summary      Создать отзыв
// @Description  Публичный роут (создание отзыва доступно без авторизации).
// @Tags         reviews
// @Accept       json
// @Produce      json
// @Param        request  body      reviews.CreateReviewRequest  true  "Данные отзыва"
// @Success      201      {object}  reviews.Review
// @Failure      400      {object}  middleware.ErrorResponse
// @Failure      500      {object}  middleware.ErrorResponse
// @Router       /reviews [post]
func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	var req CreateReviewRequest
	if err := decodeJSONStrict(r, &req); err != nil {
		h.writeDecodeError(w, r, err)
		return
	}
	if err := h.validate.Struct(req); err != nil {
		appMiddleware.WriteError(w, r, http.StatusBadRequest, "validation_error", "Validation failed",
			validationDetails(err))
		return
	}

	created, err := h.svc.Create(ctx, req)
	if err != nil {
		if h.handleContextError(w, r, err) {
			return
		}
		log.Printf("request_id=%s create review error: %v", appMiddleware.GetRequestID(ctx), err)
		appMiddleware.WriteError(w, r, http.StatusInternalServerError, "internal", "Failed to create review", nil)
		return
	}

	w.Header().Set("Location", fmt.Sprintf("/api/v1/reviews/%d", created.ID))
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(created)
}

// GetReview godoc
// @Summary      Отзыв по ID
// @Tags         reviews
// @Produce      json
// @Security     BearerAuth
// @Param        id  path      int  true  "ID отзыва"
// @Success      200  {object}  reviews.Review       // ← было reviews.ListResponse
// @Failure      400  {object}  middleware.ErrorResponse
// @Failure      401  {object}  middleware.ErrorResponse
// @Failure      403  {object}  middleware.ErrorResponse
// @Failure      404  {object}  middleware.ErrorResponse
// @Failure      500  {object}  middleware.ErrorResponse
// @Router       /reviews/{id} [get]
func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	id, ok := h.parseID(w, r)
	if !ok {
		return
	}

	rv, err := h.svc.Get(ctx, id)
	if err != nil {
		if h.handleServiceError(w, r, err) {
			return
		}
		log.Printf("request_id=%s get review error: %v", appMiddleware.GetRequestID(ctx), err)
		appMiddleware.WriteError(w, r, http.StatusInternalServerError, "internal", "Failed to get review", nil)
		return
	}
	_ = json.NewEncoder(w).Encode(rv)
}

// ListReviews godoc
// @Summary      Список отзывов
// @Tags         reviews
// @Produce      json
// @Param        status_id       query     int     false  "ID статуса"
// @Param        sender_id       query     int     false  "ID отправителя"
// @Param        limit           query     int     false  "Размер страницы"
// @Param        offset          query     int     false  "Смещение"
// @Success      200  {object}  reviews.ListResponse
// @Failure      500  {object}  middleware.ErrorResponse
// @Router       /reviews [get]
func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	filter := ListFilter{}

	if v := r.URL.Query().Get("status_id"); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil {
			filter.StatusID = n
		}
	}
	if v := r.URL.Query().Get("sender_id"); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil {
			filter.SenderID = n
		}
	}
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			filter.Limit = n
		}
	}
	if v := r.URL.Query().Get("offset"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			filter.Offset = n
		}
	}

	page, err := h.svc.List(ctx, filter)
	if err != nil {
		if h.handleContextError(w, r, err) {
			return
		}
		log.Printf("request_id=%s list reviews error: %v", appMiddleware.GetRequestID(ctx), err)
		appMiddleware.WriteError(w, r, http.StatusInternalServerError, "internal", "Failed to list reviews", nil)
		return
	}
	_ = json.NewEncoder(w).Encode(page)
}

// UpdateReview godoc
// @Summary      Обновить отзыв
// @Tags         reviews
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        id       path      int                          true  "ID отзыва"
// @Param        request  body      reviews.UpdateReviewRequest  true  "Поля для обновления"
// @Success      200      {object}  reviews.Review
// @Failure      400      {object}  middleware.ErrorResponse
// @Failure      401      {object}  middleware.ErrorResponse
// @Failure      403      {object}  middleware.ErrorResponse
// @Failure      404      {object}  middleware.ErrorResponse
// @Failure      500      {object}  middleware.ErrorResponse
// @Router       /reviews/{id} [patch]
func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	id, ok := h.parseID(w, r)
	if !ok {
		return
	}

	var req UpdateReviewRequest
	if err := decodeJSONStrict(r, &req); err != nil {
		h.writeDecodeError(w, r, err)
		return
	}
	if err := h.validate.Struct(req); err != nil {
		appMiddleware.WriteError(w, r, http.StatusBadRequest, "validation_error", "Validation failed",
			validationDetails(err))
		return
	}

	updated, err := h.svc.Update(ctx, id, req)
	if err != nil {
		if h.handleServiceError(w, r, err) {
			return
		}
		log.Printf("request_id=%s update review error: %v", appMiddleware.GetRequestID(ctx), err)
		appMiddleware.WriteError(w, r, http.StatusInternalServerError, "internal", "Failed to update review", nil)
		return
	}
	_ = json.NewEncoder(w).Encode(updated)
}

// DeleteReview godoc
// @Summary      Удалить отзыв
// @Tags         reviews
// @Security     BearerAuth
// @Param        id  path  int  true  "ID отзыва"
// @Success      204  "Удалено"
// @Failure      400  {object}  middleware.ErrorResponse
// @Failure      401  {object}  middleware.ErrorResponse
// @Failure      403  {object}  middleware.ErrorResponse
// @Failure      404  {object}  middleware.ErrorResponse
// @Failure      500  {object}  middleware.ErrorResponse
// @Router       /reviews/{id} [delete]
func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	id, ok := h.parseID(w, r)
	if !ok {
		return
	}

	err := h.svc.Delete(ctx, id)
	if err != nil {
		if h.handleServiceError(w, r, err) {
			return
		}
		log.Printf("request_id=%s delete review error: %v", appMiddleware.GetRequestID(ctx), err)
		appMiddleware.WriteError(w, r, http.StatusInternalServerError, "internal", "Failed to delete review", nil)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ChangeReviewStatus godoc
// @Summary      Сменить статус отзыва
// @Tags         reviews
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        id       path      int                        true  "ID отзыва"
// @Param        request  body      reviews.ChangeStatusRequest  true  "Новый status_id"
// @Success      200      {object}  reviews.Review
// @Failure      400      {object}  middleware.ErrorResponse
// @Failure      401      {object}  middleware.ErrorResponse
// @Failure      403      {object}  middleware.ErrorResponse
// @Failure      404      {object}  middleware.ErrorResponse
// @Failure      409      {object}  middleware.ErrorResponse  "Недопустимый переход статуса"
// @Failure      500      {object}  middleware.ErrorResponse
// @Router       /reviews/{id}/status [post]
func (h *Handler) changeStatus(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	id, ok := h.parseID(w, r)
	if !ok {
		return
	}

	var req ChangeStatusRequest
	if err := decodeJSONStrict(r, &req); err != nil {
		h.writeDecodeError(w, r, err)
		return
	}
	if err := h.validate.Struct(req); err != nil {
		appMiddleware.WriteError(w, r, http.StatusBadRequest, "validation_error", "Validation failed",
			validationDetails(err))
		return
	}

	claims, ok := authz.ClaimsFrom(ctx)
	if !ok {
		appMiddleware.WriteError(w, r, http.StatusUnauthorized, "unauthorized",
			"No auth context", nil)
		return
	}

	updated, err := h.svc.ChangeStatus(ctx, id, req.StatusID, claims)
	if err != nil {
		if errors.Is(err, ErrInvalidStatusChange) {
			appMiddleware.WriteError(w, r, http.StatusConflict, "invalid_transition",
				"Invalid status transition", map[string]any{"error": err.Error()})
			return
		}
		if h.handleServiceError(w, r, err) {
			return
		}
		log.Printf("request_id=%s change status error: %v",
			appMiddleware.GetRequestID(ctx), err)
		appMiddleware.WriteError(w, r, http.StatusInternalServerError, "internal",
			"Failed to change status", nil)
		return
	}
	_ = json.NewEncoder(w).Encode(updated)
}

// AssignReview godoc
// @Summary      Назначить модератора и перевести отзыв в работу
// @Tags         reviews
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        id       path      int                        true  "ID отзыва"
// @Param        request  body      reviews.AssignReviewRequest true  "ID модератора"
// @Success      200      {object}  reviews.Review
// @Failure      400      {object}  middleware.ErrorResponse
// @Failure      401      {object}  middleware.ErrorResponse
// @Failure      403      {object}  middleware.ErrorResponse
// @Failure      404      {object}  middleware.ErrorResponse
// @Failure      409      {object}  middleware.ErrorResponse  "Отзыв не в статусе New"
// @Failure      500      {object}  middleware.ErrorResponse
// @Router       /reviews/{id}/assign [post]
func (h *Handler) assign(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	id, ok := h.parseID(w, r)
	if !ok {
		return
	}

	var req AssignReviewRequest
	if err := decodeJSONStrict(r, &req); err != nil {
		h.writeDecodeError(w, r, err)
		return
	}
	if err := h.validate.Struct(req); err != nil {
		appMiddleware.WriteError(w, r, http.StatusBadRequest, "validation_error",
			"Validation failed", validationDetails(err))
		return
	}

	claims, _ := authz.ClaimsFrom(ctx)

	updated, err := h.svc.Assign(ctx, id, req.ModeratorID, claims.UserID)
	if err != nil {
		if h.handleServiceError(w, r, err) {
			return
		}
		if errors.Is(err, ErrInvalidStatusChange) {
			appMiddleware.WriteError(w, r, http.StatusConflict, "invalid_transition",
				"Review must be in status New", nil)
			return
		}
		if errors.Is(err, ErrModeratorNotFound) {
			appMiddleware.WriteError(w, r, http.StatusBadRequest, "invalid_moderator",
				"Moderator not found or role mismatch", nil)
			return
		}
		if errors.Is(err, ErrNotFound) {
			appMiddleware.WriteError(w, r, http.StatusNotFound, "not_found",
				"Review not found", nil)
			return
		}
		log.Printf("request_id=%s assign review error: %v",
			appMiddleware.GetRequestID(ctx), err)
		appMiddleware.WriteError(w, r, http.StatusInternalServerError, "internal",
			"Failed to assign review", nil)
		return
	}
	_ = json.NewEncoder(w).Encode(updated)
}

// ListModerators godoc
// @Summary      Список модераторов
// @Description  Возвращает пользователей с ролью moderator для селекта назначения.
// @Tags         reviews
// @Produce      json
// @Security     BearerAuth
// @Success      200  {array}   reviews.ModeratorDTO
// @Failure      401  {object}  middleware.ErrorResponse
// @Failure      403  {object}  middleware.ErrorResponse
// @Failure      500  {object}  middleware.ErrorResponse
// @Router       /reviews/moderators [get]
func (h *Handler) listModerators(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	mods, err := h.svc.ListModerators(ctx)
	if err != nil {
		log.Printf("request_id=%s list moderators error: %v",
			appMiddleware.GetRequestID(ctx), err)
		appMiddleware.WriteError(w, r, http.StatusInternalServerError, "internal",
			"Failed to list moderators", nil)
		return
	}
	if mods == nil {
		mods = []ModeratorDTO{}
	}
	_ = json.NewEncoder(w).Encode(mods)
}

// ---- helpers ----

func (h *Handler) parseID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	idStr := chi.URLParam(r, "id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil || id <= 0 {
		appMiddleware.WriteError(w, r, http.StatusBadRequest, "bad_request", "Invalid ID",
			map[string]any{"id": idStr})
		return 0, false
	}
	return id, true
}

// handleServiceError — маппинг доменных ошибок в HTTP.
// Возвращает true, если ответ уже отправлен.
func (h *Handler) handleServiceError(w http.ResponseWriter, r *http.Request, err error) bool {
	if errors.Is(err, ErrNotFound) {
		appMiddleware.WriteError(w, r, http.StatusNotFound, "not_found", "Review not found", nil)
		return true
	}
	if errors.Is(err, ErrForbidden) {
		appMiddleware.WriteError(w, r, http.StatusForbidden, "forbidden",
			"Insufficient permissions for this action", nil)
		return true
	}
	if errors.Is(err, ErrConcurrentModification) {
		appMiddleware.WriteError(w, r, http.StatusConflict, "conflict",
			"Review was modified concurrently", nil)
		return true
	}
	if errors.Is(err, ErrModeratorNotFound) {
		appMiddleware.WriteError(w, r, http.StatusBadRequest, "invalid_moderator",
			"Moderator not found or role mismatch", nil)
		return true
	}
	return false
}

// handleContextError — таймаут / отмена. Из старого tasks/handler.go, живой.
func (h *Handler) handleContextError(w http.ResponseWriter, r *http.Request, err error) bool {
	switch {
	case errors.Is(err, context.Canceled):
		return true
	case errors.Is(err, context.DeadlineExceeded):
		appMiddleware.WriteError(w, r, http.StatusRequestTimeout, "timeout", "Request timeout", nil)
		return true
	default:
		return false
	}
}

func decodeJSONStrict(r *http.Request, dst any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return errors.New("request body must contain a single JSON object")
	}
	return nil
}

func (h *Handler) writeDecodeError(w http.ResponseWriter, r *http.Request, err error) {
	var maxErr *http.MaxBytesError
	switch {
	case errors.As(err, &maxErr):
		appMiddleware.WriteError(w, r, http.StatusRequestEntityTooLarge, "payload_too_large",
			"Request body is too large", map[string]any{"limit_bytes": maxErr.Limit})
	case errors.Is(err, io.EOF):
		appMiddleware.WriteError(w, r, http.StatusBadRequest, "bad_request", "Empty request body", nil)
	default:
		appMiddleware.WriteError(w, r, http.StatusBadRequest, "bad_request", "Invalid JSON",
			map[string]any{"error": err.Error()})
	}
}

func validationDetails(err error) any {
	var verrs validator.ValidationErrors
	if !errors.As(err, &verrs) {
		return map[string]any{"error": err.Error()}
	}
	type item struct {
		Field string `json:"field"`
		Rule  string `json:"rule"`
	}
	out := make([]item, 0, len(verrs))
	for _, fe := range verrs {
		out = append(out, item{Field: fe.Field(), Rule: fe.Tag()})
	}
	return out
}
