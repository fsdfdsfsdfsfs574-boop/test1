package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"uptime-up/backend/internal/auth"
	"uptime-up/backend/internal/config"
	"uptime-up/backend/internal/monitor"
)

const refreshCookieName = "refresh_token"

const maxAvatarSize = 5 << 20
const maxFileSize = 20 << 20

type Server struct {
	authService    *auth.Service
	monitorService *monitor.Service
	config         config.Config
}

func New(authService *auth.Service, monitorService *monitor.Service, appConfig config.Config) *Server {
	return &Server{authService: authService, monitorService: monitorService, config: appConfig}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/auth/register", s.register)
	mux.HandleFunc("POST /api/v1/auth/login", s.login)
	mux.HandleFunc("POST /api/v1/auth/refresh", s.refresh)
	mux.HandleFunc("POST /api/v1/auth/logout", s.logout)
	mux.HandleFunc("GET /api/v1/profile", s.profile)
	mux.HandleFunc("PATCH /api/v1/profile", s.updateProfile)
	mux.HandleFunc("POST /api/v1/profile/avatar", s.uploadAvatar)
	mux.HandleFunc("GET /api/v1/profile/avatar", s.avatar)
	mux.HandleFunc("POST /api/v1/files", s.uploadFile)
	mux.HandleFunc("GET /api/v1/files/{id}", s.file)
	mux.HandleFunc("PATCH /api/v1/profile/avatar", s.setAvatar)
	mux.HandleFunc("GET /api/v1/monitors", s.listMonitors)
	mux.HandleFunc("POST /api/v1/monitors", s.createMonitor)
	return s.cors(mux)
}

type registerRequest struct {
	Email    string `json:"email"`
	Username string `json:"username"`
	Password string `json:"password"`
}

type loginRequest struct {
	Email    string `json:"email"`
	Username string `json:"username"`
	Password string `json:"password"`
}

type tokenResponse struct {
	AccessToken string `json:"access_token"`
	ExpiresIn   int64  `json:"expires_in"`
	TokenType   string `json:"token_type"`
}

type errorResponse struct {
	Error string `json:"error"`
}

type profileResponse struct {
	Email     string `json:"email"`
	Username  string `json:"username"`
	AvatarURL string `json:"avatar_url,omitempty"`
}
type profileUpdateRequest struct {
	Username string `json:"username"`
}

type fileResponse struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	ContentType string `json:"content_type"`
	Size        int64  `json:"size"`
	URL         string `json:"url"`
}

type avatarUpdateRequest struct {
	FileID string `json:"file_id"`
}

type createMonitorRequest struct {
	URL           string `json:"url"`
	IntervalValue int    `json:"interval_value"`
	IntervalUnit  string `json:"interval_unit"`
}

type monitorResponse struct {
	ID              string    `json:"id"`
	URL             string    `json:"url"`
	IntervalSeconds int       `json:"interval_seconds"`
	IntervalValue   int       `json:"interval_value"`
	IntervalUnit    string    `json:"interval_unit"`
	CreatedAt       time.Time `json:"created_at"`
}

func (s *Server) register(w http.ResponseWriter, r *http.Request) {
	var request registerRequest
	if err := decodeJSON(r, &request); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	pair, err := s.authService.Register(r.Context(), auth.RegisterInput{Email: request.Email, Username: request.Username, Password: request.Password})
	if err != nil {
		s.writeAuthError(w, err)
		return
	}
	s.writeTokenPair(w, pair, http.StatusCreated)
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var request loginRequest
	if err := decodeJSON(r, &request); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	identity := request.Email
	if identity == "" {
		identity = request.Username
	}
	if request.Email != "" && request.Username != "" {
		writeError(w, http.StatusBadRequest, "provide either email or username")
		return
	}
	pair, err := s.authService.Login(r.Context(), auth.LoginInput{Identity: identity, Password: request.Password})
	if err != nil {
		s.writeAuthError(w, err)
		return
	}
	s.writeTokenPair(w, pair, http.StatusOK)
}

