package service

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/Mushka-pushka/flower-marketplace/backend/order-service/internal/models"
	"github.com/Mushka-pushka/flower-marketplace/backend/order-service/internal/repository"
)

type fakeShops struct {
	shopID uuid.UUID
	err    error
}

func (f *fakeShops) GetShopIDBySellerID(context.Context, uuid.UUID) (uuid.UUID, error) {
	return f.shopID, f.err
}

type fakeAnalytics struct {
	shop  uuid.UUID
	limit int
	days  int
	err   error
}

func (f *fakeAnalytics) GetSellerAnalytics(_ context.Context, shopID uuid.UUID) (*models.SellerAnalytics, error) {
	f.shop = shopID
	return &models.SellerAnalytics{}, f.err
}

func (f *fakeAnalytics) GetPopularProducts(_ context.Context, shopID uuid.UUID, limit int) ([]models.PopularProduct, error) {
	f.shop, f.limit = shopID, limit
	return []models.PopularProduct{{}}, f.err
}

func (f *fakeAnalytics) GetOrderStatsByStatus(_ context.Context, shopID uuid.UUID) ([]models.OrderStatsByStatus, error) {
	f.shop = shopID
	return []models.OrderStatsByStatus{{}}, f.err
}

func (f *fakeAnalytics) GetSalesDynamics(_ context.Context, shopID uuid.UUID, days int) ([]models.SalesDay, error) {
	f.shop, f.days = shopID, days
	return []models.SalesDay{{}}, f.err
}

type fakeOLAP struct {
	shop uuid.UUID
	days int
	err  error
}

func (f *fakeOLAP) GetSalesTrend(_ context.Context, shopID uuid.UUID, days int) ([]models.SalesTrendDay, error) {
	f.shop, f.days = shopID, days
	return []models.SalesTrendDay{{}}, f.err
}

func (f *fakeOLAP) GetStatusDays(_ context.Context, shopID uuid.UUID, days int) ([]models.StatusDay, error) {
	f.shop, f.days = shopID, days
	return []models.StatusDay{{}}, f.err
}

func (f *fakeOLAP) GetSalesByCity(_ context.Context, days int) ([]models.SalesByCity, error) {
	f.days = days
	return []models.SalesByCity{{}}, f.err
}

func TestClamp(t *testing.T) {
	tests := []struct{ value, want int }{{0, 10}, {-3, 10}, {5, 5}, {50, 50}, {51, 50}, {1000, 50}}
	for _, tt := range tests {
		if got := clamp(tt.value, 10, 50); got != tt.want {
			t.Fatalf("clamp(%d) = %d, want %d", tt.value, got, tt.want)
		}
	}
}

func TestAnalyticsService(t *testing.T) {
	ctx := context.Background()
	shopID := uuid.New()
	seller := uuid.New()

	t.Run("uses the seller's shop and clamps the parameters", func(t *testing.T) {
		repo := &fakeAnalytics{}
		svc := NewAnalyticsService(repo, &fakeShops{shopID: shopID})

		if _, err := svc.Summary(ctx, seller); err != nil || repo.shop != shopID {
			t.Fatalf("Summary: %v shop=%v", err, repo.shop)
		}
		if _, err := svc.PopularProducts(ctx, seller, 0); err != nil || repo.limit != defaultPopularLimit {
			t.Fatalf("PopularProducts default: %v limit=%d", err, repo.limit)
		}
		if _, err := svc.PopularProducts(ctx, seller, 1000); err != nil || repo.limit != maxPopularLimit {
			t.Fatalf("PopularProducts max: %v limit=%d", err, repo.limit)
		}
		if _, err := svc.StatusStats(ctx, seller); err != nil || repo.shop != shopID {
			t.Fatalf("StatusStats: %v", err)
		}
		if _, err := svc.SalesDynamics(ctx, seller, 0); err != nil || repo.days != defaultDynamicsDays {
			t.Fatalf("SalesDynamics default: %v days=%d", err, repo.days)
		}
		if _, err := svc.SalesDynamics(ctx, seller, 9999); err != nil || repo.days != maxDynamicsDays {
			t.Fatalf("SalesDynamics max: %v days=%d", err, repo.days)
		}
	})

	t.Run("a seller without a shop is forbidden", func(t *testing.T) {
		svc := NewAnalyticsService(&fakeAnalytics{}, &fakeShops{err: repository.ErrShopNotFound})
		calls := map[string]func() error{
			"Summary":         func() error { _, err := svc.Summary(ctx, seller); return err },
			"PopularProducts": func() error { _, err := svc.PopularProducts(ctx, seller, 5); return err },
			"StatusStats":     func() error { _, err := svc.StatusStats(ctx, seller); return err },
			"SalesDynamics":   func() error { _, err := svc.SalesDynamics(ctx, seller, 5); return err },
		}
		for name, call := range calls {
			wantKind(t, call(), KindForbidden)
			_ = name
		}
	})

	t.Run("repository errors are returned", func(t *testing.T) {
		svc := NewAnalyticsService(&fakeAnalytics{err: errBoom}, &fakeShops{shopID: shopID})
		if _, err := svc.Summary(ctx, seller); !errors.Is(err, errBoom) {
			t.Fatalf("Summary: %v", err)
		}
		if _, err := svc.PopularProducts(ctx, seller, 5); !errors.Is(err, errBoom) {
			t.Fatalf("PopularProducts: %v", err)
		}
		if _, err := svc.StatusStats(ctx, seller); !errors.Is(err, errBoom) {
			t.Fatalf("StatusStats: %v", err)
		}
		if _, err := svc.SalesDynamics(ctx, seller, 5); !errors.Is(err, errBoom) {
			t.Fatalf("SalesDynamics: %v", err)
		}
	})
}

