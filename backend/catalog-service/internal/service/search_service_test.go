package service

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Mushka-pushka/flower-marketplace/backend/catalog-service/internal/models"
)

type fakeAutocomplete struct {
	query string
	limit int
	err   error
}

func (f *fakeAutocomplete) GetSuggestions(_ context.Context, query string, limit int) ([]models.AutocompleteSuggestion, error) {
	f.query, f.limit = query, limit
	return []models.AutocompleteSuggestion{{}}, f.err
}

type fakeEngine struct {
	ids   []uuid.UUID
	total int64
	err   error
	calls int
}

func (f *fakeEngine) Search(context.Context, *models.SearchRequest) ([]uuid.UUID, int64, error) {
	f.calls++
	return f.ids, f.total, f.err
}

func TestNormalizeSearch(t *testing.T) {
	t.Run("defaults and cleanup", func(t *testing.T) {
		req := &models.SearchRequest{Query: "  розы ", Category: " Bukety ", City: "  САНКТ   Петербург ", Tags: []string{" A ", "a"}, Offset: -3}
		n, err := normalizeSearch(req)
		if err != nil {
			t.Fatalf("normalizeSearch: %v", err)
		}
		if n.Query != "розы" || n.Category != "bukety" || n.City != "санкт петербург" || len(n.Tags) != 1 ||
			n.SortBy != models.SortRelevance || n.Limit != defaultSearchLimit || n.Offset != 0 {
			t.Fatalf("unexpected request: %+v", n)
		}
		if req.Query != "  розы " || req.Offset != -3 {
			t.Fatal("the caller's request must not be modified")
		}
	})

	t.Run("known sort orders", func(t *testing.T) {
		for _, sort := range []string{models.SortPriceAsc, models.SortPriceDesc, models.SortRating, models.SortRelevance, models.SortNewest} {
			n, err := normalizeSearch(&models.SearchRequest{SortBy: sort})
			if err != nil || n.SortBy != sort {
				t.Fatalf("%s: %v %v", sort, n, err)
			}
		}
	})

	tests := []struct {
		name string
		req  models.SearchRequest
	}{
		{"query too long", models.SearchRequest{Query: strings.Repeat("я", maxQueryLength+1)}},
		{"tag too long", models.SearchRequest{Tags: []string{strings.Repeat("я", maxTagLength+1)}}},
		{"city too long", models.SearchRequest{City: strings.Repeat("я", maxCityLength+1)}},
		{"negative min price", models.SearchRequest{MinPrice: f64Ptr(-1)}},
		{"negative max price", models.SearchRequest{MaxPrice: f64Ptr(-1)}},
		{"min above max", models.SearchRequest{MinPrice: f64Ptr(10), MaxPrice: f64Ptr(5)}},
		{"unknown sort", models.SearchRequest{SortBy: "cheapest"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := tt.req
			if _, err := normalizeSearch(&req); !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("got %v", err)
			}
		})
	}
}

func TestSearch_Database(t *testing.T) {
	ctx := context.Background()

	t.Run("builds the response", func(t *testing.T) {
		products := &fakeProducts{search: func(context.Context, *models.SearchRequest) ([]models.Product, int64, error) {
			return []models.Product{{}, {}}, 50, nil
		}}
		cache := newFakeCache()
		svc := NewSearchService(products, &fakeAutocomplete{}, cache, nil)

		resp, err := svc.Search(ctx, &models.SearchRequest{Query: "розы", Limit: 10, Offset: 20, Tags: []string{"a"}})
		if err != nil {
			t.Fatalf("Search: %v", err)
		}
		if len(resp.Items) != 2 || resp.Total != 50 || resp.Limit != 10 || resp.Offset != 20 || resp.Query != "розы" ||
			len(resp.TagsUsed) != 1 || resp.SortBy != models.SortRelevance || !resp.HasMore {
			t.Fatalf("unexpected response: %+v", resp)
		}
		if len(cache.sets) != 0 || cache.gets != 0 {
			t.Fatal("an uncacheable request must not touch the cache")
		}
	})

	t.Run("the last page has no more", func(t *testing.T) {
		products := &fakeProducts{search: func(context.Context, *models.SearchRequest) ([]models.Product, int64, error) {
			return nil, 30, nil
		}}
		svc := NewSearchService(products, &fakeAutocomplete{}, newFakeCache(), nil)
		resp, err := svc.Search(ctx, &models.SearchRequest{Limit: 10, Offset: 20})
		if err != nil || resp.HasMore {
			t.Fatalf("got %+v %v", resp, err)
		}
	})

	t.Run("invalid request", func(t *testing.T) {
		svc := NewSearchService(&fakeProducts{}, &fakeAutocomplete{}, newFakeCache(), nil)
		if _, err := svc.Search(ctx, &models.SearchRequest{SortBy: "x"}); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("got %v", err)
		}
	})

	t.Run("database failure", func(t *testing.T) {
		products := &fakeProducts{search: func(context.Context, *models.SearchRequest) ([]models.Product, int64, error) {
			return nil, 0, errBoom
		}}
		svc := NewSearchService(products, &fakeAutocomplete{}, newFakeCache(), nil)
		if _, err := svc.Search(ctx, &models.SearchRequest{}); !errors.Is(err, errBoom) {
			t.Fatalf("got %v", err)
		}
	})
}

