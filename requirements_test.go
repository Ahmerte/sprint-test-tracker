package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
)

func TestFilterByTestStatus(t *testing.T) {
	list := []RequirementRow{
		{Requirement: Requirement{ID: 1}, TestStatus: ReqVerified},
		{Requirement: Requirement{ID: 2}, TestStatus: ReqFailed},
		{Requirement: Requirement{ID: 3}, TestStatus: ReqVerified},
	}
	tests := []struct {
		name string
		want RequirementStatus
		ids  []int64
	}{
		{"no filter keeps all", "", []int64{1, 2, 3}},
		{"verified", ReqVerified, []int64{1, 3}},
		{"no match", ReqWaitingForTests, []int64{}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := filterByTestStatus(list, tc.want)
			if len(got) != len(tc.ids) {
				t.Fatalf("got %d rows, want %d", len(got), len(tc.ids))
			}
			for i, id := range tc.ids {
				if got[i].ID != id {
					t.Errorf("row %d: id %d, want %d", i, got[i].ID, id)
				}
			}
		})
	}
}

// --- tests below need TEST_DATABASE_URL ---

// apiStep is one request and what the answer must be.
type apiStep struct {
	name, method, path, body string
	wantStatus               int
	wantBody                 string
}

// runSteps sends the requests in order; each one may depend on the ones before.
func runSteps(t *testing.T, a *App, steps []apiStep) {
	t.Helper()
	for _, tc := range steps {
		rec := projectRequest(a, tc.method, tc.path, tc.body)
		if rec.Code != tc.wantStatus || !strings.Contains(rec.Body.String(), tc.wantBody) {
			t.Fatalf("%s: got %d, want %d with %q\n%s", tc.name, rec.Code, tc.wantStatus, tc.wantBody, rec.Body)
		}
	}
}

