package config

import (
	"fmt"
	"os"
	"strings"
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
	MinioPublicURL string
	MinioUseSSL    bool

	StorageDriver string
	MediaDir      string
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
		MinioPublicURL: strings.TrimRight(getenvDefault("MINIO_PUBLIC_URL", "http://localhost:9000/myquiz-media"), "/"),
		MinioUseSSL:    getenvDefault("MINIO_USE_SSL", "false") == "true",

		StorageDriver: getenvDefault("STORAGE_DRIVER", "minio"),
		MediaDir:      getenvDefault("MEDIA_DIR", "tmp/media"),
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