func TestSearch_Cache(t *testing.T) {
	ctx := context.Background()

	t.Run("a miss stores the response, the next call is a hit", func(t *testing.T) {
		products := &fakeProducts{}
		cache := newFakeCache()
		cache.cacheable = true
		svc := NewSearchService(products, &fakeAutocomplete{}, cache, nil)

		first, err := svc.Search(ctx, &models.SearchRequest{Query: "розы"})
		if err != nil || len(cache.sets) != 1 {
			t.Fatalf("got %v %v, sets %v", first, err, cache.sets)
		}
		products.search = func(context.Context, *models.SearchRequest) ([]models.Product, int64, error) {
			t.Fatal("a cache hit must not query the database")
			return nil, 0, nil
		}
		second, err := svc.Search(ctx, &models.SearchRequest{Query: "розы"})
		if err != nil || second != first {
			t.Fatalf("got %v %v", second, err)
		}
	})

	t.Run("the cache key is built from the normalized request", func(t *testing.T) {
		cache := newFakeCache()
		cache.cacheable = true
		svc := NewSearchService(&fakeProducts{}, &fakeAutocomplete{}, cache, nil)
		if _, err := svc.Search(ctx, &models.SearchRequest{Query: "  розы "}); err != nil {
			t.Fatal(err)
		}
		if cache.keyed == nil || cache.keyed.Query != "розы" || cache.keyed.Limit != defaultSearchLimit {
			t.Fatalf("keyed: %+v", cache.keyed)
		}
	})
}

func TestSearch_Engine(t *testing.T) {
	ctx := context.Background()
	ids := []uuid.UUID{uuid.New(), uuid.New()}

	t.Run("the index result is loaded from the database", func(t *testing.T) {
		engine := &fakeEngine{ids: ids, total: 2}
		var loaded []uuid.UUID
		products := &fakeProducts{visible: func(_ context.Context, got []uuid.UUID) ([]models.Product, error) {
			loaded = got
			return []models.Product{{Name: "from index"}}, nil
		}}
		svc := NewSearchService(products, &fakeAutocomplete{}, newFakeCache(), engine)

		resp, err := svc.Search(ctx, &models.SearchRequest{})
		if err != nil || len(resp.Items) != 1 || resp.Items[0].Name != "from index" || resp.Total != 2 || len(loaded) != 2 {
			t.Fatalf("got %+v %v", resp, err)
		}
	})

	t.Run("loading products failure", func(t *testing.T) {
		products := &fakeProducts{visible: func(context.Context, []uuid.UUID) ([]models.Product, error) { return nil, errBoom }}
		svc := NewSearchService(products, &fakeAutocomplete{}, newFakeCache(), &fakeEngine{ids: ids})
		if _, err := svc.Search(ctx, &models.SearchRequest{}); !errors.Is(err, errBoom) {
			t.Fatalf("got %v", err)
		}
	})

	t.Run("an index failure falls back to the database", func(t *testing.T) {
		engine := &fakeEngine{err: errBoom}
		svc := NewSearchService(&fakeProducts{}, &fakeAutocomplete{}, newFakeCache(), engine)
		resp, err := svc.Search(ctx, &models.SearchRequest{})
		if err != nil || engine.calls != 1 || resp.Items[0].Name != "from database" {
			t.Fatalf("got %+v %v", resp, err)
		}
	})
}

func TestSuggestAndCities(t *testing.T) {
	ctx := context.Background()

	t.Run("suggestions", func(t *testing.T) {
		auto := &fakeAutocomplete{}
		svc := NewSearchService(&fakeProducts{}, auto, newFakeCache(), nil)

		if got, err := svc.Suggest(ctx, "  ро ", 0); err != nil || len(got) != 1 || auto.query != "ро" || auto.limit != defaultSuggestions {
			t.Fatalf("got %v %v, query %q limit %d", got, err, auto.query, auto.limit)
		}
		if _, err := svc.Suggest(ctx, "ро", 500); err != nil || auto.limit != maxSuggestions {
			t.Fatalf("limit = %d", auto.limit)
		}
		if _, err := svc.Suggest(ctx, strings.Repeat("я", maxQueryLength+1), 5); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("got %v", err)
		}
		auto.err = errBoom
		if _, err := svc.Suggest(ctx, "ро", 5); !errors.Is(err, errBoom) {
			t.Fatalf("got %v", err)
		}
	})

	t.Run("cities", func(t *testing.T) {
		products := &fakeProducts{}
		svc := NewSearchService(products, &fakeAutocomplete{}, newFakeCache(), nil)
		if got, err := svc.Cities(ctx); err != nil || len(got) != 1 {
			t.Fatalf("got %v %v", got, err)
		}
		products.cities = func(context.Context) ([]models.City, error) { return nil, errBoom }
		if _, err := svc.Cities(ctx); !errors.Is(err, errBoom) {
			t.Fatalf("got %v", err)
		}
	})
}
