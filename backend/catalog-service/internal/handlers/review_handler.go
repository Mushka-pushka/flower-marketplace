package handlers

import (
	"net/http"

	"github.com/Mushka-pushka/flower-marketplace/backend/catalog-service/internal/models"
	"github.com/Mushka-pushka/flower-marketplace/backend/catalog-service/internal/service"
)

// SellerReviewsResponse is a page of reviews of the seller's products.
type SellerReviewsResponse struct {
	Reviews []models.ReviewWithUser `json:"reviews"`
	Total   int64                   `json:"total" example:"42"`
	Limit   int                     `json:"limit" example:"20"`
	Offset  int                     `json:"offset" example:"0"`
	HasMore bool                    `json:"has_more"`
}

// ReviewHandler serves product reviews and seller replies.
type ReviewHandler struct {
	reviews *service.ReviewService
}

// NewReviewHandler creates a ReviewHandler.
func NewReviewHandler(reviews *service.ReviewService) *ReviewHandler {
	return &ReviewHandler{reviews: reviews}
}

// ListProductReviews godoc
// @Summary      Отзывы на товар
// @Tags         reviews
// @Produce      json
// @Param        id     path  string  true  "ID товара" format(uuid)
// @Param        limit  query integer false "Размер страницы (1-100)" default(20)
// @Param        offset query integer false "Смещение" default(0)
// @Success      200 {array} models.ReviewWithUser
// @Failure      400 {object} ErrorResponse
// @Router       /catalog/products/{id}/reviews [get]
func (h *ReviewHandler) ListProductReviews(w http.ResponseWriter, r *http.Request) {
	productID, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	limit, offset, ok := pageParams(w, r)
	if !ok {
		return
	}
	reviews, err := h.reviews.ListProductReviews(r.Context(), productID, limit, offset)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	respondJSON(w, http.StatusOK, reviews)
}

// CreateReview godoc
// @Summary      Оставить отзыв на товар
// @Description  Доступно покупателю, получившему заказ с этим товаром. Один отзыв на товар.
// @Tags         reviews
// @Accept       json
// @Produce      json
// @Security     Bearer
// @Param        id path string true "ID товара" format(uuid)
// @Param        request body models.CreateReviewRequest true "Оценка и текст"
// @Success      201 {object} models.ReviewWithUser
// @Failure      400 {object} ErrorResponse
// @Failure      401 {object} ErrorResponse
// @Failure      403 {object} ErrorResponse
// @Failure      404 {object} ErrorResponse
// @Failure      409 {object} ErrorResponse
// @Failure      413 {object} ErrorResponse
// @Router       /catalog/products/{id}/reviews [post]
func (h *ReviewHandler) CreateReview(w http.ResponseWriter, r *http.Request) {
	userID, ok := currentUserID(w, r)
	if !ok {
		return
	}
	productID, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	var req models.CreateReviewRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	review, err := h.reviews.CreateReview(r.Context(), userID, productID, &req)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	respondJSON(w, http.StatusCreated, review)
}

// ListMyReviews godoc
// @Summary      Мои отзывы
// @Tags         reviews
// @Produce      json
// @Security     Bearer
// @Success      200 {array} models.ReviewWithUser
// @Failure      401 {object} ErrorResponse
// @Router       /catalog/reviews/me [get]
func (h *ReviewHandler) ListMyReviews(w http.ResponseWriter, r *http.Request) {
	userID, ok := currentUserID(w, r)
	if !ok {
		return
	}
	reviews, err := h.reviews.ListMyReviews(r.Context(), userID)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	respondJSON(w, http.StatusOK, reviews)
}

// UpdateReview godoc
// @Summary      Изменить свой отзыв
// @Tags         reviews
// @Accept       json
// @Produce      json
// @Security     Bearer
// @Param        id path string true "ID отзыва" format(uuid)
// @Param        request body models.UpdateReviewRequest true "Оценка и текст"
// @Success      200 {object} models.ReviewWithUser
// @Failure      400 {object} ErrorResponse
// @Failure      401 {object} ErrorResponse
// @Failure      404 {object} ErrorResponse
// @Failure      413 {object} ErrorResponse
// @Router       /catalog/reviews/{id} [put]
func (h *ReviewHandler) UpdateReview(w http.ResponseWriter, r *http.Request) {
	userID, ok := currentUserID(w, r)
	if !ok {
		return
	}
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	var req models.UpdateReviewRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	review, err := h.reviews.UpdateReview(r.Context(), userID, id, &req)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	respondJSON(w, http.StatusOK, review)
}

