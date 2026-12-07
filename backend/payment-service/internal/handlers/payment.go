package handlers

import (
	"net/http"

	"github.com/Mushka-pushka/flower-marketplace/backend/payment-service/internal/models"
	"github.com/Mushka-pushka/flower-marketplace/backend/payment-service/internal/service"
)

// PaymentHandler serves the payment endpoints.
type PaymentHandler struct {
	payments *service.PaymentService
}

// NewPaymentHandler creates a PaymentHandler.
func NewPaymentHandler(payments *service.PaymentService) *PaymentHandler {
	return &PaymentHandler{payments: payments}
}

// CreatePayment godoc
// @Summary      Начало оплаты заказа
// @Description  Создаёт платёж по заказу текущего пользователя; сумма берётся из заказа. Для card возвращается платёж pending, его нужно оплатить через POST /payments/{id}/pay. Для cash (оплата при получении) платёж принимается сразу. Повторный вызов возвращает уже созданный платёж (200).
// @Tags         payments
// @Accept       json
// @Produce      json
// @Security     Bearer
// @Param        request body models.CreatePaymentRequest true "Заказ и способ оплаты"
// @Success      200 {object} models.Payment "Платёж уже существует"
// @Success      201 {object} models.Payment
// @Failure      400 {object} ErrorResponse
// @Failure      401 {object} ErrorResponse
// @Failure      413 {object} ErrorResponse
// @Failure      404 {object} ErrorResponse
// @Failure      409 {object} ErrorResponse
// @Failure      503 {object} ErrorResponse
// @Router       /payments [post]
func (h *PaymentHandler) CreatePayment(w http.ResponseWriter, r *http.Request) {
	var req models.CreatePaymentRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	payment, created, err := h.payments.CreatePayment(r.Context(), actorFrom(r), req)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	respondJSON(w, status, payment)
}

// Pay godoc
// @Summary      Оплата картой
// @Description  Списывает сумму платежа с карты через платёжный шлюз (песочница). Отказ банка возвращается как обычный ответ 200 с полями failure_code и failure_message; после трёх отказов платёж получает статус failed. Неверные данные карты дают 400 и не считаются попыткой. Данные карты не сохраняются. Тестовые карты: 4242 4242 4242 4242 (успех), 4000 0000 0000 0002 (отказ), 4000 0000 0000 9995 (нет средств).
// @Tags         payments
// @Accept       json
// @Produce      json
// @Security     Bearer
// @Param        id path string true "ID платежа" format(uuid)
// @Param        request body models.PayRequest true "Данные карты"
// @Success      200 {object} models.Payment
// @Failure      400 {object} ErrorResponse
// @Failure      401 {object} ErrorResponse
// @Failure      413 {object} ErrorResponse
// @Failure      404 {object} ErrorResponse
// @Failure      409 {object} ErrorResponse
// @Failure      503 {object} ErrorResponse
// @Router       /payments/{id}/pay [post]
func (h *PaymentHandler) Pay(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	var req models.PayRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	payment, err := h.payments.Pay(r.Context(), actorFrom(r), id, req)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	respondJSON(w, http.StatusOK, payment)
}

// GetPayment godoc
// @Summary      Получение платежа
// @Description  Доступен покупателю платежа и администратору; для остальных 404
// @Tags         payments
// @Produce      json
// @Security     Bearer
// @Param        id path string true "ID платежа" format(uuid)
// @Success      200 {object} models.Payment
// @Failure      400 {object} ErrorResponse
// @Failure      401 {object} ErrorResponse
// @Failure      404 {object} ErrorResponse
// @Router       /payments/{id} [get]
func (h *PaymentHandler) GetPayment(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	payment, err := h.payments.GetPayment(r.Context(), actorFrom(r), id)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	respondJSON(w, http.StatusOK, payment)
}

// GetPaymentByOrder godoc
// @Summary      Платёж по заказу
// @Description  Возвращает актуальный платёж заказа (открытый или успешный, иначе последний). Доступен покупателю и администратору.
// @Tags         payments
// @Produce      json
// @Security     Bearer
// @Param        orderId path string true "ID заказа" format(uuid)
// @Success      200 {object} models.Payment
// @Failure      400 {object} ErrorResponse
// @Failure      401 {object} ErrorResponse
// @Failure      404 {object} ErrorResponse
// @Router       /payments/order/{orderId} [get]
func (h *PaymentHandler) GetPaymentByOrder(w http.ResponseWriter, r *http.Request) {
	orderID, ok := pathUUID(w, r, "orderId")
	if !ok {
		return
	}
	payment, err := h.payments.GetPaymentByOrder(r.Context(), actorFrom(r), orderID)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	respondJSON(w, http.StatusOK, payment)
}
