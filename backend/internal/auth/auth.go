package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/mail"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

const (
	AccessTokenTTL  = 15 * time.Minute
	RefreshTokenTTL = 30 * 24 * time.Hour
)

var (
	ErrValidation          = errors.New("validation failed")
	ErrConflict            = errors.New("resource already exists")
	ErrInvalidCredentials  = errors.New("invalid credentials")
	ErrInvalidRefreshToken = errors.New("invalid refresh token")
	ErrNotFound            = errors.New("not found")
	usernamePattern        = regexp.MustCompile(`^[a-zA-Z0-9_.-]{3,32}$`)
	profileNamePattern     = regexp.MustCompile(`^[\p{L}]+(?:[ '-][\p{L}]+)*$`)
)

type User struct {
	ID                 uuid.UUID
	Email              string
	NormalizedEmail    string
	Username           string
	NormalizedUsername string
	PasswordHash       string
	CreatedAt          time.Time
	AvatarData         []byte
	AvatarMimeType     string
	AvatarFileID       *uuid.UUID
}

type File struct {
	ID        uuid.UUID
	OwnerID   uuid.UUID
	Name      string
	MimeType  string
	Size      int64
	Data      []byte
	CreatedAt time.Time
}

type Monitor struct {
	ID              uuid.UUID
	OwnerID         uuid.UUID
	URL             string
	IntervalSeconds int
	CreatedAt       time.Time
}

const (
	IntervalUnitSeconds = "seconds"
	IntervalUnitMinutes = "minutes"
	IntervalUnitHours   = "hours"
)

type RefreshSession struct {
	ID        uuid.UUID
	UserID    uuid.UUID
	TokenHash string
	ExpiresAt time.Time
	RevokedAt *time.Time
	CreatedAt time.Time
}

type Repository interface {
	CreateUserWithSession(context.Context, User, RefreshSession) error
	CreateRefreshSession(context.Context, RefreshSession) error
	FindUserByIdentity(context.Context, string) (User, error)
	FindActiveRefreshSessionByTokenHash(context.Context, string, time.Time) (RefreshSession, error)
	RotateRefreshSession(context.Context, uuid.UUID, RefreshSession, time.Time) error
	RevokeRefreshSession(context.Context, uuid.UUID, time.Time) error
}

type ProfileRepository interface {
	FindUserByID(context.Context, uuid.UUID) (User, error)
	UpdateUsername(context.Context, uuid.UUID, string) error
}

type AvatarRepository interface {
	ProfileRepository
	UpdateAvatar(context.Context, uuid.UUID, []byte, string) error
}

type FileRepository interface {
	CreateFile(context.Context, File) error
	FindFileByID(context.Context, uuid.UUID) (File, error)
	SetAvatarFile(context.Context, uuid.UUID, uuid.UUID) error
}

type MonitorRepository interface {
	CreateMonitor(context.Context, Monitor) error
	ListMonitors(context.Context, uuid.UUID) ([]Monitor, error)
}

type Service struct {
	repository Repository
	jwtSecret  []byte
	now        func() time.Time
}

type TokenPair struct {
	AccessToken   string
	ExpiresIn     int64
	RefreshToken  string
	RefreshExpiry time.Time
}

type RegisterInput struct {
	Email    string
	Username string
	Password string
}

type LoginInput struct {
	Identity string
	Password string
}

func NewService(repository Repository, jwtSecret []byte) (*Service, error) {
	if repository == nil {
		return nil, fmt.Errorf("auth repository is required")
	}
	if len(jwtSecret) < 32 {
		return nil, fmt.Errorf("JWT secret must contain at least 32 bytes")
	}
	return &Service{repository: repository, jwtSecret: jwtSecret, now: time.Now}, nil
}

func (s *Service) Register(ctx context.Context, input RegisterInput) (TokenPair, error) {
	email, username, err := validateRegistration(input)
	if err != nil {
		return TokenPair{}, err
	}
	passwordHash, err := bcrypt.GenerateFromPassword([]byte(input.Password), bcrypt.DefaultCost)
	if err != nil {
		return TokenPair{}, fmt.Errorf("hash password: %w", err)
	}

	now := s.now().UTC()
	user := User{ID: uuid.New(), Email: email, NormalizedEmail: strings.ToLower(email), Username: username, NormalizedUsername: strings.ToLower(username), PasswordHash: string(passwordHash), CreatedAt: now}
	pair, session, err := s.newTokenPair(user.ID, now)
	if err != nil {
		return TokenPair{}, err
	}
	if err := s.repository.CreateUserWithSession(ctx, user, session); err != nil {
		return TokenPair{}, err
	}
	return pair, nil
}

