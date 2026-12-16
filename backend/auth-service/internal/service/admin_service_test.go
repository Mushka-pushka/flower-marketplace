package service

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Mushka-pushka/flower-marketplace/backend/auth-service/internal/models"
)

func boolPtr(v bool) *bool { return &v }

// fakeAdmin is a hand-written AdminStore; unset functions return zero values.
type fakeAdmin struct {
	sellers        func(ctx context.Context, verified *bool) ([]models.SellerWithUser, error)
	verifyShop     func(ctx context.Context, shopID uuid.UUID, verified bool) error
	requestVerify  func(ctx context.Context, shopID uuid.UUID) error
	userStatus     func(ctx context.Context, userID uuid.UUID, isActive bool) error
	usersList      func(ctx context.Context, role string, isActive *bool, limit, offset int) ([]models.User, error)
	usersFiltered  func(ctx context.Context, req *models.UsersListRequest) ([]models.UserDetails, int64, error)
	userDetails    func(ctx context.Context, userID uuid.UUID) (*models.UserDetails, error)
	shopByID       func(ctx context.Context, shopID uuid.UUID) (*models.Shop, error)
	updateShop     func(ctx context.Context, shopID uuid.UUID, name string, city *string) error
	shopIDBySeller func(ctx context.Context, sellerID uuid.UUID) (uuid.UUID, error)
}

func (f *fakeAdmin) GetSellersWithShops(ctx context.Context, verified *bool) ([]models.SellerWithUser, error) {
	if f.sellers != nil {
		return f.sellers(ctx, verified)
	}
	return nil, nil
}

func (f *fakeAdmin) VerifyShop(ctx context.Context, shopID uuid.UUID, verified bool) error {
	if f.verifyShop != nil {
		return f.verifyShop(ctx, shopID, verified)
	}
	return nil
}

func (f *fakeAdmin) RequestShopVerification(ctx context.Context, shopID uuid.UUID) error {
	if f.requestVerify != nil {
		return f.requestVerify(ctx, shopID)
	}
	return nil
}

func (f *fakeAdmin) UpdateUserStatus(ctx context.Context, userID uuid.UUID, isActive bool) error {
	if f.userStatus != nil {
		return f.userStatus(ctx, userID, isActive)
	}
	return nil
}

func (f *fakeAdmin) GetUsersList(ctx context.Context, role string, isActive *bool, limit, offset int) ([]models.User, error) {
	if f.usersList != nil {
		return f.usersList(ctx, role, isActive, limit, offset)
	}
	return nil, nil
}

func (f *fakeAdmin) GetUsersListWithFilters(ctx context.Context, req *models.UsersListRequest) ([]models.UserDetails, int64, error) {
	if f.usersFiltered != nil {
		return f.usersFiltered(ctx, req)
	}
	return nil, 0, nil
}

func (f *fakeAdmin) GetUserByIDForAdmin(ctx context.Context, userID uuid.UUID) (*models.UserDetails, error) {
	if f.userDetails != nil {
		return f.userDetails(ctx, userID)
	}
	return nil, nil
}

func (f *fakeAdmin) GetShopByID(ctx context.Context, shopID uuid.UUID) (*models.Shop, error) {
	if f.shopByID != nil {
		return f.shopByID(ctx, shopID)
	}
	return nil, nil
}

func (f *fakeAdmin) UpdateShopDetails(ctx context.Context, shopID uuid.UUID, name string, city *string) error {
	if f.updateShop != nil {
		return f.updateShop(ctx, shopID, name, city)
	}
	return nil
}

func (f *fakeAdmin) GetShopIDBySellerID(ctx context.Context, sellerID uuid.UUID) (uuid.UUID, error) {
	if f.shopIDBySeller != nil {
		return f.shopIDBySeller(ctx, sellerID)
	}
	return uuid.Nil, nil
}

func TestNormalizePage(t *testing.T) {
	tests := []struct {
		name                  string
		limit, offset         int
		wantLimit, wantOffset int
	}{
		{"defaults", 0, 0, defaultPageLimit, 0},
		{"negative limit", -5, 10, defaultPageLimit, 10},
		{"limit is capped", 1000, 0, maxPageLimit, 0},
		{"negative offset", 10, -3, 10, 0},
		{"unchanged", 50, 100, 50, 100},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			limit, offset := normalizePage(tt.limit, tt.offset)
			if limit != tt.wantLimit || offset != tt.wantOffset {
				t.Fatalf("got %d, %d; want %d, %d", limit, offset, tt.wantLimit, tt.wantOffset)
			}
		})
	}
}