func (s *Server) refresh(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie(refreshCookieName)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "invalid refresh token")
		return
	}
	pair, err := s.authService.Refresh(r.Context(), cookie.Value)
	if err != nil {
		s.writeAuthError(w, err)
		return
	}
	s.writeTokenPair(w, pair, http.StatusOK)
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie(refreshCookieName)
	if err == nil {
		if err := s.authService.Logout(r.Context(), cookie.Value); err != nil {
			s.writeAuthError(w, err)
			return
		}
	}
	s.clearRefreshCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) profile(w http.ResponseWriter, r *http.Request) {
	user, ok := s.authenticatedUser(w, r)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, profileResponseFromUser(user))
}

func (s *Server) updateProfile(w http.ResponseWriter, r *http.Request) {
	user, ok := s.authenticatedUser(w, r)
	if !ok {
		return
	}
	var request profileUpdateRequest
	if err := decodeJSON(r, &request); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	updated, err := s.authService.UpdateUsername(r.Context(), user.ID, request.Username)
	if err != nil {
		s.writeAuthError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, profileResponseFromUser(updated))
}

func (s *Server) uploadAvatar(w http.ResponseWriter, r *http.Request) {
	user, ok := s.authenticatedUser(w, r)
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxAvatarSize+1<<20)
	if err := r.ParseMultipartForm(maxAvatarSize + 1<<20); err != nil {
		writeError(w, http.StatusBadRequest, "avatar file is too large or invalid")
		return
	}
	file, header, err := r.FormFile("avatar")
	if err != nil {
		writeError(w, http.StatusBadRequest, "avatar file is required")
		return
	}
	defer file.Close()
	if header.Size > maxAvatarSize {
		writeError(w, http.StatusRequestEntityTooLarge, "avatar file must be 5 MB or smaller")
		return
	}
	data, err := io.ReadAll(io.LimitReader(file, maxAvatarSize+1))
	if err != nil || len(data) > maxAvatarSize {
		writeError(w, http.StatusRequestEntityTooLarge, "avatar file must be 5 MB or smaller")
		return
	}
	mimeType := http.DetectContentType(data)
	if !isSupportedAvatarType(mimeType) {
		writeError(w, http.StatusBadRequest, "avatar must be a valid JPEG, PNG, or GIF image")
		return
	}
	updated, err := s.authService.UpdateAvatar(r.Context(), user.ID, data, mimeType)
	if err != nil {
		s.writeAuthError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, profileResponseFromUser(updated))
}

func (s *Server) uploadFile(w http.ResponseWriter, r *http.Request) {
	user, ok := s.authenticatedUser(w, r)
	if !ok {
		return
	}
	file, parseErr := s.readMultipartFile(w, r, maxFileSize)
	if parseErr != nil {
		writeError(w, parseErr.status, parseErr.message)
		return
	}
	stored, serviceErr := s.authService.UploadFile(r.Context(), user.ID, file.name, file.mimeType, file.data)
	if serviceErr != nil {
		s.writeAuthError(w, serviceErr)
		return
	}
	writeJSON(w, http.StatusCreated, fileResponseFromFile(stored))
}

func (s *Server) setAvatar(w http.ResponseWriter, r *http.Request) {
	user, ok := s.authenticatedUser(w, r)
	if !ok {
		return
	}
	var request avatarUpdateRequest
	if err := decodeJSON(r, &request); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	fileID, err := uuid.Parse(request.FileID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "file_id must be a valid UUID")
		return
	}
	updated, err := s.authService.SetAvatarFile(r.Context(), user.ID, fileID)
	if err != nil {
		s.writeAuthError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, profileResponseFromUser(updated))
}

func (s *Server) createMonitor(w http.ResponseWriter, r *http.Request) {
	user, ok := s.authenticatedUser(w, r)
	if !ok {
		return
	}
	var request createMonitorRequest
	if err := decodeJSON(r, &request); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	created, err := s.monitorService.Create(r.Context(), user.ID, request.URL, request.IntervalValue, request.IntervalUnit)
	if err != nil {
		s.writeMonitorError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, monitorResponseFromMonitor(created))
}

