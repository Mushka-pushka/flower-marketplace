package service

import (
	"context"
	"errors"
	"mime/multipart"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Mushka-pushka/flower-marketplace/backend/catalog-service/internal/models"
	"github.com/Mushka-pushka/flower-marketplace/backend/catalog-service/internal/repository"
	"github.com/Mushka-pushka/flower-marketplace/backend/catalog-service/internal/storage"
)

type productEnv struct {
	svc        *ProductService
	products   *fakeProducts
	categories *fakeCategories
	images     *fakeImages
	cache      *fakeCache
	seller     uuid.UUID
}

func newProductEnv() *productEnv {
	shop := uuid.New()
	e := &productEnv{
		seller:     uuid.New(),
		products:   &fakeProducts{shop: shop},
		categories: &fakeCategories{},
		images:     &fakeImages{},
		cache:      newFakeCache(),
	}
	e.products.product = &models.Product{
		ID: uuid.New(), ShopID: shop, Name: "Старое", Slug: "staroe", Price: 10, Stock: 1, Unit: "шт",
		Images: []string{"/old1.jpg", "/old2.jpg"},
	}
	e.svc = NewProductService(e.products, e.categories, e.images, e.cache)
	return e
}

func files() []*multipart.FileHeader { return []*multipart.FileHeader{{Filename: "a.jpg"}} }

func createRequest() *models.CreateProductRequest {
	return &models.CreateProductRequest{
		CategoryID: uuid.New(), Name: " Букет роз ", Description: " красиво ", Price: 25.5, Stock: 5, Tags: []string{" Розы ", "РОЗЫ"},
	}
}

func waitSignal(t *testing.T, ch <-chan uuid.UUID) uuid.UUID {
	t.Helper()
	select {
	case id := <-ch:
		return id
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for the view counter")
		return uuid.Nil
	}
}

func TestCreateProduct_Success(t *testing.T) {
	e := newProductEnv()
	req := createRequest()

	got, err := e.svc.CreateProduct(context.Background(), e.seller, req, files())
	if err != nil || got != e.products.product {
		t.Fatalf("got %v %v", got, err)
	}
	p := e.products.created[0]
	if p.ShopID != e.products.shop || p.Name != "Букет роз" || p.Slug != "buket-roz" || p.Unit != defaultUnit ||
		p.Description != "красиво" || !p.IsActive || len(p.Tags) != 1 || p.Tags[0] != "розы" || p.CategoryID != req.CategoryID {
		t.Fatalf("unexpected product: %+v", p)
	}
	if e.cache.invalidations != 1 {
		t.Fatalf("cache invalidations = %d", e.cache.invalidations)
	}
}

func TestCreateProduct_SlugFallbackAndRetries(t *testing.T) {
	ctx := context.Background()

	t.Run("a name without letters gets the generic slug", func(t *testing.T) {
		e := newProductEnv()
		req := createRequest()
		req.Name = "!!!"
		if _, err := e.svc.CreateProduct(ctx, e.seller, req, files()); err != nil {
			t.Fatal(err)
		}
		if e.products.created[0].Slug != "product" {
			t.Fatalf("slug = %q", e.products.created[0].Slug)
		}
	})

	t.Run("a taken slug gets a suffix", func(t *testing.T) {
		e := newProductEnv()
		e.products.create = func(context.Context, *models.Product, []models.ProductImage) error {
			if len(e.products.created) < 3 {
				return repository.ErrSlugExists
			}
			return nil
		}
		if _, err := e.svc.CreateProduct(ctx, e.seller, createRequest(), files()); err != nil {
			t.Fatalf("got %v", err)
		}
		slugs := []string{e.products.created[0].Slug, e.products.created[1].Slug, e.products.created[2].Slug}
		if slugs[0] != "buket-roz" || !strings.HasPrefix(slugs[1], "buket-roz-") || slugs[1] == slugs[2] {
			t.Fatalf("slugs: %v", slugs)
		}
	})

	t.Run("giving up removes the saved photos", func(t *testing.T) {
		e := newProductEnv()
		e.products.create = func(context.Context, *models.Product, []models.ProductImage) error { return repository.ErrSlugExists }
		_, err := e.svc.CreateProduct(ctx, e.seller, createRequest(), files())
		if !errors.Is(err, repository.ErrSlugExists) || len(e.products.created) != slugAttempts {
			t.Fatalf("got %v after %d attempts", err, len(e.products.created))
		}
		if len(e.images.removed) != 1 || e.images.removed[0] != "/img/new.jpg" || e.cache.invalidations != 0 {
			t.Fatalf("removed %v, invalidations %d", e.images.removed, e.cache.invalidations)
		}
	})

	t.Run("a storage error removes the saved photos", func(t *testing.T) {
		e := newProductEnv()
		e.products.create = func(context.Context, *models.Product, []models.ProductImage) error { return errBoom }
		if _, err := e.svc.CreateProduct(ctx, e.seller, createRequest(), files()); !errors.Is(err, errBoom) {
			t.Fatalf("got %v", err)
		}
		if len(e.images.removed) != 1 {
			t.Fatalf("removed %v", e.images.removed)
		}
	})
}

