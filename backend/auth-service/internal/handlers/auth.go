package handlers

import (
	"errors"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Mushka-pushka/flower-marketplace/backend/auth-service/internal/middleware"
	"github.com/Mushka-pushka/flower-marketplace/backend/auth-service/internal/models"
	"github.com/Mushka-pushka/flower-marketplace/backend/auth-service/internal/ratelimit"
	"github.com/Mushka-pushka/flower-marketplace/backend/auth-service/internal/service"
	"github.com/Mushka-pushka/flower-marketplace/backend/auth-service/internal/storage"
)

// AuthHandler serves registration, authentication and profile endpoints.
type AuthHandler struct {
	authService *service.AuthService
	blob        storage.Blob
	limiter     *ratelimit.LoginLimiter
}

// NewAuthHandler creates a new AuthHandler.
func NewAuthHandler(authService *service.AuthService, blob storage.Blob, limiter *ratelimit.LoginLimiter) *AuthHandler {
	return &AuthHandler{
		authService: authService,
		blob:        blob,
		limiter:     limiter,
	}
}

// Register godoc
// @Summary      Регистрация нового пользователя
// @Description  Создаёт нового пользователя с ролью customer или seller. Для продавца автоматически создаётся магазин
// @Tags         auth
// @Accept       json
// @Produce      json
// @Param        request body models.RegisterRequest true "Данные для регистрации"
// @Success      201 {object} models.UserResponse
// @Failure      400 {object} ErrorResponse
// @Failure      413 {object} ErrorResponse
// @Failure      409 {object} ErrorResponse "Email уже зарегистрирован"
// @Failure      500 {object} ErrorResponse
// @Router       /auth/register [post]
func (h *AuthHandler) Register(w http.ResponseWriter, r *http.Request) {
	var req models.RegisterRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	user, err := h.authService.Register(r.Context(), &req)
	if err != nil {
		respondServiceError(w, r, err)
		return
	}

	respondJSON(w, http.StatusCreated, user.ToResponse())
}

// Login godoc
// @Summary      Вход в систему
// @Description  Авторизация пользователя с выдачей JWT-токенов
// @Tags         auth
// @Accept       json
// @Produce      json
// @Param        request body models.LoginRequest true "Email и пароль"
// @Success      200 {object} models.LoginResponse
// @Failure      400 {object} ErrorResponse
// @Failure      401 {object} ErrorResponse "Неверный email или пароль"
// @Failure      413 {object} ErrorResponse
// @Failure      403 {object} ErrorResponse "Аккаунт заблокирован"
// @Failure      429 {object} ErrorResponse "Слишком много попыток входа"
// @Failure      500 {object} ErrorResponse
// @Router       /auth/login [post]
func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	var req models.LoginRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	ip := clientIP(r)
	email := strings.ToLower(strings.TrimSpace(req.Email))

	if wait, blocked := h.limiter.Blocked(r.Context(), ip, email); blocked {
		w.Header().Set("Retry-After", strconv.Itoa(int(wait/time.Second)+1))
		respondError(w, http.StatusTooManyRequests, "too many login attempts, try again later")
		return
	}

	user, accessToken, refreshToken, err := h.authService.Login(r.Context(), &req)
	if err != nil {
		if errors.Is(err, service.ErrInvalidCredentials) {
			h.limiter.Fail(r.Context(), ip, email)
		}
		respondServiceError(w, r, err)
		return
	}
	h.limiter.Reset(r.Context(), ip, email)

	userResponse := user.ToResponse()
	respondJSON(w, http.StatusOK, models.LoginResponse{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		TokenType:    tokenTypeBearer,
		ExpiresIn:    int64(h.authService.AccessTokenTTL().Seconds()),
		User:         &userResponse,
	})
}

