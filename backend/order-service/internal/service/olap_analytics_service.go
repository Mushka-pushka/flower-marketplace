package service

import (
	"context"

	"github.com/google/uuid"

	"github.com/Mushka-pushka/flower-marketplace/backend/order-service/internal/models"
	"github.com/Mushka-pushka/flower-marketplace/backend/order-service/internal/repository"
)

// OLAPAnalyticsService provides reports built on SereneDB.
type OLAPAnalyticsService struct {
	olap   *repository.OLAPAnalyticsRepository
	orders *repository.OrderRepository
}

// NewOLAPAnalyticsService creates an OLAPAnalyticsService.
func NewOLAPAnalyticsService(olap *repository.OLAPAnalyticsRepository, orders *repository.OrderRepository) *OLAPAnalyticsService {
	return &OLAPAnalyticsService{olap: olap, orders: orders}
}

// SalesTrend returns daily sales of the seller's shop with a running total and a moving average.
func (s *OLAPAnalyticsService) SalesTrend(ctx context.Context, sellerID uuid.UUID, days int) ([]models.SalesTrendDay, error) {
	shopID, err := resolveShop(ctx, s.orders, sellerID)
	if err != nil {
		return nil, err
	}
	return s.olap.GetSalesTrend(ctx, shopID, clamp(days, defaultDynamicsDays, maxDynamicsDays))
}

// StatusDays returns the number of orders of the seller's shop per day and status.
func (s *OLAPAnalyticsService) StatusDays(ctx context.Context, sellerID uuid.UUID, days int) ([]models.StatusDay, error) {
	shopID, err := resolveShop(ctx, s.orders, sellerID)
	if err != nil {
		return nil, err
	}
	return s.olap.GetStatusDays(ctx, shopID, clamp(days, defaultDynamicsDays, maxDynamicsDays))
}

// SalesByCity returns the platform revenue by city and category with subtotals.
func (s *OLAPAnalyticsService) SalesByCity(ctx context.Context, days int) ([]models.SalesByCity, error) {
	return s.olap.GetSalesByCity(ctx, clamp(days, defaultDynamicsDays, maxDynamicsDays))
}
