package handlers

import (
	"net/http"

	"github.com/Mushka-pushka/flower-marketplace/backend/catalog-service/internal/models"
	"github.com/Mushka-pushka/flower-marketplace/backend/catalog-service/internal/service"
)

// CategoryHandler serves the public category list and category administration.
type CategoryHandler struct {
	categories *service.CategoryService
}

// NewCategoryHandler creates a CategoryHandler.
func NewCategoryHandler(categories *service.CategoryService) *CategoryHandler {
	return &CategoryHandler{categories: categories}
}

// List godoc
// @Summary      Список категорий
// @Description  Поле product_count присутствует только при with_count=true
// @Tags         categories
// @Produce      json
// @Param        with_count query boolean false "Добавить число товаров в каждой категории"
// @Success      200 {array} models.CategoryWithCount
// @Router       /catalog/categories [get]
func (h *CategoryHandler) List(w http.ResponseWriter, r *http.Request) {
	h.respondList(w, r, r.URL.Query().Get("with_count") == "true")
}

// AdminList godoc
// @Summary      Список категорий (админ)
// @Tags         admin-categories
// @Produce      json
// @Security     Bearer
// @Success      200 {array} models.CategoryWithCount
// @Failure      401 {object} ErrorResponse
// @Failure      403 {object} ErrorResponse
// @Router       /admin/categories [get]
func (h *CategoryHandler) AdminList(w http.ResponseWriter, r *http.Request) {
	h.respondList(w, r, true)
}

// AdminGet godoc
// @Summary      Категория по ID (админ)
// @Tags         admin-categories
// @Produce      json
// @Security     Bearer
// @Param        id path string true "ID категории" format(uuid)
// @Success      200 {object} models.Category
// @Failure      400 {object} ErrorResponse
// @Failure      401 {object} ErrorResponse
// @Failure      403 {object} ErrorResponse
// @Failure      404 {object} ErrorResponse
// @Router       /admin/categories/{id} [get]
func (h *CategoryHandler) AdminGet(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	category, err := h.categories.Get(r.Context(), id)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	respondJSON(w, http.StatusOK, category)
}

// AdminCreate godoc
// @Summary      Создание категории (админ)
// @Tags         admin-categories
// @Accept       json
// @Produce      json
// @Security     Bearer
// @Param        request body models.CreateCategoryRequest true "Данные категории"
// @Success      201 {object} models.Category
// @Failure      400 {object} ErrorResponse
// @Failure      401 {object} ErrorResponse
// @Failure      403 {object} ErrorResponse
// @Failure      409 {object} ErrorResponse
// @Failure      413 {object} ErrorResponse
// @Router       /admin/categories [post]
func (h *CategoryHandler) AdminCreate(w http.ResponseWriter, r *http.Request) {
	var req models.CreateCategoryRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	category, err := h.categories.Create(r.Context(), &req)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	respondJSON(w, http.StatusCreated, category)
}

// AdminUpdate godoc
// @Summary      Изменение категории (админ)
// @Description  Заменяет все редактируемые поля категории
// @Tags         admin-categories
// @Accept       json
// @Produce      json
// @Security     Bearer
// @Param        id path string true "ID категории" format(uuid)
// @Param        request body models.UpdateCategoryRequest true "Данные категории"
// @Success      200 {object} models.Category
// @Failure      400 {object} ErrorResponse
// @Failure      401 {object} ErrorResponse
// @Failure      403 {object} ErrorResponse
// @Failure      404 {object} ErrorResponse
// @Failure      409 {object} ErrorResponse
// @Failure      413 {object} ErrorResponse
// @Router       /admin/categories/{id} [put]
func (h *CategoryHandler) AdminUpdate(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	var req models.UpdateCategoryRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	category, err := h.categories.Update(r.Context(), id, &req)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	respondJSON(w, http.StatusOK, category)
}

// AdminDelete godoc
// @Summary      Удаление категории (админ)
// @Description  Удаляет категорию без товаров и подкатегорий
// @Tags         admin-categories
// @Security     Bearer
// @Param        id path string true "ID категории" format(uuid)
// @Success      204 "No Content"
// @Failure      400 {object} ErrorResponse
// @Failure      401 {object} ErrorResponse
// @Failure      403 {object} ErrorResponse
// @Failure      404 {object} ErrorResponse
// @Failure      409 {object} ErrorResponse
// @Router       /admin/categories/{id} [delete]
func (h *CategoryHandler) AdminDelete(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	if err := h.categories.Delete(r.Context(), id); err != nil {
		writeServiceError(w, r, err)
		return
	}
	respondNoContent(w)
}

func (h *CategoryHandler) respondList(w http.ResponseWriter, r *http.Request, withCount bool) {
	categories, err := h.categories.List(r.Context(), withCount)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	if withCount {
		respondJSON(w, http.StatusOK, categories)
		return
	}

	plain := make([]models.Category, len(categories))
	for i, c := range categories {
		plain[i] = c.Category
	}
	respondJSON(w, http.StatusOK, plain)
}
