//go:build integration

package persistence_test

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"

	"uptime-up/backend/internal/auth"
	"uptime-up/backend/internal/persistence"
)

func TestRepositoryEnforcesUniquenessAndRotatesSession(t *testing.T) {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	repository, err := persistence.Open(databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer repository.Close()

	ctx := context.Background()
	now := time.Now().UTC()
	userID := uuid.New()
	user := auth.User{ID: userID, Email: userID.String() + "@example.test", NormalizedEmail: userID.String() + "@example.test", Username: "u" + userID.String()[:8], NormalizedUsername: "u" + userID.String()[:8], PasswordHash: "hash", CreatedAt: now}
	first := auth.RefreshSession{ID: uuid.New(), UserID: userID, TokenHash: "first-" + uuid.NewString(), ExpiresAt: now.Add(time.Hour), CreatedAt: now}
	if err := repository.CreateUserWithSession(ctx, user, first); err != nil {
		t.Fatal(err)
	}

	duplicate := user
	duplicate.ID = uuid.New()
	duplicate.Username = "u" + duplicate.ID.String()[:8]
	duplicate.NormalizedUsername = duplicate.Username
	if err := repository.CreateUserWithSession(ctx, duplicate, auth.RefreshSession{ID: uuid.New(), UserID: duplicate.ID, TokenHash: "duplicate-" + uuid.NewString(), ExpiresAt: now.Add(time.Hour), CreatedAt: now}); !errors.Is(err, auth.ErrConflict) {
		t.Fatalf("expected uniqueness conflict, got %v", err)
	}

	replacement := auth.RefreshSession{ID: uuid.New(), UserID: userID, TokenHash: "replacement-" + uuid.NewString(), ExpiresAt: now.Add(time.Hour), CreatedAt: now}
	if err := repository.RotateRefreshSession(ctx, first.ID, replacement, now); err != nil {
		t.Fatal(err)
	}
	if _, err := repository.FindActiveRefreshSessionByTokenHash(ctx, first.TokenHash, now); !errors.Is(err, auth.ErrNotFound) {
		t.Fatalf("expected old session to be revoked, got %v", err)
	}
	if _, err := repository.FindActiveRefreshSessionByTokenHash(ctx, replacement.TokenHash, now); err != nil {
		t.Fatalf("expected replacement session, got %v", err)
	}
}
