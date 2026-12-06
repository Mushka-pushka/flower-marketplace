package service

import (
	"context"

	"github.com/google/uuid"

	"github.com/Mushka-pushka/flower-marketplace/backend/order-service/internal/models"
	"github.com/Mushka-pushka/flower-marketplace/backend/order-service/internal/repository"
)

const (
	defaultPopularLimit = 10
	maxPopularLimit     = 50
	defaultDynamicsDays = 30
	maxDynamicsDays     = 365
)

// AnalyticsService provides sales statistics to sellers for their own shop.
type AnalyticsService struct {
	analytics *repository.AnalyticsRepository
	orders    *repository.OrderRepository
}

// NewAnalyticsService creates an AnalyticsService.
func NewAnalyticsService(analytics *repository.AnalyticsRepository, orders *repository.OrderRepository) *AnalyticsService {
	return &AnalyticsService{analytics: analytics, orders: orders}
}

// Summary returns order counts, revenue and the average order sum of the seller's shop.
func (s *AnalyticsService) Summary(ctx context.Context, sellerID uuid.UUID) (*models.SellerAnalytics, error) {
	shopID, err := resolveShop(ctx, s.orders, sellerID)
	if err != nil {
		return nil, err
	}
	return s.analytics.GetSellerAnalytics(ctx, shopID)
}

// PopularProducts returns the best-selling products of the seller's shop.
func (s *AnalyticsService) PopularProducts(ctx context.Context, sellerID uuid.UUID, limit int) ([]models.PopularProduct, error) {
	shopID, err := resolveShop(ctx, s.orders, sellerID)
	if err != nil {
		return nil, err
	}
	return s.analytics.GetPopularProducts(ctx, shopID, clamp(limit, defaultPopularLimit, maxPopularLimit))
}

// StatusStats returns the number of orders per status of the seller's shop.
func (s *AnalyticsService) StatusStats(ctx context.Context, sellerID uuid.UUID) ([]models.OrderStatsByStatus, error) {
	shopID, err := resolveShop(ctx, s.orders, sellerID)
	if err != nil {
		return nil, err
	}
	return s.analytics.GetOrderStatsByStatus(ctx, shopID)
}

// SalesDynamics returns daily sales of the seller's shop for the last days days.
func (s *AnalyticsService) SalesDynamics(ctx context.Context, sellerID uuid.UUID, days int) ([]models.SalesDay, error) {
	shopID, err := resolveShop(ctx, s.orders, sellerID)
	if err != nil {
		return nil, err
	}
	return s.analytics.GetSalesDynamics(ctx, shopID, clamp(days, defaultDynamicsDays, maxDynamicsDays))
}

// clamp returns fallback for non-positive values and max for values above it.
func clamp(value, fallback, max int) int {
	switch {
	case value <= 0:
		return fallback
	case value > max:
		return max
	default:
		return value
	}
}
