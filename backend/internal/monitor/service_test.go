package monitor

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
)

type repositoryStub struct {
	monitors []Monitor
}

func (r *repositoryStub) CreateMonitor(_ context.Context, value Monitor) error {
	r.monitors = append(r.monitors, value)
	return nil
}

func (r *repositoryStub) CountMonitors(_ context.Context, ownerID uuid.UUID) (int64, error) {
	var count int64
	for _, value := range r.monitors {
		if value.OwnerID == ownerID {
			count++
		}
	}
	return count, nil
}

func (r *repositoryStub) ListMonitors(_ context.Context, ownerID uuid.UUID, limit, offset int) ([]Monitor, error) {
	result := make([]Monitor, 0, limit)
	for _, value := range r.monitors {
		if value.OwnerID == ownerID {
			result = append(result, value)
		}
	}
	if offset >= len(result) {
		return []Monitor{}, nil
	}
	end := offset + limit
	if end > len(result) {
		end = len(result)
	}
	return result[offset:end], nil
}

func TestCreateRejectsPrivateAndCredentialURLs(t *testing.T) {
	service, err := NewService(&repositoryStub{})
	if err != nil {
		t.Fatal(err)
	}
	ownerID := uuid.New()
	for _, rawURL := range []string{"http://127.0.0.1/health", "http://localhost/health", "https://user:password@example.com/health"} {
		if _, err := service.Create(context.Background(), ownerID, rawURL, 5, IntervalUnitSeconds); err == nil {
			t.Fatalf("URL %q was accepted", rawURL)
		}
	}
}

func TestCreateConvertsAndBoundsIntervals(t *testing.T) {
	repository := &repositoryStub{}
	service, err := NewService(repository)
	if err != nil {
		t.Fatal(err)
	}
	monitor, err := service.Create(context.Background(), uuid.New(), "https://example.com/health", 2, IntervalUnitHours)
	if err != nil || monitor.IntervalSeconds != 7200 {
		t.Fatalf("unexpected monitor: %#v, error: %v", monitor, err)
	}
	for _, testCase := range []struct {
		value int
		unit  string
	}{
		{1, IntervalUnitSeconds},
		{25, IntervalUnitHours},
		{1, "days"},
	} {
		if _, err := service.Create(context.Background(), uuid.New(), "https://example.com", testCase.value, testCase.unit); err == nil {
			t.Fatalf("interval %d %s was accepted", testCase.value, testCase.unit)
		}
	}
}

func TestListUsesSafePaginationDefaults(t *testing.T) {
	repository := &repositoryStub{}
	service, err := NewService(repository)
	if err != nil {
		t.Fatal(err)
	}
	service.now = func() time.Time { return time.Unix(1, 0) }
	ownerID := uuid.New()
	for range 3 {
		if _, err := service.Create(context.Background(), ownerID, "https://example.com", 5, IntervalUnitSeconds); err != nil {
			t.Fatal(err)
		}
	}
	monitors, err := service.List(context.Background(), ownerID, 0, 0)
	if err != nil || len(monitors) != 3 {
		t.Fatalf("unexpected list: %d, error: %v", len(monitors), err)
	}
}