func (s *Server) listMonitors(w http.ResponseWriter, r *http.Request) {
	user, ok := s.authenticatedUser(w, r)
	if !ok {
		return
	}
	limit, offset, err := parseMonitorPagination(r)
	if err != nil {
		s.writeMonitorError(w, err)
		return
	}
	monitors, err := s.monitorService.List(r.Context(), user.ID, limit, offset)
	if err != nil {
		s.writeMonitorError(w, err)
		return
	}
	response := make([]monitorResponse, 0, len(monitors))
	for _, monitor := range monitors {
		response = append(response, monitorResponseFromMonitor(monitor))
	}
	writeJSON(w, http.StatusOK, response)
}

type multipartFile struct {
	name, mimeType string
	data           []byte
}

type multipartError struct {
	status  int
	message string
}

func (s *Server) readMultipartFile(w http.ResponseWriter, r *http.Request, maxSize int64) (multipartFile, *multipartError) {
	r.Body = http.MaxBytesReader(w, r.Body, maxSize+1<<20)
	if err := r.ParseMultipartForm(maxSize + 1<<20); err != nil {
		return multipartFile{}, &multipartError{http.StatusBadRequest, "file is too large or invalid"}
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		return multipartFile{}, &multipartError{http.StatusBadRequest, "file is required"}
	}
	defer file.Close()
	if header.Size > maxSize {
		return multipartFile{}, &multipartError{http.StatusRequestEntityTooLarge, "file is too large"}
	}
	data, err := io.ReadAll(io.LimitReader(file, maxSize+1))
	if err != nil || int64(len(data)) > maxSize {
		return multipartFile{}, &multipartError{http.StatusRequestEntityTooLarge, "file is too large"}
	}
	return multipartFile{name: path.Base(header.Filename), mimeType: http.DetectContentType(data), data: data}, nil
}

func (s *Server) file(w http.ResponseWriter, r *http.Request) {
	user, ok := s.authenticatedUser(w, r)
	if !ok {
		return
	}
	fileID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "file not found")
		return
	}
	stored, err := s.authService.File(r.Context(), fileID, user.ID)
	if err != nil {
		writeError(w, http.StatusNotFound, "file not found")
		return
	}
	w.Header().Set("Content-Type", stored.MimeType)
	w.Header().Set("Content-Disposition", "inline; filename=\""+strings.ReplaceAll(stored.Name, "\"", "")+"\"")
	w.Header().Set("Cache-Control", "private, max-age=300")
	_, _ = w.Write(stored.Data)
}

func isSupportedAvatarType(mimeType string) bool {
	return mimeType == "image/jpeg" || mimeType == "image/png" || mimeType == "image/gif"
}

func (s *Server) avatar(w http.ResponseWriter, r *http.Request) {
	user, ok := s.authenticatedUser(w, r)
	if !ok {
		return
	}
	if user.AvatarFileID != nil {
		stored, err := s.authService.File(r.Context(), *user.AvatarFileID, user.ID)
		if err != nil {
			writeError(w, http.StatusNotFound, "avatar not found")
			return
		}
		w.Header().Set("Content-Type", stored.MimeType)
		w.Header().Set("Cache-Control", "private, max-age=300")
		_, _ = w.Write(stored.Data)
		return
	}
	if len(user.AvatarData) == 0 || user.AvatarMimeType == "" {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", user.AvatarMimeType)
	w.Header().Set("Cache-Control", "private, max-age=300")
	_, _ = w.Write(user.AvatarData)
}

func profileResponseFromUser(user auth.User) profileResponse {
	response := profileResponse{Email: user.Email, Username: user.Username}
	if user.AvatarFileID != nil {
		response.AvatarURL = "/api/v1/files/" + user.AvatarFileID.String()
	} else if len(user.AvatarData) > 0 {
		response.AvatarURL = "/api/v1/profile/avatar"
	}
	return response
}

func fileResponseFromFile(file auth.File) fileResponse {
	return fileResponse{ID: file.ID.String(), Name: file.Name, ContentType: file.MimeType, Size: file.Size, URL: "/api/v1/files/" + file.ID.String()}
}

func monitorResponseFromMonitor(monitor monitor.Monitor) monitorResponse {
	value, unit := intervalDisplay(monitor.IntervalSeconds)
	return monitorResponse{ID: monitor.ID.String(), URL: monitor.URL, IntervalSeconds: monitor.IntervalSeconds, IntervalValue: value, IntervalUnit: unit, CreatedAt: monitor.CreatedAt}
}

func parseMonitorPagination(r *http.Request) (int, int, error) {
	query := r.URL.Query()
	limit := monitor.DefaultListLimit
	offset := 0
	if raw := query.Get("limit"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed <= 0 {
			return 0, 0, fmt.Errorf("%w: limit must be a positive integer", monitor.ErrValidation)
		}
		if parsed > monitor.MaxListLimit {
			return 0, 0, fmt.Errorf("%w: limit must be at most %d", monitor.ErrValidation, monitor.MaxListLimit)
		}
		limit = parsed
	}
	if raw := query.Get("offset"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 0 {
			return 0, 0, fmt.Errorf("%w: offset must be a non-negative integer", monitor.ErrValidation)
		}
		offset = parsed
	}
	return limit, offset, nil
}

func intervalDisplay(seconds int) (int, string) {
	if seconds%(60*60) == 0 {
		return seconds / (60 * 60), monitor.IntervalUnitHours
	}
	if seconds%60 == 0 {
		return seconds / 60, monitor.IntervalUnitMinutes
	}
	return seconds, monitor.IntervalUnitSeconds
}

func (s *Server) authenticatedUser(w http.ResponseWriter, r *http.Request) (auth.User, bool) {
	parts := strings.Fields(r.Header.Get("Authorization"))
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		writeError(w, http.StatusUnauthorized, "invalid credentials or token")
		return auth.User{}, false
	}
	userID, err := s.authService.UserIDFromAccessToken(parts[1])
	if err != nil {
		writeError(w, http.StatusUnauthorized, "invalid credentials or token")
		return auth.User{}, false
	}
	user, err := s.authService.User(r.Context(), userID)
	if err != nil {
		s.writeAuthError(w, err)
		return auth.User{}, false
	}
	return user, true
}

