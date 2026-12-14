// Package service contains the business logic of the auth service.
package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"github.com/Mushka-pushka/flower-marketplace/backend/auth-service/internal/config"
	"github.com/Mushka-pushka/flower-marketplace/backend/auth-service/internal/models"
	"github.com/Mushka-pushka/flower-marketplace/backend/auth-service/internal/repository"
)

const (
	minPasswordLength = 6
	maxPasswordBytes  = 72 // bcrypt ignores everything after 72 bytes
	maxNameLength     = 100

	tokenTypeAccess  = "access"
	tokenTypeRefresh = "refresh"

	// refreshReuseGrace is the time window during which a reused refresh token
	// is rejected without revoking the whole session. It prevents two browser tabs
	// refreshing the token simultaneously from logging each other out.
	refreshReuseGrace = 10 * time.Second
)

// Claims are the JWT claims issued by the auth service.
type Claims struct {
	Email string `json:"email,omitempty"`
	Role  string `json:"role,omitempty"`
	Type  string `json:"typ"`
	jwt.RegisteredClaims
}

// AuthService implements registration, authentication and profile management.
type AuthService struct {
	userRepo *repository.UserRepository
	tokens   *repository.RefreshTokenRepository
	cfg      *config.Config
}

// NewAuthService creates a new AuthService.
func NewAuthService(userRepo *repository.UserRepository, tokens *repository.RefreshTokenRepository, cfg *config.Config) *AuthService {
	return &AuthService{userRepo: userRepo, tokens: tokens, cfg: cfg}
}

// AccessTokenTTL returns the lifetime of issued access tokens.
func (s *AuthService) AccessTokenTTL() time.Duration {
	return s.cfg.AccessTokenTTL
}

// Register creates a new customer or seller account.
// A seller also gets a shop, created in the same database transaction.
func (s *AuthService) Register(ctx context.Context, req *models.RegisterRequest) (*models.User, error) {
	email, err := normalizeEmail(req.Email)
	if err != nil {
		return nil, err
	}
	if err := validatePassword(req.Password); err != nil {
		return nil, err
	}
	role, err := resolveRole(req.Role)
	if err != nil {
		return nil, err
	}
	firstName, lastName, phone, err := cleanProfile(req.FirstName, req.LastName, req.Phone)
	if err != nil {
		return nil, err
	}
	city, err := normalizeCity(req.City)
	if err != nil {
		return nil, err
	}

	_, err = s.userRepo.GetByEmail(ctx, email)
	switch {
	case err == nil:
		return nil, ErrEmailTaken
	case !errors.Is(err, repository.ErrUserNotFound):
		return nil, fmt.Errorf("check email: %w", err)
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, fmt.Errorf("hash password: %w", err)
	}

	now := time.Now()
	user := &models.User{
		ID:           uuid.New(),
		Email:        email,
		Phone:        phone,
		PasswordHash: string(hash),
		FirstName:    firstName,
		LastName:     lastName,
		Role:         role,
		IsActive:     true,
		CreatedAt:    now,
		UpdatedAt:    now,
	}

	if role == models.RoleSeller {
		shopID, err := s.userRepo.CreateSellerWithShop(ctx, user, defaultShopName(firstName, lastName), city)
		if err != nil {
			return nil, createUserError(err)
		}
		user.ShopID = &shopID
		return user, nil
	}

	if err := s.userRepo.Create(ctx, user); err != nil {
		return nil, createUserError(err)
	}
	return user, nil
}

// createUserError converts repository errors raised while creating a user.
func createUserError(err error) error {
	switch {
	case errors.Is(err, repository.ErrEmailExists):
		return ErrEmailTaken
	case errors.Is(err, repository.ErrPhoneExists):
		return ErrPhoneTaken
	default:
		return fmt.Errorf("create user: %w", err)
	}
}

// defaultShopName builds the initial shop name from the owner's name.
func defaultShopName(firstName, lastName string) string {
	owner := strings.TrimSpace(firstName + " " + lastName)
	if owner == "" {
		return "Мой магазин"
	}
	name := []rune("Магазин " + owner)
	if len(name) > maxShopNameLen {
		name = name[:maxShopNameLen]
	}
	return string(name)
}

// Login verifies credentials and returns the user with a new access/refresh token pair.
func (s *AuthService) Login(ctx context.Context, req *models.LoginRequest) (*models.User, string, string, error) {
	email := strings.ToLower(strings.TrimSpace(req.Email))

	user, err := s.userRepo.GetByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, repository.ErrUserNotFound) {
			return nil, "", "", ErrInvalidCredentials
		}
		return nil, "", "", fmt.Errorf("find user: %w", err)
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.Password)); err != nil {
		return nil, "", "", ErrInvalidCredentials
	}

	if !user.IsActive {
		return nil, "", "", ErrAccountDisabled
	}

	// Best-effort cleanup of expired tokens for this user.
	if err := s.tokens.DeleteExpiredForUser(ctx, user.ID); err != nil {
		slog.Warn("failed to clean expired refresh tokens", "error", err)
	}

	// Start a new session with a new family ID.
	accessToken, refreshToken, err := s.generateTokens(ctx, user, uuid.New())
	if err != nil {
		return nil, "", "", fmt.Errorf("generate tokens: %w", err)
	}
	return user, accessToken, refreshToken, nil
}