func TestCreateProduct_Rejections(t *testing.T) {
	ctx := context.Background()
	tests := []struct {
		name   string
		mutate func(r *models.CreateProductRequest)
	}{
		{"empty name", func(r *models.CreateProductRequest) { r.Name = "   " }},
		{"name too long", func(r *models.CreateProductRequest) { r.Name = strings.Repeat("я", maxProductNameLength+1) }},
		{"description too long", func(r *models.CreateProductRequest) { r.Description = strings.Repeat("я", maxDescriptionLength+1) }},
		{"zero price", func(r *models.CreateProductRequest) { r.Price = 0 }},
		{"negative price", func(r *models.CreateProductRequest) { r.Price = -1 }},
		{"old price not positive", func(r *models.CreateProductRequest) { r.OldPrice = f64Ptr(0) }},
		{"negative stock", func(r *models.CreateProductRequest) { r.Stock = -1 }},
		{"unit too long", func(r *models.CreateProductRequest) { r.Unit = strings.Repeat("я", maxUnitLength+1) }},
		{"packaging too long", func(r *models.CreateProductRequest) { r.Packaging = strings.Repeat("я", maxPackagingLength+1) }},
		{"tag too long", func(r *models.CreateProductRequest) { r.Tags = []string{strings.Repeat("я", maxTagLength+1)} }},
		{"no category", func(r *models.CreateProductRequest) { r.CategoryID = uuid.Nil }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newProductEnv()
			req := createRequest()
			tt.mutate(req)
			if _, err := e.svc.CreateProduct(ctx, e.seller, req, files()); !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("got %v", err)
			}
			if len(e.products.created) != 0 {
				t.Fatal("nothing must be stored")
			}
		})
	}

	t.Run("unknown category", func(t *testing.T) {
		e := newProductEnv()
		e.categories.exists = func(context.Context, uuid.UUID) (bool, error) { return false, nil }
		if _, err := e.svc.CreateProduct(ctx, e.seller, createRequest(), files()); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("got %v", err)
		}
	})

	t.Run("category check failure", func(t *testing.T) {
		e := newProductEnv()
		e.categories.exists = func(context.Context, uuid.UUID) (bool, error) { return false, errBoom }
		if _, err := e.svc.CreateProduct(ctx, e.seller, createRequest(), files()); !errors.Is(err, errBoom) || errors.Is(err, ErrInvalidInput) {
			t.Fatalf("got %v", err)
		}
	})

	t.Run("seller without a shop", func(t *testing.T) {
		e := newProductEnv()
		e.products.shopID = func(context.Context, uuid.UUID) (uuid.UUID, error) { return uuid.Nil, repository.ErrShopNotFound }
		if _, err := e.svc.CreateProduct(ctx, e.seller, createRequest(), files()); !errors.Is(err, ErrShopNotFound) {
			t.Fatalf("got %v", err)
		}
	})
}

