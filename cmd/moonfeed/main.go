package main

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/eternasuno/moon-feed/internal/apitoken"
	"github.com/eternasuno/moon-feed/internal/cache"
	"github.com/eternasuno/moon-feed/internal/catalog"
	"github.com/eternasuno/moon-feed/internal/clock"
	"github.com/eternasuno/moon-feed/internal/config"
	"github.com/eternasuno/moon-feed/internal/httpapi"
	"github.com/eternasuno/moon-feed/internal/ids"
	"github.com/eternasuno/moon-feed/internal/llm"
	"github.com/eternasuno/moon-feed/internal/netguard"
	"github.com/eternasuno/moon-feed/internal/runner"
	"github.com/eternasuno/moon-feed/internal/sandbox"
	"github.com/eternasuno/moon-feed/internal/scheduler"
	"github.com/eternasuno/moon-feed/internal/settings"
	"github.com/eternasuno/moon-feed/internal/store"
	"github.com/eternasuno/moon-feed/internal/upstream"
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
	scheduler *scheduler.Scheduler
	server    *http.Server
}

type scriptCompiler struct{}

func (scriptCompiler) Check(code string) error { return sandbox.Check(code) }

func main() {
	if len(os.Args) > 1 && os.Args[1] == "worker" {
		os.Exit(worker.Main())
	}

	restrictFileCreation()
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
	prefs, err := settings.Load(ctx, db, ids.UUIDv7, version)
	if err != nil {
		return nil, err
	}

	direct := netguard.NewClient(cfg.AllowPrivate)
	fetcher := &upstream.Fetcher{Client: direct, Settings: prefs}
	plain := &http.Client{}
	llmClient := &llm.Client{HTTP: plain, Settings: prefs}
	usage := &llm.Usage{DB: db, Clock: c, NewID: ids.UUIDv7, Settings: prefs}
	catalog := &catalog.Service{
		DB: db, Clock: c, NewID: ids.UUIDv7, Settings: prefs, Compiler: scriptCompiler{}, Checker: fetcher,
	}
	caches := &cache.Store{DB: db, NewID: ids.UUIDv7, Clock: c}
	gate := runner.NewGate(prefs.Get().Concurrency)
	runs := &runner.Runner{
		DB: db, Clock: c, NewID: ids.UUIDv7, Settings: prefs, Cache: caches,
		Engine: &worker.Client{Spawner: worker.ExecSpawner{}}, AllowPrivate: cfg.AllowPrivate,
		LLM: llmClient, Decider: llmClient, LLMCalls: usage,
		Gate: gate, RSSURL: cfg.AppURL.String(),
	}
	schedule := &scheduler.Scheduler{DB: db, Clock: c, Runner: runs, LLMCalls: usage}
	if err := schedule.Recover(ctx); err != nil {
		return nil, err
	}

	static, err := fs.Sub(web.Dist, "dist")
	if err != nil {
		return nil, fmt.Errorf("open frontend assets: %w", err)
	}

	tokens := &apitoken.Service{DB: db, Clock: c, NewID: ids.UUIDv7, Rand: rand.Reader}
	handler := httpapi.New(httpapi.Deps{
		Tokens: tokens, Cache: caches,
		Config: cfg, Feeds: catalog, Scripts: catalog, Settings: prefs, Trial: runs,
		Outputs: db.Read, Clock: c, Static: static, Logger: logger,
	})

	return &application{db: db, scheduler: schedule, server: newServer(cfg.Addr, handler, logger)}, nil
}

func newServer(addr string, handler http.Handler, logger *slog.Logger) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: httpTimeout,
		ReadTimeout:       httpTimeout,
		IdleTimeout:       httpTimeout,
		MaxHeaderBytes:    64 << 10,
		ErrorLog:          slog.NewLogLogger(logger.Handler(), slog.LevelError),
	}
}

func (a *application) serve(ctx context.Context) error {
	var listenConfig net.ListenConfig
	listener, err := listenConfig.Listen(ctx, "tcp", a.server.Addr)
	if err != nil {
		return errors.Join(fmt.Errorf("listen for HTTP on %s: %w", a.server.Addr, err), a.db.Close())
	}

	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	schedulerDone, httpDone := make(chan error, 1), make(chan error, 1)
	go func() {
		err := a.scheduler.Run(runCtx)
		if err != nil {
			err = fmt.Errorf("run scheduler: %w", err)
		}
		schedulerDone <- err
	}()
	go func() { httpDone <- serveHTTP(a.server, listener) }()

	select {
	case <-ctx.Done():
	case err = <-schedulerDone:
		schedulerDone = nil
	case err = <-httpDone:
	}

	cancel()

	return errors.Join(err, a.shutdown(schedulerDone))
}

func serveHTTP(server *http.Server, listener net.Listener) error {
	if err := server.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serve HTTP on %s: %w", server.Addr, err)
	}

	return nil
}

func (a *application) shutdown(schedulerDone <-chan error) error {
	ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()

	if err := a.server.Shutdown(ctx); err != nil {
		return errors.Join(fmt.Errorf("shut down HTTP on %s: %w", a.server.Addr, err), a.server.Close())
	}

	var schedulerErr error
	if schedulerDone != nil {
		select {
		case schedulerErr = <-schedulerDone:
		case <-ctx.Done():
			return fmt.Errorf("wait for scheduler shutdown: %w", ctx.Err())
		}
	}

	return errors.Join(schedulerErr, a.db.Close())
}
