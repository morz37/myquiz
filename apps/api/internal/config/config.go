package config

import (
	"fmt"
	"os"
	"strings"
	"time"
)

// Config holds all runtime configuration loaded from the environment.
type Config struct {
	AppEnv               string
	Port                 string
	DatabaseURL          string
	HostJWTSecret        string
	ParticipantJWTSecret string
	CORSOrigin           string

	MinioEndpoint  string
	MinioAccessKey string
	MinioSecretKey string
	MinioBucket    string
	MinioUseSSL    bool

	// MediaPublicURL is the base URL media files are served from. Files are
	// always proxied through the API (GET /api/v1/media/*), so the bucket stays
	// private and the stored references never depend on the storage backend.
	MediaPublicURL string

	StorageDriver string
	MediaDir      string

	// MediaGCInterval controls how often orphaned media objects are swept.
	MediaGCInterval time.Duration
	// MediaGCGrace is how long an unreferenced object is kept before removal.
	MediaGCGrace time.Duration
}

// Load reads configuration from the environment and validates required fields.
func Load() (Config, error) {
	cfg := Config{
		AppEnv:               getenvDefault("APP_ENV", "development"),
		Port:                 getenvDefault("PORT", "8080"),
		DatabaseURL:          os.Getenv("DATABASE_URL"),
		HostJWTSecret:        os.Getenv("HOST_JWT_SECRET"),
		ParticipantJWTSecret: os.Getenv("PARTICIPANT_JWT_SECRET"),
		CORSOrigin:           getenvDefault("CORS_ORIGIN", "http://localhost:3000"),

		MinioEndpoint:  getenvDefault("MINIO_ENDPOINT", "localhost:9000"),
		MinioAccessKey: getenvDefault("MINIO_ACCESS_KEY", "myquiz"),
		MinioSecretKey: getenvDefault("MINIO_SECRET_KEY", "myquiz-secret"),
		MinioBucket:    getenvDefault("MINIO_BUCKET", "myquiz-media"),
		MinioUseSSL:    getenvDefault("MINIO_USE_SSL", "false") == "true",

		MediaPublicURL: strings.TrimRight(getenvDefault("MEDIA_PUBLIC_URL", "http://localhost:8080/api/v1/media"), "/"),

		StorageDriver: getenvDefault("STORAGE_DRIVER", "minio"),
		MediaDir:      getenvDefault("MEDIA_DIR", "tmp/media"),

		MediaGCInterval: getenvDuration("MEDIA_GC_INTERVAL", 6*time.Hour),
		MediaGCGrace:    getenvDuration("MEDIA_GC_GRACE", 24*time.Hour),
	}

	var missing []string
	if cfg.DatabaseURL == "" {
		missing = append(missing, "DATABASE_URL")
	}
	if cfg.HostJWTSecret == "" {
		missing = append(missing, "HOST_JWT_SECRET")
	}
	if cfg.ParticipantJWTSecret == "" {
		missing = append(missing, "PARTICIPANT_JWT_SECRET")
	}
	if len(missing) > 0 {
		return Config{}, fmt.Errorf("missing required env vars: %v", missing)
	}

	return cfg, nil
}

func getenvDefault(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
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
