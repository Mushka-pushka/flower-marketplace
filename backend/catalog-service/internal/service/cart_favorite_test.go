package service

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/Mushka-pushka/flower-marketplace/backend/catalog-service/internal/models"
)

type fakeCart struct {
	err      error
	added    []int
	maxSeen  int
	setCalls int
	removed  uuid.UUID
}

func (f *fakeCart) AddToCart(_ context.Context, _, _ uuid.UUID, quantity, maxQuantity int) error {
	f.added = append(f.added, quantity)
	f.maxSeen = maxQuantity
	return f.err
}

func (f *fakeCart) GetCartByUserID(context.Context, uuid.UUID) ([]models.CartItemWithProduct, error) {
	return []models.CartItemWithProduct{{}, {}}, f.err
}

func (f *fakeCart) UpdateCartItemQuantity(context.Context, uuid.UUID, uuid.UUID, int) error {
	f.setCalls++
	return f.err
}

func (f *fakeCart) RemoveFromCart(_ context.Context, _, productID uuid.UUID) error {
	f.removed = productID
	return f.err
}

func TestCartService_AddItem(t *testing.T) {
	ctx := context.Background()
	user, product := uuid.New(), uuid.New()

	t.Run("passes the quantity cap to the storage", func(t *testing.T) {
		repo := &fakeCart{}
		err := NewCartService(repo).AddItem(ctx, user, &models.AddToCartRequest{ProductID: product, Quantity: 3})
		if err != nil || len(repo.added) != 1 || repo.added[0] != 3 || repo.maxSeen != maxCartQuantity {
			t.Fatalf("got %v %+v %d", err, repo.added, repo.maxSeen)
		}
	})

	for name, req := range map[string]*models.AddToCartRequest{
		"missing product": {Quantity: 1},
		"zero quantity":   {ProductID: product, Quantity: 0},
		"too many":        {ProductID: product, Quantity: maxCartQuantity + 1},
	} {
		t.Run(name, func(t *testing.T) {
			repo := &fakeCart{}
			if err := NewCartService(repo).AddItem(ctx, user, req); !errors.Is(err, ErrInvalidInput) || len(repo.added) != 0 {
				t.Fatalf("got %v, storage calls %d", err, len(repo.added))
			}
		})
	}

	t.Run("storage error", func(t *testing.T) {
		repo := &fakeCart{err: errBoom}
		if err := NewCartService(repo).AddItem(ctx, user, &models.AddToCartRequest{ProductID: product, Quantity: 1}); !errors.Is(err, errBoom) {
			t.Fatalf("got %v", err)
		}
	})
}

func TestCartService_OtherOperations(t *testing.T) {
	ctx := context.Background()
	user, product := uuid.New(), uuid.New()

	t.Run("get cart", func(t *testing.T) {
		items, err := NewCartService(&fakeCart{}).GetCart(ctx, user)
		if err != nil || len(items) != 2 {
			t.Fatalf("got %v %v", items, err)
		}
	})

	t.Run("set quantity", func(t *testing.T) {
		repo := &fakeCart{}
		svc := NewCartService(repo)
		if err := svc.SetQuantity(ctx, user, product, 5); err != nil || repo.setCalls != 1 {
			t.Fatalf("got %v, calls %d", err, repo.setCalls)
		}
		for _, q := range []int{0, -1, maxCartQuantity + 1} {
			if err := svc.SetQuantity(ctx, user, product, q); !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("quantity %d: %v", q, err)
			}
		}
		if repo.setCalls != 1 {
			t.Fatal("invalid quantities must not reach the storage")
		}
		if err := NewCartService(&fakeCart{err: errBoom}).SetQuantity(ctx, user, product, 1); !errors.Is(err, errBoom) {
			t.Fatalf("got %v", err)
		}
	})

	t.Run("remove item", func(t *testing.T) {
		repo := &fakeCart{}
		if err := NewCartService(repo).RemoveItem(ctx, user, product); err != nil || repo.removed != product {
			t.Fatalf("got %v %v", err, repo.removed)
		}
		if err := NewCartService(&fakeCart{err: errBoom}).RemoveItem(ctx, user, product); !errors.Is(err, errBoom) {
			t.Fatalf("got %v", err)
		}
	})

	t.Run("get cart error", func(t *testing.T) {
		if _, err := NewCartService(&fakeCart{err: errBoom}).GetCart(ctx, user); !errors.Is(err, errBoom) {
			t.Fatalf("got %v", err)
		}
	})
}

type fakeFavorites struct {
	err        error
	isFavorite bool
}

func (f *fakeFavorites) AddFavorite(context.Context, uuid.UUID, uuid.UUID) error { return f.err }
func (f *fakeFavorites) RemoveFavorite(context.Context, uuid.UUID, uuid.UUID) error {
	return f.err
}
func (f *fakeFavorites) GetFavoritesByUserID(context.Context, uuid.UUID) ([]models.FavoriteWithProduct, error) {
	return []models.FavoriteWithProduct{{}}, f.err
}
func (f *fakeFavorites) IsFavorite(context.Context, uuid.UUID, uuid.UUID) (bool, error) {
	return f.isFavorite, f.err
}

func TestFavoriteService(t *testing.T) {
	ctx := context.Background()
	user, product := uuid.New(), uuid.New()

	t.Run("operations succeed", func(t *testing.T) {
		svc := NewFavoriteService(&fakeFavorites{})
		if err := svc.Add(ctx, user, product); err != nil {
			t.Fatalf("Add: %v", err)
		}
		if items, err := svc.List(ctx, user); err != nil || len(items) != 1 {
			t.Fatalf("List: %v %v", items, err)
		}
		if err := svc.Remove(ctx, user, product); err != nil {
			t.Fatalf("Remove: %v", err)
		}
	})

	t.Run("storage errors are returned", func(t *testing.T) {
		svc := NewFavoriteService(&fakeFavorites{err: errBoom})
		if err := svc.Add(ctx, user, product); !errors.Is(err, errBoom) {
			t.Fatalf("Add: %v", err)
		}
		if _, err := svc.List(ctx, user); !errors.Is(err, errBoom) {
			t.Fatalf("List: %v", err)
		}
		if err := svc.Remove(ctx, user, product); !errors.Is(err, errBoom) {
			t.Fatalf("Remove: %v", err)
		}
		if _, err := svc.Status(ctx, user, product); !errors.Is(err, errBoom) {
			t.Fatalf("Status: %v", err)
		}
	})

	t.Run("status", func(t *testing.T) {
		for _, want := range []bool{true, false} {
			status, err := NewFavoriteService(&fakeFavorites{isFavorite: want}).Status(ctx, user, product)
			if err != nil || status.IsFavorite != want {
				t.Fatalf("got %+v %v", status, err)
			}
		}
	})
}
