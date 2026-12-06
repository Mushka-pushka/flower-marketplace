package repository

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Mushka-pushka/flower-marketplace/backend/auth-service/internal/models"
)

// AdminStatsRepository reads aggregated statistics.
//
// NOTE: orders, products and categories belong to other services but live in the same database.
// If a table is missing, the corresponding statistics are returned as zero values.
type AdminStatsRepository struct {
	db *pgxpool.Pool
}

// NewAdminStatsRepository creates a new AdminStatsRepository.
func NewAdminStatsRepository(db *pgxpool.Pool) *AdminStatsRepository {
	return &AdminStatsRepository{db: db}
}

// GetUserStats returns the total number of users and their distribution by role.
func (r *AdminStatsRepository) GetUserStats(ctx context.Context) (int64, map[string]int64, error) {
	byRole, err := r.countByGroup(ctx, `SELECT role, COUNT(*) FROM users GROUP BY role`)
	if err != nil {
		return 0, nil, fmt.Errorf("users by role: %w", err)
	}

	var total int64
	for _, count := range byRole {
		total += count
	}
	return total, byRole, nil
}

// GetShopStats returns the number of all and verified shops.
func (r *AdminStatsRepository) GetShopStats(ctx context.Context) (total, verified int64, err error) {
	err = r.db.QueryRow(ctx, `
		SELECT COUNT(*), COUNT(*) FILTER (WHERE is_verified = true) FROM shops
	`).Scan(&total, &verified)
	if err != nil {
		return 0, 0, fmt.Errorf("shop stats: %w", err)
	}
	return total, verified, nil
}

// GetOrderStats returns order counts, revenue and platform commission.
func (r *AdminStatsRepository) GetOrderStats(ctx context.Context) (total int64, byStatus map[string]int64, revenue, platformRevenue float64, err error) {
	err = r.db.QueryRow(ctx, `
		SELECT COUNT(*), COALESCE(SUM(total_amount), 0), COALESCE(SUM(commission), 0) FROM orders
	`).Scan(&total, &revenue, &platformRevenue)
	if err != nil {
		if isUndefinedTable(err) {
			slog.Warn("orders table is missing, order stats are empty")
			return 0, map[string]int64{}, 0, 0, nil
		}
		return 0, nil, 0, 0, fmt.Errorf("order totals: %w", err)
	}

	byStatus, err = r.countByGroup(ctx, `SELECT current_status, COUNT(*) FROM orders GROUP BY current_status`)
	if err != nil {
		return 0, nil, 0, 0, fmt.Errorf("orders by status: %w", err)
	}
	return total, byStatus, revenue, platformRevenue, nil
}

// GetProductStats returns the number of all and active products.
func (r *AdminStatsRepository) GetProductStats(ctx context.Context) (total, active int64, err error) {
	err = r.db.QueryRow(ctx, `
		SELECT COUNT(*), COUNT(*) FILTER (WHERE is_active = true) FROM products
	`).Scan(&total, &active)
	if err != nil {
		if isUndefinedTable(err) {
			slog.Warn("products table is missing, product stats are empty")
			return 0, 0, nil
		}
		return 0, 0, fmt.Errorf("product stats: %w", err)
	}
	return total, active, nil
}

// GetCategoryStats returns the number of categories.
func (r *AdminStatsRepository) GetCategoryStats(ctx context.Context) (total int64, err error) {
	err = r.db.QueryRow(ctx, `SELECT COUNT(*) FROM categories`).Scan(&total)
	if err != nil {
		if isUndefinedTable(err) {
			slog.Warn("categories table is missing, category stats are empty")
			return 0, nil
		}
		return 0, fmt.Errorf("category stats: %w", err)
	}
	return total, nil
}

// GetDailyStats returns orders count and revenue per day for the last N days.
func (r *AdminStatsRepository) GetDailyStats(ctx context.Context, days int) ([]models.DailyStat, error) {
	rows, err := r.db.Query(ctx, `
		SELECT to_char(created_at, 'YYYY-MM-DD') AS date, COUNT(*), COALESCE(SUM(total_amount), 0)
		FROM orders
		WHERE created_at >= NOW() - make_interval(days => $1)
		GROUP BY 1
		ORDER BY 1`, days,
	)
	if err != nil {
		if isUndefinedTable(err) {
			slog.Warn("orders table is missing, daily stats are empty")
			return []models.DailyStat{}, nil
		}
		return nil, fmt.Errorf("query daily stats: %w", err)
	}
	defer rows.Close()

	stats := make([]models.DailyStat, 0)
	for rows.Next() {
		var s models.DailyStat
		if err := rows.Scan(&s.Date, &s.OrdersCount, &s.Revenue); err != nil {
			return nil, fmt.Errorf("scan daily stat: %w", err)
		}
		stats = append(stats, s)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read daily stats: %w", err)
	}
	return stats, nil
}

// countByGroup runs a "SELECT key, COUNT(*) ... GROUP BY key" query into a map.
func (r *AdminStatsRepository) countByGroup(ctx context.Context, query string) (map[string]int64, error) {
	rows, err := r.db.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make(map[string]int64)
	for rows.Next() {
		var key string
		var count int64
		if err := rows.Scan(&key, &count); err != nil {
			return nil, err
		}
		result[key] = count
	}
	return result, rows.Err()
}
