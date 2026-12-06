package service

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/Mushka-pushka/flower-marketplace/backend/catalog-service/internal/models"
	"github.com/Mushka-pushka/flower-marketplace/backend/catalog-service/internal/repository"
)

const (
	defaultReviewsLimit = 20
	maxReviewsLimit     = 100
	maxReviewLength     = 2000
	maxReplyLength      = 1000
)

// reviewableOrderStatuses lists the order statuses after which the customer may review a product.
// TODO: verify these values against the order service statuses.
var reviewableOrderStatuses = []string{"delivered"}

// ReviewService implements product reviews and seller replies.
type ReviewService struct {
	reviews  *repository.ReviewRepository
	products *repository.ProductRepository
}

// NewReviewService creates a new ReviewService.
func NewReviewService(reviews *repository.ReviewRepository, products *repository.ProductRepository) *ReviewService {
	return &ReviewService{reviews: reviews, products: products}
}

// CreateReview creates a review. The author must have received an order containing the product.
func (s *ReviewService) CreateReview(ctx context.Context, userID, productID uuid.UUID, req *models.CreateReviewRequest) (*models.ReviewWithUser, error) {
	if err := validateRating(req.Rating); err != nil {
		return nil, err
	}
	comment, err := requireText("comment", req.Comment, maxReviewLength)
	if err != nil {
		return nil, err
	}

	if _, err := s.products.GetPublicProductByID(ctx, productID); err != nil {
		return nil, err
	}

	orderID, err := s.reviews.FindPurchaseOrder(ctx, userID, productID, req.OrderID, reviewableOrderStatuses)
	if err != nil {
		if errors.Is(err, repository.ErrPurchaseNotFound) {
			return nil, ErrNoPurchase
		}
		return nil, err
	}

	now := time.Now()
	review := &models.Review{
		ID:         uuid.New(),
		ProductID:  productID,
		UserID:     userID,
		OrderID:    &orderID,
		Rating:     req.Rating,
		Comment:    comment,
		IsApproved: true,
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	if err := s.reviews.CreateReview(ctx, review); err != nil {
		return nil, err
	}

	s.recalculateRating(ctx, productID)
	return s.reviews.GetReviewWithDetails(ctx, review.ID)
}

// ListProductReviews returns a page of approved reviews of a product.
func (s *ReviewService) ListProductReviews(ctx context.Context, productID uuid.UUID, limit, offset int) ([]models.ReviewWithUser, error) {
	limit, offset = normalizePage(limit, offset, defaultReviewsLimit, maxReviewsLimit)
	return s.reviews.GetReviewsByProductID(ctx, productID, limit, offset)
}

// ListMyReviews returns the reviews written by the user.
func (s *ReviewService) ListMyReviews(ctx context.Context, userID uuid.UUID) ([]models.ReviewWithUser, error) {
	return s.reviews.GetReviewsByUserID(ctx, userID)
}

// UpdateReview replaces rating and comment of the user's own review.
func (s *ReviewService) UpdateReview(ctx context.Context, userID, reviewID uuid.UUID, req *models.UpdateReviewRequest) (*models.ReviewWithUser, error) {
	if err := validateRating(req.Rating); err != nil {
		return nil, err
	}
	comment, err := requireText("comment", req.Comment, maxReviewLength)
	if err != nil {
		return nil, err
	}

	productID, err := s.reviews.UpdateReview(ctx, reviewID, userID, req.Rating, comment)
	if err != nil {
		return nil, err
	}
	s.recalculateRating(ctx, productID)
	return s.reviews.GetReviewWithDetails(ctx, reviewID)
}

// DeleteReview removes the user's own review.
func (s *ReviewService) DeleteReview(ctx context.Context, userID, reviewID uuid.UUID) error {
	productID, err := s.reviews.DeleteReview(ctx, reviewID, userID)
	if err != nil {
		return err
	}
	s.recalculateRating(ctx, productID)
	return nil
}

// ListShopReviews returns a page of reviews of the seller's products and the total count.
func (s *ReviewService) ListShopReviews(ctx context.Context, sellerID uuid.UUID, limit, offset int) ([]models.ReviewWithUser, int64, error) {
	shopID, err := s.products.GetShopIDBySellerID(ctx, sellerID)
	if err != nil {
		return nil, 0, err
	}
	limit, offset = normalizePage(limit, offset, defaultReviewsLimit, maxReviewsLimit)
	return s.reviews.GetReviewsByShopID(ctx, shopID, limit, offset)
}

// SetReply creates or replaces the seller's reply to a review of one of the shop's products.
func (s *ReviewService) SetReply(ctx context.Context, sellerID, reviewID uuid.UUID, text string) (*models.ReviewWithUser, error) {
	text, err := requireText("reply", text, maxReplyLength)
	if err != nil {
		return nil, err
	}
	shopID, err := s.products.GetShopIDBySellerID(ctx, sellerID)
	if err != nil {
		return nil, err
	}
	if err := s.reviews.SetReply(ctx, reviewID, shopID, text); err != nil {
		return nil, err
	}
	return s.reviews.GetReviewWithDetails(ctx, reviewID)
}

// DeleteReply removes the seller's reply from a review of one of the shop's products.
func (s *ReviewService) DeleteReply(ctx context.Context, sellerID, reviewID uuid.UUID) error {
	shopID, err := s.products.GetShopIDBySellerID(ctx, sellerID)
	if err != nil {
		return err
	}
	return s.reviews.DeleteReply(ctx, reviewID, shopID)
}

// recalculateRating refreshes the product rating. A failure is logged but does not fail the request,
// because the review itself has already been saved.
func (s *ReviewService) recalculateRating(ctx context.Context, productID uuid.UUID) {
	if err := s.products.RecalculateRating(ctx, productID); err != nil {
		slog.Error("failed to recalculate product rating", "product_id", productID, "error", err)
	}
}

func validateRating(rating int) error {
	if rating < 1 || rating > 5 {
		return invalidInput("rating must be between 1 and 5")
	}
	return nil
}

// NormalizeReviewPage applies the default and maximum page size used for review lists.
func NormalizeReviewPage(limit, offset int) (int, int) {
	return normalizePage(limit, offset, defaultReviewsLimit, maxReviewsLimit)
}