// RefreshToken exchanges a valid refresh token for a new token pair.
func (s *AuthService) RefreshToken(ctx context.Context, refreshToken string) (string, string, error) {
	claims, err := s.parseToken(refreshToken, tokenTypeRefresh)
	if err != nil {
		return "", "", err
	}
	userID, err := subjectID(claims)
	if err != nil {
		return "", "", err
	}
	tokenID, err := uuid.Parse(claims.ID)
	if err != nil {
		return "", "", ErrInvalidToken
	}

	stored, err := s.tokens.Get(ctx, tokenID)
	if err != nil {
		if errors.Is(err, repository.ErrRefreshTokenNotFound) {
			return "", "", ErrInvalidToken
		}
		return "", "", fmt.Errorf("find refresh token: %w", err)
	}
	if stored.UserID != userID || stored.RevokedAt != nil {
		return "", "", ErrInvalidToken
	}
	if stored.UsedAt != nil {
		// A rotated token presented again after the grace period means it leaked: end the session.
		if time.Since(*stored.UsedAt) > refreshReuseGrace {
			slog.Warn("refresh token reuse detected", "user_id", userID)
			if err := s.tokens.RevokeFamily(ctx, stored.FamilyID); err != nil {
				slog.Error("failed to revoke token family", "error", err)
			}
		}
		return "", "", ErrInvalidToken
	}

	user, err := s.userRepo.GetByID(ctx, userID)
	if err != nil {
		if errors.Is(err, repository.ErrUserNotFound) {
			return "", "", ErrInvalidToken
		}
		return "", "", fmt.Errorf("find user: %w", err)
	}
	if !user.IsActive {
		return "", "", ErrAccountDisabled
	}

	// Atomically mark used. If another concurrent request won, it fails here.
	used, err := s.tokens.MarkUsed(ctx, tokenID)
	if err != nil {
		return "", "", fmt.Errorf("mark refresh token used: %w", err)
	}
	if !used {
		return "", "", ErrInvalidToken
	}

	// Issue a new pair within the same family.
	return s.generateTokens(ctx, user, stored.FamilyID)
}

// Logout revokes the login session of the given refresh token. It is idempotent:
// a token that is invalid or unknown needs no revocation.
func (s *AuthService) Logout(ctx context.Context, refreshToken string) error {
	claims, err := s.parseToken(refreshToken, tokenTypeRefresh)
	if err != nil {
		return nil
	}
	tokenID, err := uuid.Parse(claims.ID)
	if err != nil {
		return nil
	}
	stored, err := s.tokens.Get(ctx, tokenID)
	if err != nil {
		if errors.Is(err, repository.ErrRefreshTokenNotFound) {
			return nil
		}
		return fmt.Errorf("find refresh token: %w", err)
	}
	if err := s.tokens.RevokeFamily(ctx, stored.FamilyID); err != nil {
		return fmt.Errorf("revoke session: %w", err)
	}
	return nil
}

// GetUserFromToken returns the user owning a valid access token.
func (s *AuthService) GetUserFromToken(ctx context.Context, accessToken string) (*models.User, error) {
	userID, err := s.ValidateTokenAndGetUserID(accessToken)
	if err != nil {
		return nil, err
	}
	return s.userRepo.GetByID(ctx, userID)
}

// ValidateTokenAndGetUserID validates an access token and returns the user ID.
func (s *AuthService) ValidateTokenAndGetUserID(accessToken string) (uuid.UUID, error) {
	claims, err := s.parseToken(accessToken, tokenTypeAccess)
	if err != nil {
		return uuid.Nil, err
	}
	return subjectID(claims)
}

// GetUserByID returns a user by ID.
func (s *AuthService) GetUserByID(ctx context.Context, userID uuid.UUID) (*models.User, error) {
	return s.userRepo.GetByID(ctx, userID)
}

// UpdateProfile updates non-empty profile fields of the user.
func (s *AuthService) UpdateProfile(ctx context.Context, userID uuid.UUID, req *models.UpdateProfileRequest) (*models.User, error) {
	firstName, lastName, phone, err := cleanProfile(req.FirstName, req.LastName, req.Phone)
	if err != nil {
		return nil, err
	}

	user, err := s.userRepo.GetByID(ctx, userID)
	if err != nil {
		return nil, err
	}

	if firstName != "" {
		user.FirstName = firstName
	}
	if lastName != "" {
		user.LastName = lastName
	}
	if phone != "" {
		user.Phone = phone
	}
	user.UpdatedAt = time.Now()

	if err := s.userRepo.UpdateProfile(ctx, user); err != nil {
		if errors.Is(err, repository.ErrPhoneExists) {
			return nil, ErrPhoneTaken
		}
		return nil, fmt.Errorf("update profile: %w", err)
	}
	return user, nil
}

