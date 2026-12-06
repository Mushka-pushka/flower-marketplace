package handlers

import (
	"net/http"
	"strconv"

	"github.com/Mushka-pushka/flower-marketplace/backend/order-service/internal/service"
)

// AnalyticsHandler serves sales statistics of the seller's shop.
type AnalyticsHandler struct {
	analytics *service.AnalyticsService
}

// NewAnalyticsHandler creates an AnalyticsHandler.
func NewAnalyticsHandler(analytics *service.AnalyticsService) *AnalyticsHandler {
	return &AnalyticsHandler{analytics: analytics}
}

// Summary godoc
// @Summary      Сводка продавца
// @Description  Количество заказов, выручка (без pending и cancelled), доставленные и отменённые заказы, средний чек магазина текущего продавца
// @Tags         analytics
// @Produce      json
// @Security     Bearer
// @Success      200 {object} models.SellerAnalytics
// @Failure      401 {object} ErrorResponse
// @Failure      403 {object} ErrorResponse
// @Router       /analytics/seller [get]
func (h *AnalyticsHandler) Summary(w http.ResponseWriter, r *http.Request) {
	result, err := h.analytics.Summary(r.Context(), actorFrom(r).ID)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	respondJSON(w, http.StatusOK, result)
}

// Popular godoc
// @Summary      Популярные товары
// @Description  Самые продаваемые товары магазина среди доставленных заказов
// @Tags         analytics
// @Produce      json
// @Security     Bearer
// @Param        limit query int false "Сколько товаров вернуть (1–50)" default(10)
// @Success      200 {array} models.PopularProduct
// @Failure      401 {object} ErrorResponse
// @Failure      403 {object} ErrorResponse
// @Router       /analytics/popular [get]
func (h *AnalyticsHandler) Popular(w http.ResponseWriter, r *http.Request) {
	result, err := h.analytics.PopularProducts(r.Context(), actorFrom(r).ID, queryInt(r, "limit"))
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	respondJSON(w, http.StatusOK, result)
}

// Statuses godoc
// @Summary      Заказы по статусам
// @Description  Количество заказов магазина по каждому статусу
// @Tags         analytics
// @Produce      json
// @Security     Bearer
// @Success      200 {array} models.OrderStatsByStatus
// @Failure      401 {object} ErrorResponse
// @Failure      403 {object} ErrorResponse
// @Router       /analytics/statuses [get]
func (h *AnalyticsHandler) Statuses(w http.ResponseWriter, r *http.Request) {
	result, err := h.analytics.StatusStats(r.Context(), actorFrom(r).ID)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	respondJSON(w, http.StatusOK, result)
}

// Dynamics godoc
// @Summary      Динамика продаж
// @Description  Количество заказов и выручка магазина по дням (без pending и cancelled)
// @Tags         analytics
// @Produce      json
// @Security     Bearer
// @Param        days query int false "За сколько последних дней (1–365)" default(30)
// @Success      200 {array} models.SalesDay
// @Failure      401 {object} ErrorResponse
// @Failure      403 {object} ErrorResponse
// @Router       /analytics/dynamics [get]
func (h *AnalyticsHandler) Dynamics(w http.ResponseWriter, r *http.Request) {
	result, err := h.analytics.SalesDynamics(r.Context(), actorFrom(r).ID, queryInt(r, "days"))
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	respondJSON(w, http.StatusOK, result)
}

// queryInt returns the integer query parameter or 0 if it is missing or invalid;
// the service replaces 0 with the default value.
func queryInt(r *http.Request, name string) int {
	value, err := strconv.Atoi(r.URL.Query().Get(name))
	if err != nil {
		return 0
	}
	return value
}