func TestImageErrorMapping(t *testing.T) {
	tests := []struct {
		err     error
		invalid bool
	}{
		{storage.ErrUnsupportedImage, true},
		{storage.ErrTooManyImages, true},
		{storage.ErrImageTooLarge, true},
		{errBoom, false},
	}
	for _, tt := range tests {
		e := newProductEnv()
		e.images.save = func(uuid.UUID, []*multipart.FileHeader, time.Time) ([]models.ProductImage, error) { return nil, tt.err }

		_, createErr := e.svc.CreateProduct(context.Background(), e.seller, createRequest(), files())
		_, replaceErr := e.svc.ReplaceImages(context.Background(), e.seller, e.products.product.ID, files())
		for _, err := range []error{createErr, replaceErr} {
			if errors.Is(err, ErrInvalidInput) != tt.invalid || (!tt.invalid && !errors.Is(err, errBoom)) {
				t.Fatalf("%v: got %v", tt.err, err)
			}
		}
	}
}

func TestUpdateProduct_Success(t *testing.T) {
	e := newProductEnv()
	category := uuid.New()
	req := &models.UpdateProductRequest{
		Name: strPtr(" Новое "), Description: strPtr(" описание "), Price: f64Ptr(20), OldPrice: f64Ptr(30), Stock: intPtr(7),
		Unit: strPtr("букет"), Packaging: strPtr("крафт"), Tags: []string{"A", "a", "B"},
		IsActive: boolPtr(false), IsFeatured: boolPtr(true), CategoryID: &category,
	}

	got, err := e.svc.UpdateProduct(context.Background(), e.seller, e.products.product.ID, req)
	if err != nil || got != e.products.product {
		t.Fatalf("got %v %v", got, err)
	}
	p := e.products.updated[0]
	if p.Name != "Новое" || p.Description != "описание" || p.Price != 20 || *p.OldPrice != 30 || p.Stock != 7 || p.Unit != "букет" ||
		p.Packaging != "крафт" || len(p.Tags) != 2 || p.IsActive || !p.IsFeatured || p.CategoryID != category || p.Slug != "staroe" {
		t.Fatalf("unexpected product: %+v", p)
	}
	if e.cache.invalidations != 1 {
		t.Fatalf("invalidations = %d", e.cache.invalidations)
	}
}

func TestUpdateProduct_EmptyRequestKeepsEverything(t *testing.T) {
	e := newProductEnv()
	before := *e.products.product
	if _, err := e.svc.UpdateProduct(context.Background(), e.seller, before.ID, &models.UpdateProductRequest{}); err != nil {
		t.Fatal(err)
	}
	if p := e.products.updated[0]; p.Name != before.Name || p.Price != before.Price || p.Stock != before.Stock {
		t.Fatalf("unexpected product: %+v", p)
	}
}

func TestUpdateProduct_ClearOldPrice(t *testing.T) {
	e := newProductEnv()
	e.products.product.OldPrice = f64Ptr(30)
	if _, err := e.svc.UpdateProduct(context.Background(), e.seller, e.products.product.ID, &models.UpdateProductRequest{ClearOldPrice: true}); err != nil {
		t.Fatal(err)
	}
	if p := e.products.updated[0]; p.OldPrice != nil {
		t.Fatalf("old price must be cleared, got %v", *p.OldPrice)
	}
}

func TestUpdateProduct_KeepsOldPriceWhenAbsent(t *testing.T) {
	e := newProductEnv()
	e.products.product.OldPrice = f64Ptr(30)
	if _, err := e.svc.UpdateProduct(context.Background(), e.seller, e.products.product.ID, &models.UpdateProductRequest{Price: f64Ptr(20)}); err != nil {
		t.Fatal(err)
	}
	if p := e.products.updated[0]; p.OldPrice == nil || *p.OldPrice != 30 {
		t.Fatalf("old price must be kept, got %v", p.OldPrice)
	}
}

