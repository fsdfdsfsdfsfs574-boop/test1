package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"uptime-up/backend/internal/auth"
	"uptime-up/backend/internal/config"
	"uptime-up/backend/internal/monitor"
)

type repositoryStub struct {
	created  auth.RefreshSession
	revoked  bool
	user     auth.User
	avatar   []byte
	mime     string
	files    map[uuid.UUID]auth.File
	monitors []monitor.Monitor
}

func (r *repositoryStub) CreateUserWithSession(_ context.Context, user auth.User, session auth.RefreshSession) error {
	r.created = session
	r.user = user
	return nil
}
func (r *repositoryStub) CreateRefreshSession(_ context.Context, session auth.RefreshSession) error {
	r.created = session
	return nil
}
func (r *repositoryStub) FindUserByIdentity(context.Context, string) (auth.User, error) {
	if r.user.ID == uuid.Nil {
		return auth.User{}, auth.ErrNotFound
	}
	return r.user, nil
}
func (r *repositoryStub) FindUserByID(_ context.Context, id uuid.UUID) (auth.User, error) {
	if r.user.ID != id {
		return auth.User{}, auth.ErrNotFound
	}
	return r.user, nil
}
func (r *repositoryStub) UpdateUsername(_ context.Context, id uuid.UUID, username string) error {
	if r.user.ID != id {
		return auth.ErrNotFound
	}
	r.user.Username = username
	return nil
}
func (r *repositoryStub) UpdateAvatar(_ context.Context, id uuid.UUID, data []byte, mimeType string) error {
	if r.user.ID != id {
		return auth.ErrNotFound
	}
	r.avatar, r.mime = data, mimeType
	r.user.AvatarData, r.user.AvatarMimeType = data, mimeType
	return nil
}
func (r *repositoryStub) CreateFile(_ context.Context, file auth.File) error {
	if r.files == nil {
		r.files = make(map[uuid.UUID]auth.File)
	}
	r.files[file.ID] = file
	return nil
}
func (r *repositoryStub) FindFileByID(_ context.Context, id uuid.UUID) (auth.File, error) {
	file, ok := r.files[id]
	if !ok {
		return auth.File{}, auth.ErrNotFound
	}
	return file, nil
}
func (r *repositoryStub) SetAvatarFile(_ context.Context, userID, fileID uuid.UUID) error {
	if r.user.ID != userID {
		return auth.ErrNotFound
	}
	r.user.AvatarFileID = &fileID
	return nil
}
func (r *repositoryStub) CreateMonitor(_ context.Context, value monitor.Monitor) error {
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
func (r *repositoryStub) ListMonitors(_ context.Context, ownerID uuid.UUID, limit, offset int) ([]monitor.Monitor, error) {
	monitors := make([]monitor.Monitor, 0)
	for _, value := range r.monitors {
		if value.OwnerID == ownerID {
			monitors = append(monitors, value)
		}
	}
	if offset >= len(monitors) {
		return []monitor.Monitor{}, nil
	}
	end := offset + limit
	if end > len(monitors) {
		end = len(monitors)
	}
	return monitors[offset:end], nil
}

func newTestServer(t *testing.T, repository *repositoryStub, service *auth.Service, appConfig config.Config) *Server {
	t.Helper()
	monitorService, err := monitor.NewService(repository)
	if err != nil {
		t.Fatal(err)
	}
	return New(service, monitorService, appConfig)
}
func (r *repositoryStub) FindActiveRefreshSessionByTokenHash(_ context.Context, _ string, _ time.Time) (auth.RefreshSession, error) {
	if r.revoked {
		return auth.RefreshSession{}, auth.ErrNotFound
	}
	return r.created, nil
}
func (r *repositoryStub) RotateRefreshSession(_ context.Context, _ uuid.UUID, session auth.RefreshSession, _ time.Time) error {
	r.created = session
	return nil
}

func (r *repositoryStub) RevokeRefreshSession(_ context.Context, _ uuid.UUID, _ time.Time) error {
	r.revoked = true
	return nil
}

func TestRegisterAndRefreshSetHttpOnlyCookie(t *testing.T) {
	repository := &repositoryStub{}
	service, err := auth.NewService(repository, []byte("12345678901234567890123456789012"))
	if err != nil {
		t.Fatal(err)
	}
	server := newTestServer(t, repository, service, config.Config{RefreshCookieSecure: true, CORSOrigins: []string{"https://app.example.com"}})

	registration := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", strings.NewReader(`{"email":"ada@example.com","username":"ada","password":"password1"}`))
	registration.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	server.Handler().ServeHTTP(response, registration)
	if response.Code != http.StatusCreated || !strings.Contains(response.Body.String(), `"token_type":"Bearer"`) {
		t.Fatalf("unexpected register response: %d %s", response.Code, response.Body.String())
	}
	cookies := response.Result().Cookies()
	if len(cookies) != 1 || !cookies[0].HttpOnly || !cookies[0].Secure || cookies[0].SameSite != http.SameSiteLaxMode || cookies[0].Path != "/api/v1/auth" {
		t.Fatalf("unexpected refresh cookie: %#v", cookies)
	}

	refresh := httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", nil)
	refresh.AddCookie(cookies[0])
	response = httptest.NewRecorder()
	server.Handler().ServeHTTP(response, refresh)
	if response.Code != http.StatusOK || len(response.Result().Cookies()) != 1 {
		t.Fatalf("unexpected refresh response: %d %s", response.Code, response.Body.String())
	}
}

func TestLoginRejectsAmbiguousIdentityAndErrorsAreJSON(t *testing.T) {
	service, err := auth.NewService(&repositoryStub{}, []byte("12345678901234567890123456789012"))
	if err != nil {
		t.Fatal(err)
	}
	server := newTestServer(t, &repositoryStub{}, service, config.Config{CORSOrigins: []string{"https://app.example.com"}})
	request := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(`{"email":"ada@example.com","username":"ada","password":"password1"}`))
	response := httptest.NewRecorder()
	server.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusBadRequest || response.Header().Get("Content-Type") != "application/json" || !strings.Contains(response.Body.String(), `"error"`) {
		t.Fatalf("unexpected error response: %d %s", response.Code, response.Body.String())
	}
}

