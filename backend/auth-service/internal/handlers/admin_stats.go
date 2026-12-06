package handlers

import (
	"net/http"

	"github.com/Mushka-pushka/flower-marketplace/backend/auth-service/internal/service"
)

// AdminStatsHandler serves platform statistics endpoints.
type AdminStatsHandler struct {
	statsService *service.AdminStatsService
}

// NewAdminStatsHandler creates a new AdminStatsHandler.
func NewAdminStatsHandler(statsService *service.AdminStatsService) *AdminStatsHandler {
	return &AdminStatsHandler{statsService: statsService}
}

// GetAdminStats godoc
// @Summary      Общая статистика платформы
// @Description  Возвращает количество пользователей, магазинов, заказов, товаров и категорий, а также выручку. Доступно администратору
// @Tags         admin
// @Produce      json
// @Security     Bearer
// @Success      200 {object} models.AdminStats
// @Failure      401 {object} ErrorResponse
// @Failure      403 {object} ErrorResponse
// @Failure      500 {object} ErrorResponse
// @Router       /admin/stats [get]
func (h *AdminStatsHandler) GetAdminStats(w http.ResponseWriter, r *http.Request) {
	stats, err := h.statsService.GetAdminStats(r.Context())
	if err != nil {
		respondServiceError(w, r, err)
		return
	}

	respondJSON(w, http.StatusOK, stats)
}

// GetDailyStats godoc
// @Summary      Статистика заказов по дням
// @Description  Возвращает количество заказов и выручку по дням за последние N дней (для графиков). Доступно администратору
// @Tags         admin
// @Produce      json
// @Security     Bearer
// @Param        days query int false "Количество дней (максимум 365)" default(30)
// @Success      200 {array} models.DailyStat
// @Failure      401 {object} ErrorResponse
// @Failure      403 {object} ErrorResponse
// @Failure      500 {object} ErrorResponse
// @Router       /admin/stats/daily [get]
func (h *AdminStatsHandler) GetDailyStats(w http.ResponseWriter, r *http.Request) {
	stats, err := h.statsService.GetDailyStats(r.Context(), queryInt(r, "days"))
	if err != nil {
		respondServiceError(w, r, err)
		return
	}

	respondJSON(w, http.StatusOK, stats)
}
