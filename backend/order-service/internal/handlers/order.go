package handlers

import (
	"net/http"

	"github.com/google/uuid"

	"github.com/Mushka-pushka/flower-marketplace/backend/order-service/internal/models"
	"github.com/Mushka-pushka/flower-marketplace/backend/order-service/internal/service"
)

// OrderHandler serves the order endpoints.
type OrderHandler struct {
	orders *service.OrderService
}

// NewOrderHandler creates an OrderHandler.
func NewOrderHandler(orders *service.OrderService) *OrderHandler {
	return &OrderHandler{orders: orders}
}

// CanReviewResponse tells whether the user may review a product.
type CanReviewResponse struct {
	CanReview bool `json:"can_review"`
}

// CreateOrder godoc
// @Summary      Создание заказа
// @Description  Создаёт заказ текущего пользователя. Покупатель и магазин определяются сервером (магазин — по товарам, все товары должны быть из одного магазина), цены берутся из каталога. Остатки резервируются атомарно.
// @Tags         orders
// @Accept       json
// @Produce      json
// @Security     Bearer
// @Param        request body models.CreateOrderRequest true "Данные заказа"
// @Success      201 {object} models.Order
// @Failure      400 {object} ErrorResponse
// @Failure      401 {object} ErrorResponse
// @Failure      413 {object} ErrorResponse
// @Failure      409 {object} ErrorResponse "Товара нет в наличии или он недоступен"
// @Failure      503 {object} ErrorResponse
// @Router       /orders [post]
func (h *OrderHandler) CreateOrder(w http.ResponseWriter, r *http.Request) {
	var req models.CreateOrderRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	order, err := h.orders.CreateOrder(r.Context(), actorFrom(r).ID, &req)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	respondJSON(w, http.StatusCreated, order)
}

// ListMyOrders godoc
// @Summary      Мои заказы
// @Description  Возвращает заказы текущего пользователя, новые первыми (не более 500)
// @Tags         orders
// @Produce      json
// @Security     Bearer
// @Success      200 {array} models.Order
// @Failure      401 {object} ErrorResponse
// @Router       /orders [get]
func (h *OrderHandler) ListMyOrders(w http.ResponseWriter, r *http.Request) {
	orders, err := h.orders.GetMyOrders(r.Context(), actorFrom(r).ID)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	respondJSON(w, http.StatusOK, orders)
}

// ListMyOrderItems godoc
// @Summary      Мои позиции заказов
// @Description  Возвращает все позиции заказов текущего пользователя со статусом заказа, цена — на момент покупки
// @Tags         orders
// @Produce      json
// @Security     Bearer
// @Success      200 {array} models.OrderItemWithStatus
// @Failure      401 {object} ErrorResponse
// @Router       /orders/items [get]
func (h *OrderHandler) ListMyOrderItems(w http.ResponseWriter, r *http.Request) {
	items, err := h.orders.GetMyOrderItems(r.Context(), actorFrom(r).ID)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	respondJSON(w, http.StatusOK, items)
}

// GetOrder godoc
// @Summary      Получение заказа
// @Description  Возвращает заказ с позициями и историей статусов. Доступен покупателю, продавцу магазина заказа и администратору; для остальных — 404.
// @Tags         orders
// @Produce      json
// @Security     Bearer
// @Param        id path string true "ID заказа" format(uuid)
// @Success      200 {object} models.OrderResponse
// @Failure      400 {object} ErrorResponse
// @Failure      401 {object} ErrorResponse
// @Failure      404 {object} ErrorResponse
// @Router       /orders/{id} [get]
func (h *OrderHandler) GetOrder(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	order, err := h.orders.GetOrder(r.Context(), actorFrom(r), id)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	respondJSON(w, http.StatusOK, order)
}

// ListShopOrders godoc
// @Summary      Заказы моего магазина
// @Description  Возвращает заказы магазина текущего продавца с контактами покупателя, новые первыми (не более 500)
// @Tags         seller
// @Produce      json
// @Security     Bearer
// @Success      200 {array} models.OrderWithCustomer
// @Failure      401 {object} ErrorResponse
// @Failure      403 {object} ErrorResponse
// @Router       /orders/shop [get]
func (h *OrderHandler) ListShopOrders(w http.ResponseWriter, r *http.Request) {
	orders, err := h.orders.GetShopOrders(r.Context(), actorFrom(r).ID)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	respondJSON(w, http.StatusOK, orders)
}

// CancelOrder godoc
// @Summary      Отмена заказа
// @Description  Покупатель может отменить заказ в статусах pending и paid, продавец — до начала приготовления (pending, paid, confirmed), администратор — любой незавершённый. Остатки возвращаются на склад.
// @Tags         orders
// @Produce      json
// @Security     Bearer
// @Param        id path string true "ID заказа" format(uuid)
// @Success      200 {object} MessageResponse
// @Failure      400 {object} ErrorResponse
// @Failure      401 {object} ErrorResponse
// @Failure      404 {object} ErrorResponse
// @Failure      409 {object} ErrorResponse
// @Router       /orders/{id}/cancel [post]
func (h *OrderHandler) CancelOrder(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	if err := h.orders.CancelOrder(r.Context(), actorFrom(r), id); err != nil {
		writeServiceError(w, r, err)
		return
	}
	respondJSON(w, http.StatusOK, MessageResponse{Message: "Заказ отменён"})
}

// UpdateOrderStatus godoc
// @Summary      Смена статуса заказа продавцом
// @Description  Переводит заказ магазина продавца в следующий статус по цепочке paid → confirmed → preparing → packing → delivery → delivered
// @Tags         seller
// @Accept       json
// @Produce      json
// @Security     Bearer
// @Param        id path string true "ID заказа" format(uuid)
// @Param        request body models.UpdateOrderStatusRequest true "Новый статус"
// @Success      200 {object} MessageResponse
// @Failure      400 {object} ErrorResponse
// @Failure      413 {object} ErrorResponse
// @Failure      401 {object} ErrorResponse
// @Failure      403 {object} ErrorResponse
// @Failure      404 {object} ErrorResponse
// @Failure      409 {object} ErrorResponse
// @Router       /orders/{id}/status [put]
func (h *OrderHandler) UpdateOrderStatus(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	var req models.UpdateOrderStatusRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if err := h.orders.UpdateStatusBySeller(r.Context(), actorFrom(r).ID, id, req); err != nil {
		writeServiceError(w, r, err)
		return
	}
	respondJSON(w, http.StatusOK, MessageResponse{Message: "Статус заказа обновлён"})
}

// CanReview godoc
// @Summary      Можно ли оставить отзыв
// @Description  Возвращает true, если у пользователя есть доставленный заказ с этим товаром
// @Tags         orders
// @Produce      json
// @Security     Bearer
// @Param        product_id query string true "ID товара" format(uuid)
// @Success      200 {object} CanReviewResponse
// @Failure      400 {object} ErrorResponse
// @Failure      401 {object} ErrorResponse
// @Router       /orders/can-review [get]
func (h *OrderHandler) CanReview(w http.ResponseWriter, r *http.Request) {
	productID, err := uuid.Parse(r.URL.Query().Get("product_id"))
	if err != nil {
		respondError(w, http.StatusBadRequest, "invalid product_id")
		return
	}
	can, err := h.orders.CanReview(r.Context(), actorFrom(r).ID, productID)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	respondJSON(w, http.StatusOK, CanReviewResponse{CanReview: can})
}
