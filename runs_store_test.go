package main

import (
	"context"
	"strings"
	"testing"
)

// Database tests of runs and the board. Owner: Murat.
// They need TEST_DATABASE_URL, except the pure ones at the top.

func TestValidateStepResult(t *testing.T) {
	tests := []struct {
		name, status, note string
		wantNote           string
		wantErr            string // part of the message; "" means valid
	}{
		{"pass without a note", "pass", "", "", ""},
		{"fail with a note", "fail", "  button is missing ", "button is missing", ""},
		{"unknown status", "maybe", "", "", "status must be one of pass, fail"},
		{"empty status", "", "", "", "status must be one of pass, fail"},
		{"2000 characters", "pass", strings.Repeat("ş", 2000), strings.Repeat("ş", 2000), ""},
		{"2001 characters", "pass", strings.Repeat("ş", 2001), "", "at most 2000"},
		{"a line break counts as one character", "pass", strings.Repeat("a", 1998) + "\r\nb", strings.Repeat("a", 1998) + "\nb", ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			in := StepResultInput{StepID: 1, Status: StepStatus(tc.status), Note: tc.note}
			err := validateStepResult(&in)
			checkError(t, err, tc.wantErr)
			if err == nil && in.Note != tc.wantNote {
				t.Errorf("note = %q, want %q", in.Note, tc.wantNote)
			}
		})
	}
}

func TestMergeRunSteps(t *testing.T) {
	stepID := int64(7)
	steps := []TestStep{{ID: 7, Position: 1, Action: "new text"}, {ID: 8, Position: 2, Action: "no result"}}
	results := []StepResult{
		{TestStepID: &stepID, StepPosition: 1, StepAction: "old text", Status: StepPass},
		{TestStepID: nil, StepPosition: 3, StepAction: "deleted", Status: StepFail},
	}
	got := mergeRunSteps(steps, results)
	if len(got) != 3 {
		t.Fatalf("got %d steps, want 3", len(got))
	}
	if got[0].Step.ID != 7 || got[0].Step.Action != "old text" || got[0].Result == nil {
		t.Errorf("a step with a result must show the copied text: %+v", got[0])
	}
	if got[1].Step.Action != "no result" || got[1].Result != nil {
		t.Errorf("a step without a result must show its own text: %+v", got[1])
	}
	if got[2].Step.ID != 0 || got[2].Step.Action != "deleted" || got[2].Result == nil {
		t.Errorf("the result of a deleted step must stay: %+v", got[2])
	}
}

// --- tests below need TEST_DATABASE_URL ---

