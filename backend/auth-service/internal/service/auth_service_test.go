package service

import (
	"context"
	"errors"
	"strings"
	"testing"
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
	testSecret   = "0123456789abcdef0123456789abcdef"
	testPassword = "secret123"
	testCity     = "Бобруйск"
)

var errBoom = errors.New("boom")

// fakeUsers is a hand-written UserStore; unset functions fall back to harmless defaults.
type fakeUsers struct {
	create         func(ctx context.Context, user *models.User) error
	createSeller   func(ctx context.Context, user *models.User, shopName, city string) (uuid.UUID, error)
	getByEmail     func(ctx context.Context, email string) (*models.User, error)
	getByID        func(ctx context.Context, id uuid.UUID) (*models.User, error)
	updateProfile  func(ctx context.Context, user *models.User) error
	updatePassword func(ctx context.Context, userID uuid.UUID, hash string) error
	updateAvatar   func(ctx context.Context, userID uuid.UUID, url *string) error
}

func (f *fakeUsers) Create(ctx context.Context, user *models.User) error {
	if f.create != nil {
		return f.create(ctx, user)
	}
	return nil
}

func (f *fakeUsers) CreateSellerWithShop(ctx context.Context, user *models.User, shopName, city string) (uuid.UUID, error) {
	if f.createSeller != nil {
		return f.createSeller(ctx, user, shopName, city)
	}
	return uuid.New(), nil
}

func (f *fakeUsers) GetByEmail(ctx context.Context, email string) (*models.User, error) {
	if f.getByEmail != nil {
		return f.getByEmail(ctx, email)
	}
	return nil, repository.ErrUserNotFound
}

func (f *fakeUsers) GetByID(ctx context.Context, id uuid.UUID) (*models.User, error) {
	if f.getByID != nil {
		return f.getByID(ctx, id)
	}
	return nil, repository.ErrUserNotFound
}

func (f *fakeUsers) UpdateProfile(ctx context.Context, user *models.User) error {
	if f.updateProfile != nil {
		return f.updateProfile(ctx, user)
	}
	return nil
}

func (f *fakeUsers) UpdatePassword(ctx context.Context, userID uuid.UUID, hash string) error {
	if f.updatePassword != nil {
		return f.updatePassword(ctx, userID, hash)
	}
	return nil
}

func (f *fakeUsers) UpdateAvatar(ctx context.Context, userID uuid.UUID, url *string) error {
	if f.updateAvatar != nil {
		return f.updateAvatar(ctx, userID, url)
	}
	return nil
}

// fakeTokens is a hand-written RefreshTokenStore.
type fakeTokens struct {
	create        func(ctx context.Context, id, userID, familyID uuid.UUID, expiresAt time.Time) error
	get           func(ctx context.Context, id uuid.UUID) (*repository.RefreshToken, error)
	markUsed      func(ctx context.Context, id uuid.UUID) (bool, error)
	revokeFamily  func(ctx context.Context, familyID uuid.UUID) error
	revokeAll     func(ctx context.Context, userID uuid.UUID) error
	deleteExpired func(ctx context.Context, userID uuid.UUID) error
}

func (f *fakeTokens) Create(ctx context.Context, id, userID, familyID uuid.UUID, expiresAt time.Time) error {
	if f.create != nil {
		return f.create(ctx, id, userID, familyID, expiresAt)
	}
	return nil
}

func (f *fakeTokens) Get(ctx context.Context, id uuid.UUID) (*repository.RefreshToken, error) {
	if f.get != nil {
		return f.get(ctx, id)
	}
	return nil, repository.ErrRefreshTokenNotFound
}

func (f *fakeTokens) MarkUsed(ctx context.Context, id uuid.UUID) (bool, error) {
	if f.markUsed != nil {
		return f.markUsed(ctx, id)
	}
	return true, nil
}

func (f *fakeTokens) RevokeFamily(ctx context.Context, familyID uuid.UUID) error {
	if f.revokeFamily != nil {
		return f.revokeFamily(ctx, familyID)
	}
	return nil
}

func (f *fakeTokens) RevokeAllForUser(ctx context.Context, userID uuid.UUID) error {
	if f.revokeAll != nil {
		return f.revokeAll(ctx, userID)
	}
	return nil
}

func (f *fakeTokens) DeleteExpiredForUser(ctx context.Context, userID uuid.UUID) error {
	if f.deleteExpired != nil {
		return f.deleteExpired(ctx, userID)
	}
	return nil
}

