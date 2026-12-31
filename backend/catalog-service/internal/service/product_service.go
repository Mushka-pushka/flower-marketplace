package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"mime/multipart"
	"time"

	"github.com/google/uuid"

	"github.com/Mushka-pushka/flower-marketplace/backend/catalog-service/internal/models"
	"github.com/Mushka-pushka/flower-marketplace/backend/catalog-service/internal/repository"
	"github.com/Mushka-pushka/flower-marketplace/backend/catalog-service/internal/storage"
)

const (
	maxProductNameLength = 150
	maxDescriptionLength = 5000
	maxUnitLength        = 20
	maxPackagingLength   = 100
	defaultUnit          = "шт"
	slugAttempts         = 3
	maxStockItems        = 100
)

// ProductService implements product management for sellers and the public storefront.
type ProductService struct {
	products   ProductStore
	categories CategoryStore
	images     ImageStore
	cache      resultCache
}

// NewProductService creates a new ProductService.
func NewProductService(
	products ProductStore,
	categories CategoryStore,
	images ImageStore,
	cache resultCache,
) *ProductService {
	return &ProductService{products: products, categories: categories, images: images, cache: cache}
}

// CreateProduct creates a product in the seller's shop together with its photos.
func (s *ProductService) CreateProduct(ctx context.Context, sellerID uuid.UUID, req *models.CreateProductRequest, files []*multipart.FileHeader) (*models.Product, error) {
	shopID, err := s.products.GetShopIDBySellerID(ctx, sellerID)
	if err != nil {
		return nil, err
	}

	name, err := requireText("name", req.Name, maxProductNameLength)
	if err != nil {
		return nil, err
	}
	description, err := limitText("description", req.Description, maxDescriptionLength)
	if err != nil {
		return nil, err
	}
	if req.Price <= 0 {
		return nil, invalidInput("price must be greater than zero")
	}
	if req.OldPrice != nil && *req.OldPrice <= 0 {
		return nil, invalidInput("old_price must be greater than zero")
	}
	if req.Stock < 0 {
		return nil, invalidInput("stock cannot be negative")
	}
	unit, err := limitText("unit", req.Unit, maxUnitLength)
	if err != nil {
		return nil, err
	}
	if unit == "" {
		unit = defaultUnit
	}
	packaging, err := limitText("packaging", req.Packaging, maxPackagingLength)
	if err != nil {
		return nil, err
	}
	tags, err := normalizeTags(req.Tags)
	if err != nil {
		return nil, err
	}
	if err := s.ensureCategory(ctx, req.CategoryID); err != nil {
		return nil, err
	}

	now := time.Now()
	product := &models.Product{
		ID:          uuid.New(),
		ShopID:      shopID,
		CategoryID:  req.CategoryID,
		Name:        name,
		Description: description,
		Price:       req.Price,
		OldPrice:    req.OldPrice,
		Stock:       req.Stock,
		Unit:        unit,
		Packaging:   packaging,
		Tags:        tags,
		IsActive:    true,
		IsFeatured:  req.IsFeatured,
		CreatedAt:   now,
		UpdatedAt:   now,
	}

	images, err := s.images.Save(product.ID, files, now)
	if err != nil {
		return nil, mapStorageError(err)
	}

	baseSlug := generateSlug(name)
	if baseSlug == "" {
		baseSlug = "product"
	}
	for attempt := 0; attempt < slugAttempts; attempt++ {
		product.Slug = baseSlug
		if attempt > 0 {
			product.Slug = baseSlug + "-" + uuid.NewString()[:8]
		}
		err = s.products.CreateProduct(ctx, product, images)
		if !errors.Is(err, repository.ErrSlugExists) {
			break
		}
	}
	if err != nil {
		s.images.Remove(imageURLs(images)...)
		return nil, err
	}

	s.cache.Invalidate(ctx)
	return s.products.GetProductByID(ctx, product.ID)
}

