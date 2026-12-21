package main

import (
	"encoding/json"
	"errors"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

// Tests of the pure rules for test cases and steps (FR-09 to FR-13).
// Owner: Muhammed Umut Varol (220218040). No database needed.

func TestValidateTestCaseInput(t *testing.T) {
	tests := []struct {
		name    string
		in      TestCaseInput
		wantErr string // part of the error message; "" means valid
	}{
		{"valid", TestCaseInput{Title: "Login works", Description: "d", Preconditions: "p"}, ""},
		{"empty title", TestCaseInput{}, "title is required"},
		{"only spaces in title", TestCaseInput{Title: "   "}, "title is required"},
		{"201 character title", TestCaseInput{Title: strings.Repeat("a", 201)}, "at most 200"},
		{"200 character title", TestCaseInput{Title: strings.Repeat("a", 200)}, ""},
		{"5001 character description", TestCaseInput{Title: "t", Description: strings.Repeat("a", 5001)}, "description"},
		{"5000 character preconditions", TestCaseInput{Title: "t", Preconditions: strings.Repeat("a", 5000)}, ""},
		{"5001 character preconditions", TestCaseInput{Title: "t", Preconditions: strings.Repeat("a", 5001)}, "preconditions"},
		{"valid first steps", TestCaseInput{Title: "t", Steps: []StepInput{{Action: "a", ExpectedResult: "b"}}}, ""},
		{"second step is empty", TestCaseInput{Title: "t", Steps: []StepInput{{Action: "a", ExpectedResult: "b"}, {Action: "a"}}}, "step 2"},
		{"position is not allowed in first steps", TestCaseInput{Title: "t", Steps: []StepInput{{Action: "a", ExpectedResult: "b", Position: intPtr(1)}}}, "position"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := validateTestCaseInput(&tc.in)
			checkError(t, err, tc.wantErr)
		})
	}
}

func TestValidateTestCaseInputTrimsSpaces(t *testing.T) {
	in := TestCaseInput{Title: "  Login  ", Description: " d\n", Preconditions: "\tp "}
	if err := validateTestCaseInput(&in); err != nil {
		t.Fatal(err)
	}
	if in.Title != "Login" || in.Description != "d" || in.Preconditions != "p" {
		t.Errorf("fields were not trimmed: %+v", in)
	}
}

func TestValidateStepInput(t *testing.T) {
	tests := []struct {
		name    string
		in      StepInput
		wantErr string
	}{
		{"valid", StepInput{Action: "Click Login", ExpectedResult: "Dashboard opens"}, ""},
		{"empty action", StepInput{ExpectedResult: "x"}, "action is required"},
		{"only spaces in action", StepInput{Action: "  ", ExpectedResult: "x"}, "action is required"},
		{"empty expected result", StepInput{Action: "x"}, "expected_result is required"},
		{"2000 character action", StepInput{Action: strings.Repeat("a", 2000), ExpectedResult: "x"}, ""},
		{"2001 character action", StepInput{Action: strings.Repeat("a", 2001), ExpectedResult: "x"}, "at most 2000"},
		{"2001 character expected result", StepInput{Action: "x", ExpectedResult: strings.Repeat("a", 2001)}, "at most 2000"},
		{"2000 Turkish characters", StepInput{Action: strings.Repeat("ş", 2000), ExpectedResult: "x"}, ""},
		{"position 1", StepInput{Action: "x", ExpectedResult: "y", Position: intPtr(1)}, ""},
		{"position 0", StepInput{Action: "x", ExpectedResult: "y", Position: intPtr(0)}, "position"},
		{"negative position", StepInput{Action: "x", ExpectedResult: "y", Position: intPtr(-2)}, "position"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			checkError(t, validateStepInput(&tc.in), tc.wantErr)
		})
	}
}

