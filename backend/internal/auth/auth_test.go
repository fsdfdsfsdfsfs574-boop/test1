package auth

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

type repositoryStub struct {
	createUserWithSession func(context.Context, User, RefreshSession) error
	createRefreshSession  func(context.Context, RefreshSession) error
	findUser              func(context.Context, string) (User, error)
	findSession           func(context.Context, string, time.Time) (RefreshSession, error)
	rotateSession         func(context.Context, uuid.UUID, RefreshSession, time.Time) error
}

func (r repositoryStub) CreateUserWithSession(ctx context.Context, user User, session RefreshSession) error {
	return r.createUserWithSession(ctx, user, session)
}

func (r repositoryStub) CreateRefreshSession(ctx context.Context, session RefreshSession) error {
	return r.createRefreshSession(ctx, session)
}

func (r repositoryStub) FindUserByIdentity(ctx context.Context, identity string) (User, error) {
	return r.findUser(ctx, identity)
}

func (r repositoryStub) FindActiveRefreshSessionByTokenHash(ctx context.Context, hash string, now time.Time) (RefreshSession, error) {
	return r.findSession(ctx, hash, now)
}

func (r repositoryStub) RotateRefreshSession(ctx context.Context, currentID uuid.UUID, replacement RefreshSession, now time.Time) error {
	return r.rotateSession(ctx, currentID, replacement, now)
}

func (r repositoryStub) RevokeRefreshSession(context.Context, uuid.UUID, time.Time) error { return nil }

func TestServiceRegisterCreatesNormalizedUserAndSignedToken(t *testing.T) {
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	secret := []byte("12345678901234567890123456789012")
	var storedUser User
	var storedSession RefreshSession
	repository := repositoryStub{
		createUserWithSession: func(_ context.Context, user User, session RefreshSession) error {
			storedUser, storedSession = user, session
			return nil
		},
		createRefreshSession: func(context.Context, RefreshSession) error { return nil },
		findUser:             func(context.Context, string) (User, error) { return User{}, ErrNotFound },
		findSession:          func(context.Context, string, time.Time) (RefreshSession, error) { return RefreshSession{}, ErrNotFound },
		rotateSession:        func(context.Context, uuid.UUID, RefreshSession, time.Time) error { return nil },
	}
	service, err := NewService(repository, secret)
	if err != nil {
		t.Fatal(err)
	}
	service.now = func() time.Time { return now }

	pair, err := service.Register(context.Background(), RegisterInput{Email: "Ada@Example.com", Username: "Ada_Lovelace", Password: "password1"})
	if err != nil {
		t.Fatal(err)
	}
	if storedUser.NormalizedEmail != "ada@example.com" || storedUser.NormalizedUsername != "ada_lovelace" {
		t.Fatalf("user was not normalized: %+v", storedUser)
	}
	if bcrypt.CompareHashAndPassword([]byte(storedUser.PasswordHash), []byte("password1")) != nil {
		t.Fatal("stored password is not a bcrypt hash")
	}
	if storedSession.TokenHash == pair.RefreshToken || storedSession.ExpiresAt != now.Add(RefreshTokenTTL) {
		t.Fatalf("unexpected refresh session: %+v", storedSession)
	}

	parsed, err := jwt.Parse(
		pair.AccessToken,
		func(token *jwt.Token) (any, error) { return secret, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithTimeFunc(func() time.Time { return now }),
	)
	if err != nil || !parsed.Valid {
		t.Fatalf("access token is invalid: %v", err)
	}
	claims := parsed.Claims.(jwt.MapClaims)
	if claims["sub"] != storedUser.ID.String() || pair.ExpiresIn != int64(AccessTokenTTL.Seconds()) || claims["exp"] != float64(now.Add(AccessTokenTTL).Unix()) {
		t.Fatalf("unexpected claims or TTL: %#v", claims)
	}
}

func TestUserIDFromAccessTokenRejectsExpiredToken(t *testing.T) {
	service := newServiceForTest(t, repositoryStub{})
	expired := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{
		Subject:   uuid.NewString(),
		ExpiresAt: jwt.NewNumericDate(time.Unix(1, 0)),
	})
	raw, err := expired.SignedString(service.jwtSecret)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.UserIDFromAccessToken(raw); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("expected expired token to be rejected, got %v", err)
	}
}