func TestAdminService_Passthrough(t *testing.T) {
	ctx := context.Background()
	id := uuid.New()

	t.Run("GetSellers forwards the filter", func(t *testing.T) {
		var got *bool
		repo := &fakeAdmin{sellers: func(_ context.Context, v *bool) ([]models.SellerWithUser, error) {
			got = v
			return []models.SellerWithUser{{}}, nil
		}}
		sellers, err := NewAdminService(repo).GetSellers(ctx, boolPtr(true))
		if err != nil || len(sellers) != 1 || got == nil || !*got {
			t.Fatalf("got %v %v filter=%v", sellers, err, got)
		}
	})

	t.Run("VerifySeller", func(t *testing.T) {
		var gotID uuid.UUID
		var gotVerify bool
		repo := &fakeAdmin{verifyShop: func(_ context.Context, shopID uuid.UUID, verified bool) error {
			gotID, gotVerify = shopID, verified
			return nil
		}}
		if err := NewAdminService(repo).VerifySeller(ctx, id, true); err != nil || gotID != id || !gotVerify {
			t.Fatalf("got %v %v %v", err, gotID, gotVerify)
		}
	})

	t.Run("GetUserByIDForAdmin", func(t *testing.T) {
		want := &models.UserDetails{}
		repo := &fakeAdmin{userDetails: func(context.Context, uuid.UUID) (*models.UserDetails, error) { return want, nil }}
		got, err := NewAdminService(repo).GetUserByIDForAdmin(ctx, id)
		if err != nil || got != want {
			t.Fatalf("got %v %v", got, err)
		}
	})

	t.Run("GetShopByID", func(t *testing.T) {
		want := &models.Shop{}
		repo := &fakeAdmin{shopByID: func(context.Context, uuid.UUID) (*models.Shop, error) { return want, nil }}
		got, err := NewAdminService(repo).GetShopByID(ctx, id)
		if err != nil || got != want {
			t.Fatalf("got %v %v", got, err)
		}
	})

	t.Run("GetShopIDBySellerID", func(t *testing.T) {
		shopID := uuid.New()
		repo := &fakeAdmin{shopIDBySeller: func(context.Context, uuid.UUID) (uuid.UUID, error) { return shopID, nil }}
		got, err := NewAdminService(repo).GetShopIDBySellerID(ctx, id)
		if err != nil || got != shopID {
			t.Fatalf("got %v %v", got, err)
		}
	})

	t.Run("repository errors are returned", func(t *testing.T) {
		repo := &fakeAdmin{
			sellers:        func(context.Context, *bool) ([]models.SellerWithUser, error) { return nil, errBoom },
			userDetails:    func(context.Context, uuid.UUID) (*models.UserDetails, error) { return nil, errBoom },
			shopByID:       func(context.Context, uuid.UUID) (*models.Shop, error) { return nil, errBoom },
			shopIDBySeller: func(context.Context, uuid.UUID) (uuid.UUID, error) { return uuid.Nil, errBoom },
			verifyShop:     func(context.Context, uuid.UUID, bool) error { return errBoom },
		}
		svc := NewAdminService(repo)
		if _, err := svc.GetSellers(ctx, nil); !errors.Is(err, errBoom) {
			t.Fatalf("GetSellers: %v", err)
		}
		if _, err := svc.GetUserByIDForAdmin(ctx, id); !errors.Is(err, errBoom) {
			t.Fatalf("GetUserByIDForAdmin: %v", err)
		}
		if _, err := svc.GetShopByID(ctx, id); !errors.Is(err, errBoom) {
			t.Fatalf("GetShopByID: %v", err)
		}
		if _, err := svc.GetShopIDBySellerID(ctx, id); !errors.Is(err, errBoom) {
			t.Fatalf("GetShopIDBySellerID: %v", err)
		}
		if err := svc.VerifySeller(ctx, id, false); !errors.Is(err, errBoom) {
			t.Fatalf("VerifySeller: %v", err)
		}
	})
}

