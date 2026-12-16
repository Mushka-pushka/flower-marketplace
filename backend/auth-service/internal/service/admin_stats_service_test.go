package service

import (
	"context"
	"errors"
	"testing"

	"github.com/Mushka-pushka/flower-marketplace/backend/auth-service/internal/models"
)

// fakeStats is a hand-written AdminStatsStore; failAt names the step that must fail.
type fakeStats struct {
	failAt   string
	daysSeen int
}

func (f *fakeStats) fail(step string) error {
	if f.failAt == step {
		return errBoom
	}
	return nil
}

func (f *fakeStats) GetUserStats(context.Context) (int64, map[string]int64, error) {
	return 10, map[string]int64{"customer": 8, "seller": 2}, f.fail("user")
}

func (f *fakeStats) GetShopStats(context.Context) (int64, int64, error) {
	return 2, 1, f.fail("shop")
}

func (f *fakeStats) GetOrderStats(context.Context) (int64, map[string]int64, float64, float64, error) {
	return 29, map[string]int64{"delivered": 9, "cancelled": 20}, 4404.5, 440.45, f.fail("order")
}

func (f *fakeStats) GetProductStats(context.Context) (int64, int64, error) {
	return 15, 12, f.fail("product")
}

func (f *fakeStats) GetCategoryStats(context.Context) (int64, error) {
	return 5, f.fail("category")
}

func (f *fakeStats) GetDailyStats(_ context.Context, days int) ([]models.DailyStat, error) {
	f.daysSeen = days
	if err := f.fail("daily"); err != nil {
		return nil, err
	}
	return []models.DailyStat{{}, {}}, nil
}

func TestAdminStatsService_GetAdminStats(t *testing.T) {
	ctx := context.Background()

	t.Run("aggregates every section", func(t *testing.T) {
		stats, err := NewAdminStatsService(&fakeStats{}).GetAdminStats(ctx)
		if err != nil {
			t.Fatalf("GetAdminStats: %v", err)
		}
		if stats.TotalUsers != 10 || stats.UsersByRole["seller"] != 2 {
			t.Fatalf("users: %+v", stats)
		}
		if stats.TotalShops != 2 || stats.VerifiedShops != 1 {
			t.Fatalf("shops: %+v", stats)
		}
		if stats.TotalOrders != 29 || stats.OrdersByStatus["cancelled"] != 20 || stats.TotalRevenue != 4404.5 || stats.PlatformRevenue != 440.45 {
			t.Fatalf("orders: %+v", stats)
		}
		if stats.TotalProducts != 15 || stats.ActiveProducts != 12 || stats.TotalCategories != 5 {
			t.Fatalf("catalog: %+v", stats)
		}
	})

	for _, step := range []string{"user", "shop", "order", "product", "category"} {
		t.Run("failure in "+step+" stats", func(t *testing.T) {
			stats, err := NewAdminStatsService(&fakeStats{failAt: step}).GetAdminStats(ctx)
			if !errors.Is(err, errBoom) || stats != nil {
				t.Fatalf("got %v %v", stats, err)
			}
		})
	}
}

func TestAdminStatsService_GetDailyStats(t *testing.T) {
	ctx := context.Background()
	tests := []struct {
		name     string
		days     int
		wantDays int
	}{
		{"zero uses the default", 0, defaultStatsDays},
		{"negative uses the default", -7, defaultStatsDays},
		{"within limits", 7, 7},
		{"capped", 1000, maxStatsDays},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &fakeStats{}
			stats, err := NewAdminStatsService(repo).GetDailyStats(ctx, tt.days)
			if err != nil || len(stats) != 2 {
				t.Fatalf("got %v %v", stats, err)
			}
			if repo.daysSeen != tt.wantDays {
				t.Fatalf("repository got %d days, want %d", repo.daysSeen, tt.wantDays)
			}
		})
	}

	t.Run("repository error", func(t *testing.T) {
		if _, err := NewAdminStatsService(&fakeStats{failAt: "daily"}).GetDailyStats(ctx, 7); !errors.Is(err, errBoom) {
			t.Fatalf("got %v", err)
		}
	})
}
