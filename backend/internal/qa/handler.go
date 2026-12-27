package qa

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

	appMiddleware "task-manager/internal/middleware"

	"github.com/go-chi/chi/v5"
	"github.com/go-playground/validator/v10"
)

// Скоуп, который есть только у super-admin (через "*:*").
// Не выдавать другим ролям: он открывает ответы, FAQ и категории.
const scopeManage = "qa:manage"

type Handler struct {
	svc          *Service
	validate     *validator.Validate
	authVerifier appMiddleware.Verifier
}

func NewHandler(svc *Service, verifier appMiddleware.Verifier) *Handler {
	return &Handler{
		svc:          svc,
		validate:     validator.New(),
		authVerifier: verifier,
	}
}

// Router — БЕЗ префикса, монтируется как
//
//	r.Mount("/api/v1/qa", qaHandler.Router())
func (h *Handler) Router() http.Handler {
	r := chi.NewRouter()

	// ВАЖНО: все r.Use — до регистрации роутов, иначе chi паникует.
	r.Use(appMiddleware.JSONHeaderMiddleware)
	r.Use(appMiddleware.RequestTimeoutMiddleware(2 * time.Second))
	r.Use(appMiddleware.BodyLimitMiddleware(1 << 20))

	r.NotFound(func(w http.ResponseWriter, req *http.Request) {
		appMiddleware.WriteError(w, req, http.StatusNotFound, "not_found", "Route not found", nil)
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, req *http.Request) {
		appMiddleware.WriteError(w, req, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed", nil)
	})

	// Публичные.
	r.Get("/categories", h.listCategories)
	r.Get("/faq", h.listFAQ)

	// Любой залогиненный (скоуп не нужен): задать вопрос и смотреть свои.
	r.Group(func(r chi.Router) {
		r.Use(appMiddleware.AuthMiddleware(h.authVerifier))

		r.Post("/", h.create)
		r.Get("/my", h.listMine)
		r.Get("/my/{id}", h.getMine)

		// Только super-admin.
		r.Group(func(r chi.Router) {
			r.Use(appMiddleware.RequireScope(scopeManage))

			r.Get("/admin", h.adminList)
			r.Post("/{id}/answer", h.answer)
			r.Post("/{id}/faq", h.moveToFAQ)
			r.Delete("/{id}/faq", h.removeFromFAQ)

			r.Post("/categories", h.createCategory)
			r.Put("/categories/{id}", h.updateCategory)
			r.Delete("/categories/{id}", h.deleteCategory)
		})
	})

	return r
}

// ---- пользователь ----

// CreateQuestion godoc
// @Summary      Задать вопрос
// @Description  Только для авторизованных. Автор берётся из токена.
// @Tags         qa
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        request  body      qa.CreateQARequest  true  "Текст вопроса"
// @Success      201      {object}  qa.QA
// @Failure      400      {object}  middleware.ErrorResponse
// @Failure      401      {object}  middleware.ErrorResponse
// @Failure      500      {object}  middleware.ErrorResponse
// @Router       /qa [post]
func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	uid, ok := h.userID(w, r)
	if !ok {
		return
	}
	var req CreateQARequest
	if !h.decode(w, r, &req) {
		return
	}
	created, err := h.svc.Create(r.Context(), uid, req)
	if err != nil {
		h.respondError(w, r, "create", err)
		return
	}
	w.Header().Set("Location", fmt.Sprintf("/api/v1/qa/my/%d", created.ID))
	w.WriteHeader(http.StatusCreated)
	writeJSON(w, created)
}

// ListMyQuestions godoc
// @Summary      Мои вопросы с ответами
// @Tags         qa
// @Produce      json
// @Security     BearerAuth
// @Param        limit   query     int  false  "Размер страницы"
// @Param        offset  query     int  false  "Смещение"
// @Success      200     {object}  qa.QAPage
// @Failure      401     {object}  middleware.ErrorResponse
// @Failure      500     {object}  middleware.ErrorResponse
// @Router       /qa/my [get]
func (h *Handler) listMine(w http.ResponseWriter, r *http.Request) {
	uid, ok := h.userID(w, r)
	if !ok {
		return
	}
	limit, offset := h.pageParams(r)
	page, err := h.svc.ListMine(r.Context(), uid, limit, offset)
	if err != nil {
		h.respondError(w, r, "list mine", err)
		return
	}
	writeJSON(w, page)
}

