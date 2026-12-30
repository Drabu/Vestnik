// Package pgtest starts a throwaway Postgres with the backend schema for integration tests.
package pgtest

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Start uses TEST_DATABASE_URL if set, else a postgres:16-alpine container via the docker CLI.
func Start(ctx context.Context) (*pgxpool.Pool, func(), error) {
	url := os.Getenv("TEST_DATABASE_URL")
	cleanup := func() {}
	if url == "" {
		var err error
		if url, cleanup, err = startContainer(); err != nil {
			return nil, nil, err
		}
	}
	pool, err := connectWithRetry(ctx, url)
	if err != nil {
		cleanup()
		return nil, nil, err
	}
	if err := applySchema(ctx, pool); err != nil {
		pool.Close()
		cleanup()
		return nil, nil, err
	}
	return pool, func() { pool.Close(); cleanup() }, nil
}

func startContainer() (string, func(), error) {
	if _, err := exec.LookPath("docker"); err != nil {
		return "", nil, err
	}
	name := fmt.Sprintf("rythmn-schedular-test-%d", time.Now().UnixNano())
	out, err := exec.Command("docker", "run", "-d", "--rm", "--name", name,
		"-e", "POSTGRES_USER=rythmn", "-e", "POSTGRES_PASSWORD=rythmn", "-e", "POSTGRES_DB=rythmn_test",
		"-p", "127.0.0.1::5432", "postgres:16-alpine").CombinedOutput()
	if err != nil {
		return "", nil, fmt.Errorf("docker run: %v: %s", err, out)
	}
	cleanup := func() { _ = exec.Command("docker", "rm", "-f", name).Run() }
	port, err := exec.Command("docker", "port", name, "5432/tcp").Output()
	if err != nil {
		cleanup()
		return "", nil, fmt.Errorf("docker port: %v", err)
	}
	hostPort := strings.TrimSpace(strings.Split(string(port), "\n")[0])
	return fmt.Sprintf("postgres://rythmn:rythmn@%s/rythmn_test?sslmode=disable", hostPort), cleanup, nil
}

func connectWithRetry(ctx context.Context, url string) (*pgxpool.Pool, error) {
	var lastErr error
	for i := 0; i < 60; i++ {
		pool, err := pgxpool.New(ctx, url)
		if err == nil {
			if err = pool.Ping(ctx); err == nil {
				return pool, nil
			}
			pool.Close()
		}
		lastErr = err
		time.Sleep(500 * time.Millisecond)
	}
	return nil, lastErr
}

// applySchema runs the Up half of every backend goose migration, in order, so tests share the real schema.
func applySchema(ctx context.Context, pool *pgxpool.Pool) error {
	var exists bool
	if err := pool.QueryRow(ctx, `SELECT to_regclass('public.events') IS NOT NULL`).Scan(&exists); err != nil {
		return err
	}
	if exists {
		return nil
	}
	_, self, _, _ := runtime.Caller(0)
	files, err := filepath.Glob(filepath.Join(filepath.Dir(self), "..", "..", "..", "backend", "db", "migrations", "*.sql"))
	if err != nil || len(files) == 0 {
		return fmt.Errorf("read backend migrations: %v", err)
	}
	sort.Strings(files)
	for _, path := range files {
		raw, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("read backend migration: %w", err)
		}
		up := string(raw)
		if i := strings.Index(up, "-- +goose Down"); i >= 0 {
			up = up[:i]
		}
		if _, err := pool.Exec(ctx, up); err != nil {
			return fmt.Errorf("%s: %w", filepath.Base(path), err)
		}
	}
	return nil
}
