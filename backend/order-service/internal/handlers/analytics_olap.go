package handlers

import (
	"net/http"

	"github.com/Mushka-pushka/flower-marketplace/backend/order-service/internal/service"
)

// OLAPAnalyticsHandler serves the reports built on SereneDB.
type OLAPAnalyticsHandler struct {
	analytics *service.OLAPAnalyticsService
}

// NewOLAPAnalyticsHandler creates an OLAPAnalyticsHandler.
func NewOLAPAnalyticsHandler(analytics *service.OLAPAnalyticsService) *OLAPAnalyticsHandler {
	return &OLAPAnalyticsHandler{analytics: analytics}
}

// Trend godoc
// @Summary      Динамика продаж с трендом
// @Description  Заказы и выручка магазина по каждому дню (включая дни без продаж), накопительная выручка и скользящее среднее за 7 дней
// @Tags         analytics
// @Produce      json
// @Security     Bearer
// @Param        days query int false "За сколько последних дней (1–365)" default(30)
// @Success      200 {array} models.SalesTrendDay
// @Failure      401 {object} ErrorResponse
// @Failure      403 {object} ErrorResponse
// @Router       /analytics/seller/trend [get]
func (h *OLAPAnalyticsHandler) Trend(w http.ResponseWriter, r *http.Request) {
	result, err := h.analytics.SalesTrend(r.Context(), actorFrom(r).ID, queryInt(r, "days"))
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	respondJSON(w, http.StatusOK, result)
}

// StatusDays godoc
// @Summary      Заказы по дням и статусам
// @Description  Количество заказов магазина по каждому дню и статусу (сводная таблица)
// @Tags         analytics
// @Produce      json
// @Security     Bearer
// @Param        days query int false "За сколько последних дней (1–365)" default(30)
// @Success      200 {array} models.StatusDay
// @Failure      401 {object} ErrorResponse
// @Failure      403 {object} ErrorResponse
// @Router       /analytics/seller/status-days [get]
func (h *OLAPAnalyticsHandler) StatusDays(w http.ResponseWriter, r *http.Request) {
	result, err := h.analytics.StatusDays(r.Context(), actorFrom(r).ID, queryInt(r, "days"))
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	respondJSON(w, http.StatusOK, result)
}

// SalesByCity godoc
// @Summary      Выручка по городам и категориям
// @Description  Выручка платформы по городам магазинов и категориям товаров с подытогами по городу и общим итогом (без pending и cancelled)
// @Tags         analytics
// @Produce      json
// @Security     Bearer
// @Param        days query int false "За сколько последних дней (1–365)" default(30)
// @Success      200 {array} models.SalesByCity
// @Failure      401 {object} ErrorResponse
// @Failure      403 {object} ErrorResponse
// @Router       /analytics/admin/sales-by-city [get]
func (h *OLAPAnalyticsHandler) SalesByCity(w http.ResponseWriter, r *http.Request) {
	result, err := h.analytics.SalesByCity(r.Context(), queryInt(r, "days"))
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	respondJSON(w, http.StatusOK, result)
}
