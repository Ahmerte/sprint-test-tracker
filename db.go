package main

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"sort"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	// Registers the "pgx" driver for database/sql. We use plain database/sql
	// with hand-written SQL; there is no ORM.
	_ "github.com/jackc/pgx/v5/stdlib"
)

//go:embed migrations/*.sql
var migrationFS embed.FS

// ErrNotFound is returned by store functions when a row does not exist.
// Handlers turn it into 404.
var ErrNotFound = errors.New("not found")

// Store is the only thing that talks to PostgreSQL. Each team member adds
// their own methods on *Store in their own files (projects_store.go, ...).
type Store struct {
	db *sql.DB
}

// OpenStore connects to PostgreSQL. url comes from DATABASE_URL and is never logged.
func OpenStore(ctx context.Context, url string) (*Store, error) {
	db, err := sql.Open("pgx", url)
	if err != nil {
		return nil, err
	}
	// Small pool: VibeHub gives each app a modest database.
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(5)
	db.SetConnMaxIdleTime(5 * time.Minute)

	pingCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := db.PingContext(pingCtx); err != nil {
		db.Close()
		return nil, fmt.Errorf("database ping: %w", err)
	}
	return &Store{db: db}, nil
}

// Close releases the connection pool.
func (s *Store) Close() error { return s.db.Close() }

// Ping is used by /readyz.
func (s *Store) Ping(ctx context.Context) error { return s.db.PingContext(ctx) }

// migrationLockID is an arbitrary constant. The advisory lock makes sure only
// one replica applies migrations when several start at the same time.
const migrationLockID = 413_2026

// Migrate applies every migrations/NNN_*.sql file that has not been applied
// yet, in file name order, each in its own transaction. Applied file names are
// recorded in schema_migrations.
func (s *Store) Migrate(ctx context.Context) error {
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()

	if _, err := conn.ExecContext(ctx, `SELECT pg_advisory_lock($1)`, migrationLockID); err != nil {
		return fmt.Errorf("migration lock: %w", err)
	}
	defer conn.ExecContext(context.Background(), `SELECT pg_advisory_unlock($1)`, migrationLockID) //nolint:errcheck

	if _, err := conn.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		name       TEXT PRIMARY KEY,
		applied_at TIMESTAMPTZ NOT NULL DEFAULT now())`); err != nil {
		return err
	}

	names, err := fs.Glob(migrationFS, "migrations/*.sql")
	if err != nil {
		return err
	}
	sort.Strings(names)
	for _, name := range names {
		var done bool
		if err := conn.QueryRowContext(ctx,
			`SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE name = $1)`, name).Scan(&done); err != nil {
			return err
		}
		if done {
			continue
		}
		body, err := migrationFS.ReadFile(name)
		if err != nil {
			return err
		}
		tx, err := conn.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, string(body)); err != nil {
			tx.Rollback() //nolint:errcheck
			return fmt.Errorf("migration %s: %w", name, err)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations (name) VALUES ($1)`, name); err != nil {
			tx.Rollback() //nolint:errcheck
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

// ProjectArchived reports whether a project is archived. Archived projects are
// read-only for everyone: handlers answer 409 when they would change one.
// Returns ErrNotFound when the project does not exist.
func (s *Store) ProjectArchived(ctx context.Context, projectID int64) (bool, error) {
	var archived bool
	err := s.db.QueryRowContext(ctx, `SELECT archived FROM projects WHERE id = $1`, projectID).Scan(&archived)
	if errors.Is(err, sql.ErrNoRows) {
		return false, ErrNotFound
	}
	return archived, err
}

// isUniqueViolation reports whether err is a PostgreSQL unique constraint
// error (SQLSTATE 23505), e.g. adding the same requirement to a sprint twice
// or starting a second active sprint. Handlers turn it into 409.
func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