// ChangePassword changes the password after verifying the old one.
func (s *AuthService) ChangePassword(ctx context.Context, userID uuid.UUID, req *models.ChangePasswordRequest) error {
	if err := validatePassword(req.NewPassword); err != nil {
		return err
	}

	user, err := s.userRepo.GetByID(ctx, userID)
	if err != nil {
		return err
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.OldPassword)); err != nil {
		return ErrInvalidOldPassword
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(req.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("hash password: %w", err)
	}

	if err := s.userRepo.UpdatePassword(ctx, userID, string(hash)); err != nil {
		return err
	}

	// Revoke all refresh tokens of the user (log out other devices).
	if err := s.tokens.RevokeAllForUser(ctx, userID); err != nil {
		slog.Warn("failed to revoke refresh tokens", "user_id", userID, "error", err)
	}
	return nil
}

// UpdateAvatar stores the avatar URL of the user.
func (s *AuthService) UpdateAvatar(ctx context.Context, userID uuid.UUID, avatarURL *string) error {
	return s.userRepo.UpdateAvatar(ctx, userID, avatarURL)
}

// generateTokens issues an access and a refresh token for the user.
func (s *AuthService) generateTokens(ctx context.Context, user *models.User, familyID uuid.UUID) (string, string, error) {
	access, err := s.signToken(user, tokenTypeAccess, s.cfg.AccessTokenTTL, "")
	if err != nil {
		return "", "", err
	}
	tokenID := uuid.New()
	refresh, err := s.signToken(user, tokenTypeRefresh, s.cfg.RefreshTokenTTL, tokenID.String())
	if err != nil {
		return "", "", err
	}
	expiresAt := time.Now().Add(s.cfg.RefreshTokenTTL)
	if err := s.tokens.Create(ctx, tokenID, user.ID, familyID, expiresAt); err != nil {
		return "", "", fmt.Errorf("store refresh token: %w", err)
	}
	return access, refresh, nil
}

func (s *AuthService) signToken(user *models.User, tokenType string, ttl time.Duration, tokenID string) (string, error) {
	now := time.Now()
	claims := Claims{
		Type: tokenType,
		RegisteredClaims: jwt.RegisteredClaims{
			ID:        tokenID,
			Subject:   user.ID.String(),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
		},
	}
	if tokenType == tokenTypeAccess {
		claims.Email = user.Email
		claims.Role = user.Role
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(s.cfg.JWTSecret))
}

// parseToken verifies signature, expiration and the expected token type.
func (s *AuthService) parseToken(tokenString, expectedType string) (*Claims, error) {
	claims := &Claims{}
	token, err := jwt.ParseWithClaims(
		tokenString,
		claims,
		func(*jwt.Token) (any, error) { return []byte(s.cfg.JWTSecret), nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithExpirationRequired(),
	)
	if err != nil || !token.Valid {
		slog.Debug("token rejected", "error", err)
		return nil, ErrInvalidToken
	}
	if claims.Type != expectedType {
		slog.Debug("unexpected token type", "got", claims.Type, "want", expectedType)
		return nil, ErrInvalidToken
	}
	return claims, nil
}

func subjectID(claims *Claims) (uuid.UUID, error) {
	id, err := uuid.Parse(claims.Subject)
	if err != nil {
		return uuid.Nil, ErrInvalidToken
	}
	return id, nil
}

func normalizeEmail(raw string) (string, error) {
	email := strings.ToLower(strings.TrimSpace(raw))
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email {
		return "", invalidInput("email is invalid")
	}
	return email, nil
}

func validatePassword(password string) error {
	if utf8.RuneCountInString(password) < minPasswordLength {
		return invalidInput(fmt.Sprintf("password must be at least %d characters", minPasswordLength))
	}
	if len(password) > maxPasswordBytes {
		return invalidInput(fmt.Sprintf("password must be at most %d bytes", maxPasswordBytes))
	}
	return nil
}

func resolveRole(role string) (string, error) {
	switch role {
	case "":
		return models.RoleCustomer, nil
	case models.RoleCustomer, models.RoleSeller:
		return role, nil
	default:
		return "", ErrInvalidRole
	}
}

// cleanProfile trims profile fields and checks their length.
func cleanProfile(firstName, lastName, phone string) (string, string, string, error) {
	firstName = strings.TrimSpace(firstName)
	lastName = strings.TrimSpace(lastName)
	phone = strings.TrimSpace(phone)

	for field, value := range map[string]string{"first_name": firstName, "last_name": lastName, "phone": phone} {
		if utf8.RuneCountInString(value) > maxNameLength {
			return "", "", "", invalidInput(fmt.Sprintf("%s is too long", field))
		}
	}
	return firstName, lastName, phone, nil
}
