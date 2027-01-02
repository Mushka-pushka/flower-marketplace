// @title           Flower Marketplace Auth Service API
// @version         1.0
// @description     Сервис аутентификации и управления пользователями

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
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
	"github.com/redis/go-redis/v9"
	httpSwagger "github.com/swaggo/http-swagger"

	_ "github.com/Mushka-pushka/flower-marketplace/backend/auth-service/docs"
	"github.com/Mushka-pushka/flower-marketplace/backend/auth-service/internal/clientip"
	"github.com/Mushka-pushka/flower-marketplace/backend/auth-service/internal/config"
	"github.com/Mushka-pushka/flower-marketplace/backend/auth-service/internal/handlers"
	"github.com/Mushka-pushka/flower-marketplace/backend/auth-service/internal/middleware"
	"github.com/Mushka-pushka/flower-marketplace/backend/auth-service/internal/models"
	"github.com/Mushka-pushka/flower-marketplace/backend/auth-service/internal/ratelimit"
	"github.com/Mushka-pushka/flower-marketplace/backend/auth-service/internal/repository"
	"github.com/Mushka-pushka/flower-marketplace/backend/auth-service/internal/service"
	"github.com/Mushka-pushka/flower-marketplace/backend/auth-service/internal/storage"
	"github.com/Mushka-pushka/flower-marketplace/backend/auth-service/internal/tracing"
)

const (
	shutdownTimeout = 5 * time.Second
	avatarURLPrefix = "/uploads/avatars/"
)

func main() {
	if err := run(); err != nil {
		slog.Error("auth service stopped with error", "error", err)
		os.Exit(1)
	}
}

func run() error {
	// 1. Загружаем .env из ENV_FILE (или .env в текущей папке).
	//    В K8s ENV_FILE не задан, файла нет — переменные придут из окружения.
	envFile := os.Getenv("ENV_FILE")
	if envFile == "" {
		envFile = ".env"
	}
	loadEnvFiles(envFile)

	// 2. Читаем конфигурацию.
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	// 3. Устанавливаем логгер (JSON) — только после загрузки конфига.
	slog.SetDefault(newLogger(cfg.LogLevel))

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	shutdownTracing, err := tracing.Setup(ctx, "auth-service")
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
		return err
	}
	defer db.Close()

	if err := db.Ping(ctx); err != nil {
		return err
	}
	slog.Info("connected to PostgreSQL", "host", cfg.DBHost, "db", cfg.DBName)

	// Парсим доверенные прокси для определения IP клиента
	trusted, err := clientip.ParseTrusted(os.Getenv("TRUSTED_GATEWAY"))
	if err != nil {
		return fmt.Errorf("TRUSTED_GATEWAY: %w", err)
	}
	ips := clientip.NewResolver(trusted)

	server := &http.Server{
		Addr:         ":" + cfg.Port,
		Handler:      tracing.Handler(newRouter(db, cfg, ips), "auth-service"),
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
func newRouter(db *pgxpool.Pool, cfg *config.Config, ips *clientip.Resolver) http.Handler {
	userRepo := repository.NewUserRepository(db)
	adminRepo := repository.NewAdminRepository(db)
	statsRepo := repository.NewAdminStatsRepository(db)
	tokenRepo := repository.NewRefreshTokenRepository(db)

	// Используем локальную папку для разработки. Для продакшена здесь будет S3/MinIO.
	blob, err := storage.NewBlobFromEnv(context.Background(), "./uploads/avatars", "avatars/")
	if err != nil {
		slog.Error("failed to init avatar storage", "error", err)
		os.Exit(1)
	}

	// Подключаем Valkey для Rate Limit
	valkey := redis.NewClient(&redis.Options{Addr: net.JoinHostPort(cfg.ValkeyHost, cfg.ValkeyPort)})
	tracing.Redis(valkey)
	loginLimiter := ratelimit.NewLoginLimiter(valkey, 15*time.Minute, 5, 20)

	authService := service.NewAuthService(userRepo, tokenRepo, cfg)
	adminService := service.NewAdminService(adminRepo)
	statsService := service.NewAdminStatsService(statsRepo)

	authHandler := handlers.NewAuthHandler(authService, blob, loginLimiter, ips)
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

	// Health check (readiness: проверяет базу).
	readiness := func(w http.ResponseWriter, r *http.Request) {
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
	mux.HandleFunc("GET /health", readiness)
	mux.HandleFunc("GET /readyz", readiness)

	// Liveness: процесс жив, зависимости не проверяются.
	mux.HandleFunc("GET /livez", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})

	// Public endpoints.
	mux.HandleFunc("POST /api/v1/auth/register", authHandler.Register)
	mux.HandleFunc("POST /api/v1/auth/login", authHandler.Login)
	mux.HandleFunc("POST /api/v1/auth/refresh", authHandler.RefreshToken)
	mux.HandleFunc("POST /api/v1/auth/logout", authHandler.Logout)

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

	mux.Handle("GET "+avatarURLPrefix, storage.ServeHandler(blob, avatarURLPrefix))

	// Swagger UI.
	mux.Handle("GET /swagger/", httpSwagger.WrapHandler)

	return mux
}

// loadEnvFiles loads the given .env files in order. Missing files are ignored,
// and variables that are already set are never overridden, so earlier files win.
// No logging here: slog.SetDefault is called only after config.Load().
func loadEnvFiles(paths ...string) {
	for _, p := range paths {
		_ = godotenv.Load(p)
	}
}

// newLogger returns a JSON logger with the given level.
func newLogger(level string) *slog.Logger {
	var l slog.Level
	if err := l.UnmarshalText([]byte(level)); err != nil {
		l = slog.LevelInfo
	}
	return slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: l}))
}