func TestAdminService_UpdateUserStatus(t *testing.T) {
	ctx := context.Background()
	admin, other := uuid.New(), uuid.New()

	tests := []struct {
		name       string
		actor      uuid.UUID
		target     uuid.UUID
		active     bool
		repoErr    error
		wantErr    error
		wantCalled bool
	}{
		{"cannot block yourself", admin, admin, false, nil, ErrSelfDeactivation, false},
		{"can activate yourself", admin, admin, true, nil, nil, true},
		{"can block another user", admin, other, false, nil, nil, true},
		{"repository error", admin, other, false, errBoom, errBoom, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			called := false
			repo := &fakeAdmin{userStatus: func(_ context.Context, userID uuid.UUID, isActive bool) error {
				called = true
				if userID != tt.target || isActive != tt.active {
					t.Fatalf("unexpected call: %v %v", userID, isActive)
				}
				return tt.repoErr
			}}
			err := NewAdminService(repo).UpdateUserStatus(ctx, tt.actor, tt.target, tt.active)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("got %v, want %v", err, tt.wantErr)
			}
			if called != tt.wantCalled {
				t.Fatalf("repository called = %v, want %v", called, tt.wantCalled)
			}
		})
	}
}

func TestAdminService_GetUsersList(t *testing.T) {
	var gotRole string
	var gotLimit, gotOffset int
	repo := &fakeAdmin{usersList: func(_ context.Context, role string, _ *bool, limit, offset int) ([]models.User, error) {
		gotRole, gotLimit, gotOffset = role, limit, offset
		return []models.User{{}}, nil
	}}
	users, err := NewAdminService(repo).GetUsersList(context.Background(), "seller", nil, 0, -4)
	if err != nil || len(users) != 1 {
		t.Fatalf("got %v %v", users, err)
	}
	if gotRole != "seller" || gotLimit != defaultPageLimit || gotOffset != 0 {
		t.Fatalf("repository got %q %d %d", gotRole, gotLimit, gotOffset)
	}
}

func TestAdminService_GetUsersListWithFilters(t *testing.T) {
	ctx := context.Background()

	tests := []struct {
		name        string
		limit       int
		offset      int
		total       int64
		wantLimit   int
		wantOffset  int
		wantHasMore bool
	}{
		{"more pages left", 10, 0, 25, 10, 0, true},
		{"last page", 10, 20, 25, 10, 20, false},
		{"exactly fills the last page", 10, 15, 25, 10, 15, false},
		{"defaults are applied", 0, -1, 500, defaultPageLimit, 0, true},
		{"limit is capped", 1000, 0, 50, maxPageLimit, 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var seen models.UsersListRequest
			repo := &fakeAdmin{usersFiltered: func(_ context.Context, req *models.UsersListRequest) ([]models.UserDetails, int64, error) {
				seen = *req
				return []models.UserDetails{{}}, tt.total, nil
			}}
			req := &models.UsersListRequest{Limit: tt.limit, Offset: tt.offset}
			resp, err := NewAdminService(repo).GetUsersListWithFilters(ctx, req)
			if err != nil {
				t.Fatalf("error: %v", err)
			}
			if seen.Limit != tt.wantLimit || seen.Offset != tt.wantOffset {
				t.Fatalf("repository got %d/%d", seen.Limit, seen.Offset)
			}
			if resp.Total != tt.total || resp.Limit != tt.wantLimit || resp.Offset != tt.wantOffset || resp.HasMore != tt.wantHasMore || len(resp.Users) != 1 {
				t.Fatalf("unexpected response: %+v", resp)
			}
			if req.Limit != tt.limit || req.Offset != tt.offset {
				t.Fatal("the caller's request must not be modified")
			}
		})
	}

	t.Run("repository error", func(t *testing.T) {
		repo := &fakeAdmin{usersFiltered: func(context.Context, *models.UsersListRequest) ([]models.UserDetails, int64, error) {
			return nil, 0, errBoom
		}}
		if _, err := NewAdminService(repo).GetUsersListWithFilters(ctx, &models.UsersListRequest{}); !errors.Is(err, errBoom) {
			t.Fatalf("got %v", err)
		}
	})
}