// GetMyQuestion godoc
// @Summary      Мой вопрос с ответом
// @Description  Чужой вопрос возвращает 404.
// @Tags         qa
// @Produce      json
// @Security     BearerAuth
// @Param        id   path      int  true  "ID вопроса"
// @Success      200  {object}  qa.QA
// @Failure      400  {object}  middleware.ErrorResponse
// @Failure      401  {object}  middleware.ErrorResponse
// @Failure      404  {object}  middleware.ErrorResponse
// @Failure      500  {object}  middleware.ErrorResponse
// @Router       /qa/my/{id} [get]
func (h *Handler) getMine(w http.ResponseWriter, r *http.Request) {
	uid, ok := h.userID(w, r)
	if !ok {
		return
	}
	id, ok := h.parseID(w, r)
	if !ok {
		return
	}
	q, err := h.svc.GetMine(r.Context(), id, uid)
	if err != nil {
		h.respondError(w, r, "get mine", err)
		return
	}
	writeJSON(w, q)
}

// ---- публичные ----

// ListCategories godoc
// @Summary      Категории частых вопросов
// @Tags         qa
// @Produce      json
// @Success      200  {array}   qa.Category
// @Failure      500  {object}  middleware.ErrorResponse
// @Router       /qa/categories [get]
func (h *Handler) listCategories(w http.ResponseWriter, r *http.Request) {
	items, err := h.svc.ListCategories(r.Context())
	if err != nil {
		h.respondError(w, r, "list categories", err)
		return
	}
	writeJSON(w, items)
}

// ListFAQ godoc
// @Summary      Частые вопросы
// @Tags         qa
// @Produce      json
// @Param        category_id  query     int  false  "ID категории"
// @Param        limit        query     int  false  "Размер страницы"
// @Param        offset       query     int  false  "Смещение"
// @Success      200          {object}  qa.FAQPage
// @Failure      400          {object}  middleware.ErrorResponse
// @Failure      500          {object}  middleware.ErrorResponse
// @Router       /qa/faq [get]
func (h *Handler) listFAQ(w http.ResponseWriter, r *http.Request) {
	f := FAQFilter{}
	f.Limit, f.Offset = h.pageParams(r)
	if v := r.URL.Query().Get("category_id"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n <= 0 {
			appMiddleware.WriteError(w, r, http.StatusBadRequest, "bad_request", "Invalid category_id",
				map[string]any{"category_id": v})
			return
		}
		f.CategoryID = n
	}
	page, err := h.svc.ListFAQ(r.Context(), f)
	if err != nil {
		h.respondError(w, r, "list faq", err)
		return
	}
	writeJSON(w, page)
}

// ---- super-admin ----

// ListAllQuestions godoc
// @Summary      Все вопросы (super-admin)
// @Tags         qa
// @Produce      json
// @Security     BearerAuth
// @Param        answered  query     bool  false  "true — с ответом, false — без ответа"
// @Param        limit     query     int   false  "Размер страницы"
// @Param        offset    query     int   false  "Смещение"
// @Success      200       {object}  qa.QAPage
// @Failure      400       {object}  middleware.ErrorResponse
// @Failure      401       {object}  middleware.ErrorResponse
// @Failure      403       {object}  middleware.ErrorResponse
// @Failure      500       {object}  middleware.ErrorResponse
// @Router       /qa/admin [get]
func (h *Handler) adminList(w http.ResponseWriter, r *http.Request) {
	f := AdminFilter{}
	f.Limit, f.Offset = h.pageParams(r)
	if v := r.URL.Query().Get("answered"); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			appMiddleware.WriteError(w, r, http.StatusBadRequest, "bad_request", "Invalid answered",
				map[string]any{"answered": v})
			return
		}
		f.Answered = &b
	}
	page, err := h.svc.AdminList(r.Context(), f)
	if err != nil {
		h.respondError(w, r, "admin list", err)
		return
	}
	writeJSON(w, page)
}

// AnswerQuestion godoc
// @Summary      Ответить на вопрос (super-admin)
// @Description  Ответить можно один раз. Повторный ответ — 409.
// @Tags         qa
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        id       path      int                  true  "ID вопроса"
// @Param        request  body      qa.AnswerQARequest   true  "Ответ"
// @Success      200      {object}  qa.QA
// @Failure      400      {object}  middleware.ErrorResponse
// @Failure      401      {object}  middleware.ErrorResponse
// @Failure      403      {object}  middleware.ErrorResponse
// @Failure      404      {object}  middleware.ErrorResponse
// @Failure      409      {object}  middleware.ErrorResponse  "Уже отвечен"
// @Failure      500      {object}  middleware.ErrorResponse
// @Router       /qa/{id}/answer [post]
func (h *Handler) answer(w http.ResponseWriter, r *http.Request) {
	id, ok := h.parseID(w, r)
	if !ok {
		return
	}
	var req AnswerQARequest
	if !h.decode(w, r, &req) {
		return
	}
	updated, err := h.svc.Answer(r.Context(), id, req.Answer)
	if err != nil {
		h.respondError(w, r, "answer", err)
		return
	}
	writeJSON(w, updated)
}