func TestParseStepLines(t *testing.T) {
	tests := []struct {
		name    string
		text    string
		want    []StepInput
		wantErr string
	}{
		{"empty text", "", []StepInput{}, ""},
		{"one line", "Open page | Page opens", []StepInput{{Action: "Open page", ExpectedResult: "Page opens"}}, ""},
		{"blank lines are skipped", "\n a | b \n\n   \n c | d\n", []StepInput{{Action: "a", ExpectedResult: "b"}, {Action: "c", ExpectedResult: "d"}}, ""},
		{"extra spaces are trimmed", "   a   |   b   ", []StepInput{{Action: "a", ExpectedResult: "b"}}, ""},
		{"windows line ends", "a | b\r\nc | d\r\n", []StepInput{{Action: "a", ExpectedResult: "b"}, {Action: "c", ExpectedResult: "d"}}, ""},
		{"only the first bar splits", "a | b | c", []StepInput{{Action: "a", ExpectedResult: "b | c"}}, ""},
		{"missing bar", "a | b\nno separator here", nil, "line 2"},
		{"empty action", " | b", nil, "action is required"},
		{"empty expected result", "a |", nil, "expected_result is required"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseStepLines(tc.text)
			checkError(t, err, tc.wantErr)
			if tc.wantErr == "" && !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestMoveStep(t *testing.T) {
	tests := []struct {
		name    string
		ids     []int64
		stepID  int64
		dir     string
		want    []int64
		wantErr error
	}{
		{"middle step up", []int64{10, 20, 30}, 20, "up", []int64{20, 10, 30}, nil},
		{"middle step down", []int64{10, 20, 30}, 20, "down", []int64{10, 30, 20}, nil},
		{"last step up", []int64{10, 20, 30}, 30, "up", []int64{10, 30, 20}, nil},
		{"first step down", []int64{10, 20, 30}, 10, "down", []int64{20, 10, 30}, nil},
		{"first step up is refused", []int64{10, 20, 30}, 10, "up", nil, ErrStepAtEdge},
		{"last step down is refused", []int64{10, 20, 30}, 30, "down", nil, ErrStepAtEdge},
		{"only step up is refused", []int64{10}, 10, "up", nil, ErrStepAtEdge},
		{"step that is not in the list", []int64{10, 20}, 99, "up", nil, ErrNotFound},
		{"unknown direction", []int64{10, 20}, 10, "left", nil, inputError("dir must be \"up\" or \"down\"")},
		{"empty direction", []int64{10, 20}, 10, "", nil, inputError("dir must be \"up\" or \"down\"")},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			before := append([]int64(nil), tc.ids...)
			got, err := moveStep(tc.ids, tc.stepID, tc.dir)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("error = %v, want %v", err, tc.wantErr)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %v, want %v", got, tc.want)
			}
			if !reflect.DeepEqual(tc.ids, before) {
				t.Errorf("the input slice was changed: %v", tc.ids)
			}
		})
	}
}

func TestValidateStepOrder(t *testing.T) {
	current := []int64{5, 3, 4}
	tests := []struct {
		name     string
		proposed []int64
		wantErr  string
	}{
		{"same order", []int64{5, 3, 4}, ""},
		{"another permutation", []int64{4, 5, 3}, ""},
		{"reversed", []int64{4, 3, 5}, ""},
		{"missing id", []int64{5, 3}, "all 3 steps"},
		{"extra id", []int64{5, 3, 4, 9}, "step 9 does not belong"},
		{"repeated id", []int64{5, 3, 3}, "more than once"},
		{"id of another test case", []int64{5, 3, 99}, "step 99 does not belong"},
		{"empty list", []int64{}, "must not be empty"},
		{"nil list", nil, "must not be empty"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := validateStepOrder(current, tc.proposed)
			checkError(t, err, tc.wantErr)
			var bad inputError
			if tc.wantErr != "" && !errors.As(err, &bad) {
				t.Errorf("error %v should be an inputError (400)", err)
			}
		})
	}
}

