package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"
)

func TestValidateProjectInput(t *testing.T) {
	tests := []struct {
		name        string
		projectName string
		description string
		wantErr     bool
	}{
		{"valid", "Sprint Tracker", "A demo project", false},
		{"empty name", "", "", true},
		{"only spaces", "   ", "", true},
		{"200 characters", strings.Repeat("a", 200), "", false},
		{"201 characters", strings.Repeat("a", 201), "", true},
		{"200 Turkish characters", strings.Repeat("ş", 200), "", false},
		{"5000 character description", "ok", strings.Repeat("a", 5000), false},
		{"5001 character description", "ok", strings.Repeat("a", 5001), true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			in := ProjectInput{Name: tc.projectName, Description: tc.description}
			err := validateProjectInput(&in)
			if (err != nil) != tc.wantErr {
				t.Fatalf("got error %v, want error: %v", err, tc.wantErr)
			}
		})
	}
}

func TestValidateProjectInputTrimsSpaces(t *testing.T) {
	in := ProjectInput{Name: "  Tracker  ", Description: " text\n"}
	if err := validateProjectInput(&in); err != nil {
		t.Fatal(err)
	}
	if in.Name != "Tracker" || in.Description != "text" {
		t.Errorf("fields were not trimmed: %+v", in)
	}
}

func TestValidatePriority(t *testing.T) {
	tests := []struct {
		value   Priority
		wantErr bool
	}{
		{"high", false},
		{"medium", false},
		{"low", false},
		{"urgent", true},
		{"High", true},
		{"", true},
	}
	for _, tc := range tests {
		t.Run(string(tc.value), func(t *testing.T) {
			if err := validatePriority(tc.value); (err != nil) != tc.wantErr {
				t.Errorf("got error %v, want error: %v", err, tc.wantErr)
			}
		})
	}
}

func TestValidateRequirementState(t *testing.T) {
	tests := []struct {
		value   RequirementState
		wantErr bool
	}{
		{"draft", false},
		{"approved", false},
		{"deprecated", false},
		{"verified", true}, // a derived status is not a writing state
		{"", true},
	}
	for _, tc := range tests {
		t.Run(string(tc.value), func(t *testing.T) {
			if err := validateRequirementState(tc.value); (err != nil) != tc.wantErr {
				t.Errorf("got error %v, want error: %v", err, tc.wantErr)
			}
		})
	}
}

func TestValidateEpicInput(t *testing.T) {
	tests := []struct {
		name    string
		in      EpicInput
		wantErr bool
	}{
		{"valid", EpicInput{Title: "Login", Priority: "high"}, false},
		{"empty title", EpicInput{Title: " ", Priority: "high"}, true},
		{"bad priority", EpicInput{Title: "Login", Priority: "urgent"}, true},
		{"missing priority", EpicInput{Title: "Login"}, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if err := validateEpicInput(&tc.in); (err != nil) != tc.wantErr {
				t.Errorf("got error %v, want error: %v", err, tc.wantErr)
			}
		})
	}
}

func TestValidateRequirementInput(t *testing.T) {
	tests := []struct {
		name    string
		in      RequirementInput
		wantErr bool
	}{
		{"valid", RequirementInput{Title: "Sign in", Priority: "low", State: "approved"}, false},
		{"empty title", RequirementInput{Priority: "low", State: "draft"}, true},
		{"bad priority", RequirementInput{Title: "Sign in", Priority: "x", State: "draft"}, true},
		{"bad state", RequirementInput{Title: "Sign in", Priority: "low", State: "x"}, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if err := validateRequirementInput(&tc.in); (err != nil) != tc.wantErr {
				t.Errorf("got error %v, want error: %v", err, tc.wantErr)
			}
		})
	}
}

func TestSetDefaults(t *testing.T) {
	epic := EpicInput{}
	epic.setDefaults()
	if epic.Priority != "medium" {
		t.Errorf("epic priority = %q, want medium", epic.Priority)
	}

	requirement := RequirementInput{}
	requirement.setDefaults()
	if requirement.Priority != "medium" || requirement.State != "draft" {
		t.Errorf("wrong requirement defaults: %+v", requirement)
	}

	chosen := RequirementInput{Priority: "high", State: "approved"}
	chosen.setDefaults()
	if chosen.Priority != "high" || chosen.State != "approved" {
		t.Errorf("defaults replaced the chosen values: %+v", chosen)
	}
}