// MoveToFAQ godoc
// @Summary      Добавить в FAQ / перенести в другую категорию (super-admin)
// @Description  Только для отвеченных вопросов. После этого вопрос и ответ публичны (без автора).
// @Tags         qa
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        id       path      int                    true  "ID вопроса"
// @Param        request  body      qa.MoveToFAQRequest    true  "Категория"
// @Success      200      {object}  qa.FAQItem
// @Failure      400      {object}  middleware.ErrorResponse  "Нет такой категории"
// @Failure      401      {object}  middleware.ErrorResponse
// @Failure      403      {object}  middleware.ErrorResponse
// @Failure      404      {object}  middleware.ErrorResponse
// @Failure      409      {object}  middleware.ErrorResponse  "Вопрос без ответа"
// @Failure      500      {object}  middleware.ErrorResponse
// @Router       /qa/{id}/faq [post]
func (h *Handler) moveToFAQ(w http.ResponseWriter, r *http.Request) {
	id, ok := h.parseID(w, r)
	if !ok {
		return
	}
	var req MoveToFAQRequest
	if !h.decode(w, r, &req) {
		return
	}
	item, err := h.svc.MoveToFAQ(r.Context(), id, req.CategoryID)
	if err != nil {
		// Категория пришла в теле, поэтому «нет категории» — это 400, а не 404.
		if errors.Is(err, ErrCategoryNotFound) {
			appMiddleware.WriteError(w, r, http.StatusBadRequest, "invalid_category", "Category not found",
				map[string]any{"category_id": req.CategoryID})
			return
		}
		h.respondError(w, r, "move to faq", err)
		return
	}
	writeJSON(w, item)
}

// RemoveFromFAQ godoc
// @Summary      Убрать вопрос из FAQ (super-admin)
// @Tags         qa
// @Security     BearerAuth
// @Param        id  path  int  true  "ID вопроса"
// @Success      204  "Убрано"
// @Failure      400  {object}  middleware.ErrorResponse
// @Failure      401  {object}  middleware.ErrorResponse
// @Failure      403  {object}  middleware.ErrorResponse
// @Failure      404  {object}  middleware.ErrorResponse
// @Failure      500  {object}  middleware.ErrorResponse
// @Router       /qa/{id}/faq [delete]
func (h *Handler) removeFromFAQ(w http.ResponseWriter, r *http.Request) {
	id, ok := h.parseID(w, r)
	if !ok {
		return
	}
	if err := h.svc.RemoveFromFAQ(r.Context(), id); err != nil {
		h.respondError(w, r, "remove from faq", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// CreateCategory godoc
// @Summary      Создать категорию (super-admin)
// @Tags         qa
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        request  body      qa.CategoryRequest  true  "Название"
// @Success      201      {object}  qa.Category
// @Failure      400      {object}  middleware.ErrorResponse
// @Failure      401      {object}  middleware.ErrorResponse
// @Failure      403      {object}  middleware.ErrorResponse
// @Failure      409      {object}  middleware.ErrorResponse  "Такая категория уже есть"
// @Failure      500      {object}  middleware.ErrorResponse
// @Router       /qa/categories [post]
func (h *Handler) createCategory(w http.ResponseWriter, r *http.Request) {
	var req CategoryRequest
	if !h.decode(w, r, &req) {
		return
	}
	c, err := h.svc.CreateCategory(r.Context(), req)
	if err != nil {
		h.respondError(w, r, "create category", err)
		return
	}
	w.WriteHeader(http.StatusCreated)
	writeJSON(w, c)
}

// UpdateCategory godoc
// @Summary      Переименовать категорию (super-admin)
// @Tags         qa
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        id       path      int                 true  "ID категории"
// @Param        request  body      qa.CategoryRequest  true  "Название"
// @Success      200      {object}  qa.Category
// @Failure      400      {object}  middleware.ErrorResponse
// @Failure      401      {object}  middleware.ErrorResponse
// @Failure      403      {object}  middleware.ErrorResponse
// @Failure      404      {object}  middleware.ErrorResponse
// @Failure      409      {object}  middleware.ErrorResponse  "Такая категория уже есть"
// @Failure      500      {object}  middleware.ErrorResponse
// @Router       /qa/categories/{id} [put]
func (h *Handler) updateCategory(w http.ResponseWriter, r *http.Request) {
	id, ok := h.parseID(w, r)
	if !ok {
		return
	}
	var req CategoryRequest
	if !h.decode(w, r, &req) {
		return
	}
	c, err := h.svc.UpdateCategory(r.Context(), id, req)
	if err != nil {
		h.respondError(w, r, "update category", err)
		return
	}
	writeJSON(w, c)
}

// DeleteCategory godoc
// @Summary      Удалить категорию (super-admin)
// @Description  Нельзя удалить категорию, в которой есть вопросы FAQ (409).
// @Tags         qa
// @Security     BearerAuth
// @Param        id  path  int  true  "ID категории"
// @Success      204  "Удалено"
// @Failure      400  {object}  middleware.ErrorResponse
// @Failure      401  {object}  middleware.ErrorResponse
// @Failure      403  {object}  middleware.ErrorResponse
// @Failure      404  {object}  middleware.ErrorResponse
// @Failure      409  {object}  middleware.ErrorResponse
// @Failure      500  {object}  middleware.ErrorResponse
// @Router       /qa/categories/{id} [delete]
func (h *Handler) deleteCategory(w http.ResponseWriter, r *http.Request) {
	id, ok := h.parseID(w, r)
	if !ok {
		return
	}
	if err := h.svc.DeleteCategory(r.Context(), id); err != nil {
		h.respondError(w, r, "delete category", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---- helpers ----

// userID достаёт id пользователя из claims (их кладёт AuthMiddleware).
func (h *Handler) userID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	claims, ok := appMiddleware.ClaimsFrom(r.Context())
	if !ok || claims == nil {
		appMiddleware.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "Authentication required", nil)
		return 0, false
	}
	return claims.UserID, true
}

// decode — строгий JSON + валидация. Возвращает false, если ответ уже отправлен.
func (h *Handler) decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	if err := decodeJSONStrict(r, dst); err != nil {
		h.writeDecodeError(w, r, err)
		return false
	}
	if err := h.validate.Struct(dst); err != nil {
		appMiddleware.WriteError(w, r, http.StatusBadRequest, "validation_error", "Validation failed",
			validationDetails(err))
		return false
	}
	return true
}

func (h *Handler) pageParams(r *http.Request) (limit, offset int) {
	q := r.URL.Query()
	if v := q.Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			limit = n
		}
	}
	if v := q.Get("offset"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			offset = n
		}
	}
	return
}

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

