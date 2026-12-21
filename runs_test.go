package main

import (
	"encoding/json"
	"fmt"
	"net/url"
	"reflect"
	"strings"
	"testing"
)

// Tests of the run and board handlers. Owner: Murat.

func TestParseResultsForm(t *testing.T) {
	form := url.Values{
		"status_12": {"fail"}, "note_12": {" broken "},
		"status_3": {"pass"}, "note_3": {""},
		"note_4": {"no choice was made for this step"},
	}
	got, err := parseResultsForm(form)
	if err != nil {
		t.Fatal(err)
	}
	want := []StepResultInput{{3, StepPass, ""}, {12, StepFail, "broken"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	for _, bad := range []url.Values{{"status_x": {"pass"}}, {"status_1": {"maybe"}}} {
		if _, err := parseResultsForm(bad); err == nil {
			t.Errorf("%v: want an error", bad)
		}
	}
}

func TestSplitColumns(t *testing.T) {
	cols := splitColumns([]BoardCard{{RequirementID: 1, Status: ReqFailed}, {RequirementID: 2, Status: ReqVerified}, {RequirementID: 3, Status: ReqFailed}})
	if len(cols.Failed) != 2 || cols.Failed[0].RequirementID != 1 || len(cols.Verified) != 1 {
		t.Fatalf("columns = %+v", cols)
	}
	if cols.Waiting == nil {
		t.Fatal("an empty column must be an empty list, not nil (JSON null)")
	}
}

// --- handler tests below need TEST_DATABASE_URL ---

// runApp is an app on top of the scenario. All ids in a fresh test database
// start at 1: test case 1 has steps 1 and 2, test case 2 has steps 3 and 4.
func runApp(t *testing.T) (*App, scenario) {
	t.Helper()
	a := newTestAppWithStore(t)
	sc := seedScenario(t, a.store)
	insertID(t, a.store, `INSERT INTO test_cases (requirement_id, title) VALUES ($1, 'No steps') RETURNING id`, sc.requirementID)
	return a, sc
}

func TestRunAPI(t *testing.T) {
	a, _ := runApp(t)
	runSteps(t, a, []apiStep{
		// FR-18 start
		{"no steps", "POST", "/api/testcases/3/runs", `{}`, 409, "This test case has no steps"},
		{"missing test case", "POST", "/api/testcases/99/runs", `{}`, 404, "not found"},
		{"missing sprint", "POST", "/api/testcases/1/runs", `{"sprint_id":99}`, 400, "same project"},
		{"unknown field", "POST", "/api/testcases/1/runs", `{"x":1}`, 400, "invalid JSON"},
		{"start in a sprint", "POST", "/api/testcases/1/runs", `{"sprint_id":1}`, 201, `"status":"not_run"`},
		{"start without a sprint", "POST", "/api/testcases/2/runs", `{}`, 201, `"sprint_id":null`},

		// FR-19 results
		{"unknown status", "PUT", "/api/runs/1/steps/1", `{"status":"maybe"}`, 400, "status must be one of pass, fail"},
		{"step of another test case", "PUT", "/api/runs/1/steps/3", `{"status":"pass"}`, 404, "not found"},
		{"missing run", "PUT", "/api/runs/99/steps/1", `{"status":"pass"}`, 404, "not found"},
		{"bad step id", "PUT", "/api/runs/1/steps/x", `{"status":"pass"}`, 400, "invalid stepID"},
		{"first step", "PUT", "/api/runs/1/steps/1", `{"status":"pass","note":"ok"}`, 200, `"requirement_status":"waiting_for_tests"`},
		// FR-22: the answer already has the new status of the requirement.
		{"a fail changes the requirement at once", "PUT", "/api/runs/1/steps/2", `{"status":"fail"}`, 200, `"requirement_status":"failed"`},

		// FR-24 reading
		{"run with steps", "GET", "/api/runs/1", "", 200, `"steps":[{"step":{"id":1,`},
		{"step without a result has no result field", "GET", "/api/runs/2", "", 200, `"expected_result":"it works"}},{"step"`},
		{"missing run", "GET", "/api/runs/99", "", 404, "not found"},
		{"history", "GET", "/api/testcases/1/runs", "", 200, `"status":"failed","passed_steps":1,"total_steps":2`},
		{"empty history", "GET", "/api/testcases/3/runs", "", 200, "[]"},
		{"history of a missing test case", "GET", "/api/testcases/99/runs", "", 404, "not found"},

		// FR-21
		{"requirement status", "GET", "/api/requirements/1/status", "", 200,
			`{"requirement_id":1,"status":"failed","tests":[{"test_case_id":1,"title":"Valid card","status":"failed"},`},
		{"missing requirement", "GET", "/api/requirements/99/status", "", 404, "not found"},

		// The other parts show the derived status too.
		{"test case API", "GET", "/api/testcases/1", "", 200, `"status":"failed"`},
		{"sprint API", "GET", "/api/sprints/1", "", 200, `"test_status":"failed"`},

		{"complete the sprint", "POST", "/api/sprints/1/status", `{"status":"completed"}`, 200, ""},
		{"result in a completed sprint", "PUT", "/api/runs/1/steps/1", `{"status":"pass"}`, 409, "read-only"},
		{"start in a completed sprint", "POST", "/api/testcases/1/runs", `{"sprint_id":1}`, 409, "read-only"},
		{"archive", "POST", "/api/projects/1/archive", "", 200, ""},
		{"start in an archived project", "POST", "/api/testcases/1/runs", `{}`, 409, "read-only"},
		{"result in an archived project", "PUT", "/api/runs/2/steps/3", `{"status":"pass"}`, 409, "read-only"},
	})
}

func TestBoardAPI(t *testing.T) {
	a, _ := runApp(t)
	runSteps(t, a, []apiStep{
		{"start", "POST", "/api/testcases/1/runs", `{"sprint_id":1}`, 201, ""},
		{"fail", "PUT", "/api/runs/1/steps/1", `{"status":"fail"}`, 200, ""},
		{"missing sprint", "GET", "/api/sprints/99/board", "", 404, "not found"},
		{"empty columns are lists", "GET", "/api/sprints/1/board", "", 200, `"waiting_for_tests":[]`},
	})
	var got struct {
		Sprint struct {
			Name      string `json:"name"`
			StartDate string `json:"start_date"`
		} `json:"sprint"`
		Summary BoardSummary           `json:"summary"`
		Columns map[string][]BoardCard `json:"columns"`
		Runs    []RunRow               `json:"recent_runs"`
	}
	if err := json.Unmarshal(projectRequest(a, "GET", "/api/sprints/1/board", "").Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Sprint.Name != "Sprint 1" || got.Sprint.StartDate != "2026-12-21" {
		t.Errorf("sprint = %+v", got.Sprint)
	}
	if want := (BoardSummary{Total: 1, Failed: 1}); got.Summary != want {
		t.Errorf("summary = %+v, want %+v", got.Summary, want)
	}
	wantCard := BoardCard{RequirementID: 1, Title: "Pay by card", EpicTitle: "Checkout", Priority: PriorityMedium, Status: ReqFailed, TotalTests: 3}
	if len(got.Columns) != 3 || len(got.Columns["failed"]) != 1 || got.Columns["failed"][0] != wantCard {
		t.Errorf("columns = %+v", got.Columns)
	}
	if len(got.Runs) != 1 || got.Runs[0].Status != TestFailed || got.Runs[0].TestCaseTitle != "Valid card" {
		t.Errorf("recent runs = %+v", got.Runs)
	}
}

// TestRunScreens walks through the pages like a user in the browser.
func TestRunScreens(t *testing.T) {
	a, sc := runApp(t)
	page := func(path string, wantStatus int, want ...string) string {
		t.Helper()
		rec := projectRequest(a, "GET", path, "")
		if rec.Code != wantStatus {
			t.Fatalf("GET %s: got %d, want %d", path, rec.Code, wantStatus)
		}
		for _, text := range want {
			if !strings.Contains(rec.Body.String(), text) {
				t.Errorf("GET %s: %q is missing\n%s", path, text, rec.Body)
			}
		}
		return rec.Body.String()
	}
	post := func(path, form string, wantStatus int, wantLocation string) {
		t.Helper()
		rec := projectRequest(a, "POST", path, form)
		if rec.Code != wantStatus || rec.Header().Get("Location") != wantLocation {
			t.Fatalf("POST %s: got %d to %q, want %d to %q\n%s", path, rec.Code, rec.Header().Get("Location"), wantStatus, wantLocation, rec.Body)
		}
	}
	wantSprint := func(runID int64, want string) {
		t.Helper()
		var got string
		if err := a.store.db.QueryRow(`SELECT COALESCE(sprint_id::text, 'none') FROM test_runs WHERE id = $1`, runID).Scan(&got); err != nil || got != want {
			t.Fatalf("run %d: sprint = %s, %v; want %s", runID, got, err, want)
		}
	}

	page("/testcases/1/runs", 200, "has not been run yet", "/testcases/1/runs/new")
	page("/testcases/1/runs/new", 200, "No sprint", `<option value="1" selected>Sprint 1 (active)</option>`)
	page("/testcases/99/runs", 404)

	post("/testcases/1/runs", "", 303, "/runs/1") // the "Run this test" button
	wantSprint(1, fmt.Sprint(sc.sprintID))
	post("/testcases/1/runs", "sprint_id=", 303, "/runs/2") // "No sprint"
	wantSprint(2, "none")
	post("/testcases/2/runs", "sprint_id=1", 303, "/runs/3")
	wantSprint(3, "1")
	post("/testcases/1/runs", "sprint_id=x", 400, "")
	post("/testcases/3/runs", "", 409, "")

	page("/runs/1", 200, `name="status_1" value="pass" `, `name="note_2"`, "Not run", `href="/sprints/1/board"`, `href="/requirements/1"`, "This is an older run", `href="/runs/2"`)
	page("/runs/99", 404)

	post("/runs/3/results", "status_3=pass&note_3=&status_4=fail&note_4=%3Cb%3Ebroken%3C%2Fb%3E", 303, "/runs/3")
	body := page("/runs/3", 200, `value="fail" checked`, "&lt;b&gt;broken", "pill-fail", "finished")
	if strings.Contains(body, "<b>broken") || strings.Contains(body, "older run") {
		t.Error("the note must be escaped, and the latest run must not be called old")
	}
	post("/runs/3/results", "status_1=pass", 404, "")
	post("/runs/3/results", "status_3=maybe", 400, "")

	page("/testcases/2/runs", 200, "Run #3", "1/2", "Failed", `href="/sprints/1/board"`)
	page("/sprints/1/board", 200, `data-count="failed">1<`, `value="0"`, "Pay by card", "0/3 tests passed", "Run #3", "/static/js/board.js?v=")
	page("/sprints/99/board", 404)

	// A completed sprint: the results are shown, but there is no form.
	runSteps(t, a, []apiStep{{"complete", "POST", "/api/sprints/1/status", `{"status":"completed"}`, 200, ""}})
	if body := page("/runs/3", 200, "cannot be changed", "Fail"); strings.Contains(body, "Save results") || strings.Contains(body, `type="radio"`) {
		t.Error("a completed sprint must not show the form")
	}
	post("/runs/3/results", "status_3=pass", 409, "")
	if body := page("/testcases/1/runs/new", 200); strings.Contains(body, "Sprint 1") {
		t.Error("a completed sprint must not be offered")
	}
}

// TestRunPagesWithoutDatabase: the app also starts without DATABASE_URL.
func TestRunPagesWithoutDatabase(t *testing.T) {
	a := newTestApp(t, map[string]string{})
	for _, path := range []string{"/runs/1", "/testcases/1/runs", "/sprints/1/board", "/api/sprints/1/board"} {
		if rec := projectRequest(a, "GET", path, ""); rec.Code != 503 {
			t.Errorf("GET %s: got %d, want 503", path, rec.Code)
		}
	}
}
