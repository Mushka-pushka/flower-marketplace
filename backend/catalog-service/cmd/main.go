// @title           Flower Marketplace Catalog Service API
// @version         1.0
// @description     Каталог: товары, поиск, категории, корзина, избранное, адреса доставки и отзывы
// @host            localhost:8082
// @BasePath        /api/v1

// @securityDefinitions.apikey Bearer
// @in                         header
// @name                       Authorization
// @description                Формат: "Bearer {access token}"

package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
	"github.com/redis/go-redis/v9"
	httpSwagger "github.com/swaggo/http-swagger"

	_ "github.com/Mushka-pushka/flower-marketplace/backend/catalog-service/docs"
	"github.com/Mushka-pushka/flower-marketplace/backend/catalog-service/internal/assistant"
	"github.com/Mushka-pushka/flower-marketplace/backend/catalog-service/internal/config"
	"github.com/Mushka-pushka/flower-marketplace/backend/catalog-service/internal/handlers"
	"github.com/Mushka-pushka/flower-marketplace/backend/catalog-service/internal/middleware"
	"github.com/Mushka-pushka/flower-marketplace/backend/catalog-service/internal/repository"
	"github.com/Mushka-pushka/flower-marketplace/backend/catalog-service/internal/searchindex"
	"github.com/Mushka-pushka/flower-marketplace/backend/catalog-service/internal/service"
	"github.com/Mushka-pushka/flower-marketplace/backend/catalog-service/internal/storage"
	"github.com/Mushka-pushka/flower-marketplace/backend/catalog-service/internal/tracing"
)

const (
	apiPrefix      = "/api/v1"
	uploadsDir     = "uploads/products"
	uploadsURL     = "/uploads/products/"
	shutdownPeriod = 10 * time.Second
)

