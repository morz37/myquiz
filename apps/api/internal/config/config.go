package config

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Config holds all runtime configuration. For the local desktop build the
// database and media live under DataDir; no external services are required.
type Config struct {
	AppEnv string
	Port   string
	// BindAddr is the interface the HTTP server listens on. 0.0.0.0 makes the
	// app reachable from other devices on the local network (players' phones).
	BindAddr string

	// DataDir is the root for all local state (database, media, secrets).
	DataDir string
	DBPath  string

	HostJWTSecret        string
	ParticipantJWTSecret string
	CORSOrigin           string

	// HTTPS serves the app over TLS using a generated local CA (required for
	// camera access on player devices).
	HTTPS bool

	// SecureCookies marks session cookies Secure. Defaults to HTTPS; it must
	// stay false while the app is served over plain HTTP, otherwise browsers
	// drop the cookie.
	SecureCookies bool

	// MediaPublicURL is the base URL media files are served from. Media is
	// served by this same API, so the default is a relative path that resolves
	// against whatever origin the client (host, screen or player) used.
	MediaPublicURL string

	MediaDir string

	// WebDir is an on-disk fallback for the exported frontend when the assets
	// are not embedded in the binary (used during development).
	WebDir string

	// MediaGCInterval controls how often orphaned media objects are swept.
	MediaGCInterval time.Duration
	// MediaGCGrace is how long an unreferenced object is kept before removal.
	MediaGCGrace time.Duration
}

// Load reads configuration from the environment, filling in local defaults and
// creating/persisting JWT secrets so the app works with zero configuration.
func Load() (Config, error) {
	dataDir, err := defaultDataDir()
	if err != nil {
		return Config{}, err
	}
	if v := os.Getenv("MYQUIZ_DATA_DIR"); v != "" {
		dataDir = v
	}

	cfg := Config{
		AppEnv:   getenvDefault("APP_ENV", "production"),
		Port:     getenvDefault("PORT", "8080"),
		BindAddr: getenvDefault("BIND_ADDR", "0.0.0.0"),

		DataDir: dataDir,
		DBPath:  getenvDefault("DB_PATH", filepath.Join(dataDir, "myquiz.db")),

		CORSOrigin: getenvDefault("CORS_ORIGIN", "http://localhost:3000"),
		HTTPS:      getenvBool("MYQUIZ_HTTPS", false),

		MediaPublicURL: strings.TrimRight(getenvDefault("MEDIA_PUBLIC_URL", "/api/v1/media"), "/"),
		MediaDir:       getenvDefault("MEDIA_DIR", filepath.Join(dataDir, "media")),

		WebDir: getenvDefault("WEB_DIR", ""),

		MediaGCInterval: getenvDuration("MEDIA_GC_INTERVAL", 6*time.Hour),
		MediaGCGrace:    getenvDuration("MEDIA_GC_GRACE", 24*time.Hour),
	}

	cfg.SecureCookies = getenvBool("SECURE_COOKIES", cfg.HTTPS)

	host, participant, err := loadOrCreateSecrets(dataDir)
	if err != nil {
		return Config{}, err
	}
	cfg.HostJWTSecret = getenvDefault("HOST_JWT_SECRET", host)
	cfg.ParticipantJWTSecret = getenvDefault("PARTICIPANT_JWT_SECRET", participant)

	if err := os.MkdirAll(cfg.DataDir, 0o755); err != nil {
		return Config{}, fmt.Errorf("create data dir: %w", err)
	}
	if err := os.MkdirAll(cfg.MediaDir, 0o755); err != nil {
		return Config{}, fmt.Errorf("create media dir: %w", err)
	}

	return cfg, nil
}

// defaultDataDir is the per-user application data directory for the OS.
func defaultDataDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("resolve user config dir: %w", err)
	}
	return filepath.Join(base, "myquiz"), nil
}

type secrets struct {
	Host        string `json:"host_jwt_secret"`
	Participant string `json:"participant_jwt_secret"`
}

// loadOrCreateSecrets reads the persisted JWT secrets, generating and storing
// them (0600) on first run.
func loadOrCreateSecrets(dir string) (string, string, error) {
	path := filepath.Join(dir, "secrets.json")

	if b, err := os.ReadFile(path); err == nil {
		var s secrets
		if json.Unmarshal(b, &s) == nil && s.Host != "" && s.Participant != "" {
			return s.Host, s.Participant, nil
		}
	}

	host, err := randomHex(32)
	if err != nil {
		return "", "", err
	}
	participant, err := randomHex(32)
	if err != nil {
		return "", "", err
	}

	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", "", fmt.Errorf("create data dir: %w", err)
	}
	b, err := json.MarshalIndent(secrets{Host: host, Participant: participant}, "", "  ")
	if err != nil {
		return "", "", err
	}
	if err := os.WriteFile(path, b, 0o600); err != nil {
		return "", "", fmt.Errorf("write secrets: %w", err)
	}
	return host, participant, nil
}

func randomHex(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func getenvDefault(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getenvBool(key string, fallback bool) bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(key))) {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	default:
		return fallback
	}
}

func getenvDuration(key string, fallback time.Duration) time.Duration {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	d, err := time.ParseDuration(v)
	if err != nil || d <= 0 {
		return fallback
	}
	return d
}