func TestLogoutClearsRefreshCookie(t *testing.T) {
	repository := &repositoryStub{}
	service, err := auth.NewService(repository, []byte("12345678901234567890123456789012"))
	if err != nil {
		t.Fatal(err)
	}
	server := newTestServer(t, repository, service, config.Config{CORSOrigins: []string{"https://app.example.com"}})
	registration := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", strings.NewReader(`{"email":"ada@example.com","username":"ada","password":"password1"}`))
	registration.Header.Set("Content-Type", "application/json")
	registered := httptest.NewRecorder()
	server.Handler().ServeHTTP(registered, registration)

	request := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
	request.AddCookie(registered.Result().Cookies()[0])
	response := httptest.NewRecorder()
	server.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusNoContent {
		t.Fatalf("unexpected logout response: %d", response.Code)
	}
	cookies := response.Result().Cookies()
	if len(cookies) != 1 || cookies[0].MaxAge >= 0 || !cookies[0].HttpOnly {
		t.Fatalf("refresh cookie was not cleared: %#v", cookies)
	}
	if !repository.revoked {
		t.Fatal("refresh session was not revoked")
	}

	refresh := httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", nil)
	refresh.AddCookie(registered.Result().Cookies()[0])
	refreshed := httptest.NewRecorder()
	server.Handler().ServeHTTP(refreshed, refresh)
	if refreshed.Code != http.StatusUnauthorized {
		t.Fatalf("revoked refresh session was accepted: %d", refreshed.Code)
	}
}