// respondError — единая точка: контекст → доменные ошибки → 500 с логом.
func (h *Handler) respondError(w http.ResponseWriter, r *http.Request, op string, err error) {
	if h.handleContextError(w, r, err) {
		return
	}
	if h.handleServiceError(w, r, err) {
		return
	}
	log.Printf("request_id=%s qa %s error: %v", appMiddleware.GetRequestID(r.Context()), op, err)
	appMiddleware.WriteError(w, r, http.StatusInternalServerError, "internal", "Operation failed", nil)
}

// handleServiceError — маппинг доменных ошибок в HTTP. true, если ответ отправлен.
func (h *Handler) handleServiceError(w http.ResponseWriter, r *http.Request, err error) bool {
	switch {
	case errors.Is(err, ErrNotFound):
		appMiddleware.WriteError(w, r, http.StatusNotFound, "not_found", "Question not found", nil)
	case errors.Is(err, ErrNotInFAQ):
		appMiddleware.WriteError(w, r, http.StatusNotFound, "not_found", "Question is not in FAQ", nil)
	case errors.Is(err, ErrCategoryNotFound):
		appMiddleware.WriteError(w, r, http.StatusNotFound, "not_found", "Category not found", nil)
	case errors.Is(err, ErrAlreadyAnswered):
		appMiddleware.WriteError(w, r, http.StatusConflict, "already_answered", "Question is already answered", nil)
	case errors.Is(err, ErrNotAnswered):
		appMiddleware.WriteError(w, r, http.StatusConflict, "not_answered", "Only answered questions can be added to FAQ", nil)
	case errors.Is(err, ErrCategoryExists):
		appMiddleware.WriteError(w, r, http.StatusConflict, "category_exists", "Category already exists", nil)
	case errors.Is(err, ErrCategoryInUse):
		appMiddleware.WriteError(w, r, http.StatusConflict, "category_in_use", "Category has FAQ questions", nil)
	case errors.Is(err, ErrEmptyText):
		appMiddleware.WriteError(w, r, http.StatusBadRequest, "validation_error", "Text must not be empty", nil)
	default:
		return false
	}
	return true
}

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

func writeJSON(w http.ResponseWriter, v any) {
	_ = json.NewEncoder(w).Encode(v)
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