func TestRenumber(t *testing.T) {
	tests := []struct {
		name string
		ids  []int64
		want map[int64]int
	}{
		{"empty", nil, map[int64]int{}},
		{"one", []int64{7}, map[int64]int{7: 1}},
		{"starts at 1 with no gaps", []int64{40, 10, 30, 20}, map[int64]int{40: 1, 10: 2, 30: 3, 20: 4}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := renumber(tc.ids); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestCopyTitle(t *testing.T) {
	long := strings.Repeat("ş", 200)
	tests := []struct {
		name, title string
		wantRunes   int
		wantPrefix  string
	}{
		{"short title", "Login", 13, "Copy of Login"},
		{"title of 200 characters is cut", long, 200, "Copy of ş"},
		{"copy of a copy", "Copy of Login", 21, "Copy of Copy of Login"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := copyTitle(tc.title)
			if n := len([]rune(got)); n != tc.wantRunes {
				t.Errorf("length = %d characters, want %d", n, tc.wantRunes)
			}
			if !strings.HasPrefix(got, tc.wantPrefix) {
				t.Errorf("got %q, want prefix %q", got, tc.wantPrefix)
			}
		})
	}
}

// --- helpers ---

func intPtr(n int) *int { return &n }

// checkError fails the test when err does not match want: "" means no error,
// anything else must be part of the error message.
func checkError(t *testing.T, err error, want string) {
	t.Helper()
	switch {
	case want == "" && err != nil:
		t.Fatalf("unexpected error: %v", err)
	case want != "" && err == nil:
		t.Fatalf("got no error, want one containing %q", want)
	case want != "" && !strings.Contains(err.Error(), want):
		t.Fatalf("error %q does not contain %q", err, want)
	}
}

// --- handler tests below need TEST_DATABASE_URL ---

// tcStart creates the data the handler tests use, through the API:
//
//	project 1 "P" with epic 1 and requirements 1 and 2
//	project 2 "Other" with epic 2 and requirement 3
//	archived project 3 "Old" with epic 3 and requirement 4
func tcStart(t *testing.T) *App {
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
		{"old project", "POST", "/api/projects", `{"name":"Old"}`, 201, ""},
		{"old epic", "POST", "/api/projects/3/epics", `{"title":"E"}`, 201, ""},
		{"requirement 4", "POST", "/api/epics/3/requirements", `{"title":"R4"}`, 201, ""},
	})
	return a
}

func TestTestCaseAPI(t *testing.T) {
	a := tcStart(t)
	runSteps(t, a, []apiStep{
		{"create with steps", "POST", "/api/requirements/1/testcases",
			`{"title":"Login","description":"d","preconditions":"p","steps":[{"action":"open","expected_result":"page"},{"action":"submit","expected_result":"home"}]}`,
			201, `"position":2`},
		{"status is not_run", "GET", "/api/testcases/1", "", 200, `"status":"not_run"`},
		{"steps come in order", "GET", "/api/testcases/1/steps", "", 200, `"action":"open"`},
		{"create without steps", "POST", "/api/requirements/1/testcases", `{"title":"Empty"}`, 201, `"steps":[]`},
		{"empty title", "POST", "/api/requirements/1/testcases", `{"title":" "}`, 400, "title is required"},
		{"step without action", "POST", "/api/requirements/1/testcases", `{"title":"x","steps":[{"expected_result":"r"}]}`, 400, "step 1"},
		{"requirement_id in body", "POST", "/api/requirements/1/testcases", `{"title":"x","requirement_id":2}`, 400, "requirement_id"},
		{"unknown field", "POST", "/api/requirements/1/testcases", `{"title":"x","colour":"red"}`, 400, "invalid JSON"},
		{"missing requirement", "POST", "/api/requirements/99/testcases", `{"title":"x"}`, 404, "not found"},
		{"missing test case", "GET", "/api/testcases/99", "", 404, "not found"},
		{"bad id", "GET", "/api/testcases/abc", "", 400, "invalid id"},
		{"deprecated requirement still accepts tests", "PUT", "/api/requirements/2", `{"title":"R2","priority":"low","state":"deprecated"}`, 200, ""},
		{"create under deprecated", "POST", "/api/requirements/2/testcases", `{"title":"Late"}`, 201, ""},

		{"update", "PUT", "/api/testcases/1", `{"title":"Login v2","description":"","preconditions":"p"}`, 200, `"title":"Login v2"`},
		{"update keeps the steps", "GET", "/api/testcases/1", "", 200, `"action":"submit"`},
		{"update with empty title", "PUT", "/api/testcases/1", `{"title":""}`, 400, "title is required"},
		{"update with steps", "PUT", "/api/testcases/1", `{"title":"x","steps":[]}`, 400, "steps cannot be changed"},
		{"move to a requirement of the project", "PUT", "/api/testcases/1", `{"title":"Login v2","requirement_id":2}`, 200, `"requirement_id":2`},
		{"move to another project", "PUT", "/api/testcases/1", `{"title":"Login v2","requirement_id":3}`, 400, "same project"},
		{"move to a missing requirement", "PUT", "/api/testcases/1", `{"title":"Login v2","requirement_id":99}`, 400, "same project"},
		{"update a missing test case", "PUT", "/api/testcases/99", `{"title":"x"}`, 404, "not found"},
	})
}

