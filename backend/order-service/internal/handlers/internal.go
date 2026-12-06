package handlers

import "net/http"

// InternalGetOrder godoc
// @Summary      Данные заказа для сервисов (внутренний)
// @Description  Возвращает покупателя, магазин, сумму и статус заказа. Только для сервисов (X-Internal-Token).
// @Tags         internal
// @Produce      json
// @Param        X-Internal-Token header string true "Внутренний токен"
// @Param        id path string true "ID заказа" format(uuid)
// @Success      200 {object} models.OrderSummary
// @Failure      400 {object} ErrorResponse
// @Failure      403 {object} ErrorResponse
// @Failure      404 {object} ErrorResponse
// @Router       /internal/orders/{id} [get]
func (h *OrderHandler) InternalGetOrder(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	summary, err := h.orders.GetOrderSummary(r.Context(), id)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	respondJSON(w, http.StatusOK, summary)
}
