package service

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Mushka-pushka/flower-marketplace/backend/catalog-service/internal/models"
	"github.com/Mushka-pushka/flower-marketplace/backend/catalog-service/internal/repository"
)

func newCategoryEnv() (*CategoryService, *fakeCategories, *fakeCache) {
	cats := &fakeCategories{}
	cache := newFakeCache()
	return NewCategoryService(cats, cache), cats, cache
}

func createCategory() *models.CreateCategoryRequest {
	return &models.CreateCategoryRequest{Name: " Розы ", Slug: " ROZY ", Description: "красные", ImageURL: "/c.jpg", SortOrder: 3}
}

func updateCategory() *models.UpdateCategoryRequest {
	return &models.UpdateCategoryRequest{Name: "Пионы", Slug: "pionyi", Description: "", ImageURL: "", SortOrder: 1}
}

func TestCategoryService_ReadOperations(t *testing.T) {
	ctx := context.Background()
	svc, cats, _ := newCategoryEnv()
	want := &models.Category{ID: uuid.New()}
	cats.getByID = func(context.Context, uuid.UUID) (*models.Category, error) { return want, nil }

	if list, err := svc.List(ctx, true); err != nil || len(list) != 1 {
		t.Fatalf("List: %v %v", list, err)
	}
	if got, err := svc.Get(ctx, want.ID); err != nil || got != want {
		t.Fatalf("Get: %v %v", got, err)
	}
}

func TestCategoryService_Create(t *testing.T) {
	ctx := context.Background()

	t.Run("success", func(t *testing.T) {
		svc, cats, cache := newCategoryEnv()
		got, err := svc.Create(ctx, createCategory())
		if err != nil {
			t.Fatalf("Create: %v", err)
		}
		if got.Name != "Розы" || got.Slug != "rozy" || got.SortOrder != 3 || got.ID == uuid.Nil || len(cats.created) != 1 || cache.invalidations != 1 {
			t.Fatalf("unexpected category: %+v", got)
		}
	})

	t.Run("storage failure", func(t *testing.T) {
		svc, cats, cache := newCategoryEnv()
		cats.create = func(context.Context, *models.Category) error { return repository.ErrCategorySlugExists }
		if _, err := svc.Create(ctx, createCategory()); !errors.Is(err, ErrCategorySlugExists) || cache.invalidations != 0 {
			t.Fatalf("got %v", err)
		}
	})

	tests := []struct {
		name   string
		mutate func(r *models.CreateCategoryRequest)
	}{
		{"empty name", func(r *models.CreateCategoryRequest) { r.Name = " " }},
		{"name too long", func(r *models.CreateCategoryRequest) { r.Name = strings.Repeat("я", maxCategoryNameLength+1) }},
		{"empty slug", func(r *models.CreateCategoryRequest) { r.Slug = "" }},
		{"slug too long", func(r *models.CreateCategoryRequest) { r.Slug = strings.Repeat("a", maxSlugLen+1) }},
		{"slug with spaces", func(r *models.CreateCategoryRequest) { r.Slug = "bad slug" }},
		{"slug with cyrillic", func(r *models.CreateCategoryRequest) { r.Slug = "розы" }},
		{"slug with a trailing dash", func(r *models.CreateCategoryRequest) { r.Slug = "rozy-" }},
		{"description too long", func(r *models.CreateCategoryRequest) { r.Description = strings.Repeat("я", maxCategoryDescLength+1) }},
		{"image url too long", func(r *models.CreateCategoryRequest) { r.ImageURL = strings.Repeat("a", maxCategoryImageURL+1) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, cats, _ := newCategoryEnv()
			req := createCategory()
			tt.mutate(req)
			if _, err := svc.Create(ctx, req); !errors.Is(err, ErrInvalidInput) || len(cats.created) != 0 {
				t.Fatalf("got %v", err)
			}
		})
	}
}