func TestStepAPI(t *testing.T) {
	a := tcStart(t)
	runSteps(t, a, []apiStep{
		{"test case", "POST", "/api/requirements/1/testcases", `{"title":"T"}`, 201, ""},
		{"first step", "POST", "/api/testcases/1/steps", `{"action":"a","expected_result":"r"}`, 201, `"position":1`},
		{"second step", "POST", "/api/testcases/1/steps", `{"action":"b","expected_result":"r"}`, 201, `"position":2`},
		{"insert at the start", "POST", "/api/testcases/1/steps", `{"action":"c","expected_result":"r","position":1}`, 201, `"position":1`},
		{"position too large", "POST", "/api/testcases/1/steps", `{"action":"d","expected_result":"r","position":9}`, 400, "between 1 and 4"},
		{"position zero", "POST", "/api/testcases/1/steps", `{"action":"d","expected_result":"r","position":0}`, 400, "position"},
		{"empty expected result", "POST", "/api/testcases/1/steps", `{"action":"d","expected_result":""}`, 400, "expected_result is required"},
		{"steps of a missing test case", "POST", "/api/testcases/99/steps", `{"action":"d","expected_result":"r"}`, 404, "not found"},
		{"list", "GET", "/api/testcases/1/steps", "", 200, `"action":"c"`},
		{"list of a missing test case", "GET", "/api/testcases/99/steps", "", 404, "not found"},

		{"edit a step", "PUT", "/api/steps/2", `{"action":"a2","expected_result":"r2"}`, 200, `"action":"a2"`},
		{"edit with a position", "PUT", "/api/steps/2", `{"action":"a","expected_result":"r","position":1}`, 400, "position cannot be changed"},
		{"edit with empty action", "PUT", "/api/steps/2", `{"action":"","expected_result":"r"}`, 400, "action is required"},
		{"edit a missing step", "PUT", "/api/steps/99", `{"action":"a","expected_result":"r"}`, 404, "not found"},

		// Steps now: c (id 3, position 1), a (id 1, position 2), a2 (id 2, position 3).
		{"delete", "DELETE", "/api/steps/3", "", 204, ""},
		{"delete again", "DELETE", "/api/steps/3", "", 404, "not found"},
	})

	// After the delete the steps must be numbered 1, 2 again.
	var steps []TestStep
	decodeBody(t, projectRequest(a, "GET", "/api/testcases/1/steps", "").Body.Bytes(), &steps)
	if len(steps) != 2 || steps[0].Position != 1 || steps[1].Position != 2 {
		t.Fatalf("positions after delete: %+v", steps)
	}
	first, second := steps[0].ID, steps[1].ID

	order := func(ids string) (int, string) {
		rec := projectRequest(a, "PUT", "/api/testcases/1/steps/order", `{"step_ids":`+ids+`}`)
		return rec.Code, rec.Body.String()
	}
	for _, bad := range []string{"[]", "[" + itoa(first) + "]", "[" + itoa(first) + "," + itoa(first) + "]",
		"[" + itoa(first) + "," + itoa(second) + ",99]", "[" + itoa(first) + ",99]"} {
		if code, body := order(bad); code != 400 {
			t.Errorf("order %s: status %d, want 400 (%s)", bad, code, body)
		}
	}
	code, body := order("[" + itoa(second) + "," + itoa(first) + "]")
	if code != 200 || !strings.Contains(body, `"id":`+itoa(second)+`,"test_case_id":1,"position":1`) {
		t.Fatalf("reverse order: %d %s", code, body)
	}
	runSteps(t, a, []apiStep{
		{"order of a missing test case", "PUT", "/api/testcases/99/steps/order", `{"step_ids":[1]}`, 404, "not found"},
		{"order with a wrong field", "PUT", "/api/testcases/1/steps/order", `{"ids":[1]}`, 400, "invalid JSON"},
	})
}

