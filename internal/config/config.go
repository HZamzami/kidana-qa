// Package config reads settings from the environment (12-factor style).
package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Env             string // development | production
	HTTPAddr        string
	DatabaseURL     string
	UploadDir       string
	MaxUploadBytes  int64
	SessionSecure   bool
	SessionLifetime time.Duration

	// Microsoft (Entra ID) or any OIDC sign-in; off unless all are set.
	OIDCIssuer, OIDCClientID, OIDCClientSecret, OIDCRedirectURL string
	OIDCLabel                                                   string // button text, e.g. "Microsoft"

	// SigningKey seals electronic signatures (HMAC-SHA256); OldSigningKeys
	// are retired keys still trusted when checking older signatures.
	SigningKey     []byte
	OldSigningKeys [][]byte

	// TrustProxy reads the client IP from X-Forwarded-For (set it only
	// behind a reverse proxy that overwrites that header).
	TrustProxy bool

	// First-run admin, created only when there are no users.
	AdminEmail    string
	AdminName     string
	AdminPassword string
}

func (c Config) IsDev() bool { return c.Env != "production" }

// OIDCEnabled reports whether single sign-on is configured.
func (c Config) OIDCEnabled() bool {
	return c.OIDCIssuer != "" && c.OIDCClientID != "" && c.OIDCClientSecret != "" && c.OIDCRedirectURL != ""
}

func Load() (Config, error) {
	c := Config{
		Env:           get("APP_ENV", "development"),
		HTTPAddr:      get("HTTP_ADDR", ":8080"),
		DatabaseURL:   os.Getenv("DATABASE_URL"),
		UploadDir:     get("UPLOAD_DIR", "./data/uploads"),
		AdminEmail:    os.Getenv("ADMIN_EMAIL"),
		AdminName:     get("ADMIN_NAME", "مدير النظام"),
		AdminPassword: os.Getenv("ADMIN_PASSWORD"),

		OIDCIssuer:       os.Getenv("OIDC_ISSUER"),
		OIDCClientID:     os.Getenv("OIDC_CLIENT_ID"),
		OIDCClientSecret: os.Getenv("OIDC_CLIENT_SECRET"),
		OIDCRedirectURL:  os.Getenv("OIDC_REDIRECT_URL"),
		OIDCLabel:        get("OIDC_LABEL", "Microsoft"),
	}
	var errs []error
	if c.DatabaseURL == "" {
		errs = append(errs, errors.New("DATABASE_URL is required"))
	}

	mb, err := strconv.Atoi(get("MAX_UPLOAD_MB", "10"))
	if err != nil || mb <= 0 {
		errs = append(errs, fmt.Errorf("MAX_UPLOAD_MB: invalid value"))
	}
	c.MaxUploadBytes = int64(mb) << 20

	c.SessionSecure, err = strconv.ParseBool(get("SESSION_SECURE", strconv.FormatBool(c.Env == "production")))
	if err != nil {
		errs = append(errs, fmt.Errorf("SESSION_SECURE: %w", err))
	}
	c.SessionLifetime, err = time.ParseDuration(get("SESSION_LIFETIME", "12h"))
	if err != nil {
		errs = append(errs, fmt.Errorf("SESSION_LIFETIME: %w", err))
	}
	c.TrustProxy, err = strconv.ParseBool(get("TRUST_PROXY", "false"))
	if err != nil {
		errs = append(errs, fmt.Errorf("TRUST_PROXY: %w", err))
	}
	key := os.Getenv("SIGNING_KEY")
	switch {
	case key == "" && c.Env == "production":
		errs = append(errs, errors.New("SIGNING_KEY is required in production (at least 32 random characters)"))
	case key == "":
		key = devSigningKey
	case len(key) < 32:
		errs = append(errs, errors.New("SIGNING_KEY must be at least 32 characters"))
	}
	c.SigningKey = []byte(key)
	for _, k := range strings.Split(os.Getenv("SIGNING_KEYS_OLD"), ",") {
		if k = strings.TrimSpace(k); k != "" {
			c.OldSigningKeys = append(c.OldSigningKeys, []byte(k))
		}
	}
	if c.Env == "production" && c.AdminPassword == "change-me-now" {
		errs = append(errs, errors.New("ADMIN_PASSWORD must be changed from the example value in production"))
	}
	return c, errors.Join(errs...)
}

// devSigningKey seals signatures in development only; production refuses
// to start without its own SIGNING_KEY.
const devSigningKey = "kidana-quality-development-signing-key" //nolint:gosec // dev only

// SigningKeys returns the current key first, then the retired ones.
func (c Config) SigningKeys() [][]byte { return append([][]byte{c.SigningKey}, c.OldSigningKeys...) }

func get(key, def string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return def
}
