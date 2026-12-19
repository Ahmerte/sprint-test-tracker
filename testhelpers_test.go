package main

import (
	"context"
	"os"
	"testing"
)

// trackerTables lists every tracker table, used to empty the test database.
const trackerTables = `step_results, test_runs, sprint_requirements, sprints,
	test_steps, test_cases, acceptance_criteria, requirements, epics, projects`

// newTestStore connects to TEST_DATABASE_URL, applies migrations and empties
// all tracker tables before and after the test. Without TEST_DATABASE_URL the
// test is skipped, so `go test ./...` stays green without a database.
//
// Do not call t.Parallel() in tests that use it: they share one database.
func newTestStore(t *testing.T) *Store {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	s, err := OpenStore(ctx, url)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	if err := s.Migrate(ctx); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	truncate := func() {
		if _, err := s.db.ExecContext(ctx, `TRUNCATE `+trackerTables+` RESTART IDENTITY CASCADE`); err != nil {
			t.Fatalf("truncate: %v", err)
		}
	}
	truncate()
	t.Cleanup(func() {
		truncate()
		s.Close()
	})
	return s
}

// newTestAppWithStore is newTestApp plus a connected test database.
func newTestAppWithStore(t *testing.T) *App {
	t.Helper()
	s := newTestStore(t)
	a := newTestApp(t, map[string]string{})
	a.store = s
	return a
}