func TestCopyAPI(t *testing.T) {
	a := tcStart(t)
	runSteps(t, a, []apiStep{
		{"original", "POST", "/api/requirements/1/testcases", `{"title":"Login","steps":[{"action":"a","expected_result":"r"},{"action":"b","expected_result":"s"}]}`, 201, ""},
		{"copy without a body", "POST", "/api/testcases/1/copy", "", 201, `"title":"Copy of Login"`},
		{"copy knows its origin", "GET", "/api/testcases/2", "", 200, `"copied_from_id":1`},
		{"copy has the steps", "GET", "/api/testcases/2/steps", "", 200, `"action":"b"`},
		{"copy to another requirement", "POST", "/api/testcases/1/copy", `{"requirement_id":2}`, 201, `"requirement_id":2`},
		{"copy to another project", "POST", "/api/testcases/1/copy", `{"requirement_id":3}`, 400, "same project"},
		{"copy of a missing test case", "POST", "/api/testcases/99/copy", `{}`, 404, "not found"},
		{"copy with an unknown field", "POST", "/api/testcases/1/copy", `{"title":"x"}`, 400, "invalid JSON"},
	})
}

func TestArchivedProjectAPI(t *testing.T) {
	a := tcStart(t)
	runSteps(t, a, []apiStep{
		{"test case", "POST", "/api/requirements/4/testcases", `{"title":"T","steps":[{"action":"a","expected_result":"r"},{"action":"b","expected_result":"r"}]}`, 201, ""},
		{"archive", "POST", "/api/projects/3/archive", "", 200, ""},
		{"create", "POST", "/api/requirements/4/testcases", `{"title":"x"}`, 409, "read-only"},
		{"update", "PUT", "/api/testcases/1", `{"title":"x"}`, 409, "read-only"},
		{"add step", "POST", "/api/testcases/1/steps", `{"action":"a","expected_result":"r"}`, 409, "read-only"},
		{"edit step", "PUT", "/api/steps/1", `{"action":"a","expected_result":"r"}`, 409, "read-only"},
		{"delete step", "DELETE", "/api/steps/1", "", 409, "read-only"},
		{"order", "PUT", "/api/testcases/1/steps/order", `{"step_ids":[2,1]}`, 409, "read-only"},
		{"copy", "POST", "/api/testcases/1/copy", "", 409, "read-only"},
		{"reading still works", "GET", "/api/testcases/1", "", 200, `"title":"T"`},
		{"unarchive", "POST", "/api/projects/3/unarchive", "", 200, ""},
		{"writing works again", "POST", "/api/testcases/1/steps", `{"action":"c","expected_result":"r"}`, 201, ""},
	})
}