// startRun starts a run of test case number i in the sprint of the scenario.
func (sc scenario) startRun(t *testing.T, i int) int64 {
	t.Helper()
	id, err := sc.s.StartRun(context.Background(), sc.testIDs[i], &sc.sprintID, "qa")
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// record saves the result of step j (0 or 1) of test case number i.
func (sc scenario) record(t *testing.T, runID int64, i, j int, status StepStatus, note string) {
	t.Helper()
	in := []StepResultInput{{StepID: sc.stepIDs[i][j], Status: status, Note: note}}
	if err := sc.s.SaveResults(context.Background(), runID, in); err != nil {
		t.Fatal(err)
	}
}

// wantBoard checks the numbers on the sprint board.
func (sc scenario) wantBoard(t *testing.T, want BoardSummary) Board {
	t.Helper()
	board, err := sc.s.SprintBoard(context.Background(), sc.sprintID)
	if err != nil {
		t.Fatal(err)
	}
	if board.Summary != want {
		t.Fatalf("board = %+v, want %+v", board.Summary, want)
	}
	return board
}

// TestDemoScenario is the story of the course demo from start to end.
func TestDemoScenario(t *testing.T) {
	sc := seedScenario(t, newTestStore(t))
	sc.wantBoard(t, BoardSummary{Total: 1, Waiting: 1})

	// The first test passes; the second one was not run yet.
	run1 := sc.startRun(t, 0)
	sc.record(t, run1, 0, 0, StepPass, "")
	sc.wantTest(t, 0, TestNotRun) // one of two steps
	sc.record(t, run1, 0, 1, StepPass, "")
	sc.wantTest(t, 0, TestPassed)
	sc.wantRequirement(t, ReqWaitingForTests)

	// One step of the second test fails: the board changes.
	run2 := sc.startRun(t, 1)
	sc.record(t, run2, 1, 0, StepPass, "")
	sc.record(t, run2, 1, 1, StepFail, "card was accepted")
	sc.wantRequirement(t, ReqFailed)
	board := sc.wantBoard(t, BoardSummary{Total: 1, Failed: 1})
	if len(board.Columns.Failed) != 1 || board.Columns.Failed[0].PassedTests != 1 || board.Columns.Failed[0].TotalTests != 2 {
		t.Fatalf("failed column = %+v", board.Columns.Failed)
	}

	// The bug is fixed and the second test is run again.
	run3 := sc.startRun(t, 1)
	sc.wantRequirement(t, ReqWaitingForTests) // the new run has no results yet
	sc.record(t, run3, 1, 0, StepPass, "")
	sc.record(t, run3, 1, 1, StepPass, "")
	sc.wantRequirement(t, ReqVerified)
	board = sc.wantBoard(t, BoardSummary{Total: 1, Verified: 1, VerifiedPercent: 100})

	// The history keeps all runs, newest first, each with its own result.
	if len(board.RecentRuns) != 3 || board.RecentRuns[0].ID != run3 {
		t.Fatalf("recent runs = %+v", board.RecentRuns)
	}
	runs, err := sc.s.RunsForTestCase(context.Background(), sc.testIDs[1])
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 2 || runs[0].ID != run3 || runs[0].Status != TestPassed || runs[1].Status != TestFailed ||
		runs[1].PassedSteps != 1 || runs[1].TotalSteps != 2 || runs[1].SprintName != "Sprint 1" || runs[1].ExecutedBy != "qa" {
		t.Fatalf("history = %+v", runs)
	}
}

func TestSaveResultsTwiceKeepsOneRow(t *testing.T) {
	sc := seedScenario(t, newTestStore(t))
	ctx := context.Background()
	runID := sc.startRun(t, 0)
	sc.record(t, runID, 0, 0, StepFail, "broken")
	if run, _ := sc.s.GetRun(ctx, runID); run.FinishedAt != nil {
		t.Fatal("a run with a step left must not be finished")
	}
	sc.record(t, runID, 0, 1, StepPass, "")
	first, err := sc.s.GetRun(ctx, runID)
	if err != nil || first.FinishedAt == nil {
		t.Fatalf("every step has a result, want finished: %+v, %v", first, err)
	}

	sc.record(t, runID, 0, 0, StepPass, "fixed")
	var rows int
	var status, note string
	if err := sc.s.db.QueryRow(`SELECT count(*), max(status), max(note) FROM step_results WHERE test_run_id = $1 AND test_step_id = $2`,
		runID, sc.stepIDs[0][0]).Scan(&rows, &status, &note); err != nil {
		t.Fatal(err)
	}
	if rows != 1 || status != "pass" || note != "fixed" {
		t.Fatalf("got %d rows, %s, %q; want one row with the last value", rows, status, note)
	}
	again, err := sc.s.GetRun(ctx, runID)
	if err != nil || again.Status != TestPassed || !again.FinishedAt.Equal(*first.FinishedAt) {
		t.Fatalf("want passed with the first finish time: %+v, %v", again, err)
	}
}

func TestSaveResultsIsAllOrNothing(t *testing.T) {
	sc := seedScenario(t, newTestStore(t))
	runID := sc.startRun(t, 0)
	err := sc.s.SaveResults(context.Background(), runID, []StepResultInput{
		{StepID: sc.stepIDs[0][0], Status: StepPass},
		{StepID: sc.stepIDs[1][0], Status: StepPass}, // a step of the other test case
	})
	wantErr(t, err, ErrNotFound)
	var rows int
	if err := sc.s.db.QueryRow(`SELECT count(*) FROM step_results`).Scan(&rows); err != nil || rows != 0 {
		t.Fatalf("%d results saved, %v; want none", rows, err)
	}
}

func TestHistoryKeepsTheOldStepText(t *testing.T) {
	sc := seedScenario(t, newTestStore(t))
	ctx := context.Background()
	runID := sc.startRun(t, 0)
	sc.record(t, runID, 0, 0, StepPass, "")
	sc.record(t, runID, 0, 1, StepPass, "")
	if _, err := sc.s.UpdateStep(ctx, sc.stepIDs[0][0], StepInput{Action: "changed", ExpectedResult: "changed"}); err != nil {
		t.Fatal(err)
	}
	if _, err := sc.s.DeleteStep(ctx, sc.stepIDs[0][1]); err != nil {
		t.Fatal(err)
	}
	run, err := sc.s.GetRun(ctx, runID)
	if err != nil {
		t.Fatal(err)
	}
	steps, err := sc.s.RunSteps(ctx, run.TestRun)
	if err != nil {
		t.Fatal(err)
	}
	if len(steps) != 2 || steps[0].Step.Action != "open the page" || steps[1].Step.Action != "press pay" || steps[1].Step.ID != 0 {
		t.Fatalf("steps = %+v", steps)
	}
}

func TestRunRules(t *testing.T) {
	sc := seedScenario(t, newTestStore(t))
	ctx := context.Background()
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := sc.s.db.Exec(query, args...); err != nil {
			t.Fatal(err)
		}
	}
	otherProject := insertID(t, sc.s, `INSERT INTO projects (name) VALUES ('Other') RETURNING id`)
	otherSprint := insertID(t, sc.s, `INSERT INTO sprints (project_id, name, start_date, end_date)
		VALUES ($1, 'S', '2026-12-21', '2026-12-22') RETURNING id`, otherProject)
	missing := int64(999)
	runID := sc.startRun(t, 0)
	result := []StepResultInput{{StepID: sc.stepIDs[0][0], Status: StepPass}}

	start := func(testCaseID int64, sprintID *int64) error {
		_, err := sc.s.StartRun(ctx, testCaseID, sprintID, "")
		return err
	}
	if err := start(sc.testIDs[0], nil); err != nil {
		t.Fatalf("a run without a sprint: %v", err)
	}
	wantErr(t, start(missing, nil), ErrNotFound)
	wantErr(t, start(sc.testIDs[0], &otherSprint), ErrSprintNotInProject)
	wantErr(t, start(sc.testIDs[0], &missing), ErrSprintNotInProject)
	wantErr(t, sc.s.SaveResults(ctx, missing, result), ErrNotFound)

	exec(`UPDATE sprints SET status = 'completed' WHERE id = $1`, sc.sprintID)
	wantErr(t, start(sc.testIDs[0], &sc.sprintID), ErrSprintCompleted)
	wantErr(t, sc.s.SaveResults(ctx, runID, result), ErrSprintCompleted)

	exec(`UPDATE sprints SET status = 'active' WHERE id = $1`, sc.sprintID)
	exec(`UPDATE projects SET archived = TRUE WHERE id = $1`, sc.projectID)
	wantErr(t, start(sc.testIDs[0], nil), ErrProjectArchived)
	wantErr(t, sc.s.SaveResults(ctx, runID, result), ErrProjectArchived)
}