func newTestService(users *fakeUsers, tokens *fakeTokens) *AuthService {
	return NewAuthService(users, tokens, &config.Config{
		JWTSecret:       testSecret,
		AccessTokenTTL:  15 * time.Minute,
		RefreshTokenTTL: 24 * time.Hour,
	})
}

func testUser(t *testing.T, role string) *models.User {
	t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte(testPassword), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	return &models.User{
		ID:           uuid.New(),
		Email:        "anna@example.com",
		PasswordHash: string(hash),
		FirstName:    "Анна",
		LastName:     "Иванова",
		Role:         role,
		IsActive:     true,
	}
}

func signClaims(t *testing.T, claims Claims) string {
	t.Helper()
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(testSecret))
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	return token
}

func validRegisterRequest() *models.RegisterRequest {
	return &models.RegisterRequest{
		Email:     "Anna@Example.com",
		Password:  testPassword,
		Role:      models.RoleCustomer,
		FirstName: "Анна",
		LastName:  "Иванова",
		Phone:     "+375291234567",
		City:      testCity,
	}
}

func TestAccessTokenTTL(t *testing.T) {
	svc := newTestService(&fakeUsers{}, &fakeTokens{})
	if got := svc.AccessTokenTTL(); got != 15*time.Minute {
		t.Fatalf("got %v", got)
	}
}

