package monitor

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
)

const (
	IntervalUnitSeconds = "seconds"
	IntervalUnitMinutes = "minutes"
	IntervalUnitHours   = "hours"
	MinIntervalSeconds  = 5
	MaxIntervalSeconds  = 24 * 60 * 60
	MaxURLLength        = 2048
	MaxMonitorsPerUser  = 1000
	DefaultListLimit    = 50
	MaxListLimit        = 100
)

var (
	ErrValidation    = errors.New("validation failed")
	ErrLimitExceeded = errors.New("monitor limit exceeded")
)

type Monitor struct {
	ID              uuid.UUID
	OwnerID         uuid.UUID
	URL             string
	IntervalSeconds int
	CreatedAt       time.Time
}

type Repository interface {
	CreateMonitor(context.Context, Monitor) error
	CountMonitors(context.Context, uuid.UUID) (int64, error)
	ListMonitors(context.Context, uuid.UUID, int, int) ([]Monitor, error)
}

type Service struct {
	repository Repository
	now        func() time.Time
}

func NewService(repository Repository) (*Service, error) {
	if repository == nil {
		return nil, fmt.Errorf("monitor repository is required")
	}
	return &Service{repository: repository, now: time.Now}, nil
}

func (s *Service) Create(ctx context.Context, ownerID uuid.UUID, rawURL string, intervalValue int, intervalUnit string) (Monitor, error) {
	validatedURL, err := validateURL(rawURL)
	if err != nil {
		return Monitor{}, err
	}
	intervalSeconds, err := intervalToSeconds(intervalValue, intervalUnit)
	if err != nil {
		return Monitor{}, err
	}
	count, err := s.repository.CountMonitors(ctx, ownerID)
	if err != nil {
		return Monitor{}, err
	}
	if count >= MaxMonitorsPerUser {
		return Monitor{}, ErrLimitExceeded
	}
	monitor := Monitor{ID: uuid.New(), OwnerID: ownerID, URL: validatedURL, IntervalSeconds: intervalSeconds, CreatedAt: s.now().UTC()}
	if err := s.repository.CreateMonitor(ctx, monitor); err != nil {
		return Monitor{}, err
	}
	return monitor, nil
}

func (s *Service) List(ctx context.Context, ownerID uuid.UUID, limit, offset int) ([]Monitor, error) {
	if limit <= 0 {
		limit = DefaultListLimit
	}
	if limit > MaxListLimit {
		limit = MaxListLimit
	}
	if offset < 0 {
		return nil, fmt.Errorf("%w: offset must not be negative", ErrValidation)
	}
	return s.repository.ListMonitors(ctx, ownerID, limit, offset)
}

func validateURL(rawURL string) (string, error) {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" || len(rawURL) > MaxURLLength {
		return "", fmt.Errorf("%w: URL must be between 1 and %d characters", ErrValidation, MaxURLLength)
	}
	parsed, err := url.ParseRequestURI(rawURL)
	if err != nil || parsed.Host == "" || parsed.Opaque != "" || parsed.Fragment != "" || parsed.User != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return "", fmt.Errorf("%w: URL must be a valid HTTP or HTTPS address without credentials", ErrValidation)
	}
	hostname := strings.TrimSuffix(strings.ToLower(parsed.Hostname()), ".")
	if hostname == "" || hostname == "localhost" {
		return "", fmt.Errorf("%w: URL host is not allowed", ErrValidation)
	}
	if ip := net.ParseIP(hostname); ip != nil && isPrivateOrLocalIP(ip) {
		return "", fmt.Errorf("%w: URL host is not allowed", ErrValidation)
	}
	return rawURL, nil
}

func isPrivateOrLocalIP(ip net.IP) bool {
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsUnspecified() || ip.IsMulticast()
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
	if value <= 0 || value > MaxIntervalSeconds/multiplier {
		return 0, fmt.Errorf("%w: interval must be between %d seconds and %d hours", ErrValidation, MinIntervalSeconds, MaxIntervalSeconds/3600)
	}
	seconds := value * multiplier
	if seconds < MinIntervalSeconds || seconds > MaxIntervalSeconds {
		return 0, fmt.Errorf("%w: interval must be between %d seconds and %d hours", ErrValidation, MinIntervalSeconds, MaxIntervalSeconds/3600)
	}
	return seconds, nil
}