func TestUpdateProduct_Rejections(t *testing.T) {
	ctx := context.Background()
	tests := []struct {
		name string
		req  models.UpdateProductRequest
	}{
		{"empty name", models.UpdateProductRequest{Name: strPtr(" ")}},
		{"description too long", models.UpdateProductRequest{Description: strPtr(strings.Repeat("я", maxDescriptionLength+1))}},
		{"price not positive", models.UpdateProductRequest{Price: f64Ptr(0)}},
		{"old price not positive", models.UpdateProductRequest{OldPrice: f64Ptr(-1)}},
		{"old price set and cleared", models.UpdateProductRequest{OldPrice: f64Ptr(30), ClearOldPrice: true}},
		{"negative stock", models.UpdateProductRequest{Stock: intPtr(-1)}},
		{"empty unit", models.UpdateProductRequest{Unit: strPtr("")}},
		{"packaging too long", models.UpdateProductRequest{Packaging: strPtr(strings.Repeat("я", maxPackagingLength+1))}},
		{"tag too long", models.UpdateProductRequest{Tags: []string{strings.Repeat("я", maxTagLength+1)}}},
		{"no category", models.UpdateProductRequest{CategoryID: uuidPtr(uuid.Nil)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newProductEnv()
			req := tt.req
			if _, err := e.svc.UpdateProduct(ctx, e.seller, e.products.product.ID, &req); !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("got %v", err)
			}
			if len(e.products.updated) != 0 {
				t.Fatal("nothing must be stored")
			}
		})
	}

	t.Run("storage failure", func(t *testing.T) {
		e := newProductEnv()
		e.products.update = func(context.Context, *models.Product) error { return errBoom }
		if _, err := e.svc.UpdateProduct(ctx, e.seller, e.products.product.ID, &models.UpdateProductRequest{}); !errors.Is(err, errBoom) {
			t.Fatalf("got %v", err)
		}
	})

	t.Run("unknown category", func(t *testing.T) {
		e := newProductEnv()
		e.categories.exists = func(context.Context, uuid.UUID) (bool, error) { return false, nil }
		_, err := e.svc.UpdateProduct(ctx, e.seller, e.products.product.ID, &models.UpdateProductRequest{CategoryID: uuidPtr(uuid.New())})
		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("got %v", err)
		}
	})
}

func TestOwnership(t *testing.T) {
	ctx := context.Background()
	calls := map[string]func(e *productEnv, id uuid.UUID) error{
		"update": func(e *productEnv, id uuid.UUID) error {
			_, err := e.svc.UpdateProduct(ctx, e.seller, id, &models.UpdateProductRequest{})
			return err
		},
		"replace images": func(e *productEnv, id uuid.UUID) error {
			_, err := e.svc.ReplaceImages(ctx, e.seller, id, files())
			return err
		},
		"delete": func(e *productEnv, id uuid.UUID) error { return e.svc.DeleteProduct(ctx, e.seller, id) },
	}
	for name, call := range calls {
		t.Run(name+"/another shop's product", func(t *testing.T) {
			e := newProductEnv()
			id := e.products.product.ID
			e.products.product.ShopID = uuid.New()
			if err := call(e, id); !errors.Is(err, ErrProductNotFound) {
				t.Fatalf("got %v", err)
			}
		})
		t.Run(name+"/seller without a shop", func(t *testing.T) {
			e := newProductEnv()
			id := e.products.product.ID
			e.products.shopID = func(context.Context, uuid.UUID) (uuid.UUID, error) { return uuid.Nil, repository.ErrShopNotFound }
			if err := call(e, id); !errors.Is(err, ErrShopNotFound) {
				t.Fatalf("got %v", err)
			}
		})
		t.Run(name+"/unknown product", func(t *testing.T) {
			e := newProductEnv()
			id := e.products.product.ID
			e.products.product = nil
			if err := call(e, id); !errors.Is(err, ErrProductNotFound) {
				t.Fatalf("got %v", err)
			}
		})
	}
}