// UpdateProduct partially updates a product of the seller's shop.
// The slug is intentionally kept stable so existing links keep working.
func (s *ProductService) UpdateProduct(ctx context.Context, sellerID, productID uuid.UUID, req *models.UpdateProductRequest) (*models.Product, error) {
	product, err := s.ownedProduct(ctx, sellerID, productID)
	if err != nil {
		return nil, err
	}

	if req.Name != nil {
		if product.Name, err = requireText("name", *req.Name, maxProductNameLength); err != nil {
			return nil, err
		}
	}
	if req.Description != nil {
		if product.Description, err = limitText("description", *req.Description, maxDescriptionLength); err != nil {
			return nil, err
		}
	}
	if req.Price != nil {
		if *req.Price <= 0 {
			return nil, invalidInput("price must be greater than zero")
		}
		product.Price = *req.Price
	}
	switch {
	case req.ClearOldPrice && req.OldPrice != nil:
		return nil, invalidInput("old_price and clear_old_price are mutually exclusive")
	case req.ClearOldPrice:
		product.OldPrice = nil
	case req.OldPrice != nil:
		if *req.OldPrice <= 0 {
			return nil, invalidInput("old_price must be greater than zero")
		}
		product.OldPrice = req.OldPrice
	}
	if req.Stock != nil {
		if *req.Stock < 0 {
			return nil, invalidInput("stock cannot be negative")
		}
		product.Stock = *req.Stock
	}
	if req.Unit != nil {
		if product.Unit, err = requireText("unit", *req.Unit, maxUnitLength); err != nil {
			return nil, err
		}
	}
	if req.Packaging != nil {
		if product.Packaging, err = limitText("packaging", *req.Packaging, maxPackagingLength); err != nil {
			return nil, err
		}
	}
	if req.Tags != nil {
		if product.Tags, err = normalizeTags(req.Tags); err != nil {
			return nil, err
		}
	}
	if req.IsActive != nil {
		product.IsActive = *req.IsActive
	}
	if req.IsFeatured != nil {
		product.IsFeatured = *req.IsFeatured
	}
	if req.CategoryID != nil {
		if err := s.ensureCategory(ctx, *req.CategoryID); err != nil {
			return nil, err
		}
		product.CategoryID = *req.CategoryID
	}
	product.UpdatedAt = time.Now()

	if err := s.products.UpdateProduct(ctx, product); err != nil {
		return nil, err
	}
	s.cache.Invalidate(ctx)
	return s.products.GetProductByID(ctx, productID)
}

// ReplaceImages replaces all photos of a product of the seller's shop.
func (s *ProductService) ReplaceImages(ctx context.Context, sellerID, productID uuid.UUID, files []*multipart.FileHeader) (*models.Product, error) {
	product, err := s.ownedProduct(ctx, sellerID, productID)
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, invalidInput("at least one image is required")
	}

	images, err := s.images.Save(productID, files, time.Now())
	if err != nil {
		return nil, mapStorageError(err)
	}
	if err := s.products.ReplaceProductImages(ctx, productID, images); err != nil {
		s.images.Remove(imageURLs(images)...)
		return nil, err
	}

	s.images.Remove(product.Images...)
	s.cache.Invalidate(ctx)
	return s.products.GetProductByID(ctx, productID)
}

// DeleteProduct hides a product of the seller's shop (soft delete).
func (s *ProductService) DeleteProduct(ctx context.Context, sellerID, productID uuid.UUID) error {
	if _, err := s.ownedProduct(ctx, sellerID, productID); err != nil {
		return err
	}
	if err := s.products.DeleteProduct(ctx, productID); err != nil {
		return err
	}
	s.cache.Invalidate(ctx)
	return nil
}

// GetSellerProducts returns all products of the seller's shop, including inactive ones.
func (s *ProductService) GetSellerProducts(ctx context.Context, sellerID uuid.UUID) ([]models.Product, error) {
	shopID, err := s.products.GetShopIDBySellerID(ctx, sellerID)
	if err != nil {
		return nil, err
	}
	return s.products.GetProductsByShopID(ctx, shopID)
}

// GetPublicProduct returns a storefront-visible product and counts the view.
func (s *ProductService) GetPublicProduct(ctx context.Context, id uuid.UUID) (*models.Product, error) {
	product, err := s.products.GetPublicProductByID(ctx, id)
	if err != nil {
		return nil, err
	}
	s.trackView(ctx, product.ID)
	return product, nil
}

