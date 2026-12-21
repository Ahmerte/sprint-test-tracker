package main

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
)

// Tests of the sprint part. Owner: Emirhan.
// The pure tests run everywhere; the handler tests need TEST_DATABASE_URL.

func TestValidateSprintInput(t *testing.T) {
	tests := []struct {
		name               string
		in, start, end     string
		wantErr            string // part of the error message; "" means valid
		wantStart, wantEnd string
	}{
		{"valid range", "Sprint 1", "2026-12-21", "2027-01-03", "", "2026-12-21", "2027-01-03"},
		{"same day is valid", "Sprint 1", "2026-12-21", "2026-12-21", "", "2026-12-21", "2026-12-21"},
		{"spaces are trimmed", "  Sprint 1  ", " 2026-12-21 ", "2026-12-22", "", "2026-12-21", "2026-12-22"},
		{"empty name", "", "2026-12-21", "2026-12-22", "name is required", "", ""},
		{"only spaces in name", "   ", "2026-12-21", "2026-12-22", "name is required", "", ""},
		{"200 character name", strings.Repeat("a", 200), "2026-12-21", "2026-12-22", "", "2026-12-21", "2026-12-22"},
		{"201 character name", strings.Repeat("a", 201), "2026-12-21", "2026-12-22", "at most 200", "", ""},
		{"missing start", "S", "", "2026-12-22", "start_date is required", "", ""},
		{"missing end", "S", "2026-12-21", "", "end_date is required", "", ""},
		{"wrong start format", "S", "21.12.2026", "2026-12-22", "start_date must be a date in YYYY-MM-DD", "", ""},
		{"wrong end format", "S", "2026-12-21", "2026/12/22", "end_date must be a date in YYYY-MM-DD", "", ""},
		{"day that does not exist", "S", "2026-02-30", "2026-03-02", "start_date must be a date", "", ""},
		{"end before start", "S", "2026-12-22", "2026-12-21", "End date must be on or after the start date", "", ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := validateSprintInput(tc.in, tc.start, tc.end)
			checkError(t, err, tc.wantErr)
			if err != nil {
				var bad inputError
				if !errors.As(err, &bad) {
					t.Fatalf("error %v is not an inputError (would not be 400)", err)
				}
				return
			}
			if got.Name != strings.TrimSpace(tc.in) {
				t.Errorf("name = %q", got.Name)
			}
			if s := got.StartDate.Format(DateLayout); s != tc.wantStart {
				t.Errorf("start = %s, want %s", s, tc.wantStart)
			}
			if e := got.EndDate.Format(DateLayout); e != tc.wantEnd {
				t.Errorf("end = %s, want %s", e, tc.wantEnd)
			}
		})
	}
}

// TestCanTransition checks all 3 x 3 combinations of FR-17.
func TestCanTransition(t *testing.T) {
	tests := []struct {
		from, to SprintStatus
		ok       bool
	}{
		{SprintPlanned, SprintPlanned, false},
		{SprintPlanned, SprintActive, true},
		{SprintPlanned, SprintCompleted, false}, // no skipping
		{SprintActive, SprintPlanned, false},    // no way back
		{SprintActive, SprintActive, false},
		{SprintActive, SprintCompleted, true},
		{SprintCompleted, SprintPlanned, false},
		{SprintCompleted, SprintActive, false},
		{SprintCompleted, SprintCompleted, false},
	}
	for _, tc := range tests {
		t.Run(string(tc.from)+"->"+string(tc.to), func(t *testing.T) {
			err := canTransition(tc.from, tc.to)
			if tc.ok && err != nil {
				t.Fatalf("got %v, want allowed", err)
			}
			if !tc.ok && !errors.Is(err, ErrBadTransition) {
				t.Fatalf("got %v, want ErrBadTransition", err)
			}
		})
	}
}

func TestParseSprintStatus(t *testing.T) {
	for _, s := range []string{"planned", "active", "completed"} {
		if got, err := parseSprintStatus(s); err != nil || string(got) != s {
			t.Errorf("%q: got %q, %v", s, got, err)
		}
	}
	for _, s := range []string{"", "Active", "done"} {
		if _, err := parseSprintStatus(s); err == nil {
			t.Errorf("%q: want an error", s)
		}
	}
}