func TestAdminService_UpdateShop(t *testing.T) {
	ctx := context.Background()
	shopID := uuid.New()

	t.Run("trims the name and keeps the city untouched when nil", func(t *testing.T) {
		var gotName string
		var gotCity *string
		repo := &fakeAdmin{updateShop: func(_ context.Context, id uuid.UUID, name string, city *string) error {
			if id != shopID {
				t.Fatalf("shop id = %v", id)
			}
			gotName, gotCity = name, city
			return nil
		}}
		if err := NewAdminService(repo).UpdateShopName(ctx, shopID, "  Розы  "); err != nil {
			t.Fatalf("UpdateShopName: %v", err)
		}
		if gotName != "Розы" || gotCity != nil {
			t.Fatalf("got %q %v", gotName, gotCity)
		}
	})

	t.Run("normalizes the city", func(t *testing.T) {
		var gotCity *string
		repo := &fakeAdmin{updateShop: func(_ context.Context, _ uuid.UUID, _ string, city *string) error {
			gotCity = city
			return nil
		}}
		city := "  Санкт   Петербург "
		if err := NewAdminService(repo).UpdateShop(ctx, shopID, "Розы", &city); err != nil {
			t.Fatalf("UpdateShop: %v", err)
		}
		if gotCity == nil || *gotCity != "Санкт Петербург" {
			t.Fatalf("city = %v", gotCity)
		}
	})

	t.Run("an empty city clears it", func(t *testing.T) {
		var gotCity *string
		repo := &fakeAdmin{updateShop: func(_ context.Context, _ uuid.UUID, _ string, city *string) error {
			gotCity = city
			return nil
		}}
		empty := "   "
		if err := NewAdminService(repo).UpdateShop(ctx, shopID, "Розы", &empty); err != nil {
			t.Fatalf("UpdateShop: %v", err)
		}
		if gotCity == nil || *gotCity != "" {
			t.Fatalf("city = %v", gotCity)
		}
	})

	t.Run("invalid input is rejected before the repository", func(t *testing.T) {
		badCity := "Мин\x07ск"
		tooLongCity := strings.Repeat("я", maxCityLen+1)
		tests := []struct {
			name string
			shop string
			city *string
		}{
			{"empty name", "   ", nil},
			{"name too long", strings.Repeat("я", maxShopNameLen+1), nil},
			{"city with control characters", "Розы", &badCity},
			{"city too long", "Розы", &tooLongCity},
		}
		for _, tt := range tests {
			called := false
			repo := &fakeAdmin{updateShop: func(context.Context, uuid.UUID, string, *string) error { called = true; return nil }}
			err := NewAdminService(repo).UpdateShop(ctx, shopID, tt.shop, tt.city)
			if !errors.Is(err, ErrInvalidInput) || called {
				t.Fatalf("%s: err = %v, repository called = %v", tt.name, err, called)
			}
		}
	})

	t.Run("repository error", func(t *testing.T) {
		repo := &fakeAdmin{updateShop: func(context.Context, uuid.UUID, string, *string) error { return errBoom }}
		if err := NewAdminService(repo).UpdateShopName(ctx, shopID, "Розы"); !errors.Is(err, errBoom) {
			t.Fatalf("got %v", err)
		}
	})
}

func TestAdminService_RequestShopVerification(t *testing.T) {
	ctx := context.Background()
	sellerID, shopID := uuid.New(), uuid.New()

	t.Run("sends the seller's shop to verification", func(t *testing.T) {
		var requested uuid.UUID
		repo := &fakeAdmin{
			shopIDBySeller: func(_ context.Context, id uuid.UUID) (uuid.UUID, error) {
				if id != sellerID {
					t.Fatalf("seller id = %v", id)
				}
				return shopID, nil
			},
			requestVerify: func(_ context.Context, id uuid.UUID) error { requested = id; return nil },
		}
		if err := NewAdminService(repo).RequestShopVerification(ctx, sellerID); err != nil || requested != shopID {
			t.Fatalf("got %v, requested %v", err, requested)
		}
	})

	t.Run("seller without a shop", func(t *testing.T) {
		repo := &fakeAdmin{shopIDBySeller: func(context.Context, uuid.UUID) (uuid.UUID, error) { return uuid.Nil, ErrShopNotFound }}
		if err := NewAdminService(repo).RequestShopVerification(ctx, sellerID); !errors.Is(err, ErrShopNotFound) {
			t.Fatalf("got %v", err)
		}
	})

	t.Run("request failure", func(t *testing.T) {
		repo := &fakeAdmin{requestVerify: func(context.Context, uuid.UUID) error { return errBoom }}
		if err := NewAdminService(repo).RequestShopVerification(ctx, sellerID); !errors.Is(err, errBoom) {
			t.Fatalf("got %v", err)
		}
	})
}
