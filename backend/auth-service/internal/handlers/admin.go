package handlers

import (
	"errors"
	"net/http"

	"github.com/google/uuid"

	"github.com/Mushka-pushka/flower-marketplace/backend/auth-service/internal/models"
	"github.com/Mushka-pushka/flower-marketplace/backend/auth-service/internal/service"
)

// AdminHandler serves administrator endpoints and seller shop management.
type AdminHandler struct {
	adminService *service.AdminService
}

// NewAdminHandler creates a new AdminHandler.
func NewAdminHandler(adminService *service.AdminService) *AdminHandler {
	return &AdminHandler{adminService: adminService}
}

// GetSellers godoc
// @Summary      Получение списка продавцов
// @Description  Возвращает список всех продавцов с фильтром по верификации. Доступно администратору
// @Tags         admin
// @Produce      json
// @Security     Bearer
// @Param        verified query bool false "Фильтр по верификации"
// @Success      200 {array} models.SellerWithUser
// @Failure      400 {object} ErrorResponse
// @Failure      401 {object} ErrorResponse
// @Failure      403 {object} ErrorResponse
// @Failure      500 {object} ErrorResponse
// @Router       /admin/sellers [get]
func (h *AdminHandler) GetSellers(w http.ResponseWriter, r *http.Request) {
	verified, ok := queryBool(w, r, "verified")
	if !ok {
		return
	}

	sellers, err := h.adminService.GetSellers(r.Context(), verified)
	if err != nil {
		respondServiceError(w, r, err)
		return
	}

	respondJSON(w, http.StatusOK, sellers)
}

// VerifySeller godoc
// @Summary      Верификация продавца
// @Description  Подтверждает или отклоняет магазин продавца. Доступно администратору
// @Tags         admin
// @Accept       json
// @Produce      json
// @Security     Bearer
// @Param        request body models.VerifySellerRequest true "Данные для верификации"
// @Success      200 {object} MessageResponse
// @Failure      400 {object} ErrorResponse
// @Failure      401 {object} ErrorResponse
// @Failure      413 {object} ErrorResponse
// @Failure      403 {object} ErrorResponse
// @Failure      404 {object} ErrorResponse "Магазин не найден"
// @Failure      500 {object} ErrorResponse
// @Router       /admin/sellers/verify [put]
func (h *AdminHandler) VerifySeller(w http.ResponseWriter, r *http.Request) {
	var req models.VerifySellerRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.ShopID == uuid.Nil {
		respondError(w, http.StatusBadRequest, "shop_id is required")
		return
	}

	if err := h.adminService.VerifySeller(r.Context(), req.ShopID, req.Verify); err != nil {
		respondServiceError(w, r, err)
		return
	}

	message := "Продавец подтверждён"
	if !req.Verify {
		message = "Продавец отклонён"
	}
	respondJSON(w, http.StatusOK, MessageResponse{Message: message})
}

// UpdateUserStatus godoc
// @Summary      Блокировка/разблокировка пользователя
// @Description  Изменяет статус пользователя (активен/заблокирован). Администратор не может заблокировать себя. Доступно администратору
// @Tags         admin
// @Accept       json
// @Produce      json
// @Security     Bearer
// @Param        request body models.UpdateUserStatusRequest true "Данные для обновления"
// @Success      200 {object} MessageResponse
// @Failure      400 {object} ErrorResponse
// @Failure      401 {object} ErrorResponse
// @Failure      413 {object} ErrorResponse
// @Failure      403 {object} ErrorResponse
// @Failure      404 {object} ErrorResponse "Пользователь не найден"
// @Failure      500 {object} ErrorResponse
// @Router       /admin/users/status [put]
func (h *AdminHandler) UpdateUserStatus(w http.ResponseWriter, r *http.Request) {
	actorID, ok := currentUserID(w, r)
	if !ok {
		return
	}

	var req models.UpdateUserStatusRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.UserID == uuid.Nil {
		respondError(w, http.StatusBadRequest, "user_id is required")
		return
	}

	if err := h.adminService.UpdateUserStatus(r.Context(), actorID, req.UserID, req.IsActive); err != nil {
		respondServiceError(w, r, err)
		return
	}

	message := "Пользователь разблокирован"
	if !req.IsActive {
		message = "Пользователь заблокирован"
	}
	respondJSON(w, http.StatusOK, MessageResponse{Message: message})
}

