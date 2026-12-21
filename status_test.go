package main

import (
	"context"
	"errors"
	"testing"
)

// Tests of the derived status rules (FR-20, FR-21). Owner: Murat.

func TestDeriveTestStatus(t *testing.T) {
	const pass, fail = StepPass, StepFail
	tests := []struct {
		name      string
		stepCount int
		results   []StepStatus
		want      TestStatus
	}{
		{"all three steps passed", 3, []StepStatus{pass, pass, pass}, TestPassed},
		{"one failed step fails the test", 3, []StepStatus{pass, fail, pass}, TestFailed},
		{"one failed step fails the test even if others are not run", 3, []StepStatus{fail}, TestFailed},
		{"every step failed", 2, []StepStatus{fail, fail}, TestFailed},
		{"a half finished run is not run", 3, []StepStatus{pass, pass}, TestNotRun},
		{"no results yet", 3, nil, TestNotRun},
		{"a test case without steps never passes", 0, nil, TestNotRun},
		{"the only step passed", 1, []StepStatus{pass}, TestPassed},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := DeriveTestStatus(tc.stepCount, tc.results); got != tc.want {
				t.Errorf("got %s, want %s", got, tc.want)
			}
		})
	}
}

func TestDeriveRequirementStatus(t *testing.T) {
	tests := []struct {
		name  string
		tests []TestStatus
		want  RequirementStatus
	}{
		{"no test cases", nil, ReqWaitingForTests},
		{"the only test passed", []TestStatus{TestPassed}, ReqVerified},
		{"all tests passed", []TestStatus{TestPassed, TestPassed}, ReqVerified},
		{"one failed test fails the requirement", []TestStatus{TestPassed, TestFailed}, ReqFailed},
		{"a test that was not run keeps it waiting", []TestStatus{TestPassed, TestNotRun}, ReqWaitingForTests},
		{"failed wins over not run", []TestStatus{TestFailed, TestNotRun}, ReqFailed},
		{"failed wins in any order", []TestStatus{TestNotRun, TestFailed}, ReqFailed},
		{"nothing was run", []TestStatus{TestNotRun}, ReqWaitingForTests},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := DeriveRequirementStatus(tc.tests); got != tc.want {
				t.Errorf("got %s, want %s", got, tc.want)
			}
		})
	}
}

