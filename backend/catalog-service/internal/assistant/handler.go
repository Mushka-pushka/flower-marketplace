package assistant

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"
)

// Handler serves the assistant endpoint.
type Handler struct {
	service *Service
}

// NewHandler creates a Handler.
func NewHandler(service *Service) *Handler { return &Handler{service: service} }

// Ask godoc
// @Summary      Вопрос ассистенту
// @Description  Отвечает на вопрос об оформлении и оплате заказа, доставке, возврате и работе сайта по базе знаний. Режимы ответа: generated (ответ модели), fallback (найденный текст, если модель недоступна), declined (вопрос не по теме)
// @Tags         assistant
// @Accept       json
// @Produce      json
// @Param        body body assistantRequest true "Вопрос (до 300 символов) и аудитория: customer или seller"
// @Success      200 {object} Answer
// @Failure      400 {object} map[string]interface{}
// @Failure      429 {object} map[string]interface{}
// @Failure      503 {object} map[string]interface{}
// @Router       /catalog/assistant/ask [post]
func (h *Handler) Ask(w http.ResponseWriter, r *http.Request) {
	// The model may need time to load and answer: extend the write deadline for this request only.
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(90 * time.Second))
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	var req assistantRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid request body", "code": http.StatusBadRequest})
		return
	}
	answer, err := h.service.Ask(r.Context(), req.Question, req.Audience)
	switch {
	case errors.Is(err, ErrEmptyQuestion), errors.Is(err, ErrQuestionTooLong):
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error(), "code": http.StatusBadRequest})
	case errors.Is(err, ErrBusy):
		writeJSON(w, http.StatusTooManyRequests, map[string]any{"error": "assistant is busy, try again in a moment", "code": http.StatusTooManyRequests})
	case err != nil:
		slog.Error("assistant failed", "error", err)
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "assistant is unavailable", "code": http.StatusServiceUnavailable})
	default:
		writeJSON(w, http.StatusOK, answer)
	}
}

type assistantRequest struct {
	Question string `json:"question"`
	Audience string `json:"audience"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