func TestCountNotVerified(t *testing.T) {
	rows := []SprintRequirementRow{
		{TestStatus: ReqVerified}, {TestStatus: ReqFailed}, {TestStatus: ReqWaitingForTests}, {TestStatus: ReqVerified},
	}
	if n := countNotVerified(rows); n != 2 {
		t.Fatalf("got %d, want 2", n)
	}
	if n := countNotVerified(nil); n != 0 {
		t.Fatalf("empty: got %d, want 0", n)
	}
}

func TestGroupByEpic(t *testing.T) {
	r := func(id, epic int64, epicTitle string) requirementWithEpic {
		return requirementWithEpic{Requirement{ID: id, EpicID: epic}, epicTitle}
	}
	got := groupByEpic([]requirementWithEpic{r(1, 10, "A"), r(2, 10, "A"), r(3, 20, "B")})
	if len(got) != 2 || got[0].EpicTitle != "A" || got[1].EpicTitle != "B" {
		t.Fatalf("groups = %+v", got)
	}
	ids := func(g EpicGroup) []int64 {
		var out []int64
		for _, q := range g.Requirements {
			out = append(out, q.ID)
		}
		return out
	}
	if !reflect.DeepEqual(ids(got[0]), []int64{1, 2}) || !reflect.DeepEqual(ids(got[1]), []int64{3}) {
		t.Fatalf("requirements = %v, %v", ids(got[0]), ids(got[1]))
	}
	if groupByEpic(nil) != nil {
		t.Fatal("empty input should give no groups")
	}
}

// TestSprintListItemJSON checks that the dates stay "YYYY-MM-DD" when a sprint
// is embedded in a list item (Mert's TestSprintJSONDates covers a plain Sprint).
func TestSprintListItemJSON(t *testing.T) {
	sp := Sprint{ID: 1, ProjectID: 2, Name: "S", Status: SprintPlanned,
		StartDate: time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC),
		EndDate:   time.Date(2027, 1, 3, 0, 0, 0, 0, time.UTC)}
	b, err := json.Marshal(sprintListItem{toSprintJSON(sp), 4})
	if err != nil {
		t.Fatal(err)
	}
	want := `{"id":1,"project_id":2,"name":"S","start_date":"2026-12-21","end_date":"2027-01-03","status":"planned","requirement_count":4}`
	if string(b) != want {
		t.Fatalf("got  %s\nwant %s", b, want)
	}
}

// --- handler tests below need TEST_DATABASE_URL ---

// sprintStart creates, through the API:
//
//	project 1 "P": epic 1, requirements 1 and 2
//	project 2 "Other": epic 2, requirement 3
//	sprint 1 "S1" in project 1
func sprintStart(t *testing.T) *App {
	t.Helper()
	a := newTestAppWithStore(t)
	runSteps(t, a, []apiStep{
		{"project", "POST", "/api/projects", `{"name":"P"}`, 201, ""},
		{"epic", "POST", "/api/projects/1/epics", `{"title":"E"}`, 201, ""},
		{"requirement 1", "POST", "/api/epics/1/requirements", `{"title":"R1"}`, 201, ""},
		{"requirement 2", "POST", "/api/epics/1/requirements", `{"title":"R2"}`, 201, ""},
		{"other project", "POST", "/api/projects", `{"name":"Other"}`, 201, ""},
		{"other epic", "POST", "/api/projects/2/epics", `{"title":"E"}`, 201, ""},
		{"requirement 3", "POST", "/api/epics/2/requirements", `{"title":"R3"}`, 201, ""},
		{"sprint", "POST", "/api/projects/1/sprints", `{"name":"S1","start_date":"2026-12-21","end_date":"2027-01-03"}`, 201, `"start_date":"2026-12-21"`},
	})
	return a
}