func TestNormalizeEmail(t *testing.T) {
	tests := []struct {
		name    string
		in      string
		want    string
		wantErr bool
	}{
		{"trims and lowercases", "  Anna@Example.com ", "anna@example.com", false},
		{"empty", "", "", true},
		{"no at sign", "not-an-email", "", true},
		{"display name rejected", "Anna <anna@example.com>", "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := normalizeEmail(tt.in)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestValidatePassword(t *testing.T) {
	tests := []struct {
		name    string
		in      string
		wantErr bool
	}{
		{"too short", "12345", true},
		{"minimum length", "123456", false},
		{"72 bytes", strings.Repeat("a", 72), false},
		{"73 bytes", strings.Repeat("a", 73), true},
		{"40 cyrillic runes exceed 72 bytes", strings.Repeat("я", 40), true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := validatePassword(tt.in); (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestResolveRole(t *testing.T) {
	tests := []struct {
		in      string
		want    string
		wantErr error
	}{
		{"", models.RoleCustomer, nil},
		{models.RoleCustomer, models.RoleCustomer, nil},
		{models.RoleSeller, models.RoleSeller, nil},
		{"admin", "", ErrInvalidRole},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			got, err := resolveRole(tt.in)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestCleanProfile(t *testing.T) {
	first, last, phone, err := cleanProfile("  Анна ", " Иванова", " +375291234567 ")
	if err != nil || first != "Анна" || last != "Иванова" || phone != "+375291234567" {
		t.Fatalf("got %q %q %q %v", first, last, phone, err)
	}
	long := strings.Repeat("a", maxNameLength+1)
	for _, args := range [][3]string{{long, "", ""}, {"", long, ""}, {"", "", long}} {
		if _, _, _, err := cleanProfile(args[0], args[1], args[2]); err == nil {
			t.Fatalf("expected error for %v", args)
		}
	}
}

func TestDefaultShopName(t *testing.T) {
	if got := defaultShopName("", ""); got != "Мой магазин" {
		t.Fatalf("got %q", got)
	}
	if got := defaultShopName("Анна", "Иванова"); got != "Магазин Анна Иванова" {
		t.Fatalf("got %q", got)
	}
	got := defaultShopName(strings.Repeat("я", 300), "")
	if utf8.RuneCountInString(got) != maxShopNameLen {
		t.Fatalf("name length = %d, want %d", utf8.RuneCountInString(got), maxShopNameLen)
	}
}

func TestCreateUserError(t *testing.T) {
	if err := createUserError(repository.ErrEmailExists); !errors.Is(err, ErrEmailTaken) {
		t.Fatalf("got %v", err)
	}
	if err := createUserError(repository.ErrPhoneExists); !errors.Is(err, ErrPhoneTaken) {
		t.Fatalf("got %v", err)
	}
	if err := createUserError(errBoom); !errors.Is(err, errBoom) {
		t.Fatalf("got %v", err)
	}
}

func TestRegister_Customer(t *testing.T) {
	var created *models.User
	users := &fakeUsers{create: func(_ context.Context, u *models.User) error {
		created = u
		return nil
	}}
	svc := newTestService(users, &fakeTokens{})

	user, err := svc.Register(context.Background(), validRegisterRequest())
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	if created == nil || created.Email != "anna@example.com" || created.Role != models.RoleCustomer || !created.IsActive {
		t.Fatalf("unexpected created user: %+v", created)
	}
	if user.ShopID != nil {
		t.Fatal("customer must not get a shop")
	}
	if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(testPassword)) != nil {
		t.Fatal("password is not hashed correctly")
	}
}

func TestRegister_Seller(t *testing.T) {
	shopID := uuid.New()
	var gotShopName, gotCity string
	users := &fakeUsers{createSeller: func(_ context.Context, _ *models.User, shopName, city string) (uuid.UUID, error) {
		gotShopName, gotCity = shopName, city
		return shopID, nil
	}}
	svc := newTestService(users, &fakeTokens{})

	req := validRegisterRequest()
	req.Role = models.RoleSeller
	user, err := svc.Register(context.Background(), req)
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	if user.ShopID == nil || *user.ShopID != shopID {
		t.Fatalf("shop id = %v, want %v", user.ShopID, shopID)
	}
	if gotShopName != "Магазин Анна Иванова" || gotCity == "" {
		t.Fatalf("shop = %q, city = %q", gotShopName, gotCity)
	}
}

func TestRegister_InvalidInput(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*models.RegisterRequest)
	}{
		{"bad email", func(r *models.RegisterRequest) { r.Email = "nope" }},
		{"short password", func(r *models.RegisterRequest) { r.Password = "123" }},
		{"unknown role", func(r *models.RegisterRequest) { r.Role = "admin" }},
		{"too long name", func(r *models.RegisterRequest) { r.FirstName = strings.Repeat("a", maxNameLength+1) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			called := false
			users := &fakeUsers{
				getByEmail: func(context.Context, string) (*models.User, error) {
					called = true
					return nil, repository.ErrUserNotFound
				},
			}
			svc := newTestService(users, &fakeTokens{})
			req := validRegisterRequest()
			tt.mutate(req)
			if _, err := svc.Register(context.Background(), req); err == nil {
				t.Fatal("expected error")
			}
			if called {
				t.Fatal("repository must not be called for invalid input")
			}
		})
	}
}

func TestRegister_EmailChecks(t *testing.T) {
	existing := testUser(t, models.RoleCustomer)

	t.Run("email taken", func(t *testing.T) {
		users := &fakeUsers{getByEmail: func(context.Context, string) (*models.User, error) { return existing, nil }}
		_, err := newTestService(users, &fakeTokens{}).Register(context.Background(), validRegisterRequest())
		if !errors.Is(err, ErrEmailTaken) {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("lookup failure", func(t *testing.T) {
		users := &fakeUsers{getByEmail: func(context.Context, string) (*models.User, error) { return nil, errBoom }}
		_, err := newTestService(users, &fakeTokens{}).Register(context.Background(), validRegisterRequest())
		if !errors.Is(err, errBoom) {
			t.Fatalf("got %v", err)
		}
	})
}

func TestRegister_CreateErrors(t *testing.T) {
	tests := []struct {
		name string
		repo error
		want error
	}{
		{"email exists", repository.ErrEmailExists, ErrEmailTaken},
		{"phone exists", repository.ErrPhoneExists, ErrPhoneTaken},
		{"other", errBoom, errBoom},
	}
	for _, tt := range tests {
		t.Run("customer/"+tt.name, func(t *testing.T) {
			users := &fakeUsers{create: func(context.Context, *models.User) error { return tt.repo }}
			_, err := newTestService(users, &fakeTokens{}).Register(context.Background(), validRegisterRequest())
			if !errors.Is(err, tt.want) {
				t.Fatalf("got %v, want %v", err, tt.want)
			}
		})
		t.Run("seller/"+tt.name, func(t *testing.T) {
			users := &fakeUsers{createSeller: func(context.Context, *models.User, string, string) (uuid.UUID, error) {
				return uuid.Nil, tt.repo
			}}
			req := validRegisterRequest()
			req.Role = models.RoleSeller
			_, err := newTestService(users, &fakeTokens{}).Register(context.Background(), req)
			if !errors.Is(err, tt.want) {
				t.Fatalf("got %v, want %v", err, tt.want)
			}
		})
	}
}

func TestLogin(t *testing.T) {
	ctx := context.Background()

	t.Run("success issues tokens", func(t *testing.T) {
		user := testUser(t, models.RoleCustomer)
		stored := false
		users := &fakeUsers{getByEmail: func(_ context.Context, email string) (*models.User, error) {
			if email != "anna@example.com" {
				t.Fatalf("email not normalized: %q", email)
			}
			return user, nil
		}}
		tokens := &fakeTokens{
			create: func(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, time.Time) error { stored = true; return nil },
			// Cleanup failure must not break the login.
			deleteExpired: func(context.Context, uuid.UUID) error { return errBoom },
		}
		svc := newTestService(users, tokens)

		got, access, refresh, err := svc.Login(ctx, &models.LoginRequest{Email: "  Anna@Example.com ", Password: testPassword})
		if err != nil {
			t.Fatalf("Login: %v", err)
		}
		if got.ID != user.ID || access == "" || refresh == "" || !stored {
			t.Fatalf("unexpected result: %v %q %q stored=%v", got.ID, access, refresh, stored)
		}
		if id, err := svc.ValidateTokenAndGetUserID(access); err != nil || id != user.ID {
			t.Fatalf("access token invalid: %v %v", id, err)
		}
	})

	t.Run("unknown user", func(t *testing.T) {
		svc := newTestService(&fakeUsers{}, &fakeTokens{})
		_, _, _, err := svc.Login(ctx, &models.LoginRequest{Email: "x@example.com", Password: testPassword})
		if !errors.Is(err, ErrInvalidCredentials) {
			t.Fatalf("got %v", err)
		}
	})

	t.Run("lookup failure", func(t *testing.T) {
		users := &fakeUsers{getByEmail: func(context.Context, string) (*models.User, error) { return nil, errBoom }}
		_, _, _, err := newTestService(users, &fakeTokens{}).Login(ctx, &models.LoginRequest{Email: "x@example.com", Password: testPassword})
		if !errors.Is(err, errBoom) {
			t.Fatalf("got %v", err)
		}
	})

	t.Run("wrong password", func(t *testing.T) {
		user := testUser(t, models.RoleCustomer)
		users := &fakeUsers{getByEmail: func(context.Context, string) (*models.User, error) { return user, nil }}
		_, _, _, err := newTestService(users, &fakeTokens{}).Login(ctx, &models.LoginRequest{Email: user.Email, Password: "wrong-password"})
		if !errors.Is(err, ErrInvalidCredentials) {
			t.Fatalf("got %v", err)
		}
	})

	t.Run("disabled account", func(t *testing.T) {
		user := testUser(t, models.RoleCustomer)
		user.IsActive = false
		users := &fakeUsers{getByEmail: func(context.Context, string) (*models.User, error) { return user, nil }}
		_, _, _, err := newTestService(users, &fakeTokens{}).Login(ctx, &models.LoginRequest{Email: user.Email, Password: testPassword})
		if !errors.Is(err, ErrAccountDisabled) {
			t.Fatalf("got %v", err)
		}
	})

	t.Run("token storage failure", func(t *testing.T) {
		user := testUser(t, models.RoleCustomer)
		users := &fakeUsers{getByEmail: func(context.Context, string) (*models.User, error) { return user, nil }}
		tokens := &fakeTokens{create: func(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, time.Time) error { return errBoom }}
		_, _, _, err := newTestService(users, tokens).Login(ctx, &models.LoginRequest{Email: user.Email, Password: testPassword})
		if !errors.Is(err, errBoom) {
			t.Fatalf("got %v", err)
		}
	})
}

func TestValidateTokenAndGetUserID(t *testing.T) {
	svc := newTestService(&fakeUsers{}, &fakeTokens{})
	user := testUser(t, models.RoleSeller)

	access, err := svc.signToken(user, tokenTypeAccess, time.Minute, "")
	if err != nil {
		t.Fatal(err)
	}
	refresh, err := svc.signToken(user, tokenTypeRefresh, time.Minute, uuid.NewString())
	if err != nil {
		t.Fatal(err)
	}
	expired := signClaims(t, Claims{Type: tokenTypeAccess, RegisteredClaims: jwt.RegisteredClaims{
		Subject:   user.ID.String(),
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(-time.Minute)),
	}})
	badSubject := signClaims(t, Claims{Type: tokenTypeAccess, RegisteredClaims: jwt.RegisteredClaims{
		Subject:   "not-a-uuid",
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Minute)),
	}})
	noExpiry := signClaims(t, Claims{Type: tokenTypeAccess, RegisteredClaims: jwt.RegisteredClaims{Subject: user.ID.String()}})
	otherSecret, err := jwt.NewWithClaims(jwt.SigningMethodHS256, Claims{Type: tokenTypeAccess, RegisteredClaims: jwt.RegisteredClaims{
		Subject:   user.ID.String(),
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Minute)),
	}}).SignedString([]byte("another-secret-another-secret-123"))
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name    string
		token   string
		wantErr bool
	}{
		{"valid access token", access, false},
		{"refresh token is rejected", refresh, true},
		{"expired", expired, true},
		{"subject is not a uuid", badSubject, true},
		{"expiration is required", noExpiry, true},
		{"wrong signature", otherSecret, true},
		{"garbage", "not.a.jwt", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			id, err := svc.ValidateTokenAndGetUserID(tt.token)
			if tt.wantErr {
				if !errors.Is(err, ErrInvalidToken) {
					t.Fatalf("got %v, want ErrInvalidToken", err)
				}
				return
			}
			if err != nil || id != user.ID {
				t.Fatalf("got %v %v", id, err)
			}
		})
	}
}

func TestGetUserFromToken(t *testing.T) {
	user := testUser(t, models.RoleCustomer)
	users := &fakeUsers{getByID: func(_ context.Context, id uuid.UUID) (*models.User, error) {
		if id != user.ID {
			return nil, repository.ErrUserNotFound
		}
		return user, nil
	}}
	svc := newTestService(users, &fakeTokens{})
	access, err := svc.signToken(user, tokenTypeAccess, time.Minute, "")
	if err != nil {
		t.Fatal(err)
	}

	got, err := svc.GetUserFromToken(context.Background(), access)
	if err != nil || got.ID != user.ID {
		t.Fatalf("got %v %v", got, err)
	}
	if _, err := svc.GetUserFromToken(context.Background(), "garbage"); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("got %v", err)
	}
	if got, err := svc.GetUserByID(context.Background(), user.ID); err != nil || got.ID != user.ID {
		t.Fatalf("GetUserByID: %v %v", got, err)
	}
}