func (s *Service) Login(ctx context.Context, input LoginInput) (TokenPair, error) {
	identity := normalizeIdentity(input.Identity)
	if identity == "" || input.Password == "" {
		return TokenPair{}, ErrInvalidCredentials
	}
	user, err := s.repository.FindUserByIdentity(ctx, identity)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return TokenPair{}, ErrInvalidCredentials
		}
		return TokenPair{}, err
	}
	if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(input.Password)) != nil {
		return TokenPair{}, ErrInvalidCredentials
	}

	now := s.now().UTC()
	pair, session, err := s.newTokenPair(user.ID, now)
	if err != nil {
		return TokenPair{}, err
	}
	// A login creates an independent refresh session; it does not revoke other devices.
	if err := s.repository.CreateRefreshSession(ctx, session); err != nil {
		return TokenPair{}, err
	}
	return pair, nil
}

func (s *Service) User(ctx context.Context, userID uuid.UUID) (User, error) {
	repository, ok := s.repository.(ProfileRepository)
	if !ok {
		return User{}, ErrNotFound
	}
	return repository.FindUserByID(ctx, userID)
}

func (s *Service) UserIDFromAccessToken(raw string) (uuid.UUID, error) {
	token, err := jwt.ParseWithClaims(raw, &jwt.RegisteredClaims{}, func(token *jwt.Token) (any, error) {
		if token.Method.Alg() != jwt.SigningMethodHS256.Alg() {
			return nil, ErrInvalidCredentials
		}
		return s.jwtSecret, nil
	})
	if err != nil || !token.Valid {
		return uuid.Nil, ErrInvalidCredentials
	}
	subject, err := token.Claims.GetSubject()
	if err != nil || subject == "" {
		return uuid.Nil, ErrInvalidCredentials
	}
	userID, err := uuid.Parse(subject)
	if err != nil {
		return uuid.Nil, ErrInvalidCredentials
	}
	return userID, nil
}

func (s *Service) UpdateUsername(ctx context.Context, userID uuid.UUID, username string) (User, error) {
	username = strings.TrimSpace(username)
	if len([]rune(username)) < 2 || len([]rune(username)) > 64 || !profileNamePattern.MatchString(username) {
		return User{}, fmt.Errorf("%w: name must contain 2-64 letters and may include spaces, hyphens, or apostrophes", ErrValidation)
	}
	repository, ok := s.repository.(ProfileRepository)
	if !ok {
		return User{}, ErrNotFound
	}
	if err := repository.UpdateUsername(ctx, userID, username); err != nil {
		return User{}, err
	}
	return s.User(ctx, userID)
}

func (s *Service) UpdateAvatar(ctx context.Context, userID uuid.UUID, data []byte, mimeType string) (User, error) {
	repository, ok := s.repository.(AvatarRepository)
	if !ok {
		return User{}, ErrNotFound
	}
	if err := repository.UpdateAvatar(ctx, userID, data, mimeType); err != nil {
		return User{}, err
	}
	return s.User(ctx, userID)
}

func (s *Service) UploadFile(ctx context.Context, ownerID uuid.UUID, name, mimeType string, data []byte) (File, error) {
	repository, ok := s.repository.(FileRepository)
	if !ok {
		return File{}, ErrNotFound
	}
	file := File{ID: uuid.New(), OwnerID: ownerID, Name: name, MimeType: mimeType, Size: int64(len(data)), Data: data, CreatedAt: s.now().UTC()}
	if err := repository.CreateFile(ctx, file); err != nil {
		return File{}, err
	}
	return file, nil
}

func (s *Service) File(ctx context.Context, fileID, ownerID uuid.UUID) (File, error) {
	repository, ok := s.repository.(FileRepository)
	if !ok {
		return File{}, ErrNotFound
	}
	file, err := repository.FindFileByID(ctx, fileID)
	if err != nil || file.OwnerID != ownerID {
		return File{}, ErrNotFound
	}
	return file, nil
}

func (s *Service) SetAvatarFile(ctx context.Context, userID, fileID uuid.UUID) (User, error) {
	repository, ok := s.repository.(FileRepository)
	if !ok {
		return User{}, ErrNotFound
	}
	file, err := repository.FindFileByID(ctx, fileID)
	if err != nil || file.OwnerID != userID {
		return User{}, ErrNotFound
	}
	if err := repository.SetAvatarFile(ctx, userID, fileID); err != nil {
		return User{}, err
	}
	return s.User(ctx, userID)
}

func (s *Service) CreateMonitor(ctx context.Context, ownerID uuid.UUID, rawURL string, intervalValue int, intervalUnit string) (Monitor, error) {
	rawURL = strings.TrimSpace(rawURL)
	parsed, err := url.ParseRequestURI(rawURL)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return Monitor{}, fmt.Errorf("%w: URL must be a valid HTTP or HTTPS address", ErrValidation)
	}
	if intervalValue <= 0 {
		return Monitor{}, fmt.Errorf("%w: interval value must be positive", ErrValidation)
	}
	intervalSeconds, err := intervalToSeconds(intervalValue, intervalUnit)
	if err != nil {
		return Monitor{}, err
	}
	repository, ok := s.repository.(MonitorRepository)
	if !ok {
		return Monitor{}, ErrNotFound
	}
	monitor := Monitor{ID: uuid.New(), OwnerID: ownerID, URL: rawURL, IntervalSeconds: intervalSeconds, CreatedAt: s.now().UTC()}
	if err := repository.CreateMonitor(ctx, monitor); err != nil {
		return Monitor{}, err
	}
	return monitor, nil
}