func TestOLAPAnalyticsService(t *testing.T) {
	ctx := context.Background()
	shopID := uuid.New()
	seller := uuid.New()

	t.Run("uses the seller's shop and clamps the days", func(t *testing.T) {
		repo := &fakeOLAP{}
		svc := NewOLAPAnalyticsService(repo, &fakeShops{shopID: shopID})

		if _, err := svc.SalesTrend(ctx, seller, 0); err != nil || repo.shop != shopID || repo.days != defaultDynamicsDays {
			t.Fatalf("SalesTrend: %v shop=%v days=%d", err, repo.shop, repo.days)
		}
		if _, err := svc.StatusDays(ctx, seller, 1000); err != nil || repo.days != maxDynamicsDays {
			t.Fatalf("StatusDays: %v days=%d", err, repo.days)
		}
		if _, err := svc.SalesByCity(ctx, 7); err != nil || repo.days != 7 {
			t.Fatalf("SalesByCity: %v days=%d", err, repo.days)
		}
	})

	t.Run("a seller without a shop is forbidden", func(t *testing.T) {
		svc := NewOLAPAnalyticsService(&fakeOLAP{}, &fakeShops{err: repository.ErrShopNotFound})
		_, err := svc.SalesTrend(ctx, seller, 7)
		wantKind(t, err, KindForbidden)
		_, err = svc.StatusDays(ctx, seller, 7)
		wantKind(t, err, KindForbidden)
	})

	t.Run("repository errors are returned", func(t *testing.T) {
		svc := NewOLAPAnalyticsService(&fakeOLAP{err: errBoom}, &fakeShops{shopID: shopID})
		if _, err := svc.SalesTrend(ctx, seller, 7); !errors.Is(err, errBoom) {
			t.Fatalf("SalesTrend: %v", err)
		}
		if _, err := svc.StatusDays(ctx, seller, 7); !errors.Is(err, errBoom) {
			t.Fatalf("StatusDays: %v", err)
		}
		if _, err := svc.SalesByCity(ctx, 7); !errors.Is(err, errBoom) {
			t.Fatalf("SalesByCity: %v", err)
		}
	})
}

func TestNotificationService(t *testing.T) {
	err := NewNotificationService().Send(context.Background(), &models.EmailNotification{To: "anna@example.com", Type: "order_created", Subject: "s"})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
}

func TestMaskEmail(t *testing.T) {
	tests := []struct{ in, want string }{
		{"anna@example.com", "a***@example.com"},
		{"анна@example.by", "а***@example.by"},
		{"no-at-sign", "***"},
		{"@example.com", "***"},
		{"", "***"},
	}
	for _, tt := range tests {
		if got := maskEmail(tt.in); got != tt.want {
			t.Fatalf("maskEmail(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestErrorKinds(t *testing.T) {
	tests := []struct {
		err  error
		kind Kind
	}{
		{invalid("a"), KindInvalid},
		{forbidden("b"), KindForbidden},
		{notFound("c"), KindNotFound},
		{conflict("d"), KindConflict},
		{unavailable("e"), KindUnavailable},
	}
	for _, tt := range tests {
		if got, ok := KindOf(tt.err); !ok || got != tt.kind {
			t.Fatalf("KindOf(%v) = %v, %v; want %v", tt.err, got, ok, tt.kind)
		}
	}
	if invalid("bad field").Error() != "bad field" {
		t.Fatal("Error() must return the message")
	}
	if _, ok := KindOf(errors.New("unexpected")); ok {
		t.Fatal("unexpected errors have no kind")
	}
}