func TestTestCaseScreens(t *testing.T) {
	a := tcStart(t)
	form := func(path, body string) (int, string, string) {
		rec := projectRequest(a, "POST", path, body)
		return rec.Code, rec.Header().Get("Location"), rec.Body.String()
	}
	get := func(path string) (int, string) {
		rec := projectRequest(a, "GET", path, "")
		return rec.Code, rec.Body.String()
	}
	mustContain := func(name, body string, parts ...string) {
		t.Helper()
		for _, p := range parts {
			if !strings.Contains(body, p) {
				t.Errorf("%s: page does not contain %q", name, p)
			}
		}
	}

	if code, body := get("/requirements/1/testcases/new"); code != 200 {
		t.Fatalf("new form: %d", code)
	} else {
		mustContain("new form", body, "New test case", "action | expected result", `href="/requirements/1"`)
	}
	if code, _ := get("/requirements/99/testcases/new"); code != 404 {
		t.Errorf("new form of a missing requirement: %d, want 404", code)
	}

	// Create with first steps: redirect (303) to the new page.
	code, loc, _ := form("/requirements/1/testcases", "title=Login&description=d&preconditions=p&steps=open+%7C+page%0A%0Asubmit+%7C+home")
	if code != 303 || loc != "/testcases/1" {
		t.Fatalf("create: %d %q, want 303 /testcases/1", code, loc)
	}
	// A mistake shows the form again with the typed values.
	code, _, body := form("/requirements/1/testcases", "title=&description=keep+me&steps=no+bar")
	if code != 400 || !strings.Contains(body, "keep me") || !strings.Contains(body, "no bar") {
		t.Errorf("create with errors: %d, typed values must stay in the form", code)
	}
	if code, _, body := form("/requirements/1/testcases", "title=ok&steps=no+bar"); code != 400 || !strings.Contains(body, "line 1") {
		t.Errorf("a step line without a bar: %d, want 400 naming the line", code)
	}

	code, body = get("/testcases/1")
	if code != 200 {
		t.Fatalf("detail: %d", code)
	}
	mustContain("detail", body, "Login", "Not run", "open", "home", "Run this test", `action="/testcases/1/runs"`,
		`href="/testcases/1/runs"`, "Run history", `href="/requirements/1"`, "Copy", "Edit",
		`/steps/1/move?dir=down`, `/steps/2/move?dir=up`)
	if strings.Contains(body, `/steps/1/move?dir=up`) || strings.Contains(body, `/steps/2/move?dir=down`) {
		t.Error("the first step must not have Up and the last step must not have Down")
	}
	if code, _ := get("/testcases/99"); code != 404 {
		t.Errorf("missing test case: %d, want 404", code)
	}

	// Add, edit, move, delete.
	if code, loc, _ := form("/testcases/1/steps", "action=third&expected_result=done"); code != 303 || loc != "/testcases/1" {
		t.Errorf("add step: %d %q", code, loc)
	}
	if code, _, body := form("/testcases/1/steps", "action=&expected_result=x&position=abc"); code != 400 || !strings.Contains(body, "position must be a number") {
		t.Errorf("add step with a bad position: %d", code)
	}
	if code, _, body := form("/testcases/1/steps", "action=typed&expected_result=x&position=9"); code != 400 || !strings.Contains(body, "typed") || !strings.Contains(body, "between 1 and 4") {
		t.Errorf("add step too far: %d, want 400 with the input kept", code)
	}
	if code, _ := get("/steps/1/edit"); code != 200 {
		t.Errorf("step edit form: %d", code)
	}
	if code, loc, _ := form("/steps/1/edit", "action=open+it&expected_result=page+opens"); code != 303 || loc != "/testcases/1" {
		t.Errorf("edit step: %d %q", code, loc)
	}
	if code, _, _ := form("/steps/1/edit", "action=&expected_result=x"); code != 400 {
		t.Errorf("edit step with empty action: %d, want 400", code)
	}
	if code, loc, _ := form("/steps/2/move?dir=up", ""); code != 303 || loc != "/testcases/1" {
		t.Errorf("move up: %d %q", code, loc)
	}
	if code, _, _ := form("/steps/2/move?dir=up", ""); code != 409 {
		t.Errorf("move the first step up: %d, want 409", code)
	}
	if code, _, _ := form("/steps/2/move?dir=sideways", ""); code != 400 {
		t.Errorf("move in a bad direction: %d, want 400", code)
	}
	if code, _, _ := form("/steps/99/move?dir=up", ""); code != 404 {
		t.Errorf("move a missing step: %d, want 404", code)
	}
	if code, loc, _ := form("/steps/3/delete", ""); code != 303 || loc != "/testcases/1" {
		t.Errorf("delete step: %d %q", code, loc)
	}
	if code, _, _ := form("/steps/3/delete", ""); code != 404 {
		t.Errorf("delete again: %d, want 404", code)
	}

	// Edit the test case, including a move to another requirement.
	if code, body := get("/testcases/1/edit"); code != 200 {
		t.Errorf("edit form: %d", code)
	} else {
		mustContain("edit form", body, `value="Login"`, "E: R1", "E: R2")
		if strings.Contains(body, "E: R3") {
			t.Error("the move list must only hold requirements of the same project")
		}
	}
	if code, loc, _ := form("/testcases/1/edit", "title=Login+2&description=&preconditions=&requirement_id=2"); code != 303 || loc != "/testcases/1" {
		t.Errorf("edit: %d %q", code, loc)
	}
	if code, _, body := form("/testcases/1/edit", "title=x&requirement_id=3"); code != 400 || !strings.Contains(body, "same project") {
		t.Errorf("edit to another project: %d, want 400", code)
	}
	if code, _, _ := form("/testcases/1/edit", "title=&requirement_id=2"); code != 400 {
		t.Errorf("edit with empty title: %d, want 400", code)
	}

	// Copy: the form, then the copy opens.
	if code, body := get("/testcases/1/copy"); code != 200 || !strings.Contains(body, "Copy into requirement") {
		t.Errorf("copy form: %d", code)
	}
	if code, loc, _ := form("/testcases/1/copy", "requirement_id=1"); code != 303 || loc != "/testcases/2" {
		t.Errorf("copy: %d %q, want 303 /testcases/2", code, loc)
	}
	if code, _, body := form("/testcases/1/copy", "requirement_id=3"); code != 400 || !strings.Contains(body, "same project") {
		t.Errorf("copy to another project: %d, want 400", code)
	}
	if _, body := get("/testcases/2"); !strings.Contains(body, `Copied from <a href="/testcases/1">#1</a>`) {
		t.Error("the copy must link to its origin")
	}

	// A test case without steps cannot be run from the screen.
	form("/requirements/1/testcases", "title=Empty")
	if _, body := get("/testcases/3"); !strings.Contains(body, "Add at least one step first") || strings.Contains(body, `action="/testcases/3/runs"`) {
		t.Error("the run button must be disabled when there are no steps")
	}

	// A deprecated requirement shows a warning but accepts the test case.
	projectRequest(a, "PUT", "/api/requirements/2", `{"title":"R2","priority":"low","state":"deprecated"}`)
	if code, body := get("/requirements/2/testcases/new"); code != 200 || !strings.Contains(body, "deprecated") {
		t.Errorf("deprecated warning: %d", code)
	}
}