func TestSprintAPI(t *testing.T) {
	a := sprintStart(t)
	runSteps(t, a, []apiStep{
		// FR-14 create / edit
		{"new sprint is planned", "GET", "/api/sprints/1", "", 200, `"status":"planned"`},
		{"end before start", "POST", "/api/projects/1/sprints", `{"name":"S2","start_date":"2026-12-22","end_date":"2026-12-21"}`, 400, "End date must be on or after the start date"},
		{"bad date", "POST", "/api/projects/1/sprints", `{"name":"S2","start_date":"21-12-2026","end_date":"2026-12-22"}`, 400, "YYYY-MM-DD"},
		{"unknown field", "POST", "/api/projects/1/sprints", `{"name":"S2","start_date":"2026-12-21","end_date":"2026-12-22","x":1}`, 400, "invalid JSON"},
		{"same name, other case", "POST", "/api/projects/1/sprints", `{"name":"s1","start_date":"2026-12-21","end_date":"2026-12-22"}`, 409, "already exists"},
		{"same name in another project", "POST", "/api/projects/2/sprints", `{"name":"S1","start_date":"2026-12-21","end_date":"2026-12-22"}`, 201, ""},
		{"missing project", "POST", "/api/projects/99/sprints", `{"name":"S","start_date":"2026-12-21","end_date":"2026-12-22"}`, 404, ""},
		{"edit", "PUT", "/api/sprints/1", `{"name":"Sprint one","start_date":"2026-12-21","end_date":"2026-12-28"}`, 200, `"end_date":"2026-12-28"`},
		{"edit missing sprint", "PUT", "/api/sprints/99", `{"name":"S","start_date":"2026-12-21","end_date":"2026-12-22"}`, 404, ""},
		{"list", "GET", "/api/projects/1/sprints", "", 200, `"requirement_count":0`},
		{"list missing project", "GET", "/api/projects/99/sprints", "", 404, ""},

		// FR-15 add
		{"start empty sprint", "POST", "/api/sprints/1/status", `{"status":"active"}`, 409, "Add at least one requirement"},
		{"add", "POST", "/api/sprints/1/requirements", `{"requirement_id":1}`, 201, ""},
		{"add twice", "POST", "/api/sprints/1/requirements", `{"requirement_id":1}`, 409, "already in this sprint"},
		{"add from another project", "POST", "/api/sprints/1/requirements", `{"requirement_id":3}`, 400, "same project"},
		{"add missing requirement", "POST", "/api/sprints/1/requirements", `{"requirement_id":99}`, 404, ""},
		{"add without id", "POST", "/api/sprints/1/requirements", `{}`, 400, "requirement_id is required"},
		{"add 2", "POST", "/api/sprints/1/requirements", `{"requirement_id":2}`, 201, ""},
		{"detail lists requirements", "GET", "/api/sprints/1", "", 200, `"test_status":"waiting_for_tests"`},

		// FR-16 remove
		{"remove", "DELETE", "/api/sprints/1/requirements/2", "", 204, ""},
		{"remove again", "DELETE", "/api/sprints/1/requirements/2", "", 404, ""},
		{"requirement still exists", "GET", "/api/requirements/2", "", 200, ""},

		// FR-17 status
		{"unknown status", "POST", "/api/sprints/1/status", `{"status":"done"}`, 400, "status must be one of"},
		{"planned to completed", "POST", "/api/sprints/1/status", `{"status":"completed"}`, 409, "cannot become completed"},
		{"start", "POST", "/api/sprints/1/status", `{"status":"active"}`, 200, `"status":"active"`},
		{"second sprint", "POST", "/api/projects/1/sprints", `{"name":"S2","start_date":"2027-01-04","end_date":"2027-01-17"}`, 201, ""},
		{"add to second", "POST", "/api/sprints/3/requirements", `{"requirement_id":1}`, 201, ""},
		{"start second", "POST", "/api/sprints/3/status", `{"status":"active"}`, 409, "Another sprint is already active"},
		{"list: active first", "GET", "/api/projects/1/sprints", "", 200, `[{"id":1,`},
		{"active back to planned", "POST", "/api/sprints/1/status", `{"status":"planned"}`, 409, ""},
		{"complete", "POST", "/api/sprints/1/status", `{"status":"completed"}`, 200, `"status":"completed"`},
		{"edit completed", "PUT", "/api/sprints/1", `{"name":"X","start_date":"2026-12-21","end_date":"2026-12-28"}`, 409, "completed"},
		{"add to completed", "POST", "/api/sprints/1/requirements", `{"requirement_id":2}`, 409, "completed"},
		{"remove from completed", "DELETE", "/api/sprints/1/requirements/1", "", 409, "completed"},
		{"now second can start", "POST", "/api/sprints/3/status", `{"status":"active"}`, 200, ""},
		{"bad sprint id", "GET", "/api/sprints/abc", "", 400, ""},
	})
}

