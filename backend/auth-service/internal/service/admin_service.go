package service

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/Mushka-pushka/flower-marketplace/backend/auth-service/internal/models"
	"github.com/Mushka-pushka/flower-marketplace/backend/auth-service/internal/repository"
)

const (
	defaultPageLimit = 20
	maxPageLimit     = 100
	maxShopNameLen   = 100
)

// AdminService implements administrative operations and seller shop management.
type AdminService struct {
	adminRepo *repository.AdminRepository
}

// NewAdminService creates a new AdminService.
func NewAdminService(adminRepo *repository.AdminRepository) *AdminService {
	return &AdminService{adminRepo: adminRepo}
}

// GetSellers returns sellers with their shops; verified filters by verification status when not nil.
func (s *AdminService) GetSellers(ctx context.Context, verified *bool) ([]models.SellerWithUser, error) {
	return s.adminRepo.GetSellersWithShops(ctx, verified)
}

// VerifySeller approves or rejects a shop.
func (s *AdminService) VerifySeller(ctx context.Context, shopID uuid.UUID, verify bool) error {
	return s.adminRepo.VerifyShop(ctx, shopID, verify)
}

// UpdateUserStatus blocks or unblocks a user. Administrators cannot block themselves.
func (s *AdminService) UpdateUserStatus(ctx context.Context, actorID, userID uuid.UUID, isActive bool) error {
	if !isActive && actorID == userID {
		return ErrSelfDeactivation
	}
	return s.adminRepo.UpdateUserStatus(ctx, userID, isActive)
}

// GetUsersList returns a page of users filtered by role and activity.
func (s *AdminService) GetUsersList(ctx context.Context, role string, isActive *bool, limit, offset int) ([]models.User, error) {
	limit, offset = normalizePage(limit, offset)
	return s.adminRepo.GetUsersList(ctx, role, isActive, limit, offset)
}

// GetUsersListWithFilters returns a page of users with search and total count.
func (s *AdminService) GetUsersListWithFilters(ctx context.Context, req *models.UsersListRequest) (*models.UsersListResponse, error) {
	normalized := *req
	normalized.Limit, normalized.Offset = normalizePage(req.Limit, req.Offset)

	users, total, err := s.adminRepo.GetUsersListWithFilters(ctx, &normalized)
	if err != nil {
		return nil, err
	}

	return &models.UsersListResponse{
		Users:   users,
		Total:   total,
		Limit:   normalized.Limit,
		Offset:  normalized.Offset,
		HasMore: int64(normalized.Offset+normalized.Limit) < total,
	}, nil
}

// GetUserByIDForAdmin returns detailed information about a user.
func (s *AdminService) GetUserByIDForAdmin(ctx context.Context, userID uuid.UUID) (*models.UserDetails, error) {
	return s.adminRepo.GetUserByIDForAdmin(ctx, userID)
}

// GetShopByID returns a shop by its ID.
func (s *AdminService) GetShopByID(ctx context.Context, shopID uuid.UUID) (*models.Shop, error) {
	return s.adminRepo.GetShopByID(ctx, shopID)
}

// UpdateShopName renames a shop.
func (s *AdminService) UpdateShopName(ctx context.Context, shopID uuid.UUID, name string) error {
	return s.UpdateShop(ctx, shopID, name, nil)
}

// UpdateShop renames a shop and, when city is given, changes its city. An empty city clears it.
func (s *AdminService) UpdateShop(ctx context.Context, shopID uuid.UUID, name string, city *string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return invalidInput("shop name is required")
	}
	if utf8.RuneCountInString(name) > maxShopNameLen {
		return invalidInput(fmt.Sprintf("shop name must be at most %d characters", maxShopNameLen))
	}
	var normalized *string
	if city != nil {
		c, err := normalizeCity(*city)
		if err != nil {
			return err
		}
		normalized = &c
	}
	return s.adminRepo.UpdateShopDetails(ctx, shopID, name, normalized)
}

// GetShopIDBySellerID returns the ID of the seller's shop.
func (s *AdminService) GetShopIDBySellerID(ctx context.Context, sellerID uuid.UUID) (uuid.UUID, error) {
	return s.adminRepo.GetShopIDBySellerID(ctx, sellerID)
}

// RequestShopVerification sends the seller's shop to verification.
func (s *AdminService) RequestShopVerification(ctx context.Context, sellerID uuid.UUID) error {
	shopID, err := s.adminRepo.GetShopIDBySellerID(ctx, sellerID)
	if err != nil {
		return err
	}
	return s.adminRepo.RequestShopVerification(ctx, shopID)
}

// normalizePage applies default and maximum values to pagination parameters.
func normalizePage(limit, offset int) (int, int) {
	if limit <= 0 {
		limit = defaultPageLimit
	}
	if limit > maxPageLimit {
		limit = maxPageLimit
	}
	if offset < 0 {
		offset = 0
	}
	return limit, offset
}