func TestReplaceImages(t *testing.T) {
	ctx := context.Background()

	t.Run("replaces the photos and removes the old ones", func(t *testing.T) {
		e := newProductEnv()
		got, err := e.svc.ReplaceImages(ctx, e.seller, e.products.product.ID, files())
		if err != nil || got != e.products.product {
			t.Fatalf("got %v %v", got, err)
		}
		if len(e.images.removed) != 2 || e.images.removed[0] != "/old1.jpg" || e.cache.invalidations != 1 || len(e.products.replaced) != 1 {
			t.Fatalf("removed %v, invalidations %d", e.images.removed, e.cache.invalidations)
		}
	})

	t.Run("at least one file is required", func(t *testing.T) {
		e := newProductEnv()
		if _, err := e.svc.ReplaceImages(ctx, e.seller, e.products.product.ID, nil); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("got %v", err)
		}
	})

	t.Run("a storage failure removes the new photos only", func(t *testing.T) {
		e := newProductEnv()
		e.products.replaceImages = func(context.Context, uuid.UUID, []models.ProductImage) error { return errBoom }
		if _, err := e.svc.ReplaceImages(ctx, e.seller, e.products.product.ID, files()); !errors.Is(err, errBoom) {
			t.Fatalf("got %v", err)
		}
		if len(e.images.removed) != 1 || e.images.removed[0] != "/img/new.jpg" || e.cache.invalidations != 0 {
			t.Fatalf("removed %v", e.images.removed)
		}
	})
}

func TestDeleteProductAndSellerProducts(t *testing.T) {
	ctx := context.Background()

	t.Run("delete", func(t *testing.T) {
		e := newProductEnv()
		if err := e.svc.DeleteProduct(ctx, e.seller, e.products.product.ID); err != nil || e.cache.invalidations != 1 {
			t.Fatalf("got %v, invalidations %d", err, e.cache.invalidations)
		}
		e.products.del = func(context.Context, uuid.UUID) error { return errBoom }
		if err := e.svc.DeleteProduct(ctx, e.seller, e.products.product.ID); !errors.Is(err, errBoom) || e.cache.invalidations != 1 {
			t.Fatalf("got %v", err)
		}
	})

	t.Run("seller products", func(t *testing.T) {
		e := newProductEnv()
		if items, err := e.svc.GetSellerProducts(ctx, e.seller); err != nil || len(items) != 1 {
			t.Fatalf("got %v %v", items, err)
		}
		e.products.shopID = func(context.Context, uuid.UUID) (uuid.UUID, error) { return uuid.Nil, errBoom }
		if _, err := e.svc.GetSellerProducts(ctx, e.seller); !errors.Is(err, errBoom) {
			t.Fatalf("got %v", err)
		}
	})
}

