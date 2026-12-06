package service

import (
	"context"

	"github.com/google/uuid"

	"github.com/Mushka-pushka/flower-marketplace/backend/catalog-service/internal/models"
	"github.com/Mushka-pushka/flower-marketplace/backend/catalog-service/internal/repository"
)

const maxCartQuantity = 99

// CartService implements shopping cart operations of a user.
type CartService struct {
	cart *repository.CartRepository
}

// NewCartService creates a new CartService.
func NewCartService(cart *repository.CartRepository) *CartService {
	return &CartService{cart: cart}
}

// AddItem adds a product to the cart or increases its quantity.
func (s *CartService) AddItem(ctx context.Context, userID uuid.UUID, req *models.AddToCartRequest) error {
	if req.ProductID == uuid.Nil {
		return invalidInput("product_id is required")
	}
	if err := validateQuantity(req.Quantity); err != nil {
		return err
	}
	return s.cart.AddToCart(ctx, userID, req.ProductID, req.Quantity, maxCartQuantity)
}

// GetCart returns the user's cart.
func (s *CartService) GetCart(ctx context.Context, userID uuid.UUID) ([]models.CartItemWithProduct, error) {
	return s.cart.GetCartByUserID(ctx, userID)
}

// SetQuantity sets the quantity of a product in the cart.
func (s *CartService) SetQuantity(ctx context.Context, userID, productID uuid.UUID, quantity int) error {
	if err := validateQuantity(quantity); err != nil {
		return err
	}
	return s.cart.UpdateCartItemQuantity(ctx, userID, productID, quantity)
}

// RemoveItem removes a product from the cart.
func (s *CartService) RemoveItem(ctx context.Context, userID, productID uuid.UUID) error {
	return s.cart.RemoveFromCart(ctx, userID, productID)
}

func validateQuantity(quantity int) error {
	if quantity < 1 || quantity > maxCartQuantity {
		return invalidInput("quantity must be between 1 and 99")
	}
	return nil
}