func TestSprintAPIArchivedProject(t *testing.T) {
	a := sprintStart(t)
	runSteps(t, a, []apiStep{
		{"archive", "POST", "/api/projects/1/archive", "", 200, ""},
		{"create", "POST", "/api/projects/1/sprints", `{"name":"S2","start_date":"2026-12-21","end_date":"2026-12-22"}`, 409, "archived"},
		{"edit", "PUT", "/api/sprints/1", `{"name":"S","start_date":"2026-12-21","end_date":"2026-12-22"}`, 409, "archived"},
		{"add", "POST", "/api/sprints/1/requirements", `{"requirement_id":1}`, 409, "archived"},
		{"status", "POST", "/api/sprints/1/status", `{"status":"active"}`, 409, "archived"},
		{"read still works", "GET", "/api/sprints/1", "", 200, ""},
	})
}

func TestSprintScreens(t *testing.T) {
	a := sprintStart(t)
	steps := []struct {
		name, method, path, body string
		wantStatus               int
		wantBody                 string // part of the body, or of Location for 303
	}{
		{"list", "GET", "/projects/1/sprints", "", 200, "S1"},
		{"list missing project", "GET", "/projects/99/sprints", "", 404, ""},
		{"new form", "GET", "/projects/1/sprints/new", "", 200, `type="date"`},
		{"create", "POST", "/projects/1/sprints", "name=S2&start_date=2027-01-04&end_date=2027-01-17", 303, "/sprints/2"},
		{"create with bad dates shows the form", "POST", "/projects/1/sprints", "name=S3&start_date=2027-01-04&end_date=2027-01-01", 400, "End date must be on or after the start date"},
		{"create with taken name", "POST", "/projects/1/sprints", "name=s2&start_date=2027-01-04&end_date=2027-01-05", 409, "already exists"},
		{"detail", "GET", "/sprints/1", "", 200, "Add selected"},
		{"detail missing", "GET", "/sprints/99", "", 404, ""},
		{"edit form", "GET", "/sprints/1/edit", "", 200, `value="2026-12-21"`},
		{"edit", "POST", "/sprints/1/edit", "name=Sprint+one&start_date=2026-12-21&end_date=2026-12-30", 303, "/sprints/1"},
		{"edit with empty name", "POST", "/sprints/1/edit", "name=&start_date=2026-12-21&end_date=2026-12-30", 400, "name is required"},
		{"start empty", "POST", "/sprints/1/start", "", 409, "Add at least one requirement"},
		{"add none", "POST", "/sprints/1/requirements", "", 400, "select at least one"},
		{"add two", "POST", "/sprints/1/requirements", "requirement_id=1&requirement_id=2", 303, "/sprints/1"},
		{"add from another project", "POST", "/sprints/1/requirements", "requirement_id=3", 400, "same project"},
		{"remove", "POST", "/sprints/1/requirements/2/remove", "", 303, "/sprints/1"},
		{"remove missing", "POST", "/sprints/1/requirements/2/remove", "", 404, ""},
		{"start", "POST", "/sprints/1/start", "", 303, "/sprints/1"},
		{"detail shows complete button", "GET", "/sprints/1", "", 200, "Complete sprint"},
		{"complete asks first", "POST", "/sprints/1/complete", "", 200, "1 requirement is not verified. Complete anyway?"},
		{"complete confirmed", "POST", "/sprints/1/complete", "confirm=yes", 303, "/sprints/1"},
		{"completed is read-only", "GET", "/sprints/1/edit", "", 409, "completed"},
		{"complete again", "POST", "/sprints/1/complete", "confirm=yes", 409, ""},
	}
	for _, tc := range steps {
		rec := projectRequest(a, tc.method, tc.path, tc.body)
		got := rec.Body.String()
		if rec.Code == 303 {
			got = rec.Header().Get("Location")
		}
		if rec.Code != tc.wantStatus || !strings.Contains(got, tc.wantBody) {
			t.Fatalf("%s: got %d, want %d with %q\n%s", tc.name, rec.Code, tc.wantStatus, tc.wantBody, got)
		}
	}
}