// DeleteReview godoc
// @Summary      Удалить свой отзыв
// @Tags         reviews
// @Security     Bearer
// @Param        id path string true "ID отзыва" format(uuid)
// @Success      204 "No Content"
// @Failure      400 {object} ErrorResponse
// @Failure      401 {object} ErrorResponse
// @Failure      404 {object} ErrorResponse
// @Router       /catalog/reviews/{id} [delete]
func (h *ReviewHandler) DeleteReview(w http.ResponseWriter, r *http.Request) {
	userID, ok := currentUserID(w, r)
	if !ok {
		return
	}
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	if err := h.reviews.DeleteReview(r.Context(), userID, id); err != nil {
		writeServiceError(w, r, err)
		return
	}
	respondNoContent(w)
}

// SellerListReviews godoc
// @Summary      Отзывы на товары продавца
// @Tags         seller-reviews
// @Produce      json
// @Security     Bearer
// @Param        limit  query integer false "Размер страницы (1-100)" default(20)
// @Param        offset query integer false "Смещение" default(0)
// @Success      200 {object} SellerReviewsResponse
// @Failure      400 {object} ErrorResponse
// @Failure      401 {object} ErrorResponse
// @Failure      403 {object} ErrorResponse
// @Router       /catalog/seller/reviews [get]
func (h *ReviewHandler) SellerListReviews(w http.ResponseWriter, r *http.Request) {
	sellerID, ok := currentUserID(w, r)
	if !ok {
		return
	}
	limit, offset, ok := pageParams(w, r)
	if !ok {
		return
	}
	reviews, total, err := h.reviews.ListShopReviews(r.Context(), sellerID, limit, offset)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}

	limit, offset = service.NormalizeReviewPage(limit, offset)
	respondJSON(w, http.StatusOK, SellerReviewsResponse{
		Reviews: reviews,
		Total:   total,
		Limit:   limit,
		Offset:  offset,
		HasMore: int64(offset+limit) < total,
	})
}

// SellerSetReply godoc
// @Summary      Ответить на отзыв
// @Description  Создаёт или заменяет ответ магазина на отзыв о его товаре
// @Tags         seller-reviews
// @Accept       json
// @Produce      json
// @Security     Bearer
// @Param        id path string true "ID отзыва" format(uuid)
// @Param        request body models.ReplyRequest true "Текст ответа"
// @Success      200 {object} models.ReviewWithUser
// @Failure      400 {object} ErrorResponse
// @Failure      401 {object} ErrorResponse
// @Failure      403 {object} ErrorResponse
// @Failure      404 {object} ErrorResponse
// @Failure      413 {object} ErrorResponse
// @Router       /catalog/seller/reviews/{id}/reply [put]
func (h *ReviewHandler) SellerSetReply(w http.ResponseWriter, r *http.Request) {
	sellerID, ok := currentUserID(w, r)
	if !ok {
		return
	}
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	var req models.ReplyRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	review, err := h.reviews.SetReply(r.Context(), sellerID, id, req.Text)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	respondJSON(w, http.StatusOK, review)
}

// SellerDeleteReply godoc
// @Summary      Удалить ответ на отзыв
// @Tags         seller-reviews
// @Security     Bearer
// @Param        id path string true "ID отзыва" format(uuid)
// @Success      204 "No Content"
// @Failure      400 {object} ErrorResponse
// @Failure      401 {object} ErrorResponse
// @Failure      403 {object} ErrorResponse
// @Failure      404 {object} ErrorResponse
// @Router       /catalog/seller/reviews/{id}/reply [delete]
func (h *ReviewHandler) SellerDeleteReply(w http.ResponseWriter, r *http.Request) {
	sellerID, ok := currentUserID(w, r)
	if !ok {
		return
	}
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	if err := h.reviews.DeleteReply(r.Context(), sellerID, id); err != nil {
		writeServiceError(w, r, err)
		return
	}
	respondNoContent(w)
}