func TestSummarizeBoard(t *testing.T) {
	const v, f, w = ReqVerified, ReqFailed, ReqWaitingForTests
	tests := []struct {
		name string
		reqs []RequirementStatus
		want BoardSummary
	}{
		{"an empty sprint is 0 percent", nil, BoardSummary{}},
		{"mixed", []RequirementStatus{v, f, w, w}, BoardSummary{Total: 4, Verified: 1, Failed: 1, Waiting: 2, VerifiedPercent: 25}},
		{"all verified", []RequirementStatus{v, v}, BoardSummary{Total: 2, Verified: 2, VerifiedPercent: 100}},
		{"one of three is rounded down to 33", []RequirementStatus{v, w, f}, BoardSummary{Total: 3, Verified: 1, Failed: 1, Waiting: 1, VerifiedPercent: 33}},
		{"two of three is rounded down to 66", []RequirementStatus{v, v, f}, BoardSummary{Total: 3, Verified: 2, Failed: 1, VerifiedPercent: 66}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := SummarizeBoard(tc.reqs); got != tc.want {
				t.Errorf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}

// --- tests below need TEST_DATABASE_URL ---

// scenario is the data most database tests start from: one project with one
// requirement, two test cases with two steps each, and an active sprint that
// contains the requirement.
type scenario struct {
	s                                  *Store
	projectID, requirementID, sprintID int64
	testIDs                            [2]int64
	stepIDs                            [2][2]int64
}

// insertID runs an INSERT ... RETURNING id and returns the id.
func insertID(t *testing.T, s *Store, query string, args ...any) int64 {
	t.Helper()
	var id int64
	if err := s.db.QueryRow(query, args...).Scan(&id); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return id
}

// seedScenario inserts the scenario with plain SQL, so these tests do not
// depend on the handlers of the other parts.
func seedScenario(t *testing.T, s *Store) scenario {
	t.Helper()
	sc := scenario{s: s}
	sc.projectID = insertID(t, s, `INSERT INTO projects (name) VALUES ('Shop') RETURNING id`)
	epicID := insertID(t, s, `INSERT INTO epics (project_id, title) VALUES ($1, 'Checkout') RETURNING id`, sc.projectID)
	sc.requirementID = insertID(t, s, `INSERT INTO requirements (epic_id, title) VALUES ($1, 'Pay by card') RETURNING id`, epicID)
	for i, title := range []string{"Valid card", "Expired card"} {
		sc.testIDs[i] = insertID(t, s, `INSERT INTO test_cases (requirement_id, title) VALUES ($1, $2) RETURNING id`, sc.requirementID, title)
		for j, action := range []string{"open the page", "press pay"} {
			sc.stepIDs[i][j] = insertID(t, s,
				`INSERT INTO test_steps (test_case_id, position, action, expected_result) VALUES ($1, $2, $3, 'it works') RETURNING id`,
				sc.testIDs[i], j+1, action)
		}
	}
	sc.sprintID = insertID(t, s,
		`INSERT INTO sprints (project_id, name, start_date, end_date, status)
		 VALUES ($1, 'Sprint 1', '2026-12-21', '2027-01-03', 'active') RETURNING id`, sc.projectID)
	if _, err := s.db.Exec(`INSERT INTO sprint_requirements (sprint_id, requirement_id) VALUES ($1, $2)`, sc.sprintID, sc.requirementID); err != nil {
		t.Fatal(err)
	}
	return sc
}

// insertRun writes a run of test case number i with the given step results.
func (sc scenario) insertRun(t *testing.T, i int, results ...StepStatus) int64 {
	t.Helper()
	runID := insertID(t, sc.s, `INSERT INTO test_runs (test_case_id) VALUES ($1) RETURNING id`, sc.testIDs[i])
	for j, status := range results {
		insertID(t, sc.s,
			`INSERT INTO step_results (test_run_id, test_step_id, step_position, step_action, step_expected, status)
			 VALUES ($1, $2, $3, 'a', 'e', $4) RETURNING id`, runID, sc.stepIDs[i][j], j+1, status)
	}
	return runID
}

// wantTest checks the derived status of test case number i.
func (sc scenario) wantTest(t *testing.T, i int, want TestStatus) {
	t.Helper()
	got, err := sc.s.TestCaseStatus(context.Background(), sc.testIDs[i])
	if err != nil || got != want {
		t.Fatalf("test case status = %q, %v; want %s", got, err, want)
	}
}

// wantRequirement checks the derived status of the requirement.
func (sc scenario) wantRequirement(t *testing.T, want RequirementStatus) {
	t.Helper()
	got, err := sc.s.RequirementStatuses(context.Background(), []int64{sc.requirementID})
	if err != nil || got[sc.requirementID] != want {
		t.Fatalf("requirement status = %v, %v; want %s", got, err, want)
	}
}

func TestLatestRunDecides(t *testing.T) {
	sc := seedScenario(t, newTestStore(t))
	sc.wantTest(t, 0, TestNotRun) // never run
	sc.insertRun(t, 0, StepPass, StepPass)
	sc.wantTest(t, 0, TestPassed)
	sc.insertRun(t, 0) // a new run without results replaces the passed one
	sc.wantTest(t, 0, TestNotRun)
	sc.insertRun(t, 0, StepFail)
	sc.wantTest(t, 0, TestFailed)

	// started_at decides, not the id: this run has the highest id but is old.
	old := sc.insertRun(t, 0, StepPass, StepPass)
	if _, err := sc.s.db.Exec(`UPDATE test_runs SET started_at = now() - interval '1 day' WHERE id = $1`, old); err != nil {
		t.Fatal(err)
	}
	sc.wantTest(t, 0, TestFailed)

	if _, err := sc.s.TestCaseStatus(context.Background(), 999); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing test case: got %v, want ErrNotFound", err)
	}
}

func TestChangedStepsNeedANewRun(t *testing.T) {
	ctx := context.Background()
	addStep := func(t *testing.T, sc scenario) {
		t.Helper()
		if _, err := sc.s.AddStep(ctx, sc.testIDs[0], StepInput{Action: "new", ExpectedResult: "ok"}); err != nil {
			t.Fatal(err)
		}
	}
	deleteStep := func(t *testing.T, sc scenario, j int) {
		t.Helper()
		if _, err := sc.s.DeleteStep(ctx, sc.stepIDs[0][j]); err != nil {
			t.Fatal(err)
		}
	}
	t.Run("a step was added", func(t *testing.T) {
		sc := seedScenario(t, newTestStore(t))
		sc.insertRun(t, 0, StepPass, StepPass)
		addStep(t, sc)
		sc.wantTest(t, 0, TestNotRun)
	})
	t.Run("a passed step was replaced by a new one", func(t *testing.T) {
		// Two results and two steps, but the new step was never tried.
		sc := seedScenario(t, newTestStore(t))
		sc.insertRun(t, 0, StepPass, StepPass)
		deleteStep(t, sc, 1)
		sc.wantTest(t, 0, TestPassed) // every step that is left did pass
		addStep(t, sc)
		sc.wantTest(t, 0, TestNotRun)
	})
	t.Run("deleting the failed step does not make the test pass", func(t *testing.T) {
		sc := seedScenario(t, newTestStore(t))
		sc.insertRun(t, 0, StepPass, StepFail)
		deleteStep(t, sc, 1)
		sc.wantTest(t, 0, TestFailed)
	})
}

func TestRequirementStatuses(t *testing.T) {
	sc := seedScenario(t, newTestStore(t))
	ctx := context.Background()
	noTests := insertID(t, sc.s, `INSERT INTO requirements (epic_id, title) SELECT epic_id, 'No tests' FROM requirements LIMIT 1 RETURNING id`)
	sc.insertRun(t, 0, StepPass, StepPass)
	sc.insertRun(t, 1, StepPass, StepPass)

	got, err := sc.s.RequirementStatuses(ctx, []int64{sc.requirementID, noTests})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[sc.requirementID] != ReqVerified || got[noTests] != ReqWaitingForTests {
		t.Fatalf("statuses = %v", got)
	}
	if got, err := sc.s.RequirementStatuses(ctx, nil); err != nil || len(got) != 0 {
		t.Fatalf("no ids: got %v, %v", got, err)
	}
}