func TestParseCriteriaLines(t *testing.T) {
	tests := []struct {
		name string
		text string
		want []string
	}{
		{"empty", "", []string{}},
		{"only blank lines", "\n  \n\t\n", []string{}},
		{"keeps order", "first\nsecond\nthird", []string{"first", "second", "third"}},
		{"skips blank lines", "first\n\n\nsecond\n", []string{"first", "second"}},
		{"trims spaces", "  first  \n\tsecond", []string{"first", "second"}},
		{"browser line endings", "first\r\nsecond\r\n", []string{"first", "second"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := parseCriteriaLines(tc.text); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestCleanCriteriaKeepsOneLinePerItem(t *testing.T) {
	got := cleanCriteria([]string{"first\npart", " ", "second"})
	want := []string{"first part", "second"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestParseRequirementFilter(t *testing.T) {
	tests := []struct {
		name    string
		query   string
		want    RequirementFilter
		wantErr bool
	}{
		{"no filter", "", RequirementFilter{}, false},
		{"blank values mean all", "epic=&state=&priority=&test_status=", RequirementFilter{}, false},
		{"one filter", "priority=high", RequirementFilter{Priority: "high"}, false},
		{"html epic name", "epic=7", RequirementFilter{EpicID: 7}, false},
		{"api epic name", "epic_id=7", RequirementFilter{EpicID: 7}, false},
		{
			"all together",
			"epic=7&state=approved&priority=low&test_status=failed",
			RequirementFilter{EpicID: 7, State: "approved", Priority: "low", TestStatus: "failed"},
			false,
		},
		{"bad priority", "priority=urgent", RequirementFilter{}, true},
		{"bad state", "state=done", RequirementFilter{}, true},
		{"bad test status", "test_status=passed", RequirementFilter{}, true},
		{"epic is not a number", "epic=abc", RequirementFilter{}, true},
		{"epic is zero", "epic=0", RequirementFilter{}, true},
		{"valid part is kept", "state=draft&priority=urgent", RequirementFilter{State: "draft"}, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			query, err := url.ParseQuery(tc.query)
			if err != nil {
				t.Fatal(err)
			}
			got, err := parseRequirementFilter(query)
			if (err != nil) != tc.wantErr {
				t.Fatalf("got error %v, want error: %v", err, tc.wantErr)
			}
			if got != tc.want {
				t.Errorf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestRequirementWhere(t *testing.T) {
	tests := []struct {
		name     string
		filter   RequirementFilter
		wantSQL  string
		wantArgs []any
	}{
		{"project only", RequirementFilter{}, "e.project_id = $1", []any{int64(3)}},
		{
			"numbers follow the used filters",
			RequirementFilter{Priority: "high"},
			"e.project_id = $1 AND r.priority = $2",
			[]any{int64(3), "high"},
		},
		{
			"all stored filters",
			RequirementFilter{EpicID: 7, State: "draft", Priority: "low", TestStatus: "failed"},
			"e.project_id = $1 AND r.epic_id = $2 AND r.status = $3 AND r.priority = $4",
			[]any{int64(3), int64(7), "draft", "low"},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			sql, args := requirementWhere(3, tc.filter)
			if sql != tc.wantSQL {
				t.Errorf("sql = %q, want %q", sql, tc.wantSQL)
			}
			if !reflect.DeepEqual(args, tc.wantArgs) {
				t.Errorf("args = %v, want %v", args, tc.wantArgs)
			}
		})
	}
}

// --- handler tests below need TEST_DATABASE_URL ---

// projectRequest sends one request through the real router. A body that starts
// with "{" is JSON; any other body is an HTML form.
func projectRequest(a *App, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if strings.HasPrefix(body, "{") {
		req.Header.Set("Content-Type", "application/json")
	} else {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	rec := httptest.NewRecorder()
	a.Routes().ServeHTTP(rec, req)
	return rec
}

func TestProjectAPI(t *testing.T) {
	a := newTestAppWithStore(t)
	// The steps run in order: each one depends on the ones before it.
	steps := []struct {
		name, method, path, body string
		wantStatus               int
		wantBody                 string
	}{
		{"empty list", "GET", "/api/projects", "", 200, "[]"},
		{"create", "POST", "/api/projects", `{"name":" Tracker ","description":"d"}`, 201, `"name":"Tracker"`},
		{"empty name", "POST", "/api/projects", `{"name":"  "}`, 400, "name is required"},
		{"unknown field", "POST", "/api/projects", `{"name":"X","owner":"Y"}`, 400, "error"},
		{"same name", "POST", "/api/projects", `{"name":"tracker"}`, 409, "already exists"},
		{"get", "GET", "/api/projects/1", "", 200, `"archived":false`},
		{"missing id", "GET", "/api/projects/999", "", 404, "not found"},
		{"bad id", "GET", "/api/projects/abc", "", 400, "invalid id"},
		{"update", "PUT", "/api/projects/1", `{"name":"Renamed"}`, 200, `"name":"Renamed"`},
		{"update missing", "PUT", "/api/projects/999", `{"name":"X"}`, 404, "not found"},
		{"archive", "POST", "/api/projects/1/archive", "", 200, `"archived":true`},
		{"update archived", "PUT", "/api/projects/1", `{"name":"X"}`, 409, "read-only"},
		{"archived is hidden", "GET", "/api/projects", "", 200, "[]"},
		{"archived is shown", "GET", "/api/projects?archived=1", "", 200, "Renamed"},
		{"unarchive", "POST", "/api/projects/1/unarchive", "", 200, `"archived":false`},
		{"archive missing", "POST", "/api/projects/999/archive", "", 404, "not found"},
	}
	for _, tc := range steps {
		rec := projectRequest(a, tc.method, tc.path, tc.body)
		if rec.Code != tc.wantStatus || !strings.Contains(rec.Body.String(), tc.wantBody) {
			t.Fatalf("%s: got %d %s, want %d with %q", tc.name, rec.Code, rec.Body, tc.wantStatus, tc.wantBody)
		}
		if !json.Valid(rec.Body.Bytes()) {
			t.Fatalf("%s: body is not JSON: %s", tc.name, rec.Body)
		}
	}
}

func TestProjectScreens(t *testing.T) {
	a := newTestAppWithStore(t)

	rec := projectRequest(a, "POST", "/projects", "name=Tracker&description=Demo")
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/projects/1" {
		t.Fatalf("create: %d, location %q", rec.Code, rec.Header().Get("Location"))
	}

	steps := []struct {
		name, method, path, body string
		wantStatus               int
		wantBody                 string
	}{
		{"list", "GET", "/projects", "", 200, "Tracker"},
		{"new form", "GET", "/projects/new", "", 200, "Create project"},
		{"detail", "GET", "/projects/1", "", 200, "/projects/1/edit"},
		{"edit form is filled", "GET", "/projects/1/edit", "", 200, `value="Tracker"`},
		{"empty name keeps the description", "POST", "/projects", "name=&description=keep+me", 400, "keep me"},
		{"same name", "POST", "/projects", "name=TRACKER", 409, "already exists"},
		{"html is escaped", "POST", "/projects", "name=&description=<script>", 400, "&lt;script&gt;"},
		{"missing project", "GET", "/projects/999", "", 404, "Not found"},
		{"edit", "POST", "/projects/1/edit", "name=Renamed", 303, ""},
		{"archive", "POST", "/projects/1/archive", "", 303, ""},
		{"archived detail", "GET", "/projects/1", "", 200, "archived and read-only"},
		{"archived edit form", "GET", "/projects/1/edit", "", 409, "read-only"},
		{"archived edit", "POST", "/projects/1/edit", "name=X", 409, "read-only"},
		{"archived list", "GET", "/projects?archived=1", "", 200, "Archived</span>"},
	}
	for _, tc := range steps {
		rec := projectRequest(a, tc.method, tc.path, tc.body)
		if rec.Code != tc.wantStatus || !strings.Contains(rec.Body.String(), tc.wantBody) {
			t.Fatalf("%s: got %d, want %d with %q\n%s", tc.name, rec.Code, tc.wantStatus, tc.wantBody, rec.Body)
		}
	}

	if body := projectRequest(a, "GET", "/projects/1", "").Body.String(); strings.Contains(body, "/projects/1/edit") {
		t.Error("an archived project must not show the edit button")
	}
}