// refreshFixture wires a service with one stored refresh token that can be tweaked per test.
type refreshFixture struct {
	svc      *AuthService
	users    *fakeUsers
	tokens   *fakeTokens
	user     *models.User
	stored   *repository.RefreshToken
	tokenID  uuid.UUID
	familyID uuid.UUID
	token    string
	revoked  bool
}

func newRefreshFixture(t *testing.T) *refreshFixture {
	t.Helper()
	f := &refreshFixture{tokenID: uuid.New(), familyID: uuid.New()}
	f.user = testUser(t, models.RoleCustomer)
	f.stored = &repository.RefreshToken{UserID: f.user.ID, FamilyID: f.familyID}
	f.users = &fakeUsers{getByID: func(context.Context, uuid.UUID) (*models.User, error) { return f.user, nil }}
	f.tokens = &fakeTokens{
		get: func(context.Context, uuid.UUID) (*repository.RefreshToken, error) { return f.stored, nil },
		revokeFamily: func(_ context.Context, id uuid.UUID) error {
			f.revoked = id == f.familyID
			return nil
		},
	}
	f.svc = newTestService(f.users, f.tokens)
	token, err := f.svc.signToken(f.user, tokenTypeRefresh, time.Hour, f.tokenID.String())
	if err != nil {
		t.Fatal(err)
	}
	f.token = token
	return f
}

