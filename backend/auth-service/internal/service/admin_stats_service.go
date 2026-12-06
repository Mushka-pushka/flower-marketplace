package service

import (
	"context"
	"fmt"

	"github.com/Mushka-pushka/flower-marketplace/backend/auth-service/internal/models"
	"github.com/Mushka-pushka/flower-marketplace/backend/auth-service/internal/repository"
)

const (
	defaultStatsDays = 30
	maxStatsDays     = 365
)

// AdminStatsService collects platform statistics for administrators.
type AdminStatsService struct {
	statsRepo *repository.AdminStatsRepository
}

// NewAdminStatsService creates a new AdminStatsService.
func NewAdminStatsService(statsRepo *repository.AdminStatsRepository) *AdminStatsService {
	return &AdminStatsService{statsRepo: statsRepo}
}

// GetAdminStats aggregates users, shops, orders, products and categories statistics.
func (s *AdminStatsService) GetAdminStats(ctx context.Context) (*models.AdminStats, error) {
	var (
		stats models.AdminStats
		err   error
	)

	if stats.TotalUsers, stats.UsersByRole, err = s.statsRepo.GetUserStats(ctx); err != nil {
		return nil, fmt.Errorf("user stats: %w", err)
	}
	if stats.TotalShops, stats.VerifiedShops, err = s.statsRepo.GetShopStats(ctx); err != nil {
		return nil, fmt.Errorf("shop stats: %w", err)
	}
	if stats.TotalOrders, stats.OrdersByStatus, stats.TotalRevenue, stats.PlatformRevenue, err = s.statsRepo.GetOrderStats(ctx); err != nil {
		return nil, fmt.Errorf("order stats: %w", err)
	}
	if stats.TotalProducts, stats.ActiveProducts, err = s.statsRepo.GetProductStats(ctx); err != nil {
		return nil, fmt.Errorf("product stats: %w", err)
	}
	if stats.TotalCategories, err = s.statsRepo.GetCategoryStats(ctx); err != nil {
		return nil, fmt.Errorf("category stats: %w", err)
	}

	return &stats, nil
}

// GetDailyStats returns orders and revenue per day for the last N days.
func (s *AdminStatsService) GetDailyStats(ctx context.Context, days int) ([]models.DailyStat, error) {
	if days <= 0 {
		days = defaultStatsDays
	}
	if days > maxStatsDays {
		days = maxStatsDays
	}
	return s.statsRepo.GetDailyStats(ctx, days)
}