func main() {
	if err := run(); err != nil {
		slog.Error("catalog service stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	envFile := os.Getenv("ENV_FILE")
	if envFile == "" {
		envFile = ".env"
	}
	if err := godotenv.Load(envFile); err != nil {
		slog.Info("no env file loaded, using the process environment", "file", envFile)
	}
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("configuration: %w", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	shutdownTracing, err := tracing.Setup(ctx, "catalog-service")
	if err != nil {
		return fmt.Errorf("set up tracing: %w", err)
	}
	defer func() {
		flushCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = shutdownTracing(flushCtx)
	}()

	dbCfg, err := pgxpool.ParseConfig(cfg.DatabaseURL())
	if err != nil {
		return fmt.Errorf("parse database url: %w", err)
	}
	db, err := pgxpool.NewWithConfig(ctx, tracing.Pgx(dbCfg))
	if err != nil {
		return fmt.Errorf("connect to database: %w", err)
	}
	defer db.Close()

	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := db.Ping(pingCtx); err != nil {
		return fmt.Errorf("ping database: %w", err)
	}
	slog.Info("connected to PostgreSQL")

	// Кэш нужен и поиску, и индексатору: после синхронизации индекса он сбрасывается.
	cache := newSearchCache(ctx, cfg)

	var assistantHandler *assistant.Handler

	// SereneDB (поиск) опционален: если SERENEDB_URL пуст или база недоступна,
	// поиск пойдёт через Postgres (fallback).
	var searchEngine service.SearchEngine // nil: only database search
	if cfg.SearchDatabaseURL != "" {
		searchDB, err := searchindex.Connect(ctx, cfg.SearchDatabaseURL)
		if err != nil {
			slog.Warn("search index disabled", "error", err)
		} else {
			defer searchDB.Close()

			// Embedder опционален: если EMBEDDER_URL пуст, поиск будет только по словам.
			var embedder *searchindex.Embedder
			if cfg.EmbedderURL != "" {
				embedder = searchindex.NewEmbedder(cfg.EmbedderURL)
			}

			searchEngine = searchindex.NewClient(searchDB, embedder, cfg.SearchVectorMaxDistance)
			// После каждого обновления индекса сбрасываем кэш поиска, чтобы не отдавать устаревшие результаты.
			go searchindex.NewIndexer(db, searchDB, embedder).OnSync(cache.Invalidate).Run(ctx)
			slog.Info("search index enabled (SereneDB)")

			// Ассистент: база знаний в SereneDB, ответы через ai_generate (Ollama).
			if embedder != nil {
				assistantStore := assistant.NewStore(searchDB, embedder, cfg.AssistantMaxDistance)
				assistantHandler = assistant.NewHandler(assistant.NewService(assistantStore, cfg.AssistantSecret))
				go func() {
					seedCtx, cancel := context.WithTimeout(ctx, time.Minute)
					defer cancel()
					if err := assistantStore.EnsureSchema(seedCtx); err != nil {
						slog.Warn("assistant schema failed", "error", err)
						return
					}
					if err := assistantStore.Seed(seedCtx); err != nil {
						slog.Warn("assistant knowledge base failed", "error", err)
						return
					}
					slog.Info("assistant knowledge base loaded")
				}()
			}
		}
	}

	productRepo := repository.NewProductRepository(db)
	categoryRepo := repository.NewCategoryRepository(db)
	cartRepo := repository.NewCartRepository(db)
	favoriteRepo := repository.NewFavoriteRepository(db)
	reviewRepo := repository.NewReviewRepository(db)
	autocompleteRepo := repository.NewAutocompleteRepository(db)
	addressRepo := repository.NewAddressRepository(db)

	blob, err := storage.NewBlobFromEnv(ctx, uploadsDir, "products/")
	if err != nil {
		return fmt.Errorf("image storage: %w", err)
	}
	images := storage.NewImageStorage(blob, uploadsURL)

	auth := middleware.NewAuthenticator(cfg.JWTSecret, cfg.InternalAPIToken)
	mux := http.NewServeMux()
	registerRoutes(mux, auth, routeHandlers{
		product:   handlers.NewProductHandler(service.NewProductService(productRepo, categoryRepo, images, cache)),
		search:    handlers.NewSearchHandler(service.NewSearchService(productRepo, autocompleteRepo, cache, searchEngine)),
		category:  handlers.NewCategoryHandler(service.NewCategoryService(categoryRepo, cache)),
		cart:      handlers.NewCartHandler(service.NewCartService(cartRepo)),
		favorite:  handlers.NewFavoriteHandler(service.NewFavoriteService(favoriteRepo)),
		address:   handlers.NewAddressHandler(service.NewAddressService(addressRepo)),
		review:    handlers.NewReviewHandler(service.NewReviewService(reviewRepo, productRepo)),
		assistant: assistantHandler,
	})
	mux.Handle("GET "+uploadsURL, storage.ServeHandler(blob, uploadsURL))
	mux.HandleFunc("GET /health", healthHandler(db))
	mux.HandleFunc("GET /readyz", healthHandler(db))
	mux.HandleFunc("GET /livez", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})
	mux.HandleFunc("GET /swagger/", httpSwagger.WrapHandler)

	server := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           tracing.Handler(middleware.Recover(middleware.Logging(mux)), "catalog-service"),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       60 * time.Second, // photo uploads can be large
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	serverErr := make(chan error, 1)
	go func() {
		slog.Info("catalog service started", "addr", server.Addr)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErr <- err
		}
	}()

	select {
	case err := <-serverErr:
		return fmt.Errorf("server: %w", err)
	case <-ctx.Done():
		slog.Info("shutting down")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownPeriod)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("graceful shutdown: %w", err)
	}
	slog.Info("server stopped")
	return nil
}

// newSearchCache connects to Valkey. The cache is optional: if Valkey is down, search works without it.
func newSearchCache(ctx context.Context, cfg *config.Config) *service.SearchCache {
	client := redis.NewClient(&redis.Options{
		Addr:         cfg.ValkeyAddr(),
		DB:           cfg.ValkeyDB,
		Password:     cfg.ValkeyPassword,
		DialTimeout:  time.Second,
		ReadTimeout:  500 * time.Millisecond,
		WriteTimeout: 500 * time.Millisecond,
	})
	tracing.Redis(client)

	pingCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if err := client.Ping(pingCtx).Err(); err != nil {
		slog.Warn("Valkey is unavailable, search cache disabled", "error", err)
		_ = client.Close()
		return service.NewSearchCache(nil)
	}
	slog.Info("connected to Valkey", "addr", cfg.ValkeyAddr())
	return service.NewSearchCache(client)
}

type routeHandlers struct {
	product   *handlers.ProductHandler
	search    *handlers.SearchHandler
	category  *handlers.CategoryHandler
	cart      *handlers.CartHandler
	favorite  *handlers.FavoriteHandler
	address   *handlers.AddressHandler
	review    *handlers.ReviewHandler
	assistant *assistant.Handler
}