func TestListEpicsOrder(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	p, err := s.CreateProject(ctx, ProjectInput{Name: "P"})
	if err != nil {
		t.Fatal(err)
	}
	for _, in := range []EpicInput{
		{Title: "low", Priority: PriorityLow},
		{Title: "medium 1", Priority: PriorityMedium},
		{Title: "high", Priority: PriorityHigh},
		{Title: "medium 2", Priority: PriorityMedium},
	} {
		if _, err := s.CreateEpic(ctx, p.ID, in); err != nil {
			t.Fatal(err)
		}
	}
	epics, err := s.ListEpics(ctx, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	got := []string{}
	for _, e := range epics {
		got = append(got, e.Title)
	}
	if want := "high,medium 1,medium 2,low"; strings.Join(got, ",") != want {
		t.Errorf("order = %v, want %s", got, want)
	}
}

func TestEpicAPI(t *testing.T) {
	a := newTestAppWithStore(t)
	runSteps(t, a, []apiStep{
		{"project", "POST", "/api/projects", `{"name":"P"}`, 201, ""},
		{"create, default priority", "POST", "/api/projects/1/epics", `{"title":"E1"}`, 201, `"priority":"medium"`},
		{"empty title", "POST", "/api/projects/1/epics", `{"title":" "}`, 400, "title is required"},
		{"bad priority", "POST", "/api/projects/1/epics", `{"title":"E","priority":"urgent"}`, 400, "priority must be"},
		{"missing project", "POST", "/api/projects/99/epics", `{"title":"E"}`, 404, "not found"},
		{"list", "GET", "/api/projects/1/epics", "", 200, `"requirement_count":0`},
		{"list of a missing project", "GET", "/api/projects/99/epics", "", 404, "not found"},
		{"project has epics", "GET", "/api/projects/1", "", 200, `"epics":[{`},
		{"update", "PUT", "/api/epics/1", `{"title":"E2","priority":"high"}`, 200, `"priority":"high"`},
		{"update without priority", "PUT", "/api/epics/1", `{"title":"E2"}`, 400, "priority must be"},
		{"missing epic", "GET", "/api/epics/99", "", 404, "not found"},
		{"archive", "POST", "/api/projects/1/archive", "", 200, ""},
		{"create in archived", "POST", "/api/projects/1/epics", `{"title":"E"}`, 409, "read-only"},
		{"update in archived", "PUT", "/api/epics/1", `{"title":"E","priority":"low"}`, 409, "read-only"},
	})
}

func TestRequirementAPI(t *testing.T) {
	a := newTestAppWithStore(t)
	runSteps(t, a, []apiStep{
		{"project", "POST", "/api/projects", `{"name":"P"}`, 201, ""},
		{"epic", "POST", "/api/projects/1/epics", `{"title":"E1"}`, 201, ""},
		{"second epic", "POST", "/api/projects/1/epics", `{"title":"E2"}`, 201, ""},
		{"other project", "POST", "/api/projects", `{"name":"Other"}`, 201, ""},
		{"epic of the other project", "POST", "/api/projects/2/epics", `{"title":"E3"}`, 201, ""},
		{"create", "POST", "/api/epics/1/requirements", `{"title":"R1","acceptance_criteria":["one"," ","two","three"]}`, 201, `"state":"draft"`},
		{"empty title", "POST", "/api/epics/1/requirements", `{"title":""}`, 400, "title is required"},
		{"epic_id in body", "POST", "/api/epics/1/requirements", `{"title":"R","epic_id":2}`, 400, "epic_id"},
		{"missing epic", "POST", "/api/epics/99/requirements", `{"title":"R"}`, 404, "not found"},
	})

	var got requirementJSON
	if err := json.Unmarshal(projectRequest(a, "GET", "/api/requirements/1", "").Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.AcceptanceCriteria) != 3 || got.AcceptanceCriteria[2].Text != "three" || got.AcceptanceCriteria[2].Position != 3 {
		t.Fatalf("criteria were not saved in order: %+v", got.AcceptanceCriteria)
	}
	if got.TestStatus != ReqWaitingForTests {
		t.Errorf("test status = %q, want waiting_for_tests", got.TestStatus)
	}

	runSteps(t, a, []apiStep{
		{"update keeps criteria that were not sent", "PUT", "/api/requirements/1", `{"title":"R1b","priority":"high","state":"approved"}`, 200, `"text":"three"`},
		{"update replaces criteria", "PUT", "/api/requirements/1", `{"title":"R1b","priority":"high","state":"approved","acceptance_criteria":["new"]}`, 200, `"acceptance_criteria":[{"id":4,"requirement_id":1,"position":1,"text":"new"}]`},
		{"move to another epic", "PUT", "/api/requirements/1", `{"title":"R1b","priority":"high","state":"approved","epic_id":2}`, 200, `"epic_id":2`},
		{"move to another project", "PUT", "/api/requirements/1", `{"title":"R1b","priority":"high","state":"approved","epic_id":3}`, 400, "same project"},
		{"move to a missing epic", "PUT", "/api/requirements/1", `{"title":"R1b","priority":"high","state":"approved","epic_id":99}`, 400, "same project"},
		{"add criterion", "POST", "/api/requirements/1/criteria", `{"text":"second"}`, 201, `"position":2`},
		{"empty criterion", "POST", "/api/requirements/1/criteria", `{"text":" "}`, 400, "text is required"},
		{"delete criterion", "DELETE", "/api/criteria/4", "", 204, ""},
		{"delete it again", "DELETE", "/api/criteria/4", "", 404, "not found"},
		{"no test cases", "GET", "/api/requirements/1/testcases", "", 200, "[]"},
		{"test cases of a missing requirement", "GET", "/api/requirements/99/testcases", "", 404, "not found"},
		{"archive", "POST", "/api/projects/1/archive", "", 200, ""},
		{"create in archived", "POST", "/api/epics/1/requirements", `{"title":"R"}`, 409, "read-only"},
		{"update in archived", "PUT", "/api/requirements/1", `{"title":"R","priority":"low","state":"draft"}`, 409, "read-only"},
		{"add criterion in archived", "POST", "/api/requirements/1/criteria", `{"text":"x"}`, 409, "read-only"},
		{"delete criterion in archived", "DELETE", "/api/criteria/5", "", 409, "read-only"},
	})
}

// A failed criterion must undo the requirement too.
func TestCreateRequirementIsOneTransaction(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	p, err := s.CreateProject(ctx, ProjectInput{Name: "P"})
	if err != nil {
		t.Fatal(err)
	}
	e, err := s.CreateEpic(ctx, p.ID, EpicInput{Title: "E", Priority: PriorityLow})
	if err != nil {
		t.Fatal(err)
	}
	// PostgreSQL does not accept a zero byte in text, so the second insert fails.
	_, err = s.CreateRequirement(ctx, e.ID, RequirementInput{
		Title: "R", Priority: PriorityLow, State: StateDraft, AcceptanceCriteria: []string{"ok", "bad\x00"},
	})
	if err == nil {
		t.Fatal("want an error")
	}
	list, err := s.ListRequirements(ctx, p.ID, RequirementFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 0 {
		t.Errorf("the requirement was saved without its criteria: %+v", list)
	}
}

func TestRequirementFilterAPI(t *testing.T) {
	a := newTestAppWithStore(t)
	runSteps(t, a, []apiStep{
		{"project", "POST", "/api/projects", `{"name":"P"}`, 201, ""},
		{"epic 1", "POST", "/api/projects/1/epics", `{"title":"E1"}`, 201, ""},
		{"epic 2", "POST", "/api/projects/1/epics", `{"title":"E2"}`, 201, ""},
		{"A", "POST", "/api/epics/1/requirements", `{"title":"A","priority":"high","state":"draft"}`, 201, ""},
		{"B", "POST", "/api/epics/1/requirements", `{"title":"B","priority":"low","state":"approved"}`, 201, ""},
		{"C", "POST", "/api/epics/2/requirements", `{"title":"C","priority":"high","state":"approved"}`, 201, ""},
		{"bad filter", "GET", "/api/projects/1/requirements?priority=urgent", "", 400, "priority must be"},
		{"missing project", "GET", "/api/projects/99/requirements", "", 404, "not found"},
		{"html ignores a bad filter", "GET", "/projects/1/requirements?priority=urgent", "", 200, "Some filters were ignored"},
	})
	tests := []struct{ query, want string }{
		{"", "ABC"},
		{"priority=high", "AC"},
		{"epic_id=1", "AB"},
		{"state=approved", "BC"},
		{"epic_id=2&state=approved&priority=high", "C"},
		{"epic_id=2&state=draft", ""},
		{"test_status=waiting_for_tests&priority=low", "B"},
		{"test_status=verified", ""},
	}
	for _, tc := range tests {
		rec := projectRequest(a, "GET", "/api/projects/1/requirements?"+tc.query, "")
		var list []RequirementRow
		if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
			t.Fatalf("%q: %v", tc.query, err)
		}
		got := ""
		for _, q := range list {
			got += q.Title
		}
		if got != tc.want {
			t.Errorf("%q: got %q, want %q", tc.query, got, tc.want)
		}
	}
}

func TestRequirementTestCases(t *testing.T) {
	a := newTestAppWithStore(t)
	runSteps(t, a, []apiStep{
		{"project", "POST", "/api/projects", `{"name":"P"}`, 201, ""},
		{"epic", "POST", "/api/projects/1/epics", `{"title":"E"}`, 201, ""},
		{"requirement", "POST", "/api/epics/1/requirements", `{"title":"R"}`, 201, ""},
	})
	// Umut's screens do not exist yet, so the test case is added with SQL.
	ctx := context.Background()
	for _, q := range []string{
		`INSERT INTO test_cases (requirement_id, title) VALUES (1, 'Login works')`,
		`INSERT INTO test_steps (test_case_id, position, action, expected_result) VALUES (1, 1, 'a', 'b'), (1, 2, 'c', 'd')`,
	} {
		if _, err := a.store.db.ExecContext(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	runSteps(t, a, []apiStep{
		{"api", "GET", "/api/requirements/1/testcases", "", 200, `"step_count":2,"status":"not_run"`},
		{"screen links to the test case", "GET", "/requirements/1", "", 200, `href="/testcases/1"`},
		{"list counts it", "GET", "/api/projects/1/requirements", "", 200, `"test_case_count":1`},
	})
}

func TestEpicAndRequirementScreens(t *testing.T) {
	a := newTestAppWithStore(t)
	runSteps(t, a, []apiStep{
		{"project", "POST", "/projects", "name=P", 303, ""},
		{"epic form", "GET", "/projects/1/epics/new", "", 200, "Create epic"},
		{"epic without title", "POST", "/projects/1/epics", "title=&priority=high", 400, "title is required"},
		{"create epic", "POST", "/projects/1/epics", "title=Login&priority=high", 303, ""},
		{"epic is listed", "GET", "/projects/1", "", 200, `href="/epics/1"`},
		{"epic edit form", "GET", "/epics/1/edit", "", 200, `value="high" selected`},
		{"edit epic", "POST", "/epics/1/edit", "title=Sign+in&priority=low", 303, ""},
		{"requirement form", "GET", "/epics/1/requirements/new", "", 200, "one per line"},
		{"error keeps the criteria", "POST", "/epics/1/requirements", "title=&criteria=keep+this", 400, "keep this"},
		{"create requirement", "POST", "/epics/1/requirements", "title=R&priority=high&state=draft&criteria=first%0D%0A%0D%0Asecond", 303, ""},
		{"detail", "GET", "/requirements/1", "", 200, "Waiting for tests"},
		{"edit form has the criteria", "GET", "/requirements/1/edit", "", 200, "first\nsecond</textarea>"},
		{"bad epic", "POST", "/requirements/1/edit", "title=R&priority=high&state=draft&epic_id=x", 400, "same project"},
		{"edit", "POST", "/requirements/1/edit", "title=R2&priority=high&state=approved&epic_id=1&criteria=only", 303, ""},
		{"add criterion", "POST", "/requirements/1/criteria", "text=added", 303, ""},
		{"empty criterion", "POST", "/requirements/1/criteria", "text=", 400, "text is required"},
		{"epic page", "GET", "/epics/1", "", 200, "R2"},
		{"list page", "GET", "/projects/1/requirements?state=approved", "", 200, "R2"},
		{"archive", "POST", "/projects/1/archive", "", 303, ""},
		{"new epic in archived", "GET", "/projects/1/epics/new", "", 409, "read-only"},
		{"new requirement in archived", "POST", "/epics/1/requirements", "title=X", 409, "read-only"},
	})
	for _, path := range []string{"/projects/1", "/epics/1", "/requirements/1"} {
		body := projectRequest(a, http.MethodGet, path, "").Body.String()
		for _, hidden := range []string{"/edit", "/new", "Delete"} {
			if strings.Contains(body, hidden) {
				t.Errorf("%s: archived page still shows %q", path, hidden)
			}
		}
	}
	if _, err := a.store.ActiveProject(context.Background(), 1); !errors.Is(err, ErrProjectArchived) {
		t.Errorf("ActiveProject: err = %v, want ErrProjectArchived", err)
	}
}