func TestRefreshToken_Success(t *testing.T) {
	f := newRefreshFixture(t)
	var newFamily uuid.UUID
	f.tokens.create = func(_ context.Context, _, _, familyID uuid.UUID, _ time.Time) error {
		newFamily = familyID
		return nil
	}

	access, refresh, err := f.svc.RefreshToken(context.Background(), f.token)
	if err != nil {
		t.Fatalf("RefreshToken: %v", err)
	}
	if access == "" || refresh == "" || refresh == f.token {
		t.Fatalf("unexpected tokens: %q %q", access, refresh)
	}
	if newFamily != f.familyID {
		t.Fatalf("the new token must stay in the same family, got %v", newFamily)
	}
}

func TestRefreshToken_Rejections(t *testing.T) {
	ctx := context.Background()
	longAgo := time.Now().Add(-time.Minute)
	justNow := time.Now()
	revokedAt := time.Now().Add(-time.Hour)

	tests := []struct {
		name        string
		setup       func(f *refreshFixture)
		token       func(f *refreshFixture) string
		want        error
		wantRevoked bool
	}{
		{name: "garbage token", token: func(*refreshFixture) string { return "garbage" }, want: ErrInvalidToken},
		{
			name: "access token instead of refresh",
			token: func(f *refreshFixture) string {
				s, _ := f.svc.signToken(f.user, tokenTypeAccess, time.Hour, "")
				return s
			},
			want: ErrInvalidToken,
		},
		{
			name: "subject is not a uuid",
			token: func(f *refreshFixture) string {
				return signClaims(t, Claims{Type: tokenTypeRefresh, RegisteredClaims: jwt.RegisteredClaims{
					Subject: "x", ID: f.tokenID.String(), ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
				}})
			},
			want: ErrInvalidToken,
		},
		{
			name: "token id is not a uuid",
			token: func(f *refreshFixture) string {
				return signClaims(t, Claims{Type: tokenTypeRefresh, RegisteredClaims: jwt.RegisteredClaims{
					Subject: f.user.ID.String(), ID: "not-a-uuid", ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
				}})
			},
			want: ErrInvalidToken,
		},
		{
			name: "unknown token",
			setup: func(f *refreshFixture) {
				f.tokens.get = func(context.Context, uuid.UUID) (*repository.RefreshToken, error) {
					return nil, repository.ErrRefreshTokenNotFound
				}
			},
			want: ErrInvalidToken,
		},
		{
			name: "storage failure",
			setup: func(f *refreshFixture) {
				f.tokens.get = func(context.Context, uuid.UUID) (*repository.RefreshToken, error) { return nil, errBoom }
			},
			want: errBoom,
		},
		{name: "owned by another user", setup: func(f *refreshFixture) { f.stored.UserID = uuid.New() }, want: ErrInvalidToken},
		{name: "revoked", setup: func(f *refreshFixture) { f.stored.RevokedAt = &revokedAt }, want: ErrInvalidToken},
		{
			name:        "reuse after grace period revokes the family",
			setup:       func(f *refreshFixture) { f.stored.UsedAt = &longAgo },
			want:        ErrInvalidToken,
			wantRevoked: true,
		},
		{
			name: "reuse after grace period survives a revoke failure",
			setup: func(f *refreshFixture) {
				f.stored.UsedAt = &longAgo
				f.tokens.revokeFamily = func(context.Context, uuid.UUID) error { return errBoom }
			},
			want: ErrInvalidToken,
		},
		{name: "reuse inside the grace period keeps the session", setup: func(f *refreshFixture) { f.stored.UsedAt = &justNow }, want: ErrInvalidToken},
		{
			name: "user deleted",
			setup: func(f *refreshFixture) {
				f.users.getByID = func(context.Context, uuid.UUID) (*models.User, error) { return nil, repository.ErrUserNotFound }
			},
			want: ErrInvalidToken,
		},
		{
			name: "user lookup failure",
			setup: func(f *refreshFixture) {
				f.users.getByID = func(context.Context, uuid.UUID) (*models.User, error) { return nil, errBoom }
			},
			want: errBoom,
		},
		{name: "account disabled", setup: func(f *refreshFixture) { f.user.IsActive = false }, want: ErrAccountDisabled},
		{
			name: "mark used failure",
			setup: func(f *refreshFixture) {
				f.tokens.markUsed = func(context.Context, uuid.UUID) (bool, error) { return false, errBoom }
			},
			want: errBoom,
		},
		{
			name: "lost the race for the token",
			setup: func(f *refreshFixture) {
				f.tokens.markUsed = func(context.Context, uuid.UUID) (bool, error) { return false, nil }
			},
			want: ErrInvalidToken,
		},
		{
			name: "new token cannot be stored",
			setup: func(f *refreshFixture) {
				f.tokens.create = func(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, time.Time) error { return errBoom }
			},
			want: errBoom,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newRefreshFixture(t)
			if tt.setup != nil {
				tt.setup(f)
			}
			token := f.token
			if tt.token != nil {
				token = tt.token(f)
			}
			_, _, err := f.svc.RefreshToken(ctx, token)
			if !errors.Is(err, tt.want) {
				t.Fatalf("got %v, want %v", err, tt.want)
			}
			if f.revoked != tt.wantRevoked {
				t.Fatalf("family revoked = %v, want %v", f.revoked, tt.wantRevoked)
			}
		})
	}
}

