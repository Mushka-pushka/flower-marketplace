package handlers

import (
	"net/http"

	"github.com/Mushka-pushka/flower-marketplace/backend/catalog-service/internal/models"
	"github.com/Mushka-pushka/flower-marketplace/backend/catalog-service/internal/service"
)

// AddressHandler serves the delivery addresses of the authenticated user.
type AddressHandler struct {
	addresses *service.AddressService
}

// NewAddressHandler creates an AddressHandler.
func NewAddressHandler(addresses *service.AddressService) *AddressHandler {
	return &AddressHandler{addresses: addresses}
}

// List godoc
// @Summary      Адреса доставки пользователя
// @Description  Адрес по умолчанию идёт первым
// @Tags         addresses
// @Produce      json
// @Security     Bearer
// @Success      200 {array} models.DeliveryAddress
// @Failure      401 {object} ErrorResponse
// @Router       /catalog/addresses [get]
func (h *AddressHandler) List(w http.ResponseWriter, r *http.Request) {
	userID, ok := currentUserID(w, r)
	if !ok {
		return
	}
	addresses, err := h.addresses.List(r.Context(), userID)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	respondJSON(w, http.StatusOK, addresses)
}

// Create godoc
// @Summary      Создание адреса доставки
// @Description  Владелец определяется по токену. Первый адрес пользователя автоматически становится основным.
// @Tags         addresses
// @Accept       json
// @Produce      json
// @Security     Bearer
// @Param        request body models.CreateAddressRequest true "Данные адреса"
// @Success      201 {object} models.DeliveryAddress
// @Failure      400 {object} ErrorResponse
// @Failure      401 {object} ErrorResponse
// @Failure      413 {object} ErrorResponse
// @Router       /catalog/addresses [post]
func (h *AddressHandler) Create(w http.ResponseWriter, r *http.Request) {
	userID, ok := currentUserID(w, r)
	if !ok {
		return
	}
	var req models.CreateAddressRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	address, err := h.addresses.Create(r.Context(), userID, &req)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	respondJSON(w, http.StatusCreated, address)
}

// Update godoc
// @Summary      Изменение адреса доставки
// @Description  Заменяет все поля адреса пользователя
// @Tags         addresses
// @Accept       json
// @Produce      json
// @Security     Bearer
// @Param        id path string true "ID адреса" format(uuid)
// @Param        request body models.UpdateAddressRequest true "Данные адреса"
// @Success      200 {object} models.DeliveryAddress
// @Failure      400 {object} ErrorResponse
// @Failure      401 {object} ErrorResponse
// @Failure      404 {object} ErrorResponse
// @Failure      413 {object} ErrorResponse
// @Router       /catalog/addresses/{id} [put]
func (h *AddressHandler) Update(w http.ResponseWriter, r *http.Request) {
	userID, ok := currentUserID(w, r)
	if !ok {
		return
	}
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	var req models.UpdateAddressRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	address, err := h.addresses.Update(r.Context(), userID, id, &req)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	respondJSON(w, http.StatusOK, address)
}

// Delete godoc
// @Summary      Удаление адреса доставки
// @Tags         addresses
// @Security     Bearer
// @Param        id path string true "ID адреса" format(uuid)
// @Success      204 "No Content"
// @Failure      400 {object} ErrorResponse
// @Failure      401 {object} ErrorResponse
// @Failure      404 {object} ErrorResponse
// @Router       /catalog/addresses/{id} [delete]
func (h *AddressHandler) Delete(w http.ResponseWriter, r *http.Request) {
	userID, ok := currentUserID(w, r)
	if !ok {
		return
	}
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	if err := h.addresses.Delete(r.Context(), userID, id); err != nil {
		writeServiceError(w, r, err)
		return
	}
	respondNoContent(w)
}

// SetDefault godoc
// @Summary      Сделать адрес основным
// @Tags         addresses
// @Security     Bearer
// @Param        id path string true "ID адреса" format(uuid)
// @Success      204 "No Content"
// @Failure      400 {object} ErrorResponse
// @Failure      401 {object} ErrorResponse
// @Failure      404 {object} ErrorResponse
// @Router       /catalog/addresses/{id}/default [put]
func (h *AddressHandler) SetDefault(w http.ResponseWriter, r *http.Request) {
	userID, ok := currentUserID(w, r)
	if !ok {
		return
	}
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	if err := h.addresses.SetDefault(r.Context(), userID, id); err != nil {
		writeServiceError(w, r, err)
		return
	}
	respondNoContent(w)
}