func TestServiceRegisterRejectsInvalidInput(t *testing.T) {
	service := newServiceForTest(t, repositoryStub{})
	_, err := service.Register(context.Background(), RegisterInput{Email: "not an email", Username: "a", Password: "short"})
	if !errors.Is(err, ErrValidation) {
		t.Fatalf("expected validation error, got %v", err)
	}
}

func TestServiceRegisterReturnsConflict(t *testing.T) {
	repository := repositoryStub{createUserWithSession: func(context.Context, User, RefreshSession) error { return ErrConflict }}
	service := newServiceForTest(t, repository)
	_, err := service.Register(context.Background(), RegisterInput{Email: "ada@example.com", Username: "ada", Password: "password1"})
	if !errors.Is(err, ErrConflict) {
		t.Fatalf("expected conflict, got %v", err)
	}
}

func TestServiceLoginRejectsWrongPassword(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("right-password"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	repository := repositoryStub{findUser: func(context.Context, string) (User, error) {
		return User{ID: uuid.New(), PasswordHash: string(hash)}, nil
	}}
	service := newServiceForTest(t, repository)
	_, err = service.Login(context.Background(), LoginInput{Identity: "ada@example.com", Password: "wrong-password"})
	if !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("expected invalid credentials, got %v", err)
	}
}

func TestServiceRefreshRotatesSessionAndRejectsReuse(t *testing.T) {
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	current := RefreshSession{ID: uuid.New(), UserID: uuid.New(), ExpiresAt: now.Add(time.Hour)}
	used := false
	repository := repositoryStub{
		findSession: func(_ context.Context, _ string, _ time.Time) (RefreshSession, error) {
			if used {
				return RefreshSession{}, ErrNotFound
			}
			return current, nil
		},
		rotateSession: func(_ context.Context, _ uuid.UUID, replacement RefreshSession, _ time.Time) error {
			used = true
			if replacement.UserID != current.UserID {
				t.Fatal("replacement has wrong user")
			}
			return nil
		},
	}
	service := newServiceForTest(t, repository)
	service.now = func() time.Time { return now }
	pair, err := service.Refresh(context.Background(), "original-token")
	if err != nil || pair.RefreshToken == "" {
		t.Fatalf("expected successful rotation, got %v", err)
	}
	_, err = service.Refresh(context.Background(), "original-token")
	if !errors.Is(err, ErrInvalidRefreshToken) {
		t.Fatalf("expected rejected reuse, got %v", err)
	}
}

func TestServiceRefreshRejectsExpiredOrTamperedToken(t *testing.T) {
	lookups := 0
	repository := repositoryStub{
		findSession: func(context.Context, string, time.Time) (RefreshSession, error) {
			lookups++
			return RefreshSession{}, ErrNotFound
		},
	}
	service := newServiceForTest(t, repository)
	for _, token := range []string{"expired-token", "tampered-token"} {
		if _, err := service.Refresh(context.Background(), token); !errors.Is(err, ErrInvalidRefreshToken) {
			t.Fatalf("expected invalid refresh token for %q, got %v", token, err)
		}
	}
	if lookups != 2 {
		t.Fatalf("expected two token lookups, got %d", lookups)
	}
}

func newServiceForTest(t *testing.T, repository repositoryStub) *Service {
	t.Helper()
	service, err := NewService(repository, []byte("12345678901234567890123456789012"))
	if err != nil {
		t.Fatal(err)
	}
	return service
}