func TestLogout(t *testing.T) {
	ctx := context.Background()

	t.Run("revokes the session family", func(t *testing.T) {
		f := newRefreshFixture(t)
		if err := f.svc.Logout(ctx, f.token); err != nil {
			t.Fatalf("Logout: %v", err)
		}
		if !f.revoked {
			t.Fatal("family was not revoked")
		}
	})

	t.Run("invalid tokens are ignored", func(t *testing.T) {
		f := newRefreshFixture(t)
		badID := signClaims(t, Claims{Type: tokenTypeRefresh, RegisteredClaims: jwt.RegisteredClaims{
			Subject: f.user.ID.String(), ID: "not-a-uuid", ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
		}})
		for _, token := range []string{"garbage", badID} {
			if err := f.svc.Logout(ctx, token); err != nil {
				t.Fatalf("Logout(%q): %v", token, err)
			}
		}
		if f.revoked {
			t.Fatal("nothing should be revoked")
		}
	})

	t.Run("unknown token is ignored", func(t *testing.T) {
		f := newRefreshFixture(t)
		f.tokens.get = func(context.Context, uuid.UUID) (*repository.RefreshToken, error) {
			return nil, repository.ErrRefreshTokenNotFound
		}
		if err := f.svc.Logout(ctx, f.token); err != nil {
			t.Fatalf("Logout: %v", err)
		}
	})

	t.Run("storage failure", func(t *testing.T) {
		f := newRefreshFixture(t)
		f.tokens.get = func(context.Context, uuid.UUID) (*repository.RefreshToken, error) { return nil, errBoom }
		if err := f.svc.Logout(ctx, f.token); !errors.Is(err, errBoom) {
			t.Fatalf("got %v", err)
		}
	})

	t.Run("revoke failure", func(t *testing.T) {
		f := newRefreshFixture(t)
		f.tokens.revokeFamily = func(context.Context, uuid.UUID) error { return errBoom }
		if err := f.svc.Logout(ctx, f.token); !errors.Is(err, errBoom) {
			t.Fatalf("got %v", err)
		}
	})
}