// GetPublicProductBySlug returns a storefront-visible product by slug and counts the view.
func (s *ProductService) GetPublicProductBySlug(ctx context.Context, slug string) (*models.Product, error) {
	slug, err := requireText("slug", slug, maxSlugLen+10)
	if err != nil {
		return nil, err
	}
	product, err := s.products.GetPublicProductBySlug(ctx, slug)
	if err != nil {
		return nil, err
	}
	s.trackView(ctx, product.ID)
	return product, nil
}

// ReserveStock atomically takes the quantities from stock and returns the reserved lines
// with their current prices. It is used by the order service.
func (s *ProductService) ReserveStock(ctx context.Context, items []models.StockItem) ([]models.ReservedItem, error) {
	if err := validateStockItems(items); err != nil {
		return nil, err
	}
	reserved, err := s.products.ReserveStock(ctx, items)
	if err != nil {
		return nil, err
	}
	s.cache.Invalidate(ctx)
	return reserved, nil
}

// RestoreStock returns reserved quantities to stock after a failed or cancelled order.
func (s *ProductService) RestoreStock(ctx context.Context, items []models.StockItem) error {
	if err := validateStockItems(items); err != nil {
		return err
	}
	if err := s.products.RestoreStock(ctx, items); err != nil {
		return err
	}
	s.cache.Invalidate(ctx)
	return nil
}

func validateStockItems(items []models.StockItem) error {
	if len(items) == 0 {
		return invalidInput("items are required")
	}
	if len(items) > maxStockItems {
		return invalidInput(fmt.Sprintf("at most %d items are allowed", maxStockItems))
	}
	seen := make(map[uuid.UUID]struct{}, len(items))
	for _, item := range items {
		if item.ProductID == uuid.Nil || item.Quantity <= 0 {
			return invalidInput("every item needs a product_id and a positive quantity")
		}
		if _, duplicate := seen[item.ProductID]; duplicate {
			return invalidInput("duplicate product_id " + item.ProductID.String())
		}
		seen[item.ProductID] = struct{}{}
	}
	return nil
}

// ownedProduct returns the product only if it belongs to the seller's shop.
// Other sellers' products are reported as not found.
func (s *ProductService) ownedProduct(ctx context.Context, sellerID, productID uuid.UUID) (*models.Product, error) {
	shopID, err := s.products.GetShopIDBySellerID(ctx, sellerID)
	if err != nil {
		return nil, err
	}
	product, err := s.products.GetProductByID(ctx, productID)
	if err != nil {
		return nil, err
	}
	if product.ShopID != shopID {
		return nil, ErrProductNotFound
	}
	return product, nil
}

func (s *ProductService) ensureCategory(ctx context.Context, id uuid.UUID) error {
	if id == uuid.Nil {
		return invalidInput("category_id is required")
	}
	exists, err := s.categories.Exists(ctx, id)
	if err != nil {
		return fmt.Errorf("check category: %w", err)
	}
	if !exists {
		return invalidInput("category does not exist")
	}
	return nil
}

// trackView increments the view counter without delaying the response.
func (s *ProductService) trackView(ctx context.Context, id uuid.UUID) {
	background := context.WithoutCancel(ctx)
	go func() {
		ctx, cancel := context.WithTimeout(background, 3*time.Second)
		defer cancel()
		if err := s.products.IncrementViews(ctx, id); err != nil {
			slog.Warn("failed to increment views", "product_id", id, "error", err)
		}
	}()
}

func mapStorageError(err error) error {
	if errors.Is(err, storage.ErrUnsupportedImage) ||
		errors.Is(err, storage.ErrTooManyImages) ||
		errors.Is(err, storage.ErrImageTooLarge) {
		return invalidInput(err.Error())
	}
	return fmt.Errorf("save images: %w", err)
}

func imageURLs(images []models.ProductImage) []string {
	urls := make([]string, len(images))
	for i, img := range images {
		urls[i] = img.ImageURL
	}
	return urls
}
