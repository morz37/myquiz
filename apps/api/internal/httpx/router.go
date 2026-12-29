package httpx

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/jackc/pgx/v5/pgxpool"

	"myquiz/internal/auth"
	"myquiz/internal/config"
	"myquiz/internal/game"
	"myquiz/internal/media"
	"myquiz/internal/quizzes"
	"myquiz/internal/rooms"
	"myquiz/internal/storage"
	"myquiz/internal/users"
)

// NewRouter builds the HTTP router with base middleware, health check and API routes.
func NewRouter(cfg config.Config, log *slog.Logger, pool *pgxpool.Pool) http.Handler {
	r := chi.NewRouter()

	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(RequestLogger(log))
	r.Use(middleware.Recoverer)
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   []string{cfg.CORSOrigin},
		AllowedMethods:   []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type", "X-Requested-With"},
		AllowCredentials: true,
		MaxAge:           300,
	}))

	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		Error(w, http.StatusNotFound, "not_found", "resource not found")
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
	})

	r.Get("/healthz", func(w http.ResponseWriter, r *http.Request) {
		JSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	usersStore := users.NewStore(pool)
	quizStore := quizzes.NewStore(pool, cfg.MediaPublicURL)
	roomsStore := rooms.NewStore(pool, cfg.MediaPublicURL)
	mediaStore := media.NewStore(pool, cfg.MediaPublicURL)
	hub := game.NewHub(roomsStore, quizStore, log, cfg.AppEnv != "production")

	var mediaStorage storage.Storage
	switch cfg.StorageDriver {
	case "fs":
		st, err := storage.NewFS(cfg.MediaDir)
		if err != nil {
			log.Warn("fs media storage init failed", "err", err)
		} else {
			mediaStorage = st
			log.Info("media storage: filesystem", "dir", st.Dir())
		}
	default:
		st, err := storage.NewMinio(cfg.MinioEndpoint, cfg.MinioAccessKey, cfg.MinioSecretKey, cfg.MinioBucket, cfg.MinioUseSSL)
		if err != nil {
			log.Warn("minio storage init failed", "err", err)
		} else {
			mediaStorage = st
			go st.EnsureBucketWithRetry(context.Background(), log, 15)
			log.Info("media storage: minio", "endpoint", cfg.MinioEndpoint, "bucket", cfg.MinioBucket)
		}
	}
	uploadHandler := NewUploadHandler(mediaStorage, mediaStore)
	mediaHandler := NewMediaHandler(mediaStorage, mediaStore)
	if mediaStorage != nil {
		go media.RunSweeps(context.Background(), log, mediaStore, mediaStorage, cfg.MediaGCInterval, cfg.MediaGCGrace)
	}

	usersSvc := users.NewService(usersStore, []byte(cfg.HostJWTSecret), auth.HostTokenTTL)
	authHandler := NewAuthHandler(usersSvc, cfg.AppEnv == "production")
	quizHandler := NewQuizHandler(quizzes.NewService(quizStore), mediaStore, mediaStorage)
	roomsSvc := rooms.NewService(roomsStore, []byte(cfg.ParticipantJWTSecret), auth.ParticipantTokenTTL)
	roomHandler := NewRoomHandler(roomsSvc, hub, mediaStorage, mediaStore, cfg.AppEnv == "production")
	wsHandler := NewWSHandler(hub, roomsSvc)

	r.Route("/api/v1", func(r chi.Router) {
		r.Post("/auth/register", authHandler.Register)
		r.Post("/auth/login", authHandler.Login)
		r.Post("/auth/logout", authHandler.Logout)

		// Media is served publicly under unguessable keys, so it works for
		// participants, screens and hosts alike without exposing the bucket.
		r.Get("/media/*", mediaHandler.Serve)

		r.Group(func(r chi.Router) {
			r.Use(RequireHost(usersSvc, []byte(cfg.HostJWTSecret)))
			r.Get("/me", authHandler.Me)
			r.Put("/me", authHandler.UpdateMe)

			r.Route("/quizzes", func(r chi.Router) {
				r.Get("/", quizHandler.List)
				r.Post("/", quizHandler.Create)

				r.Route("/{quizID}", func(r chi.Router) {
					r.Get("/", quizHandler.Get)
					r.Put("/", quizHandler.Update)
					r.Delete("/", quizHandler.Delete)

					r.Post("/rounds", quizHandler.CreateRound)
					r.Put("/rounds/reorder", quizHandler.ReorderRounds)
					r.Route("/rounds/{roundID}", func(r chi.Router) {
						r.Put("/", quizHandler.UpdateRound)
						r.Delete("/", quizHandler.DeleteRound)

						r.Post("/categories", quizHandler.CreateCategory)
						r.Put("/categories/reorder", quizHandler.ReorderCategories)
					})

					r.Put("/categories/{categoryID}", quizHandler.UpdateCategory)
					r.Delete("/categories/{categoryID}", quizHandler.DeleteCategory)
					r.Post("/categories/{categoryID}/questions", quizHandler.CreateQuestion)

					r.Put("/questions/{questionID}", quizHandler.UpdateQuestion)
					r.Delete("/questions/{questionID}", quizHandler.DeleteQuestion)
				})
			})

			r.Get("/rooms", roomHandler.List)
			r.Delete("/rooms", roomHandler.DeleteAll)
			r.Post("/rooms", roomHandler.Create)
			r.Get("/rooms/{code}", roomHandler.HostView)
			r.Get("/rooms/{code}/ws", wsHandler.Host)
			r.Post("/rooms/{code}/start", roomHandler.Start)
			r.Post("/rooms/{code}/select", roomHandler.Select)
			r.Post("/rooms/{code}/show", roomHandler.Show)
			r.Post("/rooms/{code}/skip", roomHandler.Skip)
			r.Post("/rooms/{code}/reveal", roomHandler.Reveal)
			r.Post("/rooms/{code}/correct", roomHandler.Correct)
			r.Post("/rooms/{code}/wrong", roomHandler.Wrong)
			r.Post("/rooms/{code}/complete", roomHandler.Complete)
			r.Post("/rooms/{code}/close", roomHandler.Close)
			r.Post("/rooms/{code}/stop", roomHandler.Stop)
			r.Post("/rooms/{code}/resume", roomHandler.Resume)
			r.Post("/rooms/{code}/late-accept", roomHandler.AcceptLate)
			r.Post("/rooms/{code}/late-deny", roomHandler.DenyLate)
			r.Post("/rooms/{code}/replay", roomHandler.Replay)
			r.Post("/rooms/{code}/round", roomHandler.SetRound)
			r.Post("/rooms/{code}/theme", roomHandler.SetTheme)
			r.Post("/rooms/{code}/end", roomHandler.End)

			r.Post("/uploads", uploadHandler.Media)
			r.Get("/storage", uploadHandler.Usage)
		})
	})

	r.Route("/r/{code}", func(r chi.Router) {
		r.Get("/info", roomHandler.Info)
		r.Post("/join", roomHandler.Join)

		r.Group(func(r chi.Router) {
			r.Use(RequireParticipant(roomsSvc, []byte(cfg.ParticipantJWTSecret)))
			r.Get("/me", roomHandler.Me)
			r.Post("/avatar", roomHandler.Avatar)
			r.Get("/ws", wsHandler.Participant)
		})
	})

	return r
}