func intervalToSeconds(value int, unit string) (int, error) {
	multiplier := 0
	switch unit {
	case IntervalUnitSeconds:
		multiplier = 1
	case IntervalUnitMinutes:
		multiplier = 60
	case IntervalUnitHours:
		multiplier = 60 * 60
	default:
		return 0, fmt.Errorf("%w: interval unit must be seconds, minutes, or hours", ErrValidation)
	}
	if value > int(^uint(0)>>1)/multiplier {
		return 0, fmt.Errorf("%w: interval is too large", ErrValidation)
	}
	return value * multiplier, nil
}

func (s *Service) ListMonitors(ctx context.Context, ownerID uuid.UUID) ([]Monitor, error) {
	repository, ok := s.repository.(MonitorRepository)
	if !ok {
		return nil, ErrNotFound
	}
	return repository.ListMonitors(ctx, ownerID)
}

func (s *Service) Refresh(ctx context.Context, rawToken string) (TokenPair, error) {
	if rawToken == "" {
		return TokenPair{}, ErrInvalidRefreshToken
	}
	now := s.now().UTC()
	session, err := s.repository.FindActiveRefreshSessionByTokenHash(ctx, hashRefreshToken(rawToken), now)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return TokenPair{}, ErrInvalidRefreshToken
		}
		return TokenPair{}, err
	}
	pair, replacement, err := s.newTokenPair(session.UserID, now)
	if err != nil {
		return TokenPair{}, err
	}
	if err := s.repository.RotateRefreshSession(ctx, session.ID, replacement, now); err != nil {
		if errors.Is(err, ErrNotFound) {
			return TokenPair{}, ErrInvalidRefreshToken
		}
		return TokenPair{}, err
	}
	return pair, nil
}

func (s *Service) Logout(ctx context.Context, rawToken string) error {
	if rawToken == "" {
		return nil
	}

	now := s.now().UTC()
	session, err := s.repository.FindActiveRefreshSessionByTokenHash(ctx, hashRefreshToken(rawToken), now)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil
		}
		return err
	}
	if err := s.repository.RevokeRefreshSession(ctx, session.ID, now); err != nil && !errors.Is(err, ErrNotFound) {
		return err
	}
	return nil
}

func (s *Service) newTokenPair(userID uuid.UUID, now time.Time) (TokenPair, RefreshSession, error) {
	accessExpiry := now.Add(AccessTokenTTL)
	claims := jwt.RegisteredClaims{Subject: userID.String(), IssuedAt: jwt.NewNumericDate(now), ExpiresAt: jwt.NewNumericDate(accessExpiry), ID: uuid.NewString()}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	accessToken, err := token.SignedString(s.jwtSecret)
	if err != nil {
		return TokenPair{}, RefreshSession{}, fmt.Errorf("sign access token: %w", err)
	}
	refreshToken, err := randomRefreshToken()
	if err != nil {
		return TokenPair{}, RefreshSession{}, err
	}
	refreshExpiry := now.Add(RefreshTokenTTL)
	return TokenPair{AccessToken: accessToken, ExpiresIn: int64(AccessTokenTTL.Seconds()), RefreshToken: refreshToken, RefreshExpiry: refreshExpiry}, RefreshSession{ID: uuid.New(), UserID: userID, TokenHash: hashRefreshToken(refreshToken), ExpiresAt: refreshExpiry, CreatedAt: now}, nil
}

func validateRegistration(input RegisterInput) (string, string, error) {
	email := strings.TrimSpace(input.Email)
	parsedEmail, err := mail.ParseAddress(email)
	if err != nil || parsedEmail.Address != email || !strings.Contains(parsedEmail.Address, "@") {
		return "", "", fmt.Errorf("%w: email is invalid", ErrValidation)
	}
	username := strings.TrimSpace(input.Username)
	if !usernamePattern.MatchString(username) {
		return "", "", fmt.Errorf("%w: username must be 3-32 characters and contain only letters, numbers, ., _, or -", ErrValidation)
	}
	if len(input.Password) < 8 {
		return "", "", fmt.Errorf("%w: password must contain at least 8 characters", ErrValidation)
	}
	return email, username, nil
}

func normalizeIdentity(identity string) string { return strings.ToLower(strings.TrimSpace(identity)) }

func randomRefreshToken() (string, error) {
	bytes := make([]byte, 32)
	if _, err := rand.Read(bytes); err != nil {
		return "", fmt.Errorf("generate refresh token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(bytes), nil
}

func hashRefreshToken(rawToken string) string {
	digest := sha256.Sum256([]byte(rawToken))
	return hex.EncodeToString(digest[:])
}
