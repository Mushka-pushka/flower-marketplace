package service

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Mushka-pushka/flower-marketplace/backend/catalog-service/internal/models"
	"github.com/Mushka-pushka/flower-marketplace/backend/catalog-service/internal/repository"
)

const (
	maxCategoryNameLength = 100
	maxCategoryDescLength = 1000
	maxCategoryImageURL   = 500
	maxCategoryDepth      = 20
)

// CategoryService implements category listing and administration.
type CategoryService struct {
	categories *repository.CategoryRepository
	cache      *SearchCache
}

// NewCategoryService creates a new CategoryService.
func NewCategoryService(categories *repository.CategoryRepository, cache *SearchCache) *CategoryService {
	return &CategoryService{categories: categories, cache: cache}
}

// List returns all categories; with withCount each category includes its number of visible products.
func (s *CategoryService) List(ctx context.Context, withCount bool) ([]models.CategoryWithCount, error) {
	return s.categories.List(ctx, withCount)
}

// Get returns a category by ID.
func (s *CategoryService) Get(ctx context.Context, id uuid.UUID) (*models.Category, error) {
	return s.categories.GetByID(ctx, id)
}

// Create creates a category.
func (s *CategoryService) Create(ctx context.Context, req *models.CreateCategoryRequest) (*models.Category, error) {
	category := &models.Category{ID: uuid.New(), ParentID: req.ParentID, SortOrder: req.SortOrder, CreatedAt: time.Now()}
	if err := s.fill(ctx, category, req.Name, req.Slug, req.Description, req.ImageURL); err != nil {
		return nil, err
	}
	if err := s.categories.Create(ctx, category); err != nil {
		return nil, err
	}
	s.cache.Invalidate(ctx)
	return category, nil
}

// Update replaces all editable fields of a category.
func (s *CategoryService) Update(ctx context.Context, id uuid.UUID, req *models.UpdateCategoryRequest) (*models.Category, error) {
	category, err := s.categories.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	category.ParentID = req.ParentID
	category.SortOrder = req.SortOrder
	if err := s.fill(ctx, category, req.Name, req.Slug, req.Description, req.ImageURL); err != nil {
		return nil, err
	}
	if err := s.categories.Update(ctx, category); err != nil {
		return nil, err
	}
	s.cache.Invalidate(ctx)
	return category, nil
}

// Delete removes a category without products and subcategories.
func (s *CategoryService) Delete(ctx context.Context, id uuid.UUID) error {
	if err := s.categories.Delete(ctx, id); err != nil {
		return err
	}
	s.cache.Invalidate(ctx)
	return nil
}

// fill validates the editable fields and stores them in the category.
func (s *CategoryService) fill(ctx context.Context, c *models.Category, name, slug, description, imageURL string) error {
	var err error
	if c.Name, err = requireText("name", name, maxCategoryNameLength); err != nil {
		return err
	}
	if c.Slug, err = requireText("slug", strings.ToLower(slug), maxSlugLen); err != nil {
		return err
	}
	if !slugPattern.MatchString(c.Slug) {
		return invalidInput("slug may contain only lowercase latin letters, digits and hyphens")
	}
	if c.Description, err = limitText("description", description, maxCategoryDescLength); err != nil {
		return err
	}
	if c.ImageURL, err = limitText("image_url", imageURL, maxCategoryImageURL); err != nil {
		return err
	}
	return s.checkParent(ctx, c.ID, c.ParentID)
}

// checkParent makes sure the parent exists and does not create a cycle.
func (s *CategoryService) checkParent(ctx context.Context, selfID uuid.UUID, parentID *uuid.UUID) error {
	if parentID == nil {
		return nil
	}
	if *parentID == selfID {
		return invalidInput("a category cannot be its own parent")
	}

	current := *parentID
	for depth := 0; depth < maxCategoryDepth; depth++ {
		parent, err := s.categories.GetByID(ctx, current)
		if err != nil {
			if depth == 0 && err == repository.ErrCategoryNotFound {
				return invalidInput("parent category does not exist")
			}
			return err
		}
		if parent.ParentID == nil {
			return nil
		}
		if *parent.ParentID == selfID {
			return invalidInput("the parent would create a category cycle")
		}
		current = *parent.ParentID
	}
	return invalidInput("category hierarchy is too deep")
}