func TestUpdateProfile(t *testing.T) {
	ctx := context.Background()

	t.Run("updates only non-empty fields", func(t *testing.T) {
		user := testUser(t, models.RoleCustomer)
		user.Phone = "+375291111111"
		var saved *models.User
		users := &fakeUsers{
			getByID:       func(context.Context, uuid.UUID) (*models.User, error) { return user, nil },
			updateProfile: func(_ context.Context, u *models.User) error { saved = u; return nil },
		}
		got, err := newTestService(users, &fakeTokens{}).UpdateProfile(ctx, user.ID, &models.UpdateProfileRequest{FirstName: " Мария "})
		if err != nil {
			t.Fatalf("UpdateProfile: %v", err)
		}
		if saved == nil || got.FirstName != "Мария" || got.LastName != "Иванова" || got.Phone != "+375291111111" {
			t.Fatalf("unexpected profile: %+v", got)
		}
	})

	t.Run("updates last name and phone", func(t *testing.T) {
		user := testUser(t, models.RoleCustomer)
		users := &fakeUsers{getByID: func(context.Context, uuid.UUID) (*models.User, error) { return user, nil }}
		got, err := newTestService(users, &fakeTokens{}).UpdateProfile(ctx, user.ID,
			&models.UpdateProfileRequest{LastName: "Петрова", Phone: "+375292222222"})
		if err != nil || got.LastName != "Петрова" || got.Phone != "+375292222222" {
			t.Fatalf("got %+v %v", got, err)
		}
	})

	t.Run("invalid input", func(t *testing.T) {
		_, err := newTestService(&fakeUsers{}, &fakeTokens{}).UpdateProfile(ctx, uuid.New(),
			&models.UpdateProfileRequest{FirstName: strings.Repeat("a", maxNameLength+1)})
		if err == nil {
			t.Fatal("expected error")
		}
	})

	t.Run("user not found", func(t *testing.T) {
		_, err := newTestService(&fakeUsers{}, &fakeTokens{}).UpdateProfile(ctx, uuid.New(), &models.UpdateProfileRequest{FirstName: "Мария"})
		if !errors.Is(err, repository.ErrUserNotFound) {
			t.Fatalf("got %v", err)
		}
	})

	t.Run("save errors", func(t *testing.T) {
		for _, tt := range []struct {
			repo, want error
		}{
			{repository.ErrPhoneExists, ErrPhoneTaken},
			{errBoom, errBoom},
		} {
			user := testUser(t, models.RoleCustomer)
			users := &fakeUsers{
				getByID:       func(context.Context, uuid.UUID) (*models.User, error) { return user, nil },
				updateProfile: func(context.Context, *models.User) error { return tt.repo },
			}
			_, err := newTestService(users, &fakeTokens{}).UpdateProfile(ctx, user.ID, &models.UpdateProfileRequest{FirstName: "Мария"})
			if !errors.Is(err, tt.want) {
				t.Fatalf("got %v, want %v", err, tt.want)
			}
		}
	})
}