func (s *Server) writeTokenPair(w http.ResponseWriter, pair auth.TokenPair, status int) {
	http.SetCookie(w, &http.Cookie{Name: refreshCookieName, Value: pair.RefreshToken, Path: "/api/v1/auth", Domain: s.config.RefreshCookieDomain, Expires: pair.RefreshExpiry, MaxAge: int(time.Until(pair.RefreshExpiry).Seconds()), HttpOnly: true, Secure: s.config.RefreshCookieSecure, SameSite: http.SameSiteLaxMode})
	writeJSON(w, status, tokenResponse{AccessToken: pair.AccessToken, ExpiresIn: pair.ExpiresIn, TokenType: "Bearer"})
}

func (s *Server) clearRefreshCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{Name: refreshCookieName, Value: "", Path: "/api/v1/auth", Domain: s.config.RefreshCookieDomain, MaxAge: -1, HttpOnly: true, Secure: s.config.RefreshCookieSecure, SameSite: http.SameSiteLaxMode})
}

func (s *Server) writeAuthError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, auth.ErrValidation):
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, auth.ErrConflict):
		writeError(w, http.StatusConflict, "email or username is already in use")
	case errors.Is(err, auth.ErrInvalidCredentials), errors.Is(err, auth.ErrInvalidRefreshToken):
		writeError(w, http.StatusUnauthorized, "invalid credentials or token")
	default:
		writeError(w, http.StatusInternalServerError, "internal server error")
	}
}

func (s *Server) writeMonitorError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, monitor.ErrValidation):
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, monitor.ErrLimitExceeded):
		writeError(w, http.StatusTooManyRequests, "monitor limit exceeded")
	default:
		writeError(w, http.StatusInternalServerError, "internal server error")
	}
}

func (s *Server) cors(next http.Handler) http.Handler {
	allowedOrigins := make(map[string]struct{}, len(s.config.CORSOrigins))
	for _, origin := range s.config.CORSOrigins {
		allowedOrigins[origin] = struct{}{}
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if _, ok := allowedOrigins[origin]; ok {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Credentials", "true")
			w.Header().Set("Vary", "Origin")
		}
		if r.Method == http.MethodOptions {
			if _, ok := allowedOrigins[origin]; !ok {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			w.Header().Set("Access-Control-Allow-Methods", "GET, PATCH, POST, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func decodeJSON(r *http.Request, destination any) error {
	decoder := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		return err
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return errors.New("request body must contain one JSON object")
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, errorResponse{Error: strings.TrimSpace(message)})
}
