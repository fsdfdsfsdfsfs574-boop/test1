package config

import (
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	DatabaseURL         string
	HTTPAddress         string
	JWTSecret           []byte
	RefreshCookieDomain string
	RefreshCookieSecure bool
	CORSOrigins         []string
}

func Load() (Config, error) {
	databaseURL, err := DatabaseURLFromEnv()
	if err != nil {
		return Config{}, err
	}

	jwtSecret := strings.TrimSpace(os.Getenv("JWT_SECRET"))
	if len(jwtSecret) < 32 {
		return Config{}, fmt.Errorf("JWT_SECRET must contain at least 32 characters")
	}

	secure, err := strconv.ParseBool(strings.TrimSpace(os.Getenv("REFRESH_COOKIE_SECURE")))
	if err != nil {
		return Config{}, fmt.Errorf("REFRESH_COOKIE_SECURE must be true or false: %w", err)
	}

	origins := splitCSV(os.Getenv("CORS_ORIGINS"))
	if len(origins) == 0 {
		return Config{}, fmt.Errorf("CORS_ORIGINS must contain at least one origin")
	}
	for _, origin := range origins {
		parsedOrigin, err := url.ParseRequestURI(origin)
		if err != nil || parsedOrigin.Scheme == "" || parsedOrigin.Host == "" {
			return Config{}, fmt.Errorf("CORS_ORIGINS contains an invalid origin %q", origin)
		}
	}

	address := strings.TrimSpace(os.Getenv("HTTP_ADDR"))
	if address == "" {
		address = ":8080"
	}

	return Config{
		DatabaseURL:         databaseURL,
		HTTPAddress:         address,
		JWTSecret:           []byte(jwtSecret),
		RefreshCookieDomain: strings.TrimSpace(os.Getenv("REFRESH_COOKIE_DOMAIN")),
		RefreshCookieSecure: secure,
		CORSOrigins:         origins,
	}, nil
}

func DatabaseURLFromEnv() (string, error) {
	databaseURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if databaseURL == "" {
		return "", fmt.Errorf("DATABASE_URL is required")
	}
	parsedURL, err := url.Parse(databaseURL)
	if err != nil || (parsedURL.Scheme != "postgres" && parsedURL.Scheme != "postgresql") || parsedURL.Host == "" {
		return "", fmt.Errorf("DATABASE_URL must be a valid PostgreSQL URL")
	}
	return databaseURL, nil
}

func splitCSV(value string) []string {
	parts := strings.Split(value, ",")
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		if part = strings.TrimSpace(part); part != "" {
			result = append(result, part)
		}
	}
	return result
}
