package service

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/Mushka-pushka/flower-marketplace/backend/auth-service/internal/models"
	"github.com/Mushka-pushka/flower-marketplace/backend/auth-service/internal/repository"
)

// UserStore is the user persistence the auth service depends on.
type UserStore interface {
	Create(ctx context.Context, user *models.User) error
	CreateSellerWithShop(ctx context.Context, user *models.User, shopName, city string) (uuid.UUID, error)
	GetByEmail(ctx context.Context, email string) (*models.User, error)
	GetByID(ctx context.Context, id uuid.UUID) (*models.User, error)
	UpdateProfile(ctx context.Context, user *models.User) error
	UpdatePassword(ctx context.Context, userID uuid.UUID, passwordHash string) error
	UpdateAvatar(ctx context.Context, userID uuid.UUID, avatarURL *string) error
}

// RefreshTokenStore is the refresh token persistence the auth service depends on.
type RefreshTokenStore interface {
	Create(ctx context.Context, id, userID, familyID uuid.UUID, expiresAt time.Time) error
	Get(ctx context.Context, id uuid.UUID) (*repository.RefreshToken, error)
	MarkUsed(ctx context.Context, id uuid.UUID) (bool, error)
	RevokeFamily(ctx context.Context, familyID uuid.UUID) error
	RevokeAllForUser(ctx context.Context, userID uuid.UUID) error
	DeleteExpiredForUser(ctx context.Context, userID uuid.UUID) error
}

// AdminStore is the persistence the admin service depends on.
type AdminStore interface {
	GetSellersWithShops(ctx context.Context, verified *bool) ([]models.SellerWithUser, error)
	VerifyShop(ctx context.Context, shopID uuid.UUID, verified bool) error
	RequestShopVerification(ctx context.Context, shopID uuid.UUID) error
	UpdateUserStatus(ctx context.Context, userID uuid.UUID, isActive bool) error
	GetUsersList(ctx context.Context, role string, isActive *bool, limit, offset int) ([]models.User, error)
	GetUsersListWithFilters(ctx context.Context, req *models.UsersListRequest) ([]models.UserDetails, int64, error)
	GetUserByIDForAdmin(ctx context.Context, userID uuid.UUID) (*models.UserDetails, error)
	GetShopByID(ctx context.Context, shopID uuid.UUID) (*models.Shop, error)
	UpdateShopDetails(ctx context.Context, shopID uuid.UUID, name string, city *string) error
	GetShopIDBySellerID(ctx context.Context, sellerID uuid.UUID) (uuid.UUID, error)
}

// AdminStatsStore is the statistics persistence the admin stats service depends on.
type AdminStatsStore interface {
	GetUserStats(ctx context.Context) (int64, map[string]int64, error)
	GetShopStats(ctx context.Context) (total, verified int64, err error)
	GetOrderStats(ctx context.Context) (total int64, byStatus map[string]int64, revenue, platformRevenue float64, err error)
	GetProductStats(ctx context.Context) (total, active int64, err error)
	GetCategoryStats(ctx context.Context) (total int64, err error)
	GetDailyStats(ctx context.Context, days int) ([]models.DailyStat, error)
}

var (
	_ UserStore         = (*repository.UserRepository)(nil)
	_ RefreshTokenStore = (*repository.RefreshTokenRepository)(nil)
	_ AdminStore        = (*repository.AdminRepository)(nil)
	_ AdminStatsStore   = (*repository.AdminStatsRepository)(nil)
)
