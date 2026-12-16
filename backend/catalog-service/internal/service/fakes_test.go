package service

import (
	"context"
	"mime/multipart"
	"time"

	"github.com/google/uuid"

	"github.com/Mushka-pushka/flower-marketplace/backend/catalog-service/internal/models"
	"github.com/Mushka-pushka/flower-marketplace/backend/catalog-service/internal/repository"
)

func strPtr(s string) *string        { return &s }
func f64Ptr(v float64) *float64      { return &v }
func intPtr(v int) *int              { return &v }
func boolPtr(v bool) *bool           { return &v }
func uuidPtr(v uuid.UUID) *uuid.UUID { return &v }

// fakeProducts is a hand-written ProductStore. When a function field is nil it falls back to
// the shop and product fixtures.
type fakeProducts struct {
	shop    uuid.UUID
	product *models.Product

	shopID        func(ctx context.Context, sellerID uuid.UUID) (uuid.UUID, error)
	create        func(ctx context.Context, p *models.Product, images []models.ProductImage) error
	getByID       func(ctx context.Context, id uuid.UUID) (*models.Product, error)
	getPublic     func(ctx context.Context, id uuid.UUID) (*models.Product, error)
	getBySlug     func(ctx context.Context, slug string) (*models.Product, error)
	byShop        func(ctx context.Context, shopID uuid.UUID) ([]models.Product, error)
	update        func(ctx context.Context, p *models.Product) error
	del           func(ctx context.Context, id uuid.UUID) error
	views         func(ctx context.Context, id uuid.UUID) error
	replaceImages func(ctx context.Context, id uuid.UUID, images []models.ProductImage) error
	recalc        func(ctx context.Context, id uuid.UUID) error
	reserve       func(ctx context.Context, items []models.StockItem) ([]models.ReservedItem, error)
	restore       func(ctx context.Context, items []models.StockItem) error
	search        func(ctx context.Context, req *models.SearchRequest) ([]models.Product, int64, error)
	visible       func(ctx context.Context, ids []uuid.UUID) ([]models.Product, error)
	cities        func(ctx context.Context) ([]models.City, error)

	created      []*models.Product
	updated      []*models.Product
	recalculated []uuid.UUID
	replaced     [][]models.ProductImage
}

func (f *fakeProducts) fixture() (*models.Product, error) {
	if f.product == nil {
		return nil, repository.ErrProductNotFound
	}
	return f.product, nil
}

func (f *fakeProducts) GetShopIDBySellerID(ctx context.Context, id uuid.UUID) (uuid.UUID, error) {
	if f.shopID != nil {
		return f.shopID(ctx, id)
	}
	return f.shop, nil
}

func (f *fakeProducts) CreateProduct(ctx context.Context, p *models.Product, images []models.ProductImage) error {
	copied := *p
	f.created = append(f.created, &copied)
	if f.create != nil {
		return f.create(ctx, p, images)
	}
	return nil
}

func (f *fakeProducts) GetProductByID(ctx context.Context, id uuid.UUID) (*models.Product, error) {
	if f.getByID != nil {
		return f.getByID(ctx, id)
	}
	return f.fixture()
}

func (f *fakeProducts) GetPublicProductByID(ctx context.Context, id uuid.UUID) (*models.Product, error) {
	if f.getPublic != nil {
		return f.getPublic(ctx, id)
	}
	return f.fixture()
}

func (f *fakeProducts) GetPublicProductBySlug(ctx context.Context, slug string) (*models.Product, error) {
	if f.getBySlug != nil {
		return f.getBySlug(ctx, slug)
	}
	return f.fixture()
}

func (f *fakeProducts) GetProductsByShopID(ctx context.Context, shopID uuid.UUID) ([]models.Product, error) {
	if f.byShop != nil {
		return f.byShop(ctx, shopID)
	}
	return []models.Product{{}}, nil
}

func (f *fakeProducts) UpdateProduct(ctx context.Context, p *models.Product) error {
	f.updated = append(f.updated, p)
	if f.update != nil {
		return f.update(ctx, p)
	}
	return nil
}

func (f *fakeProducts) DeleteProduct(ctx context.Context, id uuid.UUID) error {
	if f.del != nil {
		return f.del(ctx, id)
	}
	return nil
}

func (f *fakeProducts) IncrementViews(ctx context.Context, id uuid.UUID) error {
	if f.views != nil {
		return f.views(ctx, id)
	}
	return nil
}

func (f *fakeProducts) ReplaceProductImages(ctx context.Context, id uuid.UUID, images []models.ProductImage) error {
	f.replaced = append(f.replaced, images)
	if f.replaceImages != nil {
		return f.replaceImages(ctx, id, images)
	}
	return nil
}

