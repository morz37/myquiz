package main

import (
	"context"
	"errors"
	"log/slog"
	"os"

	"github.com/joho/godotenv"

	"myquiz/internal/auth"
	"myquiz/internal/config"
	"myquiz/internal/db"
	"myquiz/internal/logger"
	"myquiz/internal/users"
)

const (
	seedUsername    = "test"
	seedPassword    = "test1234"
	seedDisplayName = "Test Host"
)

func main() {
	_ = godotenv.Load()

	cfg, err := config.Load()
	if err != nil {
		slog.Error("failed to load config", "err", err)
		os.Exit(1)
	}

	log := logger.New(cfg.AppEnv)

	ctx := context.Background()
	pool, err := db.Open(cfg.DBPath)
	if err != nil {
		log.Error("failed to open database", "err", err, "path", cfg.DBPath)
		os.Exit(1)
	}
	defer pool.Close()

	svc := users.NewService(users.NewStore(pool), []byte(cfg.HostJWTSecret), auth.HostTokenTTL)

	_, _, err = svc.Register(ctx, seedUsername, seedPassword, seedDisplayName)
	if errors.Is(err, users.ErrUsernameTaken) {
		log.Info("seed host already exists", "username", seedUsername)
		return
	}
	if err != nil {
		log.Error("failed to seed host", "err", err)
		os.Exit(1)
	}

	log.Info("seeded test host", "username", seedUsername, "password", seedPassword)
}
