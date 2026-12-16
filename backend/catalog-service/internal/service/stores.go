package service

import (
	"context"
	"mime/multipart"
	"time"

	"github.com/google/uuid"

	"github.com/Mushka-pushka/flower-marketplace/backend/catalog-service/internal/models"
	"github.com/Mushka-pushka/flower-marketplace/backend/catalog-service/internal/repository"
	"github.com/Mushka-pushka/flower-marketplace/backend/catalog-service/internal/storage"
)

// CartStore is the cart storage the cart service depends on.
type CartStore interface {
	AddToCart(ctx context.Context, userID, productID uuid.UUID, quantity, maxQuantity int) error
	GetCartByUserID(ctx context.Context, userID uuid.UUID) ([]models.CartItemWithProduct, error)
	UpdateCartItemQuantity(ctx context.Context, userID, productID uuid.UUID, quantity int) error
	RemoveFromCart(ctx context.Context, userID, productID uuid.UUID) error
}

// FavoriteStore is the favorites storage.
type FavoriteStore interface {
	AddFavorite(ctx context.Context, userID, productID uuid.UUID) error
	GetFavoritesByUserID(ctx context.Context, userID uuid.UUID) ([]models.FavoriteWithProduct, error)
	RemoveFavorite(ctx context.Context, userID, productID uuid.UUID) error
	IsFavorite(ctx context.Context, userID, productID uuid.UUID) (bool, error)
}

// AddressStore is the delivery address storage.
type AddressStore interface {
	CreateAddress(ctx context.Context, a *models.DeliveryAddress) error
	GetAddressesByUserID(ctx context.Context, userID uuid.UUID) ([]models.DeliveryAddress, error)
	GetAddressByID(ctx context.Context, userID, id uuid.UUID) (*models.DeliveryAddress, error)
	UpdateAddress(ctx context.Context, a *models.DeliveryAddress) error
	DeleteAddress(ctx context.Context, userID, id uuid.UUID) error
	SetDefaultAddress(ctx context.Context, userID, id uuid.UUID) error
}

// ProductStore is the product storage used by the product, review and search services.
type ProductStore interface {
	GetShopIDBySellerID(ctx context.Context, sellerID uuid.UUID) (uuid.UUID, error)
	CreateProduct(ctx context.Context, product *models.Product, images []models.ProductImage) error
	GetProductByID(ctx context.Context, id uuid.UUID) (*models.Product, error)
	GetPublicProductByID(ctx context.Context, id uuid.UUID) (*models.Product, error)
	GetPublicProductBySlug(ctx context.Context, slug string) (*models.Product, error)
	GetProductsByShopID(ctx context.Context, shopID uuid.UUID) ([]models.Product, error)
	UpdateProduct(ctx context.Context, product *models.Product) error
	DeleteProduct(ctx context.Context, id uuid.UUID) error
	IncrementViews(ctx context.Context, id uuid.UUID) error
	ReplaceProductImages(ctx context.Context, productID uuid.UUID, images []models.ProductImage) error
	RecalculateRating(ctx context.Context, productID uuid.UUID) error
	ReserveStock(ctx context.Context, items []models.StockItem) ([]models.ReservedItem, error)
	RestoreStock(ctx context.Context, items []models.StockItem) error
	SearchProducts(ctx context.Context, req *models.SearchRequest) ([]models.Product, int64, error)
	GetVisibleProductsByIDs(ctx context.Context, ids []uuid.UUID) ([]models.Product, error)
	ListCities(ctx context.Context) ([]models.City, error)
}

// CategoryStore is the category storage.
type CategoryStore interface {
	List(ctx context.Context, withCount bool) ([]models.CategoryWithCount, error)
	GetByID(ctx context.Context, id uuid.UUID) (*models.Category, error)
	Exists(ctx context.Context, id uuid.UUID) (bool, error)
	Create(ctx context.Context, c *models.Category) error
	Update(ctx context.Context, c *models.Category) error
	Delete(ctx context.Context, id uuid.UUID) error
}

// ReviewStore is the review storage.
type ReviewStore interface {
	CreateReview(ctx context.Context, review *models.Review) error
	GetReviewsByProductID(ctx context.Context, productID uuid.UUID, limit, offset int) ([]models.ReviewWithUser, error)
	GetReviewsByUserID(ctx context.Context, userID uuid.UUID) ([]models.ReviewWithUser, error)
	GetReviewsByShopID(ctx context.Context, shopID uuid.UUID, limit, offset int) ([]models.ReviewWithUser, int64, error)
	GetReviewWithDetails(ctx context.Context, id uuid.UUID) (*models.ReviewWithUser, error)
	UpdateReview(ctx context.Context, id, userID uuid.UUID, rating int, comment string) (uuid.UUID, error)
	DeleteReview(ctx context.Context, id, userID uuid.UUID) (uuid.UUID, error)
	SetReply(ctx context.Context, reviewID, shopID uuid.UUID, text string) error
	DeleteReply(ctx context.Context, reviewID, shopID uuid.UUID) error
	FindPurchaseOrder(ctx context.Context, userID, productID uuid.UUID, orderID *uuid.UUID, statuses []string) (uuid.UUID, error)
}

// AutocompleteStore provides search suggestions.
type AutocompleteStore interface {
	GetSuggestions(ctx context.Context, query string, limit int) ([]models.AutocompleteSuggestion, error)
}

// ImageStore saves and removes product photos.
type ImageStore interface {
	Save(productID uuid.UUID, files []*multipart.FileHeader, now time.Time) ([]models.ProductImage, error)
	Remove(urls ...string)
}

// resultCache is the search result cache; SearchCache implements it.
type resultCache interface {
	Key(ctx context.Context, req *models.SearchRequest) (string, bool)
	Get(ctx context.Context, key string) (*models.SearchResponse, bool)
	Set(ctx context.Context, key string, resp *models.SearchResponse)
	Invalidate(ctx context.Context)
}

var (
	_ CartStore         = (*repository.CartRepository)(nil)
	_ FavoriteStore     = (*repository.FavoriteRepository)(nil)
	_ AddressStore      = (*repository.AddressRepository)(nil)
	_ ProductStore      = (*repository.ProductRepository)(nil)
	_ CategoryStore     = (*repository.CategoryRepository)(nil)
	_ ReviewStore       = (*repository.ReviewRepository)(nil)
	_ AutocompleteStore = (*repository.AutocompleteRepository)(nil)
	_ ImageStore        = (*storage.ImageStorage)(nil)
	_ resultCache       = (*SearchCache)(nil)
)
