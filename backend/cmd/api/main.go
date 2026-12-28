package main

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/Dhritiraj-Nath/unalone/backend/internal/auth"
	"github.com/Dhritiraj-Nath/unalone/backend/internal/chat"
	"github.com/Dhritiraj-Nath/unalone/backend/internal/config"
	"github.com/Dhritiraj-Nath/unalone/backend/internal/db"
	"github.com/Dhritiraj-Nath/unalone/backend/internal/domain"
	"github.com/Dhritiraj-Nath/unalone/backend/internal/meetups"
	"github.com/Dhritiraj-Nath/unalone/backend/internal/notifications"
	"github.com/Dhritiraj-Nath/unalone/backend/internal/participants"
	"github.com/Dhritiraj-Nath/unalone/backend/internal/requests"
	"github.com/Dhritiraj-Nath/unalone/backend/internal/safety"
	"github.com/Dhritiraj-Nath/unalone/backend/internal/users"
)

type healthResponse struct {
	Status  string `json:"status"`
	Service string `json:"service"`
	Env     string `json:"env"`
}

func buildServer(cfg config.Config, logger *slog.Logger, publisher domain.EventPublisher, backend dataStore) (http.Handler, func(), error) {
	if backend == nil {
		backend = db.NewMemoryStore()
	}
	store := &storeAdapters{s: backend}
	limiter := safety.NewRateLimiter(safety.DefaultRateLimitRules())

	authSvc, err := auth.NewService(store, auth.Config{TokenSecret: cfg.TokenSecret})
	if err != nil {
		return nil, nil, err
	}
	authMW := auth.Middleware(authSvc)

	safetySvc := safety.NewService(store, logger)
	participantsSvc, err := participants.NewService(store, participants.Options{
		Blocks: safetySvc,
		Events: publisher,
	})
	if err != nil {
		return nil, nil, err
	}
	meetupsSvc, err := meetups.NewService(store, meetups.Options{
		Participants: participantsSvc,
		Blocks:       safetySvc,
		Events:       publisher,
	})
	if err != nil {
		return nil, nil, err
	}
	requestsSvc, err := requests.NewService(store, requests.Options{
		Blocks: safetySvc,
		Events: publisher,
	})
	if err != nil {
		return nil, nil, err
	}

	hub := chat.NewHub(publisher)
	chatSvc := chat.NewService(store, meetupsSvc, safetySvc, hub, publisher)
	notifSvc := notifications.NewService(store, notifications.NewFCMStubNotifier(logger), logger)
	usersSvc, err := users.NewService(store, users.Options{
		MeetupCloser:   store,
		MessageRemover: chatSvc,
		Blocks:         safetySvc,
		TokenRevoker:   authSvc,
	})
	if err != nil {
		return nil, nil, err
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		if err := json.NewEncoder(w).Encode(healthResponse{
			Status:  "ok",
			Service: "unalone-api",
			Env:     cfg.Env,
		}); err != nil {
			logger.Error("failed to encode health response", "error", err)
		}
	})

	authMux := http.NewServeMux()
	auth.NewHandler(authSvc).RegisterRoutes(authMux)
	mux.Handle("/api/v1/auth/", limiter.Middleware(safety.RouteAuth, nil)(authMux))

	chatMux := http.NewServeMux()
	chat.NewHandler(chatSvc, hub, authSvc, logger).RegisterRoutes(chatMux)
	mux.Handle("/api/v1/meetups/{id}/messages", limiter.Middleware(safety.RouteMessages, nil)(chatMux))
	mux.Handle("/ws", limiter.Middleware(safety.RouteMessages, nil)(chatMux))

	users.NewHandler(usersSvc).RegisterRoutes(mux, authMW)
	meetups.NewHandler(meetupsSvc).RegisterRoutes(mux, authMW)
	requests.NewHandler(requestsSvc).RegisterRoutes(mux, authMW)
	notifications.NewHandler(notifSvc, authSvc, logger).RegisterRoutes(mux)
	safety.NewHandler(safetySvc, authSvc, limiter).RegisterRoutes(mux)

	cleanup := func() {
		hub.Close()
	}

	return securityAndCORS(cfg.AllowedOrigins, limiter.Middleware(safety.RouteDefault, nil)(mux)), cleanup, nil
}

func securityAndCORS(allowedOrigins string, next http.Handler) http.Handler {
	allowAll := strings.TrimSpace(allowedOrigins) == ""
	allowSet := make(map[string]struct{})
	for _, o := range strings.Split(allowedOrigins, ",") {
		if t := strings.TrimSpace(o); t != "" {
			allowSet[t] = struct{}{}
		}
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			w.Header().Set("Cache-Control", "no-store")
		}
		origin := r.Header.Get("Origin")
		if origin != "" {
			if allowAll {
				w.Header().Set("Access-Control-Allow-Origin", "*")
			} else if _, ok := allowSet[origin]; ok {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Vary", "Origin")
			}
		}
		w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PATCH, DELETE, OPTIONS")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func main() {
	cfg := config.Load()

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))
	slog.SetDefault(logger)

	if err := cfg.Validate(); err != nil {
		logger.Error("invalid configuration", "error", err)
		os.Exit(1)
	}
	if cfg.Env == "development" {
		logger.Warn("running in development mode with local TOKEN_SECRET default; set TOKEN_SECRET (32+ bytes) for staging/production")
	}

	var publisher domain.EventPublisher
	if cfg.RedisAddr != "" {
		rc, err := db.ConnectRedis(context.Background(), cfg.RedisAddr, 3*time.Second)
		if err != nil {
			logger.Warn("redis unavailable; continuing without distributed pub/sub", "error", err)
		} else {
			defer rc.Close()
			publisher = db.NewEventBus(rc)
			logger.Info("connected to redis event bus", "addr", cfg.RedisAddr)
		}
	}

	var backend dataStore
	if cfg.MongoURI != "" {
		mc, err := db.ConnectMongo(context.Background(), cfg.MongoURI, 3*time.Second)
		if err != nil {
			logger.Warn("mongodb unavailable; using in-memory dev store", "error", err)
		} else {
			defer func() { _ = mc.Disconnect(context.Background()) }()
			mdb := db.DatabaseFromURI(mc, cfg.MongoURI, db.DefaultDatabaseName)
			if err := db.EnsureIndexes(context.Background(), mdb); err != nil {
				logger.Warn("failed to ensure mongodb indexes; using in-memory dev store", "error", err)
			} else {
				backend = db.NewMongoStore(mdb)
				logger.Info("mongodb connected, indexes ensured, persistent MongoStore active")
			}
		}
	}

	handler, cleanup, err := buildServer(cfg, logger, publisher, backend)
	if err != nil {
		logger.Error("failed to initialize api server", "error", err)
		os.Exit(1)
	}
	defer cleanup()

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go func() {
		logger.Info("starting unalone api server", "addr", srv.Addr, "env", cfg.Env)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("server exited unexpectedly", "error", err)
			os.Exit(1)
		}
	}()

	<-ctx.Done()
	logger.Info("shutting down server")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("graceful shutdown failed", "error", err)
		os.Exit(1)
	}
	logger.Info("server stopped cleanly")
}