func (f *fakeProducts) RecalculateRating(ctx context.Context, id uuid.UUID) error {
	f.recalculated = append(f.recalculated, id)
	if f.recalc != nil {
		return f.recalc(ctx, id)
	}
	return nil
}

func (f *fakeProducts) ReserveStock(ctx context.Context, items []models.StockItem) ([]models.ReservedItem, error) {
	if f.reserve != nil {
		return f.reserve(ctx, items)
	}
	return []models.ReservedItem{{}}, nil
}

func (f *fakeProducts) RestoreStock(ctx context.Context, items []models.StockItem) error {
	if f.restore != nil {
		return f.restore(ctx, items)
	}
	return nil
}

func (f *fakeProducts) SearchProducts(ctx context.Context, req *models.SearchRequest) ([]models.Product, int64, error) {
	if f.search != nil {
		return f.search(ctx, req)
	}
	return []models.Product{{Name: "from database"}}, 1, nil
}

func (f *fakeProducts) GetVisibleProductsByIDs(ctx context.Context, ids []uuid.UUID) ([]models.Product, error) {
	if f.visible != nil {
		return f.visible(ctx, ids)
	}
	return []models.Product{{Name: "from index"}}, nil
}

func (f *fakeProducts) ListCities(ctx context.Context) ([]models.City, error) {
	if f.cities != nil {
		return f.cities(ctx)
	}
	return []models.City{{}}, nil
}

// fakeCategories is a hand-written CategoryStore.
type fakeCategories struct {
	list    func(ctx context.Context, withCount bool) ([]models.CategoryWithCount, error)
	getByID func(ctx context.Context, id uuid.UUID) (*models.Category, error)
	exists  func(ctx context.Context, id uuid.UUID) (bool, error)
	create  func(ctx context.Context, c *models.Category) error
	update  func(ctx context.Context, c *models.Category) error
	del     func(ctx context.Context, id uuid.UUID) error

	created []*models.Category
	updated []*models.Category
}

func (f *fakeCategories) List(ctx context.Context, withCount bool) ([]models.CategoryWithCount, error) {
	if f.list != nil {
		return f.list(ctx, withCount)
	}
	return []models.CategoryWithCount{{}}, nil
}

func (f *fakeCategories) GetByID(ctx context.Context, id uuid.UUID) (*models.Category, error) {
	if f.getByID != nil {
		return f.getByID(ctx, id)
	}
	return nil, repository.ErrCategoryNotFound
}

func (f *fakeCategories) Exists(ctx context.Context, id uuid.UUID) (bool, error) {
	if f.exists != nil {
		return f.exists(ctx, id)
	}
	return true, nil
}

func (f *fakeCategories) Create(ctx context.Context, c *models.Category) error {
	f.created = append(f.created, c)
	if f.create != nil {
		return f.create(ctx, c)
	}
	return nil
}

func (f *fakeCategories) Update(ctx context.Context, c *models.Category) error {
	f.updated = append(f.updated, c)
	if f.update != nil {
		return f.update(ctx, c)
	}
	return nil
}

func (f *fakeCategories) Delete(ctx context.Context, id uuid.UUID) error {
	if f.del != nil {
		return f.del(ctx, id)
	}
	return nil
}

// fakeImages is a hand-written ImageStore.
type fakeImages struct {
	save    func(productID uuid.UUID, files []*multipart.FileHeader, now time.Time) ([]models.ProductImage, error)
	removed []string
}

func (f *fakeImages) Save(productID uuid.UUID, files []*multipart.FileHeader, now time.Time) ([]models.ProductImage, error) {
	if f.save != nil {
		return f.save(productID, files, now)
	}
	return []models.ProductImage{{ImageURL: "/img/new.jpg", IsMain: true}}, nil
}

func (f *fakeImages) Remove(urls ...string) { f.removed = append(f.removed, urls...) }

// fakeCache is a hand-written resultCache.
type fakeCache struct {
	cacheable     bool
	entries       map[string]*models.SearchResponse
	gets          int
	sets          []string
	invalidations int
	keyed         *models.SearchRequest
}

func newFakeCache() *fakeCache {
	return &fakeCache{entries: map[string]*models.SearchResponse{}}
}

func (f *fakeCache) Key(_ context.Context, req *models.SearchRequest) (string, bool) {
	f.keyed = req
	return "key", f.cacheable
}

func (f *fakeCache) Get(_ context.Context, key string) (*models.SearchResponse, bool) {
	f.gets++
	resp, ok := f.entries[key]
	return resp, ok
}

func (f *fakeCache) Set(_ context.Context, key string, resp *models.SearchResponse) {
	f.entries[key] = resp
	f.sets = append(f.sets, key)
}

func (f *fakeCache) Invalidate(context.Context) { f.invalidations++ }