func TestChangePassword(t *testing.T) {
	ctx := context.Background()
	const newPassword = "brand-new-pass"

	t.Run("success rotates the hash and revokes sessions", func(t *testing.T) {
		user := testUser(t, models.RoleCustomer)
		var newHash string
		revoked := false
		users := &fakeUsers{
			getByID:        func(context.Context, uuid.UUID) (*models.User, error) { return user, nil },
			updatePassword: func(_ context.Context, _ uuid.UUID, hash string) error { newHash = hash; return nil },
		}
		tokens := &fakeTokens{revokeAll: func(context.Context, uuid.UUID) error { revoked = true; return nil }}
		err := newTestService(users, tokens).ChangePassword(ctx, user.ID, &models.ChangePasswordRequest{OldPassword: testPassword, NewPassword: newPassword})
		if err != nil {
			t.Fatalf("ChangePassword: %v", err)
		}
		if bcrypt.CompareHashAndPassword([]byte(newHash), []byte(newPassword)) != nil || !revoked {
			t.Fatalf("hash updated = %v, revoked = %v", newHash != "", revoked)
		}
	})

	t.Run("a failed revoke does not fail the change", func(t *testing.T) {
		user := testUser(t, models.RoleCustomer)
		users := &fakeUsers{getByID: func(context.Context, uuid.UUID) (*models.User, error) { return user, nil }}
		tokens := &fakeTokens{revokeAll: func(context.Context, uuid.UUID) error { return errBoom }}
		err := newTestService(users, tokens).ChangePassword(ctx, user.ID, &models.ChangePasswordRequest{OldPassword: testPassword, NewPassword: newPassword})
		if err != nil {
			t.Fatalf("got %v", err)
		}
	})

	t.Run("weak new password", func(t *testing.T) {
		err := newTestService(&fakeUsers{}, &fakeTokens{}).ChangePassword(ctx, uuid.New(), &models.ChangePasswordRequest{OldPassword: testPassword, NewPassword: "123"})
		if err == nil {
			t.Fatal("expected error")
		}
	})

	t.Run("user not found", func(t *testing.T) {
		err := newTestService(&fakeUsers{}, &fakeTokens{}).ChangePassword(ctx, uuid.New(), &models.ChangePasswordRequest{OldPassword: testPassword, NewPassword: newPassword})
		if !errors.Is(err, repository.ErrUserNotFound) {
			t.Fatalf("got %v", err)
		}
	})

	t.Run("wrong old password", func(t *testing.T) {
		user := testUser(t, models.RoleCustomer)
		users := &fakeUsers{getByID: func(context.Context, uuid.UUID) (*models.User, error) { return user, nil }}
		err := newTestService(users, &fakeTokens{}).ChangePassword(ctx, user.ID, &models.ChangePasswordRequest{OldPassword: "wrong-old", NewPassword: newPassword})
		if !errors.Is(err, ErrInvalidOldPassword) {
			t.Fatalf("got %v", err)
		}
	})

	t.Run("save failure", func(t *testing.T) {
		user := testUser(t, models.RoleCustomer)
		users := &fakeUsers{
			getByID:        func(context.Context, uuid.UUID) (*models.User, error) { return user, nil },
			updatePassword: func(context.Context, uuid.UUID, string) error { return errBoom },
		}
		err := newTestService(users, &fakeTokens{}).ChangePassword(ctx, user.ID, &models.ChangePasswordRequest{OldPassword: testPassword, NewPassword: newPassword})
		if !errors.Is(err, errBoom) {
			t.Fatalf("got %v", err)
		}
	})
}

func TestUpdateAvatar(t *testing.T) {
	id := uuid.New()
	url := "https://example.com/a.png"
	var gotID uuid.UUID
	var gotURL *string
	users := &fakeUsers{updateAvatar: func(_ context.Context, userID uuid.UUID, u *string) error {
		gotID, gotURL = userID, u
		return nil
	}}
	if err := newTestService(users, &fakeTokens{}).UpdateAvatar(context.Background(), id, &url); err != nil {
		t.Fatalf("UpdateAvatar: %v", err)
	}
	if gotID != id || gotURL == nil || *gotURL != url {
		t.Fatalf("unexpected call: %v %v", gotID, gotURL)
	}
}

func TestRegister_InvalidCity(t *testing.T) {
	for _, city := range []string{"Мин\x07ск", strings.Repeat("я", maxCityLen+1)} {
		svc := newTestService(&fakeUsers{}, &fakeTokens{})
		req := validRegisterRequest()
		req.City = city
		if _, err := svc.Register(context.Background(), req); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("city %q: got %v", city, err)
		}
	}
}
