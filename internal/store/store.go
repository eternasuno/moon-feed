package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"syscall"

	_ "modernc.org/sqlite" // Register the SQLite driver with database/sql.
)

const sqlitePragmas = "_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=synchronous(NORMAL)"

var memoryID atomic.Uint64

type DB struct {
	Write *sql.DB
	Read  *sql.DB

	lock      *os.File
	closeOnce sync.Once
	closeErr  error
}

func Open(ctx context.Context, dir string) (_ *DB, err error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("create store directory: %w", err)
	}

	lock, err := lockDirectory(filepath.Join(dir, "moonfeed.lock"))
	if err != nil {
		return nil, err
	}

	defer func() {
		if err != nil {
			err = errors.Join(err, lock.Close())
		}
	}()

	path, err := filepath.Abs(filepath.Join(dir, "moonfeed.db"))
	if err != nil {
		return nil, fmt.Errorf("resolve database path: %w", err)
	}

	if err := prepareDatabaseFile(ctx, path); err != nil {
		return nil, err
	}

	dsn := url.URL{Scheme: "file", Path: path, RawQuery: sqlitePragmas}
	db, err := open(ctx, dsn.String(), true)
	if err != nil {
		return nil, err
	}

	db.lock = lock

	return db, nil
}

// OpenMemory opens an isolated in-memory store for tests.
func OpenMemory(ctx context.Context) (*DB, error) {
	dsn := fmt.Sprintf("file:/moonfeed-%d?vfs=memdb&_pragma=temp_store(MEMORY)&%s", memoryID.Add(1), sqlitePragmas)

	return open(ctx, dsn, false)
}

func open(ctx context.Context, dsn string, wal bool) (_ *DB, err error) {
	db := &DB{}
	defer func() {
		if err != nil {
			err = errors.Join(err, db.Close())
		}
	}()

	if err := db.openPools(ctx, dsn, wal); err != nil {
		return nil, err
	}

	if err := db.migrate(ctx); err != nil {
		return nil, err
	}

	return db, nil
}

func lockDirectory(path string) (*os.File, error) {
	lock, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600) // #nosec G304 -- Path is a fixed filename under the configured data directory.
	if err != nil {
		return nil, fmt.Errorf("open store lock file: %w", err)
	}

	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		closeErr := lock.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, errors.Join(fmt.Errorf("another instance holds the store lock: %w", err), closeErr)
		}

		return nil, errors.Join(fmt.Errorf("lock store directory: %w", err), closeErr)
	}

	return lock, nil
}

func prepareDatabaseFile(ctx context.Context, path string) error {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600) // #nosec G304 -- Path is a fixed filename under the configured data directory.
	if err == nil {
		return file.Close()
	}

	if !errors.Is(err, os.ErrExist) {
		return fmt.Errorf("create database file: %w", err)
	}

	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("stat database file: %w", err)
	}

	if mode := info.Mode().Perm(); mode&^0o600 != 0 {
		slog.WarnContext(ctx, "restricting database file permissions to 0600", "path", path, "mode", mode)
		if err := os.Chmod(path, 0o600); err != nil {
			return fmt.Errorf("restrict database file permissions: %w", err)
		}
	}

	return nil
}

func (db *DB) openPools(ctx context.Context, dsn string, wal bool) error {
	var err error
	db.Write, err = sql.Open("sqlite", dsn)
	if err != nil {
		return fmt.Errorf("open SQLite write pool: %w", err)
	}

	db.Write.SetMaxOpenConns(1)
	if wal {
		if err := enableWAL(ctx, db.Write); err != nil {
			return err
		}
	}

	if err := verifyForeignKeys(ctx, db.Write); err != nil {
		return fmt.Errorf("SQLite write pool: %w", err)
	}

	db.Read, err = sql.Open("sqlite", dsn)
	if err != nil {
		return fmt.Errorf("open SQLite read pool: %w", err)
	}

	if err := verifyForeignKeys(ctx, db.Read); err != nil {
		return fmt.Errorf("SQLite read pool: %w", err)
	}

	return nil
}

func enableWAL(ctx context.Context, pool *sql.DB) error {
	var journalMode string
	if err := pool.QueryRowContext(ctx, "PRAGMA journal_mode=WAL").Scan(&journalMode); err != nil {
		return fmt.Errorf("enable SQLite WAL: %w", err)
	}

	if journalMode != "wal" {
		return fmt.Errorf("enable SQLite WAL: journal_mode is %q", journalMode)
	}

	return nil
}

func verifyForeignKeys(ctx context.Context, pool *sql.DB) error {
	var enabled int
	if err := pool.QueryRowContext(ctx, "PRAGMA foreign_keys").Scan(&enabled); err != nil {
		return fmt.Errorf("verify foreign keys: %w", err)
	}

	if enabled != 1 {
		return fmt.Errorf("foreign_keys = %d, want 1", enabled)
	}

	return nil
}

func (db *DB) Close() error {
	db.closeOnce.Do(func() {
		if db.Read != nil {
			db.closeErr = db.Read.Close()
		}

		if db.Write != nil {
			db.closeErr = errors.Join(db.closeErr, db.Write.Close())
		}

		if db.lock != nil {
			// Closing the descriptor releases the flock without removing the lock file.
			db.closeErr = errors.Join(db.closeErr, db.lock.Close())
		}
	})

	return db.closeErr
}

func (db *DB) WriteTx(ctx context.Context, fn func(*sql.Tx) error) error {
	return runTx(ctx, db.Write, fn)
}

func (db *DB) ReadTx(ctx context.Context, fn func(*sql.Tx) error) error {
	return runTx(ctx, db.Read, fn)
}

func runTx(ctx context.Context, pool *sql.DB, fn func(*sql.Tx) error) error {
	tx, err := pool.BeginTx(ctx, nil)
	if err != nil {
		return err
	}

	defer func() { _ = tx.Rollback() }()
	if err := fn(tx); err != nil {
		return err
	}

	return tx.Commit()
}
