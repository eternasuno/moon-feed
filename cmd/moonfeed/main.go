package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"math/rand/v2"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/eternasuno/moon-feed/internal/clock"
	"github.com/eternasuno/moon-feed/internal/config"
	"github.com/eternasuno/moon-feed/internal/feed"
	"github.com/eternasuno/moon-feed/internal/httpapi"
	"github.com/eternasuno/moon-feed/internal/ids"
	"github.com/eternasuno/moon-feed/internal/netguard"
	"github.com/eternasuno/moon-feed/internal/rss"
	"github.com/eternasuno/moon-feed/internal/sandbox"
	"github.com/eternasuno/moon-feed/internal/scheduler"
	"github.com/eternasuno/moon-feed/internal/settings"
	"github.com/eternasuno/moon-feed/internal/source"
	"github.com/eternasuno/moon-feed/internal/store"
	"github.com/eternasuno/moon-feed/internal/trial"
	"github.com/eternasuno/moon-feed/internal/worker"
	"github.com/eternasuno/moon-feed/web"
)

const (
	version         = "dev"
	httpTimeout     = 30 * time.Second
	shutdownTimeout = 10 * time.Second
)

type application struct {
	db        *store.DB
	pool      *worker.Pool
	scheduler *scheduler.Scheduler
	server    *http.Server
}

func main() {
	syscall.Umask(0o077)
	logger := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	slog.SetDefault(logger)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx, logger)
	stop()
	if err != nil {
		logger.Error("moonfeed stopped", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, logger *slog.Logger) error {
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return fmt.Errorf("load configuration: %w", err)
	}

	db, err := store.Open(ctx, cfg.DataDir)
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}

	app, err := newApplication(ctx, db, cfg, logger)
	if err != nil {
		return errors.Join(err, db.Close())
	}

	return app.serve(ctx)
}

func newApplication(ctx context.Context, db *store.DB, cfg config.Config, logger *slog.Logger) (*application, error) {
	c := clock.Real{}
	prefs, err := settings.Load(ctx, db, c, ids.UUIDv7, version)
	if err != nil {
		return nil, err
	}

	repo := &feed.Repo{DB: db, Clock: c, NewID: ids.UUIDv7, Jitter: rand.N[time.Duration]}
	reader := &source.Reader{
		Client:   netguard.NewClient(cfg.AllowPrivate),
		Settings: func() settings.Fetch { return prefs.Get().Fetch },
		Clock:    c,
	}
	runner := sandbox.Runner{}
	pool := &worker.Pool{DB: db, Clock: c, NewID: ids.UUIDv7, Exec: runner, Settings: prefs.Get, Logger: logger}
	if err := pool.Recover(ctx); err != nil {
		return nil, fmt.Errorf("recover queued jobs: %w", err)
	}

	fetcher := &scheduler.Scheduler{
		Repo: repo, Reader: reader, Clock: c, Logger: logger, OnDispatch: pool.Notify,
	}
	preview := &trial.Service{Repo: repo, Reader: reader, Exec: runner}
	static, err := fs.Sub(web.Dist, "dist")
	if err != nil {
		return nil, fmt.Errorf("open frontend assets: %w", err)
	}

	server := newServer(httpapi.Deps{
		Config: cfg, RSS: &rss.Renderer{DB: db, AppURL: cfg.AppURL.String()}, Feeds: repo, Settings: prefs, Reader: reader, Checker: runner,
		Trial: preview, Clock: c, Static: static, Logger: logger,
		OnScheduleChanged: fetcher.Notify, OnSettingsChanged: pool.Notify,
	})

	return &application{db: db, pool: pool, scheduler: fetcher, server: server}, nil
}

func newServer(deps httpapi.Deps) *http.Server {
	return &http.Server{
		Addr:              ":" + strconv.Itoa(deps.Config.Port),
		Handler:           httpapi.New(deps),
		ReadHeaderTimeout: httpTimeout,
		ReadTimeout:       httpTimeout,
		WriteTimeout:      httpTimeout,
		ErrorLog:          slog.NewLogLogger(deps.Logger.Handler(), slog.LevelError),
	}
}

func (a *application) serve(ctx context.Context) error {
	var listen net.ListenConfig
	listener, err := listen.Listen(ctx, "tcp", a.server.Addr)
	if err != nil {
		return errors.Join(fmt.Errorf("listen for HTTP: %w", err), a.db.Close())
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	a.pool.Start(ctx)
	a.scheduler.Start(ctx)

	stopped := make(chan error, 1)
	go func() {
		<-ctx.Done()
		stopped <- a.shutdown()
	}()

	serveErr := a.server.Serve(listener)
	cancel()
	shutdownErr := <-stopped
	if errors.Is(serveErr, http.ErrServerClosed) {
		return shutdownErr
	}

	return errors.Join(fmt.Errorf("serve HTTP: %w", serveErr), shutdownErr)
}

func (a *application) shutdown() error {
	ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()

	done := make(chan error, 1)
	go func() {
		if err := a.server.Shutdown(ctx); err != nil {
			done <- errors.Join(fmt.Errorf("shut down HTTP: %w", err), a.server.Close())

			return
		}

		a.scheduler.Wait()
		a.pool.Wait()
		done <- a.db.Close()
	}()

	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		return fmt.Errorf("shut down moonfeed: %w", ctx.Err())
	}
}