func TestProfileRequiresAccessTokenAndCanBeUpdated(t *testing.T) {
	repository := &repositoryStub{}
	service, err := auth.NewService(repository, []byte("12345678901234567890123456789012"))
	if err != nil {
		t.Fatal(err)
	}
	server := newTestServer(t, repository, service, config.Config{CORSOrigins: []string{"http://localhost:3000"}})
	register := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", strings.NewReader(`{"email":"ada@example.com","username":"ada","password":"password1"}`))
	register.Header.Set("Content-Type", "application/json")
	registered := httptest.NewRecorder()
	server.Handler().ServeHTTP(registered, register)
	if registered.Code != http.StatusCreated {
		t.Fatalf("register failed: %d %s", registered.Code, registered.Body.String())
	}
	var token tokenResponse
	if err := json.Unmarshal(registered.Body.Bytes(), &token); err != nil {
		t.Fatal(err)
	}
	profile := httptest.NewRequest(http.MethodGet, "/api/v1/profile", nil)
	profile.Header.Set("Authorization", "Bearer "+token.AccessToken)
	profileResponse := httptest.NewRecorder()
	server.Handler().ServeHTTP(profileResponse, profile)
	if profileResponse.Code != http.StatusOK || !strings.Contains(profileResponse.Body.String(), `"username":"ada"`) {
		t.Fatalf("profile failed: %d %s", profileResponse.Code, profileResponse.Body.String())
	}
	update := httptest.NewRequest(http.MethodPatch, "/api/v1/profile", strings.NewReader(`{"username":"Антонhu fdgd"}`))
	update.Header.Set("Authorization", "Bearer "+token.AccessToken)
	update.Header.Set("Content-Type", "application/json")
	updated := httptest.NewRecorder()
	server.Handler().ServeHTTP(updated, update)
	if updated.Code != http.StatusOK || !strings.Contains(updated.Body.String(), `"username":"Антонhu fdgd"`) {
		t.Fatalf("profile update failed: %d %s", updated.Code, updated.Body.String())
	}

	unauthorized := httptest.NewRequest(http.MethodGet, "/api/v1/profile", nil)
	unauthorizedResponse := httptest.NewRecorder()
	server.Handler().ServeHTTP(unauthorizedResponse, unauthorized)
	if unauthorizedResponse.Code != http.StatusUnauthorized {
		t.Fatalf("profile without token returned %d", unauthorizedResponse.Code)
	}
}

func TestProfileAvatarUploadRequiresImageAndReturnsIt(t *testing.T) {
	repository := &repositoryStub{}
	service, err := auth.NewService(repository, []byte("12345678901234567890123456789012"))
	if err != nil {
		t.Fatal(err)
	}
	server := newTestServer(t, repository, service, config.Config{CORSOrigins: []string{"http://localhost:3000"}})
	register := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", strings.NewReader(`{"email":"ada@example.com","username":"ada","password":"password1"}`))
	register.Header.Set("Content-Type", "application/json")
	registered := httptest.NewRecorder()
	server.Handler().ServeHTTP(registered, register)
	var token tokenResponse
	if err := json.Unmarshal(registered.Body.Bytes(), &token); err != nil {
		t.Fatal(err)
	}

	body := "\x89PNG\r\n\x1a\nvalid-enough-for-content-sniffing"
	var multipartBody strings.Builder
	multipartBody.WriteString("--avatar-boundary\r\nContent-Disposition: form-data; name=\"file\"; filename=\"avatar.png\"\r\nContent-Type: image/png\r\n\r\n")
	multipartBody.WriteString(body)
	multipartBody.WriteString("\r\n--avatar-boundary--\r\n")
	upload := httptest.NewRequest(http.MethodPost, "/api/v1/files", strings.NewReader(multipartBody.String()))
	upload.Header.Set("Authorization", "Bearer "+token.AccessToken)
	upload.Header.Set("Content-Type", "multipart/form-data; boundary=avatar-boundary")
	uploadResponse := httptest.NewRecorder()
	server.Handler().ServeHTTP(uploadResponse, upload)
	if uploadResponse.Code != http.StatusCreated {
		t.Fatalf("avatar upload failed: %d %s", uploadResponse.Code, uploadResponse.Body.String())
	}
	var uploaded fileResponse
	if err := json.Unmarshal(uploadResponse.Body.Bytes(), &uploaded); err != nil {
		t.Fatal(err)
	}
	selectAvatar := httptest.NewRequest(http.MethodPatch, "/api/v1/profile/avatar", strings.NewReader(`{"file_id":"`+uploaded.ID+`"}`))
	selectAvatar.Header.Set("Authorization", "Bearer "+token.AccessToken)
	selectAvatar.Header.Set("Content-Type", "application/json")
	selectAvatarResponse := httptest.NewRecorder()
	server.Handler().ServeHTTP(selectAvatarResponse, selectAvatar)
	if selectAvatarResponse.Code != http.StatusOK || !strings.Contains(selectAvatarResponse.Body.String(), `"avatar_url":"/api/v1/files/`) {
		t.Fatalf("avatar selection failed: %d %s", selectAvatarResponse.Code, selectAvatarResponse.Body.String())
	}

	avatar := httptest.NewRequest(http.MethodGet, "/api/v1/profile/avatar", nil)
	avatar.Header.Set("Authorization", "Bearer "+token.AccessToken)
	avatarResponse := httptest.NewRecorder()
	server.Handler().ServeHTTP(avatarResponse, avatar)
	if avatarResponse.Code != http.StatusOK || avatarResponse.Header().Get("Content-Type") != "image/png" || avatarResponse.Body.String() != body {
		t.Fatalf("avatar retrieval failed: %d %s", avatarResponse.Code, avatarResponse.Body.String())
	}
}

