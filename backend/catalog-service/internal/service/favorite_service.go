package service

import (
	"context"

	"github.com/google/uuid"

	"github.com/Mushka-pushka/flower-marketplace/backend/catalog-service/internal/models"
	"github.com/Mushka-pushka/flower-marketplace/backend/catalog-service/internal/repository"
)

// FavoriteService implements favorite products of a user.
type FavoriteService struct {
	favorites *repository.FavoriteRepository
}

// NewFavoriteService creates a new FavoriteService.
func NewFavoriteService(favorites *repository.FavoriteRepository) *FavoriteService {
	return &FavoriteService{favorites: favorites}
}

// Add marks a product as favorite. It is idempotent.
func (s *FavoriteService) Add(ctx context.Context, userID, productID uuid.UUID) error {
	return s.favorites.AddFavorite(ctx, userID, productID)
}

// List returns the user's favorite products.
func (s *FavoriteService) List(ctx context.Context, userID uuid.UUID) ([]models.FavoriteWithProduct, error) {
	return s.favorites.GetFavoritesByUserID(ctx, userID)
}

// Remove removes a product from favorites. It is idempotent.
func (s *FavoriteService) Remove(ctx context.Context, userID, productID uuid.UUID) error {
	return s.favorites.RemoveFavorite(ctx, userID, productID)
}

// Status tells whether the product is in the user's favorites.
func (s *FavoriteService) Status(ctx context.Context, userID, productID uuid.UUID) (*models.FavoriteStatus, error) {
	isFavorite, err := s.favorites.IsFavorite(ctx, userID, productID)
	if err != nil {
		return nil, err
	}
	return &models.FavoriteStatus{IsFavorite: isFavorite}, nil
}
