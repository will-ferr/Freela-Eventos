// Command api inicia o servidor HTTP do WorkEvent.
//
//	@title						WorkEvent API
//	@version					1.0
//	@description				API da plataforma de gestão de freelancers para eventos.
//	@BasePath					/api/v1
//	@securityDefinitions.apikey	BearerAuth
//	@in							header
//	@name						Authorization
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/will-ferr/Freela-Eventos/backend/config"
	"github.com/will-ferr/Freela-Eventos/backend/internal/application/health"
	"github.com/will-ferr/Freela-Eventos/backend/internal/application/identity"
	"github.com/will-ferr/Freela-Eventos/backend/internal/bootstrap"
	"github.com/will-ferr/Freela-Eventos/backend/internal/infrastructure/logger"
	"github.com/will-ferr/Freela-Eventos/backend/internal/infrastructure/mail"
	"github.com/will-ferr/Freela-Eventos/backend/internal/infrastructure/persistence/postgres"
	"github.com/will-ferr/Freela-Eventos/backend/internal/infrastructure/ratelimit"
	"github.com/will-ferr/Freela-Eventos/backend/internal/infrastructure/telemetry"
	httpapi "github.com/will-ferr/Freela-Eventos/backend/internal/interfaces/http"
	"github.com/will-ferr/Freela-Eventos/backend/internal/interfaces/http/middleware"
)

// Preenchidas via -ldflags no build (ver Dockerfile).
var (
	version   = "dev"
	commit    = "none"
	buildTime = "unknown"
)

func main() {
	healthcheck := flag.Bool("healthcheck", false, "verifica /health/live e encerra (usado pelo Docker)")
	flag.Parse()

	if *healthcheck {
		os.Exit(runHealthcheck())
	}

	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "erro fatal:", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load(os.LookupEnv)
	if err != nil {
		return err
	}

	log := logger.New(os.Stdout, cfg.Log.Level, cfg.Log.Format, cfg.Telemetry.ServiceName, cfg.Env)
	slog.SetDefault(log)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	shutdownTracing, err := telemetry.SetupTracing(ctx, telemetry.TracingOptions{
		Enabled:     cfg.Telemetry.TracingEnabled,
		ServiceName: cfg.Telemetry.ServiceName,
		Version:     version,
		Env:         cfg.Env,
		Endpoint:    cfg.Telemetry.OTLPEndpoint,
		SampleRatio: cfg.Telemetry.SampleRatio,
	})
	if err != nil {
		return err
	}

	db, err := postgres.Open(ctx, cfg.DB, log)
	if err != nil {
		return err
	}
	sqlDB, _ := db.DB()
	defer sqlDB.Close()

	build := health.BuildInfo{Version: version, Commit: commit, BuildTime: buildTime}
	metrics := telemetry.NewMetrics(map[string]string{"version": version, "commit": commit})
	metrics.RegisterDB(sqlDB, cfg.DB.Name)

	limiter, authLimiter, closeLimiters, err := buildLimiters(ctx, cfg, log)
	if err != nil {
		return err
	}
	defer closeLimiters()

	var mailer identity.Mailer // nil = só log (desenvolvimento sem SMTP)
	if cfg.Mail.Host != "" {
		if mailer, err = bootstrap.SMTPMailer(mail.Config{Host: cfg.Mail.Host, Port: cfg.Mail.Port,
			Username: cfg.Mail.Username, Password: cfg.Mail.Password, From: cfg.Mail.From, TLS: cfg.Mail.TLS}); err != nil {
			return err
		}
	} else {
		log.Warn("SMTP_HOST vazio: e-mails de verificação e de senha não serão enviados")
	}

	app, err := bootstrap.Build(db, log, bootstrap.Options{JWTSecret: cfg.Auth.JWTSecret, AccessTTL: cfg.Auth.AccessTTL,
		RefreshTTL: cfg.Auth.RefreshTTL, CookieSecure: cfg.Auth.CookieSecure, DataKey: cfg.Auth.DataKey,
		AppURL: cfg.PublicURL, UploadDir: cfg.Storage.UploadDir, Mailer: mailer})
	if err != nil {
		return err
	}
	if err := app.EnsureAdmin(ctx, log, cfg.Auth.AdminEmail, cfg.Auth.AdminName, cfg.Auth.AdminPassword); err != nil {
		return fmt.Errorf("criando administrador inicial: %w", err)
	}

	router, err := httpapi.NewRouter(httpapi.Deps{
		Config:      cfg,
		Logger:      log,
		Metrics:     metrics,
		Health:      health.NewService(build, 2*time.Second, log, postgres.NewHealthChecker(db)),
		RateLimiter: limiter,
		AuthLimiter: authLimiter,
		Tokens:      app.Tokens,
		API:         app.Handlers,
	})
	if err != nil {
		return err
	}

	srv := &http.Server{
		Addr:              fmt.Sprintf(":%d", cfg.HTTP.Port),
		Handler:           router,
		ReadTimeout:       cfg.HTTP.ReadTimeout,
		ReadHeaderTimeout: 5 * time.Second,
		WriteTimeout:      cfg.HTTP.WriteTimeout,
		IdleTimeout:       cfg.HTTP.IdleTimeout,
		MaxHeaderBytes:    1 << 20,
	}
	// Streams SSE ficam abertos: fechar o hub encerra-os para o Shutdown não esperar.
	srv.RegisterOnShutdown(app.Hub.Close)

	errCh := make(chan error, 1)
	go func() {
		log.Info("servidor iniciado",
			slog.Int("port", cfg.HTTP.Port), slog.String("version", version), slog.String("commit", commit),
			slog.Bool("tracing", cfg.Telemetry.TracingEnabled))
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}

	// Graceful shutdown: para de aceitar conexões, espera as requisições em
	// andamento e só então descarrega os spans pendentes.
	log.Info("encerrando servidor")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.HTTP.ShutdownTimeout)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Error("falha no shutdown do HTTP", slog.Any("error", err))
	}
	if err := shutdownTracing(shutdownCtx); err != nil {
		log.Error("falha ao descarregar traces", slog.Any("error", err))
	}
	log.Info("servidor encerrado")
	return nil
}

