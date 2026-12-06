package handlers

import (
	"net/http"

	"github.com/Mushka-pushka/flower-marketplace/backend/catalog-service/internal/service"
)

// FavoriteHandler serves the favorite products of the authenticated user.
type FavoriteHandler struct {
	favorites *service.FavoriteService
}

// NewFavoriteHandler creates a FavoriteHandler.
func NewFavoriteHandler(favorites *service.FavoriteService) *FavoriteHandler {
	return &FavoriteHandler{favorites: favorites}
}

// List godoc
// @Summary      Избранные товары
// @Tags         favorites
// @Produce      json
// @Security     Bearer
// @Success      200 {array} models.FavoriteWithProduct
// @Failure      401 {object} ErrorResponse
// @Router       /catalog/favorites [get]
func (h *FavoriteHandler) List(w http.ResponseWriter, r *http.Request) {
	userID, ok := currentUserID(w, r)
	if !ok {
		return
	}
	items, err := h.favorites.List(r.Context(), userID)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	respondJSON(w, http.StatusOK, items)
}

// Status godoc
// @Summary      Находится ли товар в избранном
// @Tags         favorites
// @Produce      json
// @Security     Bearer
// @Param        productId path string true "ID товара" format(uuid)
// @Success      200 {object} models.FavoriteStatus
// @Failure      400 {object} ErrorResponse
// @Failure      401 {object} ErrorResponse
// @Router       /catalog/favorites/{productId} [get]
func (h *FavoriteHandler) Status(w http.ResponseWriter, r *http.Request) {
	userID, ok := currentUserID(w, r)
	if !ok {
		return
	}
	productID, ok := pathUUID(w, r, "productId")
	if !ok {
		return
	}
	status, err := h.favorites.Status(r.Context(), userID, productID)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	respondJSON(w, http.StatusOK, status)
}

// Add godoc
// @Summary      Добавить товар в избранное
// @Description  Идемпотентно: повторное добавление не считается ошибкой
// @Tags         favorites
// @Security     Bearer
// @Param        productId path string true "ID товара" format(uuid)
// @Success      204 "No Content"
// @Failure      400 {object} ErrorResponse
// @Failure      401 {object} ErrorResponse
// @Failure      404 {object} ErrorResponse
// @Router       /catalog/favorites/{productId} [put]
func (h *FavoriteHandler) Add(w http.ResponseWriter, r *http.Request) {
	userID, ok := currentUserID(w, r)
	if !ok {
		return
	}
	productID, ok := pathUUID(w, r, "productId")
	if !ok {
		return
	}
	if err := h.favorites.Add(r.Context(), userID, productID); err != nil {
		writeServiceError(w, r, err)
		return
	}
	respondNoContent(w)
}

// Remove godoc
// @Summary      Убрать товар из избранного
// @Description  Идемпотентно: удаление отсутствующего товара не считается ошибкой
// @Tags         favorites
// @Security     Bearer
// @Param        productId path string true "ID товара" format(uuid)
// @Success      204 "No Content"
// @Failure      400 {object} ErrorResponse
// @Failure      401 {object} ErrorResponse
// @Router       /catalog/favorites/{productId} [delete]
func (h *FavoriteHandler) Remove(w http.ResponseWriter, r *http.Request) {
	userID, ok := currentUserID(w, r)
	if !ok {
		return
	}
	productID, ok := pathUUID(w, r, "productId")
	if !ok {
		return
	}
	if err := h.favorites.Remove(r.Context(), userID, productID); err != nil {
		writeServiceError(w, r, err)
		return
	}
	respondNoContent(w)
}