// RefreshToken godoc
// @Summary      Обновление JWT-токенов
// @Description  Обменивает действующий refresh-токен на новую пару access и refresh токенов
// @Tags         auth
// @Accept       json
// @Produce      json
// @Param        request body RefreshRequest true "Refresh токен"
// @Success      200 {object} RefreshResponse
// @Failure      400 {object} ErrorResponse
// @Failure      401 {object} ErrorResponse
// @Failure      413 {object} ErrorResponse
// @Failure      403 {object} ErrorResponse "Аккаунт заблокирован"
// @Failure      500 {object} ErrorResponse
// @Router       /auth/refresh [post]
func (h *AuthHandler) RefreshToken(w http.ResponseWriter, r *http.Request) {
	var req RefreshRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	accessToken, refreshToken, err := h.authService.RefreshToken(r.Context(), req.RefreshToken)
	if err != nil {
		respondServiceError(w, r, err)
		return
	}

	respondJSON(w, http.StatusOK, RefreshResponse{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		TokenType:    tokenTypeBearer,
	})
}

// Logout godoc
// @Summary      Выход из системы
// @Description  Отзывает сессию, к которой относится refresh-токен (выход на текущем устройстве)
// @Tags         auth
// @Accept       json
// @Param        request body RefreshRequest true "Refresh токен"
// @Success      204
// @Failure      400 {object} ErrorResponse
// @Failure      500 {object} ErrorResponse
// @Router       /auth/logout [post]
func (h *AuthHandler) Logout(w http.ResponseWriter, r *http.Request) {
	var req RefreshRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if err := h.authService.Logout(r.Context(), req.RefreshToken); err != nil {
		respondServiceError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ValidateToken godoc
// @Summary      Проверка JWT-токена
// @Description  Проверяет access-токен и активность аккаунта, возвращает user_id и роль. Используется другими сервисами
// @Tags         auth
// @Produce      json
// @Security     Bearer
// @Success      200 {object} ValidateResponse
// @Failure      401 {object} ErrorResponse
// @Failure      403 {object} ErrorResponse "Аккаунт заблокирован"
// @Router       /auth/validate [post]
func (h *AuthHandler) ValidateToken(w http.ResponseWriter, r *http.Request) {
	user, ok := middleware.GetUserFromContext(r.Context())
	if !ok {
		respondError(w, http.StatusUnauthorized, "user not authenticated")
		return
	}

	respondJSON(w, http.StatusOK, ValidateResponse{UserID: user.ID, Role: user.Role})
}

// Me godoc
// @Summary      Получение профиля текущего пользователя
// @Description  Возвращает данные авторизованного пользователя
// @Tags         auth
// @Produce      json
// @Security     Bearer
// @Success      200 {object} models.UserResponse
// @Failure      401 {object} ErrorResponse
// @Router       /auth/me [get]
func (h *AuthHandler) Me(w http.ResponseWriter, r *http.Request) {
	user, ok := middleware.GetUserFromContext(r.Context())
	if !ok {
		respondError(w, http.StatusUnauthorized, "user not authenticated")
		return
	}

	respondJSON(w, http.StatusOK, user.ToResponse())
}

// UpdateProfile godoc
// @Summary      Обновление профиля пользователя
// @Description  Изменяет имя, фамилию и телефон пользователя. Пустые поля не изменяются
// @Tags         profile
// @Accept       json
// @Produce      json
// @Security     Bearer
// @Param        request body models.UpdateProfileRequest true "Данные для обновления"
// @Success      200 {object} models.UserResponse
// @Failure      400 {object} ErrorResponse
// @Failure      401 {object} ErrorResponse
// @Failure      413 {object} ErrorResponse
// @Failure      500 {object} ErrorResponse
// @Router       /auth/profile [put]
func (h *AuthHandler) UpdateProfile(w http.ResponseWriter, r *http.Request) {
	userID, ok := currentUserID(w, r)
	if !ok {
		return
	}

	var req models.UpdateProfileRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	user, err := h.authService.UpdateProfile(r.Context(), userID, &req)
	if err != nil {
		respondServiceError(w, r, err)
		return
	}

	respondJSON(w, http.StatusOK, user.ToResponse())
}

// ChangePassword godoc
// @Summary      Смена пароля пользователя
// @Description  Меняет пароль при условии корректного старого пароля
// @Tags         profile
// @Accept       json
// @Produce      json
// @Security     Bearer
// @Param        request body models.ChangePasswordRequest true "Старый и новый пароль"
// @Success      200 {object} MessageResponse
// @Failure      400 {object} ErrorResponse
// @Failure      401 {object} ErrorResponse
// @Failure      413 {object} ErrorResponse
// @Failure      500 {object} ErrorResponse
// @Router       /auth/password [put]
func (h *AuthHandler) ChangePassword(w http.ResponseWriter, r *http.Request) {
	userID, ok := currentUserID(w, r)
	if !ok {
		return
	}

	var req models.ChangePasswordRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	if err := h.authService.ChangePassword(r.Context(), userID, &req); err != nil {
		respondServiceError(w, r, err)
		return
	}

	respondJSON(w, http.StatusOK, MessageResponse{Message: "Пароль успешно изменён"})
}

// UploadAvatar godoc
// @Summary      Загрузка аватара
// @Description  Загружает изображение (JPEG, PNG, GIF или WebP, до 5 МБ) и заменяет текущий аватар. Тип файла определяется по содержимому
// @Tags         profile
// @Accept       mpfd
// @Produce      json
// @Security     Bearer
// @Param        avatar formData file true "Файл изображения"
// @Success      200 {object} models.UserResponse
// @Failure      400 {object} ErrorResponse
// @Failure      401 {object} ErrorResponse
// @Failure      413 {object} ErrorResponse "Файл слишком большой"
// @Failure      500 {object} ErrorResponse
// @Router       /auth/avatar [post]
func (h *AuthHandler) UploadAvatar(w http.ResponseWriter, r *http.Request) {
	userID, ok := currentUserID(w, r)
	if !ok {
		return
	}

	// Allow 1 MB on top of the file limit for multipart overhead.
	r.Body = http.MaxBytesReader(w, r.Body, maxAvatarBytes+1<<20)
	file, header, err := r.FormFile("avatar")
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			respondError(w, http.StatusRequestEntityTooLarge, "file too large (max 5MB)")
			return
		}
		respondError(w, http.StatusBadRequest, "avatar file is required")
		return
	}
	defer file.Close()

	if header.Size > maxAvatarBytes {
		respondError(w, http.StatusRequestEntityTooLarge, "file too large (max 5MB)")
		return
	}

	user, err := h.authService.GetUserByID(r.Context(), userID)
	if err != nil {
		respondServiceError(w, r, err)
		return
	}

	avatarURL, err := saveAvatar(r.Context(), h.blob, file, userID)
	if err != nil {
		if errors.Is(err, errUnsupportedImage) {
			respondError(w, http.StatusBadRequest, "avatar must be a JPEG, PNG, GIF or WebP image")
			return
		}
		respondServiceError(w, r, err)
		return
	}

	if err := h.authService.UpdateAvatar(r.Context(), userID, &avatarURL); err != nil {
		removeAvatar(r.Context(), h.blob, avatarURL)
		respondServiceError(w, r, err)
		return
	}

	if user.AvatarURL != nil {
		removeAvatar(r.Context(), h.blob, *user.AvatarURL)
	}
	user.AvatarURL = &avatarURL
	slog.Info("avatar updated", "user_id", userID)

	respondJSON(w, http.StatusOK, user.ToResponse())
}

// clientIP returns the client address set by the gateway in X-Forwarded-For.
func clientIP(r *http.Request) string {
	if forwarded := r.Header.Get("X-Forwarded-For"); forwarded != "" {
		first, _, _ := strings.Cut(forwarded, ",")
		if ip := strings.TrimSpace(first); ip != "" {
			return ip
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
