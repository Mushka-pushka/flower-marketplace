// @title           Flower Marketplace Auth Service API
// @version         1.0
// @description     Сервис аутентификации и управления пользователями
// @termsOfService  http://swagger.io/terms/

// @contact.name   API Support
// @contact.email  support@flowermarketplace.com

// @host      localhost:8081
// @BasePath  /api/v1

// @securityDefinitions.apikey Bearer
// @in header
// @name Authorization
// @description Введите токен в формате: Bearer <token>

package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
	httpSwagger "github.com/swaggo/http-swagger"

	_ "github.com/Mushka-pushka/flower-marketplace/backend/auth-service/docs"
	"github.com/Mushka-pushka/flower-marketplace/backend/auth-service/internal/config"
	"github.com/Mushka-pushka/flower-marketplace/backend/auth-service/internal/handlers"
	"github.com/Mushka-pushka/flower-marketplace/backend/auth-service/internal/middleware"
	"github.com/Mushka-pushka/flower-marketplace/backend/auth-service/internal/models"
	"github.com/Mushka-pushka/flower-marketplace/backend/auth-service/internal/repository"
	"github.com/Mushka-pushka/flower-marketplace/backend/auth-service/internal/service"
)

const shutdownTimeout = 5 * time.Second

func main() {
	if err := run(); err != nil {
		slog.Error("auth service stopped with error", "error", err)
		os.Exit(1)
	}
}

func run() error {
	loadEnvFiles(".env", "../../.env")

	cfg, err := config.Load()
	if err != nil {
		return err
	}

	slog.SetDefault(newLogger(cfg.LogLevel))

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	db, err := pgxpool.New(ctx, cfg.DatabaseURL())
	if err != nil {
		return err
	}
	defer db.Close()

	if err := db.Ping(ctx); err != nil {
		return err
	}
	slog.Info("connected to PostgreSQL", "host", cfg.DBHost, "db", cfg.DBName)

	server := &http.Server{
		Addr:         ":" + cfg.Port,
		Handler:      newRouter(db, cfg),
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	serverErr := make(chan error, 1)
	go func() {
		slog.Info("auth service started", "addr", "http://localhost:"+cfg.Port)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErr <- err
		}
	}()

	select {
	case err := <-serverErr:
		return err
	case <-ctx.Done():
		slog.Info("shutting down server")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		return err
	}
	slog.Info("server stopped gracefully")
	return nil
}

// newRouter wires dependencies and registers all HTTP routes.
func newRouter(db *pgxpool.Pool, cfg *config.Config) http.Handler {
	userRepo := repository.NewUserRepository(db)
	adminRepo := repository.NewAdminRepository(db)
	statsRepo := repository.NewAdminStatsRepository(db)

	authService := service.NewAuthService(userRepo, cfg)
	adminService := service.NewAdminService(adminRepo)
	statsService := service.NewAdminStatsService(statsRepo)

	authHandler := handlers.NewAuthHandler(authService)
	adminHandler := handlers.NewAdminHandler(adminService)
	statsHandler := handlers.NewAdminStatsHandler(statsService)

	jwt := middleware.NewAuthMiddleware(authService).JWT
	adminOnly := func(h http.HandlerFunc) http.HandlerFunc {
		return jwt(middleware.RequireRole(models.RoleAdmin)(h))
	}
	sellerOnly := func(h http.HandlerFunc) http.HandlerFunc {
		return jwt(middleware.RequireRole(models.RoleSeller)(h))
	}

	mux := http.NewServeMux()

	// Health check.
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()

		w.Header().Set("Content-Type", "application/json")
		if err := db.Ping(ctx); err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`{"status":"unavailable"}`))
			return
		}
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})

	// Public endpoints.
	mux.HandleFunc("POST /api/v1/auth/register", authHandler.Register)
	mux.HandleFunc("POST /api/v1/auth/login", authHandler.Login)
	mux.HandleFunc("POST /api/v1/auth/refresh", authHandler.RefreshToken)

	// Authenticated endpoints (any role).
	mux.HandleFunc("POST /api/v1/auth/validate", jwt(authHandler.ValidateToken))
	mux.HandleFunc("GET /api/v1/auth/me", jwt(authHandler.Me))
	mux.HandleFunc("PUT /api/v1/auth/profile", jwt(authHandler.UpdateProfile))
	mux.HandleFunc("PUT /api/v1/auth/password", jwt(authHandler.ChangePassword))
	mux.HandleFunc("POST /api/v1/auth/avatar", jwt(authHandler.UploadAvatar))

	// Administration (role: admin).
	mux.HandleFunc("GET /api/v1/admin/sellers", adminOnly(adminHandler.GetSellers))
	mux.HandleFunc("PUT /api/v1/admin/sellers/verify", adminOnly(adminHandler.VerifySeller))
	mux.HandleFunc("GET /api/v1/admin/users", adminOnly(adminHandler.GetUsersList))
	mux.HandleFunc("GET /api/v1/admin/users/list", adminOnly(adminHandler.GetUsersListWithFilters))
	mux.HandleFunc("GET /api/v1/admin/users/details", adminOnly(adminHandler.GetUserByIDForAdmin))
	mux.HandleFunc("PUT /api/v1/admin/users/status", adminOnly(adminHandler.UpdateUserStatus))
	mux.HandleFunc("GET /api/v1/admin/stats", adminOnly(statsHandler.GetAdminStats))
	mux.HandleFunc("GET /api/v1/admin/stats/daily", adminOnly(statsHandler.GetDailyStats))

	// Seller shop management (role: seller).
	mux.HandleFunc("GET /api/v1/admin/shop", sellerOnly(adminHandler.GetShopInfo))
	mux.HandleFunc("PUT /api/v1/admin/shop", sellerOnly(adminHandler.UpdateShopName))
	mux.HandleFunc("POST /api/v1/admin/shop/request-verification", sellerOnly(adminHandler.RequestShopVerification))

	// Static files (avatars) and Swagger UI.
	mux.Handle("GET /uploads/", http.StripPrefix("/uploads/", http.FileServer(http.Dir("./uploads"))))
	mux.Handle("GET /swagger/", httpSwagger.WrapHandler)

	return mux
}

// loadEnvFiles loads the given .env files in order. Missing files are ignored,
// and variables that are already set are never overridden, so earlier files win.
func loadEnvFiles(paths ...string) {
	for _, p := range paths {
		if err := godotenv.Load(p); err == nil {
			slog.Info("loaded env file", "path", p)
		}
	}
}

func newLogger(level string) *slog.Logger {
	var l slog.Level
	if err := l.UnmarshalText([]byte(level)); err != nil {
		l = slog.LevelInfo
	}
	return slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: l}))
}

// noListingFS hides directory listings of the wrapped file system.
type noListingFS struct{ fs http.FileSystem }

func (n noListingFS) Open(name string) (http.File, error) {
	f, err := n.fs.Open(name)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	if info.IsDir() {
		_ = f.Close()
		return nil, os.ErrNotExist
	}
	return f, nil
}

// serveUploads serves uploaded files without directory listing and with MIME sniffing disabled.
func serveUploads(dir string) http.Handler {
	files := http.StripPrefix("/uploads/", http.FileServer(noListingFS{http.Dir(dir)}))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		files.ServeHTTP(w, r)
	})
}
