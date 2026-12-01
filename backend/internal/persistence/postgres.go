package persistence

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"uptime-up/backend/internal/auth"
	"uptime-up/backend/internal/monitor"
)

const (
	maxOpenConnections = 25
	maxIdleConnections = 5
)

type UserModel struct {
	ID                 uuid.UUID `gorm:"type:uuid;primaryKey"`
	Email              string
	NormalizedEmail    string
	Username           string
	NormalizedUsername string
	PasswordHash       string
	CreatedAt          time.Time
	UpdatedAt          time.Time
	AvatarData         []byte `gorm:"type:bytea"`
	AvatarMimeType     string
	AvatarUpdatedAt    *time.Time
	AvatarFileID       *uuid.UUID `gorm:"type:uuid"`
}

func (UserModel) TableName() string { return "users" }

type FileModel struct {
	ID        uuid.UUID `gorm:"type:uuid;primaryKey"`
	OwnerID   uuid.UUID `gorm:"type:uuid;index"`
	Name      string
	MimeType  string
	Size      int64
	Data      []byte `gorm:"type:bytea"`
	CreatedAt time.Time
}

type MonitorModel struct {
	ID              uuid.UUID `gorm:"type:uuid;primaryKey"`
	OwnerID         uuid.UUID `gorm:"type:uuid;index"`
	URL             string
	IntervalSeconds int
	CreatedAt       time.Time
}

func (MonitorModel) TableName() string { return "monitors" }

func (FileModel) TableName() string { return "files" }

type RefreshSessionModel struct {
	ID        uuid.UUID `gorm:"type:uuid;primaryKey"`
	UserID    uuid.UUID `gorm:"type:uuid"`
	TokenHash string
	ExpiresAt time.Time
	RevokedAt *time.Time
	CreatedAt time.Time
	UpdatedAt time.Time
}

func (RefreshSessionModel) TableName() string { return "refresh_sessions" }

type Repository struct {
	db *gorm.DB
}

func Open(databaseURL string) (*Repository, error) {
	db, err := gorm.Open(postgres.Open(databaseURL), &gorm.Config{})
	if err != nil {
		return nil, fmt.Errorf("open PostgreSQL connection: %w", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("get SQL database: %w", err)
	}
	sqlDB.SetMaxOpenConns(maxOpenConnections)
	sqlDB.SetMaxIdleConns(maxIdleConnections)
	sqlDB.SetConnMaxLifetime(5 * time.Minute)
	sqlDB.SetConnMaxIdleTime(time.Minute)
	return &Repository{db: db}, nil
}

func (r *Repository) Close() error {
	sqlDB, err := r.db.DB()
	if err != nil {
		return err
	}
	return sqlDB.Close()
}

func (r *Repository) CreateUserWithSession(ctx context.Context, user auth.User, session auth.RefreshSession) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		userModel := userModelFromDomain(user)
		if err := tx.Create(&userModel).Error; err != nil {
			return classifyError(err)
		}
		sessionModel := sessionModelFromDomain(session)
		if err := tx.Create(&sessionModel).Error; err != nil {
			return classifyError(err)
		}
		return nil
	})
}

func (r *Repository) CreateRefreshSession(ctx context.Context, session auth.RefreshSession) error {
	sessionModel := sessionModelFromDomain(session)
	if err := r.db.WithContext(ctx).Create(&sessionModel).Error; err != nil {
		return classifyError(err)
	}
	return nil
}

func (r *Repository) FindUserByIdentity(ctx context.Context, identity string) (auth.User, error) {
	var model UserModel
	err := r.db.WithContext(ctx).Where("normalized_email = ? OR normalized_username = ?", identity, identity).Take(&model).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return auth.User{}, auth.ErrNotFound
	}
	if err != nil {
		return auth.User{}, fmt.Errorf("find user: %w", err)
	}
	return userFromModel(model), nil
}

func (r *Repository) FindUserByID(ctx context.Context, id uuid.UUID) (auth.User, error) {
	var model UserModel
	err := r.db.WithContext(ctx).Where("id = ?", id).Take(&model).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return auth.User{}, auth.ErrNotFound
	}
	if err != nil {
		return auth.User{}, fmt.Errorf("find user: %w", err)
	}
	return userFromModel(model), nil
}

func (r *Repository) UpdateUsername(ctx context.Context, id uuid.UUID, username string) error {
	result := r.db.WithContext(ctx).Model(&UserModel{}).Where("id = ?", id).Updates(map[string]any{"username": username, "normalized_username": strings.ToLower(username), "updated_at": time.Now().UTC()})
	if result.Error != nil {
		return classifyError(result.Error)
	}
	if result.RowsAffected != 1 {
		return auth.ErrNotFound
	}
	return nil
}

func (r *Repository) UpdateAvatar(ctx context.Context, id uuid.UUID, data []byte, mimeType string) error {
	now := time.Now().UTC()
	result := r.db.WithContext(ctx).Model(&UserModel{}).Where("id = ?", id).Updates(map[string]any{
		"avatar_data": data, "avatar_mime_type": mimeType, "avatar_updated_at": now, "updated_at": now,
	})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return auth.ErrNotFound
	}
	return nil
}

func (r *Repository) CreateFile(ctx context.Context, file auth.File) error {
	model := FileModel{ID: file.ID, OwnerID: file.OwnerID, Name: file.Name, MimeType: file.MimeType, Size: file.Size, Data: file.Data, CreatedAt: file.CreatedAt}
	return r.db.WithContext(ctx).Create(&model).Error
}