func TestPublicProducts(t *testing.T) {
	ctx := context.Background()

	t.Run("by id counts the view", func(t *testing.T) {
		e := newProductEnv()
		views := make(chan uuid.UUID, 1)
		e.products.views = func(_ context.Context, id uuid.UUID) error { views <- id; return nil }
		got, err := e.svc.GetPublicProduct(ctx, e.products.product.ID)
		if err != nil || got != e.products.product {
			t.Fatalf("got %v %v", got, err)
		}
		if id := waitSignal(t, views); id != e.products.product.ID {
			t.Fatalf("view counted for %v", id)
		}
	})

	t.Run("a failed view counter does not matter", func(t *testing.T) {
		e := newProductEnv()
		views := make(chan uuid.UUID, 1)
		e.products.views = func(_ context.Context, id uuid.UUID) error { views <- id; return errBoom }
		if _, err := e.svc.GetPublicProduct(ctx, e.products.product.ID); err != nil {
			t.Fatal(err)
		}
		waitSignal(t, views)
		time.Sleep(50 * time.Millisecond)
	})

	t.Run("by id, not found", func(t *testing.T) {
		e := newProductEnv()
		e.products.product = nil
		if _, err := e.svc.GetPublicProduct(ctx, uuid.New()); !errors.Is(err, ErrProductNotFound) {
			t.Fatalf("got %v", err)
		}
	})

	t.Run("by slug", func(t *testing.T) {
		e := newProductEnv()
		views := make(chan uuid.UUID, 1)
		e.products.views = func(_ context.Context, id uuid.UUID) error { views <- id; return nil }
		var seen string
		e.products.getBySlug = func(_ context.Context, slug string) (*models.Product, error) {
			seen = slug
			return e.products.product, nil
		}
		if _, err := e.svc.GetPublicProductBySlug(ctx, "  buket-roz "); err != nil || seen != "buket-roz" {
			t.Fatalf("got %v, slug %q", err, seen)
		}
		waitSignal(t, views)
	})

	t.Run("by slug, invalid or unknown", func(t *testing.T) {
		e := newProductEnv()
		for _, slug := range []string{"", "   ", strings.Repeat("a", maxSlugLen+11)} {
			if _, err := e.svc.GetPublicProductBySlug(ctx, slug); !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("slug %q: %v", slug, err)
			}
		}
		e.products.product = nil
		if _, err := e.svc.GetPublicProductBySlug(ctx, "nope"); !errors.Is(err, ErrProductNotFound) {
			t.Fatalf("got %v", err)
		}
	})
}

func TestStockOperations(t *testing.T) {
	ctx := context.Background()
	valid := func() []models.StockItem {
		return []models.StockItem{{ProductID: uuid.New(), Quantity: 2}, {ProductID: uuid.New(), Quantity: 1}}
	}

	t.Run("reserve and restore invalidate the cache", func(t *testing.T) {
		e := newProductEnv()
		if reserved, err := e.svc.ReserveStock(ctx, valid()); err != nil || len(reserved) != 1 {
			t.Fatalf("ReserveStock: %v %v", reserved, err)
		}
		if err := e.svc.RestoreStock(ctx, valid()); err != nil {
			t.Fatalf("RestoreStock: %v", err)
		}
		if e.cache.invalidations != 2 {
			t.Fatalf("invalidations = %d", e.cache.invalidations)
		}
	})

	t.Run("storage errors", func(t *testing.T) {
		e := newProductEnv()
		e.products.reserve = func(context.Context, []models.StockItem) ([]models.ReservedItem, error) {
			return nil, repository.ErrInsufficientStock
		}
		e.products.restore = func(context.Context, []models.StockItem) error { return errBoom }
		if _, err := e.svc.ReserveStock(ctx, valid()); !errors.Is(err, ErrInsufficientStock) {
			t.Fatalf("ReserveStock: %v", err)
		}
		if err := e.svc.RestoreStock(ctx, valid()); !errors.Is(err, errBoom) {
			t.Fatalf("RestoreStock: %v", err)
		}
		if e.cache.invalidations != 0 {
			t.Fatal("failed operations must not invalidate the cache")
		}
	})

	t.Run("validation", func(t *testing.T) {
		dup := uuid.New()
		tooMany := make([]models.StockItem, maxStockItems+1)
		for i := range tooMany {
			tooMany[i] = models.StockItem{ProductID: uuid.New(), Quantity: 1}
		}
		tests := map[string][]models.StockItem{
			"empty":           nil,
			"too many":        tooMany,
			"no product":      {{Quantity: 1}},
			"zero quantity":   {{ProductID: uuid.New(), Quantity: 0}},
			"duplicate":       {{ProductID: dup, Quantity: 1}, {ProductID: dup, Quantity: 2}},
			"negative amount": {{ProductID: uuid.New(), Quantity: -1}},
		}
		e := newProductEnv()
		for name, items := range tests {
			if _, err := e.svc.ReserveStock(ctx, items); !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("%s reserve: %v", name, err)
			}
			if err := e.svc.RestoreStock(ctx, items); !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("%s restore: %v", name, err)
			}
		}
	})
}
