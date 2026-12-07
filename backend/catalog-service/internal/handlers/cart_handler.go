package handlers

import (
	"net/http"

	"github.com/Mushka-pushka/flower-marketplace/backend/catalog-service/internal/models"
	"github.com/Mushka-pushka/flower-marketplace/backend/catalog-service/internal/service"
)

// CartResponse is the user's cart with the total amount.
type CartResponse struct {
	Items []models.CartItemWithProduct `json:"items"`
	Total float64                      `json:"total" example:"4500"`
}

// CartHandler serves the shopping cart of the authenticated user.
type CartHandler struct {
	cart *service.CartService
}

// NewCartHandler creates a CartHandler.
func NewCartHandler(cart *service.CartService) *CartHandler {
	return &CartHandler{cart: cart}
}

// GetCart godoc
// @Summary      Корзина пользователя
// @Tags         cart
// @Produce      json
// @Security     Bearer
// @Success      200 {object} CartResponse
// @Failure      401 {object} ErrorResponse
// @Router       /catalog/cart [get]
func (h *CartHandler) GetCart(w http.ResponseWriter, r *http.Request) {
	userID, ok := currentUserID(w, r)
	if !ok {
		return
	}
	items, err := h.cart.GetCart(r.Context(), userID)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}

	var total float64
	for _, item := range items {
		total += item.TotalPrice
	}
	respondJSON(w, http.StatusOK, CartResponse{Items: items, Total: total})
}

// AddItem godoc
// @Summary      Добавить товар в корзину
// @Description  Если товар уже в корзине, количество увеличивается (не более 99)
// @Tags         cart
// @Accept       json
// @Security     Bearer
// @Param        request body models.AddToCartRequest true "Товар и количество"
// @Success      204 "No Content"
// @Failure      400 {object} ErrorResponse
// @Failure      401 {object} ErrorResponse
// @Failure      404 {object} ErrorResponse
// @Failure      413 {object} ErrorResponse
// @Router       /catalog/cart/items [post]
func (h *CartHandler) AddItem(w http.ResponseWriter, r *http.Request) {
	userID, ok := currentUserID(w, r)
	if !ok {
		return
	}
	var req models.AddToCartRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if err := h.cart.AddItem(r.Context(), userID, &req); err != nil {
		writeServiceError(w, r, err)
		return
	}
	respondNoContent(w)
}

// SetQuantity godoc
// @Summary      Изменить количество товара в корзине
// @Tags         cart
// @Accept       json
// @Security     Bearer
// @Param        productId path string true "ID товара" format(uuid)
// @Param        request body models.UpdateCartRequest true "Новое количество"
// @Success      204 "No Content"
// @Failure      400 {object} ErrorResponse
// @Failure      401 {object} ErrorResponse
// @Failure      404 {object} ErrorResponse
// @Failure      413 {object} ErrorResponse
// @Router       /catalog/cart/items/{productId} [put]
func (h *CartHandler) SetQuantity(w http.ResponseWriter, r *http.Request) {
	userID, ok := currentUserID(w, r)
	if !ok {
		return
	}
	productID, ok := pathUUID(w, r, "productId")
	if !ok {
		return
	}
	var req models.UpdateCartRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if err := h.cart.SetQuantity(r.Context(), userID, productID, req.Quantity); err != nil {
		writeServiceError(w, r, err)
		return
	}
	respondNoContent(w)
}

// RemoveItem godoc
// @Summary      Удалить товар из корзины
// @Description  Повторное удаление не считается ошибкой
// @Tags         cart
// @Security     Bearer
// @Param        productId path string true "ID товара" format(uuid)
// @Success      204 "No Content"
// @Failure      400 {object} ErrorResponse
// @Failure      401 {object} ErrorResponse
// @Router       /catalog/cart/items/{productId} [delete]
func (h *CartHandler) RemoveItem(w http.ResponseWriter, r *http.Request) {
	userID, ok := currentUserID(w, r)
	if !ok {
		return
	}
	productID, ok := pathUUID(w, r, "productId")
	if !ok {
		return
	}
	if err := h.cart.RemoveItem(r.Context(), userID, productID); err != nil {
		writeServiceError(w, r, err)
		return
	}
	respondNoContent(w)
}