// GetUsersList godoc
// @Summary      Получение списка пользователей
// @Description  Возвращает список пользователей с фильтрацией по роли и статусу. Доступно администратору
// @Deprecated
// @Tags         admin
// @Produce      json
// @Security     Bearer
// @Param        role query string false "Роль пользователя" Enums(customer, seller, admin)
// @Param        is_active query bool false "Статус активности"
// @Param        limit query int false "Количество записей (максимум 100)" default(20)
// @Param        offset query int false "Смещение" default(0)
// @Success      200 {array} models.User
// @Failure      400 {object} ErrorResponse
// @Failure      401 {object} ErrorResponse
// @Failure      403 {object} ErrorResponse
// @Failure      500 {object} ErrorResponse
// @Router       /admin/users [get]
func (h *AdminHandler) GetUsersList(w http.ResponseWriter, r *http.Request) {
	isActive, ok := queryBool(w, r, "is_active")
	if !ok {
		return
	}

	users, err := h.adminService.GetUsersList(
		r.Context(),
		r.URL.Query().Get("role"),
		isActive,
		queryInt(r, "limit"),
		queryInt(r, "offset"),
	)
	if err != nil {
		respondServiceError(w, r, err)
		return
	}

	respondJSON(w, http.StatusOK, users)
}

// GetUsersListWithFilters godoc
// @Summary      Получение списка пользователей с расширенной фильтрацией
// @Description  Возвращает страницу пользователей с фильтрацией по роли, статусу и поиску, а также общее количество. Доступно администратору
// @Tags         admin
// @Produce      json
// @Security     Bearer
// @Param        role query string false "Роль пользователя" Enums(customer, seller, admin)
// @Param        is_active query bool false "Статус активности"
// @Param        search query string false "Поиск по email или имени"
// @Param        limit query int false "Количество записей (максимум 100)" default(20)
// @Param        offset query int false "Смещение" default(0)
// @Success      200 {object} models.UsersListResponse
// @Failure      400 {object} ErrorResponse
// @Failure      401 {object} ErrorResponse
// @Failure      403 {object} ErrorResponse
// @Failure      500 {object} ErrorResponse
// @Router       /admin/users/list [get]
func (h *AdminHandler) GetUsersListWithFilters(w http.ResponseWriter, r *http.Request) {
	isActive, ok := queryBool(w, r, "is_active")
	if !ok {
		return
	}

	req := models.UsersListRequest{
		Role:     r.URL.Query().Get("role"),
		Search:   r.URL.Query().Get("search"),
		IsActive: isActive,
		Limit:    queryInt(r, "limit"),
		Offset:   queryInt(r, "offset"),
	}

	resp, err := h.adminService.GetUsersListWithFilters(r.Context(), &req)
	if err != nil {
		respondServiceError(w, r, err)
		return
	}

	respondJSON(w, http.StatusOK, resp)
}

// GetUserByIDForAdmin godoc
// @Summary      Получение детальной информации о пользователе
// @Description  Возвращает полную информацию о пользователе по ID. Доступно администратору
// @Tags         admin
// @Produce      json
// @Security     Bearer
// @Param        id query string true "ID пользователя" Format(uuid)
// @Success      200 {object} models.UserDetails
// @Failure      400 {object} ErrorResponse
// @Failure      401 {object} ErrorResponse
// @Failure      403 {object} ErrorResponse
// @Failure      404 {object} ErrorResponse
// @Failure      500 {object} ErrorResponse
// @Router       /admin/users/details [get]
func (h *AdminHandler) GetUserByIDForAdmin(w http.ResponseWriter, r *http.Request) {
	rawID := r.URL.Query().Get("id")
	if rawID == "" {
		respondError(w, http.StatusBadRequest, "id parameter is required")
		return
	}
	userID, err := uuid.Parse(rawID)
	if err != nil {
		respondError(w, http.StatusBadRequest, "invalid id format")
		return
	}

	user, err := h.adminService.GetUserByIDForAdmin(r.Context(), userID)
	if err != nil {
		respondServiceError(w, r, err)
		return
	}

	respondJSON(w, http.StatusOK, user)
}