// buildLimiters usa Redis quando REDIS_URL está definido (várias réplicas da API)
// e memória caso contrário.
func buildLimiters(ctx context.Context, cfg *config.Config, log *slog.Logger) (middleware.Limiter, middleware.Limiter, func(), error) {
	perMinute := cfg.Auth.LoginPerMinute
	if cfg.Redis.URL == "" {
		general := middleware.NewIPRateLimiter(cfg.RateLimit.RPS, cfg.RateLimit.Burst)
		go general.Run(ctx)
		auth := middleware.NewIPRateLimiter(float64(perMinute)/60, max(perMinute/2, 1))
		go auth.Run(ctx)
		return general, auth, func() {}, nil
	}
	opt, err := redis.ParseURL(cfg.Redis.URL)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("REDIS_URL inválida: %w", err)
	}
	client := redis.NewClient(opt)
	pingCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if err := client.Ping(pingCtx).Err(); err != nil {
		log.Warn("Redis indisponível no boot; o rate limit libera até ele voltar", slog.Any("error", err))
	}
	window := 10 * time.Second
	general := ratelimit.NewRedis(client, "api", int64(cfg.RateLimit.RPS*window.Seconds())+int64(cfg.RateLimit.Burst), window, log)
	auth := ratelimit.NewRedis(client, "auth", int64(perMinute), time.Minute, log)
	log.Info("rate limit compartilhado via Redis")
	return general, auth, func() { _ = client.Close() }, nil
}

// runHealthcheck existe porque a imagem final (distroless) não tem curl/wget.
func runHealthcheck() int {
	// Porta validada como número: o destino é sempre o loopback do próprio container.
	port := 8080
	if v := os.Getenv("HTTP_PORT"); v != "" {
		p, err := strconv.Atoi(v)
		if err != nil || p < 1 || p > 65535 {
			return 1
		}
		port = p
	}
	url := fmt.Sprintf("http://127.0.0.1:%d%s/health/live", port, httpapi.APIPrefix)
	client := http.Client{Timeout: 3 * time.Second}
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, url, nil) //nolint:gosec // G704: host fixo (127.0.0.1), porta numérica validada
	if err != nil {
		return 1
	}
	resp, err := client.Do(req) //nolint:gosec // G704: idem — requisição só para o próprio processo
	if err != nil {
		return 1
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 1
	}
	return 0
}
