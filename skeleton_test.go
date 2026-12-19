package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestPathID(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		want    int64
		wantErr bool
	}{
		{"positive", "42", 42, false},
		{"zero", "0", 0, true},
		{"negative", "-3", 0, true},
		{"not a number", "abc", 0, true},
		{"empty", "", 0, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest("GET", "/x", nil)
			r.SetPathValue("id", tc.raw)
			got, err := pathID(r, "id")
			if (err != nil) != tc.wantErr || got != tc.want {
				t.Fatalf("pathID(%q) = %d, %v; want %d, err=%v", tc.raw, got, err, tc.want, tc.wantErr)
			}
		})
	}
}

func TestDecodeJSON(t *testing.T) {
	type in struct {
		Name string `json:"name"`
	}
	tests := []struct {
		name    string
		body    string
		wantErr bool
	}{
		{"valid", `{"name":"x"}`, false},
		{"empty body", ``, true},
		{"unknown field", `{"name":"x","extra":1}`, true},
		{"two objects", `{"name":"x"}{"name":"y"}`, true},
		{"broken json", `{"name":`, true},
		{"too large", `{"name":"` + strings.Repeat("a", maxJSONBody) + `"}`, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest("POST", "/api/x", strings.NewReader(tc.body))
			var v in
			err := decodeJSON(httptest.NewRecorder(), r, &v)
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tc.wantErr)
			}
		})
	}
}

func TestWriteError(t *testing.T) {
	rec := httptest.NewRecorder()
	writeError(rec, http.StatusConflict, "project is archived")
	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Fatalf("content type = %q", ct)
	}
	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body["error"] != "project is archived" {
		t.Fatalf("body = %s", rec.Body)
	}
}

func TestStatusPill(t *testing.T) {
	tests := []struct {
		in   any
		want string
	}{
		{ReqVerified, "Verified"},
		{ReqFailed, "Failed"},
		{ReqWaitingForTests, "Waiting for tests"},
		{TestPassed, "Passed"},
		{TestNotRun, "Not run"},
		{SprintActive, "Active"},
		{"<script>", "Unknown"}, // user text is never echoed into HTML
	}
	for _, tc := range tests {
		got := string(statusPill(tc.in))
		if !strings.Contains(got, ">"+tc.want+"<") || strings.Contains(got, "<script>") {
			t.Errorf("statusPill(%v) = %s, want label %q", tc.in, got, tc.want)
		}
	}
}

func TestSprintJSONDates(t *testing.T) {
	s := Sprint{ID: 1, Name: "S1",
		StartDate: time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC),
		EndDate:   time.Date(2027, 1, 3, 0, 0, 0, 0, time.UTC),
		Status:    SprintPlanned}
	raw, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	got := string(raw)
	for _, want := range []string{`"start_date":"2026-12-21"`, `"end_date":"2027-01-03"`, `"status":"planned"`, `"name":"S1"`} {
		if !strings.Contains(got, want) {
			t.Errorf("json %s missing %s", got, want)
		}
	}
}

func TestPagesLoaded(t *testing.T) {
	a := newTestApp(t, map[string]string{})
	if _, ok := a.pages["db_missing"]; !ok {
		t.Fatal("pages/db_missing.html was not loaded")
	}
}

func TestNeedStoreWithoutDatabase(t *testing.T) {
	a := newTestApp(t, map[string]string{})
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !a.needStore(w, r) {
			return
		}
		w.WriteHeader(http.StatusOK)
	})

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/api/projects", nil))
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "database is not configured") {
		t.Fatalf("api: %d %s", rec.Code, rec.Body)
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/projects", nil))
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "Database not configured") {
		t.Fatalf("html: %d", rec.Code)
	}
}

// --- tests below need TEST_DATABASE_URL ---

func TestMigrateIsIdempotent(t *testing.T) {
	s := newTestStore(t) // already migrated once
	if err := s.Migrate(context.Background()); err != nil {
		t.Fatalf("second migrate: %v", err)
	}
}

func TestProjectArchived(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	var id int64
	if err := s.db.QueryRowContext(ctx,
		`INSERT INTO projects (name, archived) VALUES ('P', true) RETURNING id`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	archived, err := s.ProjectArchived(ctx, id)
	if err != nil || !archived {
		t.Fatalf("archived = %v, %v; want true", archived, err)
	}
	if _, err := s.ProjectArchived(ctx, id+1000); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing project: err = %v, want ErrNotFound", err)
	}
}

func TestSchemaRules(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	exec := func(q string, args ...any) error {
		_, err := s.db.ExecContext(ctx, q, args...)
		return err
	}
	var pid int64
	if err := s.db.QueryRowContext(ctx, `INSERT INTO projects (name) VALUES ('P') RETURNING id`).Scan(&pid); err != nil {
		t.Fatal(err)
	}

	// Two active projects cannot share a name (case-insensitive); archived ones can.
	if err := exec(`INSERT INTO projects (name) VALUES ('p')`); !isUniqueViolation(err) {
		t.Fatalf("duplicate active project name: err = %v, want unique violation", err)
	}
	if err := exec(`INSERT INTO projects (name, archived) VALUES ('P', true)`); err != nil {
		t.Fatalf("archived project with same name: %v", err)
	}

	// Only one active sprint per project, reported as a unique violation (409).
	if err := exec(`INSERT INTO sprints (project_id, name, start_date, end_date, status)
		VALUES ($1, 'S1', '2026-12-01', '2026-12-14', 'active')`, pid); err != nil {
		t.Fatal(err)
	}
	err := exec(`INSERT INTO sprints (project_id, name, start_date, end_date, status)
		VALUES ($1, 'S2', '2026-12-15', '2026-12-28', 'active')`, pid)
	if !isUniqueViolation(err) {
		t.Fatalf("second active sprint: err = %v, want unique violation", err)
	}

	// end_date before start_date is rejected by the database too.
	if err := exec(`INSERT INTO sprints (project_id, name, start_date, end_date)
		VALUES ($1, 'S3', '2026-12-10', '2026-12-01')`, pid); err == nil {
		t.Fatal("end before start was accepted")
	}

	// Bad enum values are rejected.
	if err := exec(`INSERT INTO epics (project_id, title, priority) VALUES ($1, 'E', 'urgent')`, pid); err == nil {
		t.Fatal("priority 'urgent' was accepted")
	}

	// Step positions can be swapped inside one transaction (deferred unique).
	var eid, rid, tcid int64
	if err := s.db.QueryRowContext(ctx, `INSERT INTO epics (project_id, title) VALUES ($1, 'E') RETURNING id`, pid).Scan(&eid); err != nil {
		t.Fatal(err)
	}
	if err := s.db.QueryRowContext(ctx, `INSERT INTO requirements (epic_id, title) VALUES ($1, 'R') RETURNING id`, eid).Scan(&rid); err != nil {
		t.Fatal(err)
	}
	if err := s.db.QueryRowContext(ctx, `INSERT INTO test_cases (requirement_id, title) VALUES ($1, 'T') RETURNING id`, rid).Scan(&tcid); err != nil {
		t.Fatal(err)
	}
	if err := exec(`INSERT INTO test_steps (test_case_id, position, action, expected_result)
		VALUES ($1, 1, 'a', 'x'), ($1, 2, 'b', 'y')`, tcid); err != nil {
		t.Fatal(err)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE test_steps SET position = 3 - position WHERE test_case_id = $1`, tcid); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("swap positions: %v", err)
	}
}