func TestCategoryService_Parents(t *testing.T) {
	ctx := context.Background()
	parentID := uuid.New()

	t.Run("a root parent is accepted", func(t *testing.T) {
		svc, cats, _ := newCategoryEnv()
		cats.getByID = func(_ context.Context, id uuid.UUID) (*models.Category, error) { return &models.Category{ID: id}, nil }
		req := createCategory()
		req.ParentID = &parentID
		got, err := svc.Create(ctx, req)
		if err != nil || got.ParentID == nil || *got.ParentID != parentID {
			t.Fatalf("got %+v %v", got, err)
		}
	})

	t.Run("a missing parent", func(t *testing.T) {
		svc, _, _ := newCategoryEnv()
		req := createCategory()
		req.ParentID = &parentID
		if _, err := svc.Create(ctx, req); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("got %v", err)
		}
	})

	t.Run("a parent lookup failure", func(t *testing.T) {
		svc, cats, _ := newCategoryEnv()
		cats.getByID = func(context.Context, uuid.UUID) (*models.Category, error) { return nil, errBoom }
		req := createCategory()
		req.ParentID = &parentID
		if _, err := svc.Create(ctx, req); !errors.Is(err, errBoom) {
			t.Fatalf("got %v", err)
		}
	})

	t.Run("a missing ancestor is reported as is", func(t *testing.T) {
		svc, cats, _ := newCategoryEnv()
		ancestor := uuid.New()
		cats.getByID = func(_ context.Context, id uuid.UUID) (*models.Category, error) {
			if id == parentID {
				return &models.Category{ID: id, ParentID: &ancestor}, nil
			}
			return nil, repository.ErrCategoryNotFound
		}
		req := createCategory()
		req.ParentID = &parentID
		if _, err := svc.Create(ctx, req); !errors.Is(err, ErrCategoryNotFound) {
			t.Fatalf("got %v", err)
		}
	})

	t.Run("a category cannot be its own parent", func(t *testing.T) {
		svc, cats, _ := newCategoryEnv()
		self := uuid.New()
		cats.getByID = func(context.Context, uuid.UUID) (*models.Category, error) { return &models.Category{ID: self}, nil }
		req := updateCategory()
		req.ParentID = &self
		if _, err := svc.Update(context.Background(), self, req); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("got %v", err)
		}
	})

	t.Run("a cycle is rejected", func(t *testing.T) {
		svc, cats, _ := newCategoryEnv()
		self, child := uuid.New(), uuid.New()
		cats.getByID = func(_ context.Context, id uuid.UUID) (*models.Category, error) {
			switch id {
			case self:
				return &models.Category{ID: self}, nil
			case child:
				return &models.Category{ID: child, ParentID: &self}, nil
			}
			return nil, repository.ErrCategoryNotFound
		}
		req := updateCategory()
		req.ParentID = &child
		if _, err := svc.Update(ctx, self, req); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("got %v", err)
		}
	})

	t.Run("a too deep hierarchy", func(t *testing.T) {
		svc, cats, _ := newCategoryEnv()
		cats.getByID = func(_ context.Context, id uuid.UUID) (*models.Category, error) {
			next := uuid.New()
			return &models.Category{ID: id, ParentID: &next}, nil
		}
		req := createCategory()
		req.ParentID = &parentID
		if _, err := svc.Create(ctx, req); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("got %v", err)
		}
	})
}

func TestCategoryService_UpdateAndDelete(t *testing.T) {
	ctx := context.Background()
	id := uuid.New()

	t.Run("update replaces the editable fields", func(t *testing.T) {
		svc, cats, cache := newCategoryEnv()
		cats.getByID = func(context.Context, uuid.UUID) (*models.Category, error) {
			return &models.Category{ID: id, Name: "old", Slug: "old", ParentID: uuidPtr(uuid.New())}, nil
		}
		got, err := svc.Update(ctx, id, updateCategory())
		if err != nil || got.Name != "Пионы" || got.Slug != "pionyi" || got.ParentID != nil || got.SortOrder != 1 || cache.invalidations != 1 {
			t.Fatalf("got %+v %v", got, err)
		}
	})

	t.Run("update errors", func(t *testing.T) {
		svc, cats, cache := newCategoryEnv()
		if _, err := svc.Update(ctx, id, updateCategory()); !errors.Is(err, ErrCategoryNotFound) {
			t.Fatalf("not found: %v", err)
		}
		cats.getByID = func(context.Context, uuid.UUID) (*models.Category, error) { return &models.Category{ID: id}, nil }
		bad := updateCategory()
		bad.Name = ""
		if _, err := svc.Update(ctx, id, bad); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("invalid: %v", err)
		}
		cats.update = func(context.Context, *models.Category) error { return errBoom }
		if _, err := svc.Update(ctx, id, updateCategory()); !errors.Is(err, errBoom) || cache.invalidations != 0 {
			t.Fatalf("storage: %v", err)
		}
	})

	t.Run("delete", func(t *testing.T) {
		svc, cats, cache := newCategoryEnv()
		if err := svc.Delete(ctx, id); err != nil || cache.invalidations != 1 {
			t.Fatalf("got %v", err)
		}
		cats.del = func(context.Context, uuid.UUID) error { return repository.ErrCategoryHasProducts }
		if err := svc.Delete(ctx, id); !errors.Is(err, ErrCategoryHasProducts) || cache.invalidations != 1 {
			t.Fatalf("got %v", err)
		}
	})
}