// GetShopInfo godoc
// @Summary      Информация о магазине продавца
// @Description  Возвращает магазин текущего продавца. Доступно продавцу
// @Tags         shop
// @Produce      json
// @Security     Bearer
// @Success      200 {object} models.ShopInfo
// @Failure      401 {object} ErrorResponse
// @Failure      403 {object} ErrorResponse "У продавца нет магазина"
// @Failure      500 {object} ErrorResponse
// @Router       /admin/shop [get]
func (h *AdminHandler) GetShopInfo(w http.ResponseWriter, r *http.Request) {
	shopID, ok := h.sellerShopID(w, r)
	if !ok {
		return
	}

	shop, err := h.adminService.GetShopByID(r.Context(), shopID)
	if err != nil {
		respondServiceError(w, r, err)
		return
	}

	respondJSON(w, http.StatusOK, models.ShopInfo{
		ID:         shop.ID,
		Name:       shop.Name,
		City:       shop.City,
		IsVerified: shop.IsVerified,
		Rating:     shop.Rating,
	})
}

// UpdateShopName godoc
// @Summary      Изменение названия магазина
// @Description  Меняет название магазина текущего продавца. Доступно продавцу
// @Tags         shop
// @Accept       json
// @Produce      json
// @Security     Bearer
// @Param        request body UpdateShopNameRequest true "Новое название"
// @Success      200 {object} UpdateShopNameResponse
// @Failure      400 {object} ErrorResponse
// @Failure      401 {object} ErrorResponse
// @Failure      413 {object} ErrorResponse
// @Failure      403 {object} ErrorResponse "У продавца нет магазина"
// @Failure      500 {object} ErrorResponse
// @Router       /admin/shop [put]
func (h *AdminHandler) UpdateShopName(w http.ResponseWriter, r *http.Request) {
	var req UpdateShopNameRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	shopID, ok := h.sellerShopID(w, r)
	if !ok {
		return
	}

	if err := h.adminService.UpdateShop(r.Context(), shopID, req.Name, req.City); err != nil {
		respondServiceError(w, r, err)
		return
	}

	shop, err := h.adminService.GetShopByID(r.Context(), shopID)
	if err != nil {
		respondServiceError(w, r, err)
		return
	}

	respondJSON(w, http.StatusOK, UpdateShopNameResponse{ShopID: shopID, ShopName: shop.Name, ShopCity: shop.City})
}

// RequestShopVerification godoc
// @Summary      Заявка на верификацию магазина
// @Description  Продавец отправляет свой магазин на проверку администратору. Доступно продавцу
// @Tags         shop
// @Produce      json
// @Security     Bearer
// @Success      200 {object} MessageResponse
// @Failure      401 {object} ErrorResponse
// @Failure      403 {object} ErrorResponse "У продавца нет магазина"
// @Failure      500 {object} ErrorResponse
// @Router       /admin/shop/request-verification [post]
func (h *AdminHandler) RequestShopVerification(w http.ResponseWriter, r *http.Request) {
	userID, ok := currentUserID(w, r)
	if !ok {
		return
	}

	if err := h.adminService.RequestShopVerification(r.Context(), userID); err != nil {
		if errors.Is(err, service.ErrShopNotFound) {
			respondError(w, http.StatusForbidden, "seller has no shop")
			return
		}
		respondServiceError(w, r, err)
		return
	}

	respondJSON(w, http.StatusOK, MessageResponse{Message: "Заявка на верификацию отправлена"})
}

// sellerShopID returns the shop ID of the authenticated seller or writes an error response.
func (h *AdminHandler) sellerShopID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	userID, ok := currentUserID(w, r)
	if !ok {
		return uuid.Nil, false
	}

	shopID, err := h.adminService.GetShopIDBySellerID(r.Context(), userID)
	if err != nil {
		if errors.Is(err, service.ErrShopNotFound) {
			respondError(w, http.StatusForbidden, "seller has no shop")
		} else {
			respondServiceError(w, r, err)
		}
		return uuid.Nil, false
	}
	return shopID, true
}