func TestTestCaseScreensOfAnArchivedProject(t *testing.T) {
	a := tcStart(t)
	runSteps(t, a, []apiStep{
		{"test case", "POST", "/api/requirements/4/testcases", `{"title":"T","steps":[{"action":"a","expected_result":"r"}]}`, 201, ""},
		{"archive", "POST", "/api/projects/3/archive", "", 200, ""},
		{"new form", "GET", "/requirements/4/testcases/new", "", 409, "read-only"},
		{"create", "POST", "/requirements/4/testcases", "title=x", 409, "read-only"},
		{"edit form", "GET", "/testcases/1/edit", "", 409, "read-only"},
		{"edit", "POST", "/testcases/1/edit", "title=x&requirement_id=4", 409, "read-only"},
		{"add step", "POST", "/testcases/1/steps", "action=a&expected_result=b", 409, "read-only"},
		{"step edit form", "GET", "/steps/1/edit", "", 409, "read-only"},
		{"delete step", "POST", "/steps/1/delete", "", 409, "read-only"},
		{"move step", "POST", "/steps/1/move?dir=down", "", 409, "read-only"},
		{"copy form", "GET", "/testcases/1/copy", "", 409, "read-only"},
		{"copy", "POST", "/testcases/1/copy", "requirement_id=4", 409, "read-only"},
		{"detail still opens", "GET", "/testcases/1", "", 200, "This project is archived and read-only."},
	})
	body := projectRequest(a, "GET", "/testcases/1", "").Body.String()
	for _, hidden := range []string{"/edit", "/copy", "Run this test", "New step", "Delete"} {
		if strings.Contains(body, hidden) {
			t.Errorf("an archived project must not show %q", hidden)
		}
	}
	if !strings.Contains(body, "Run history") {
		t.Error("run history stays visible in an archived project")
	}
}

// --- small helpers for the handler tests ---

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

// decodeBody reads JSON from an answer and fails the test when it is invalid.
func decodeBody(t *testing.T, body []byte, v any) {
	t.Helper()
	if err := json.Unmarshal(body, v); err != nil {
		t.Fatalf("bad JSON %q: %v", body, err)
	}
}