func registerRoutes(mux *http.ServeMux, auth *middleware.Authenticator, h routeHandlers) {
	route := func(pattern string, handler http.HandlerFunc) {
		method, path, _ := splitPattern(pattern)
		mux.HandleFunc(method+" "+apiPrefix+path, handler)
	}
	seller := func(handler http.HandlerFunc) http.HandlerFunc {
		return auth.RequireRole(middleware.RoleSeller, handler)
	}
	admin := func(handler http.HandlerFunc) http.HandlerFunc {
		return auth.RequireRole(middleware.RoleAdmin, handler)
	}

	// Public.
	route("GET /catalog/products/{idOrSlug}", h.product.GetProduct)
	route("GET /catalog/products/{id}/reviews", h.review.ListProductReviews)
	route("GET /catalog/search", h.search.Search)
	route("GET /catalog/autocomplete", h.search.Suggest)
	route("GET /catalog/cities", h.search.Cities)
	route("GET /catalog/categories", h.category.List)
	if h.assistant != nil {
		route("POST /catalog/assistant/ask", h.assistant.Ask)
	}

	// Any authenticated user.
	route("GET /catalog/cart", auth.Required(h.cart.GetCart))
	route("POST /catalog/cart/items", auth.Required(h.cart.AddItem))
	route("PUT /catalog/cart/items/{productId}", auth.Required(h.cart.SetQuantity))
	route("DELETE /catalog/cart/items/{productId}", auth.Required(h.cart.RemoveItem))

	route("GET /catalog/favorites", auth.Required(h.favorite.List))
	route("GET /catalog/favorites/{productId}", auth.Required(h.favorite.Status))
	route("PUT /catalog/favorites/{productId}", auth.Required(h.favorite.Add))
	route("DELETE /catalog/favorites/{productId}", auth.Required(h.favorite.Remove))

	route("GET /catalog/addresses", auth.Required(h.address.List))
	route("POST /catalog/addresses", auth.Required(h.address.Create))
	route("PUT /catalog/addresses/{id}", auth.Required(h.address.Update))
	route("DELETE /catalog/addresses/{id}", auth.Required(h.address.Delete))
	route("PUT /catalog/addresses/{id}/default", auth.Required(h.address.SetDefault))

	route("POST /catalog/products/{id}/reviews", auth.Required(h.review.CreateReview))
	route("GET /catalog/reviews/me", auth.Required(h.review.ListMyReviews))
	route("PUT /catalog/reviews/{id}", auth.Required(h.review.UpdateReview))
	route("DELETE /catalog/reviews/{id}", auth.Required(h.review.DeleteReview))

	// Sellers.
	route("GET /catalog/seller/products", seller(h.product.SellerListProducts))
	route("POST /catalog/seller/products", seller(h.product.SellerCreateProduct))
	route("PATCH /catalog/seller/products/{id}", seller(h.product.SellerUpdateProduct))
	route("PUT /catalog/seller/products/{id}/images", seller(h.product.SellerReplaceImages))
	route("DELETE /catalog/seller/products/{id}", seller(h.product.SellerDeleteProduct))
	route("GET /catalog/seller/reviews", seller(h.review.SellerListReviews))
	route("PUT /catalog/seller/reviews/{id}/reply", seller(h.review.SellerSetReply))
	route("DELETE /catalog/seller/reviews/{id}/reply", seller(h.review.SellerDeleteReply))

	// Administrators.
	route("GET /admin/categories", admin(h.category.AdminList))
	route("POST /admin/categories", admin(h.category.AdminCreate))
	route("GET /admin/categories/{id}", admin(h.category.AdminGet))
	route("PUT /admin/categories/{id}", admin(h.category.AdminUpdate))
	route("DELETE /admin/categories/{id}", admin(h.category.AdminDelete))

	// Service-to-service calls; the gateway must not expose /internal.
	route("POST /internal/stock/reserve", auth.InternalOnly(h.product.ReserveStock))
	route("POST /internal/stock/restore", auth.InternalOnly(h.product.RestoreStock))
}

// splitPattern splits "METHOD /path" into its parts.
func splitPattern(pattern string) (method, path string, ok bool) {
	for i := 0; i < len(pattern); i++ {
		if pattern[i] == ' ' {
			return pattern[:i], pattern[i+1:], true
		}
	}
	return "", pattern, false
}

func healthHandler(db *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		w.Header().Set("Content-Type", "application/json")
		if err := db.Ping(ctx); err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`{"status":"unavailable"}`))
			return
		}
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	}
}