func TestMonitorsCanBeCreatedAndListedForAuthenticatedUser(t *testing.T) {
	repository := &repositoryStub{}
	service, err := auth.NewService(repository, []byte("12345678901234567890123456789012"))
	if err != nil {
		t.Fatal(err)
	}
	server := newTestServer(t, repository, service, config.Config{})
	register := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", strings.NewReader(`{"email":"ada@example.com","username":"ada","password":"password1"}`))
	register.Header.Set("Content-Type", "application/json")
	registered := httptest.NewRecorder()
	server.Handler().ServeHTTP(registered, register)
	var token tokenResponse
	if err := json.Unmarshal(registered.Body.Bytes(), &token); err != nil {
		t.Fatal(err)
	}

	create := httptest.NewRequest(http.MethodPost, "/api/v1/monitors", strings.NewReader(`{"url":"https://example.com/health","interval_value":10,"interval_unit":"minutes"}`))
	create.Header.Set("Authorization", "Bearer "+token.AccessToken)
	create.Header.Set("Content-Type", "application/json")
	created := httptest.NewRecorder()
	server.Handler().ServeHTTP(created, create)
	if created.Code != http.StatusCreated || !strings.Contains(created.Body.String(), `"interval_seconds":600`) || !strings.Contains(created.Body.String(), `"interval_value":10`) {
		t.Fatalf("create failed: %d %s", created.Code, created.Body.String())
	}

	list := httptest.NewRequest(http.MethodGet, "/api/v1/monitors", nil)
	list.Header.Set("Authorization", "Bearer "+token.AccessToken)
	listed := httptest.NewRecorder()
	server.Handler().ServeHTTP(listed, list)
	if listed.Code != http.StatusOK || !strings.Contains(listed.Body.String(), `https://example.com/health`) {
		t.Fatalf("list failed: %d %s", listed.Code, listed.Body.String())
	}

	invalid := httptest.NewRequest(http.MethodPost, "/api/v1/monitors", strings.NewReader(`{"url":"ftp://example.com","interval_value":7,"interval_unit":"seconds"}`))
	invalid.Header.Set("Authorization", "Bearer "+token.AccessToken)
	invalid.Header.Set("Content-Type", "application/json")
	invalidResponse := httptest.NewRecorder()
	server.Handler().ServeHTTP(invalidResponse, invalid)
	if invalidResponse.Code != http.StatusBadRequest {
		t.Fatalf("invalid monitor returned %d", invalidResponse.Code)
	}
}