func (r *Repository) FindFileByID(ctx context.Context, id uuid.UUID) (auth.File, error) {
	var model FileModel
	if err := r.db.WithContext(ctx).Where("id = ?", id).Take(&model).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return auth.File{}, auth.ErrNotFound
		}
		return auth.File{}, fmt.Errorf("find file: %w", err)
	}
	return auth.File{ID: model.ID, OwnerID: model.OwnerID, Name: model.Name, MimeType: model.MimeType, Size: model.Size, Data: model.Data, CreatedAt: model.CreatedAt}, nil
}

func (r *Repository) SetAvatarFile(ctx context.Context, userID, fileID uuid.UUID) error {
	result := r.db.WithContext(ctx).Model(&UserModel{}).Where("id = ?", userID).Updates(map[string]any{"avatar_file_id": fileID, "updated_at": time.Now().UTC()})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return auth.ErrNotFound
	}
	return nil
}

func (r *Repository) CreateMonitor(ctx context.Context, monitor monitor.Monitor) error {
	model := MonitorModel{ID: monitor.ID, OwnerID: monitor.OwnerID, URL: monitor.URL, IntervalSeconds: monitor.IntervalSeconds, CreatedAt: monitor.CreatedAt}
	return r.db.WithContext(ctx).Create(&model).Error
}

func (r *Repository) CountMonitors(ctx context.Context, ownerID uuid.UUID) (int64, error) {
	var count int64
	if err := r.db.WithContext(ctx).Model(&MonitorModel{}).Where("owner_id = ?", ownerID).Count(&count).Error; err != nil {
		return 0, fmt.Errorf("count monitors: %w", err)
	}
	return count, nil
}

func (r *Repository) ListMonitors(ctx context.Context, ownerID uuid.UUID, limit, offset int) ([]monitor.Monitor, error) {
	var models []MonitorModel
	if err := r.db.WithContext(ctx).Where("owner_id = ?", ownerID).Order("created_at ASC, id ASC").Limit(limit).Offset(offset).Find(&models).Error; err != nil {
		return nil, fmt.Errorf("list monitors: %w", err)
	}
	monitors := make([]monitor.Monitor, 0, len(models))
	for _, model := range models {
		monitors = append(monitors, monitor.Monitor{ID: model.ID, OwnerID: model.OwnerID, URL: model.URL, IntervalSeconds: model.IntervalSeconds, CreatedAt: model.CreatedAt})
	}
	return monitors, nil
}

func (r *Repository) FindActiveRefreshSessionByTokenHash(ctx context.Context, tokenHash string, now time.Time) (auth.RefreshSession, error) {
	var model RefreshSessionModel
	err := r.db.WithContext(ctx).
		Where("token_hash = ? AND revoked_at IS NULL AND expires_at > ?", tokenHash, now).
		Take(&model).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return auth.RefreshSession{}, auth.ErrNotFound
	}
	if err != nil {
		return auth.RefreshSession{}, fmt.Errorf("find refresh session: %w", err)
	}
	return refreshSessionFromModel(model), nil
}

func (r *Repository) RotateRefreshSession(ctx context.Context, currentSessionID uuid.UUID, replacement auth.RefreshSession, now time.Time) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		result := tx.Model(&RefreshSessionModel{}).
			Where("id = ? AND revoked_at IS NULL AND expires_at > ?", currentSessionID, now).
			Update("revoked_at", now)
		if result.Error != nil {
			return fmt.Errorf("revoke refresh session: %w", result.Error)
		}
		if result.RowsAffected != 1 {
			return auth.ErrNotFound
		}
		replacementModel := sessionModelFromDomain(replacement)
		if err := tx.Create(&replacementModel).Error; err != nil {
			return classifyError(err)
		}
		return nil
	})
}

func (r *Repository) RevokeRefreshSession(ctx context.Context, sessionID uuid.UUID, now time.Time) error {
	result := r.db.WithContext(ctx).
		Model(&RefreshSessionModel{}).
		Where("id = ? AND revoked_at IS NULL AND expires_at > ?", sessionID, now).
		Update("revoked_at", now)
	if result.Error != nil {
		return fmt.Errorf("revoke refresh session: %w", result.Error)
	}
	if result.RowsAffected != 1 {
		return auth.ErrNotFound
	}
	return nil
}

func userModelFromDomain(user auth.User) UserModel {
	return UserModel{ID: user.ID, Email: user.Email, NormalizedEmail: user.NormalizedEmail, Username: user.Username, NormalizedUsername: user.NormalizedUsername, PasswordHash: user.PasswordHash, CreatedAt: user.CreatedAt, AvatarData: user.AvatarData, AvatarMimeType: user.AvatarMimeType, AvatarFileID: user.AvatarFileID}
}

func userFromModel(model UserModel) auth.User {
	return auth.User{ID: model.ID, Email: model.Email, NormalizedEmail: model.NormalizedEmail, Username: model.Username, NormalizedUsername: model.NormalizedUsername, PasswordHash: model.PasswordHash, CreatedAt: model.CreatedAt, AvatarData: model.AvatarData, AvatarMimeType: model.AvatarMimeType, AvatarFileID: model.AvatarFileID}
}

func sessionModelFromDomain(session auth.RefreshSession) RefreshSessionModel {
	return RefreshSessionModel{ID: session.ID, UserID: session.UserID, TokenHash: session.TokenHash, ExpiresAt: session.ExpiresAt, RevokedAt: session.RevokedAt, CreatedAt: session.CreatedAt}
}

func refreshSessionFromModel(model RefreshSessionModel) auth.RefreshSession {
	return auth.RefreshSession{ID: model.ID, UserID: model.UserID, TokenHash: model.TokenHash, ExpiresAt: model.ExpiresAt, RevokedAt: model.RevokedAt, CreatedAt: model.CreatedAt}
}

func classifyError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return auth.ErrConflict
	}
	return err
}
