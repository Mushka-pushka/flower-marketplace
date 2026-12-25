package handlers

import (
	"net/http"

	"github.com/Mushka-pushka/flower-marketplace/backend/order-service/internal/service"
)

// NotificationHandler serves the endpoints of the notifications on the site.
type NotificationHandler struct {
	inbox *service.InboxService
}

// NewNotificationHandler creates a NotificationHandler.
func NewNotificationHandler(inbox *service.InboxService) *NotificationHandler {
	return &NotificationHandler{inbox: inbox}
}

// List godoc
// @Summary      Мои уведомления
// @Description  Возвращает последние уведомления текущего пользователя, новые первыми (не более 50)
// @Tags         notifications
// @Produce      json
// @Security     Bearer
// @Success      200 {array} models.Notification
// @Failure      401 {object} ErrorResponse
// @Router       /notifications [get]
func (h *NotificationHandler) List(w http.ResponseWriter, r *http.Request) {
	notifications, err := h.inbox.List(r.Context(), actorFrom(r).ID)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	respondJSON(w, http.StatusOK, notifications)
}

// UnreadCount godoc
// @Summary      Количество непрочитанных уведомлений
// @Tags         notifications
// @Produce      json
// @Security     Bearer
// @Success      200 {object} models.UnreadCount
// @Failure      401 {object} ErrorResponse
// @Router       /notifications/unread-count [get]
func (h *NotificationHandler) UnreadCount(w http.ResponseWriter, r *http.Request) {
	count, err := h.inbox.UnreadCount(r.Context(), actorFrom(r).ID)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	respondJSON(w, http.StatusOK, count)
}

// MarkRead godoc
// @Summary      Отметить уведомление прочитанным
// @Tags         notifications
// @Produce      json
// @Security     Bearer
// @Param        id path string true "ID уведомления" format(uuid)
// @Success      200 {object} MessageResponse
// @Failure      400 {object} ErrorResponse
// @Failure      401 {object} ErrorResponse
// @Failure      404 {object} ErrorResponse
// @Router       /notifications/{id}/read [post]
func (h *NotificationHandler) MarkRead(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	if err := h.inbox.MarkRead(r.Context(), actorFrom(r).ID, id); err != nil {
		writeServiceError(w, r, err)
		return
	}
	respondJSON(w, http.StatusOK, MessageResponse{Message: "Уведомление прочитано"})
}

// MarkAllRead godoc
// @Summary      Отметить все уведомления прочитанными
// @Tags         notifications
// @Produce      json
// @Security     Bearer
// @Success      200 {object} MessageResponse
// @Failure      401 {object} ErrorResponse
// @Router       /notifications/read-all [post]
func (h *NotificationHandler) MarkAllRead(w http.ResponseWriter, r *http.Request) {
	if err := h.inbox.MarkAllRead(r.Context(), actorFrom(r).ID); err != nil {
		writeServiceError(w, r, err)
		return
	}
	respondJSON(w, http.StatusOK, MessageResponse{Message: "Все уведомления прочитаны"})
}
