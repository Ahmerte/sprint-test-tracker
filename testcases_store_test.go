package main

import (
	"context"
	"errors"
	"reflect"
	"sync"
	"testing"
)

// Database tests of test cases and steps. Owner: Muhammed Umut Varol (220218040).
// They need TEST_DATABASE_URL and are skipped without it.

// tcFixture is a small project: one project, one epic, two requirements, and
// a second project with one requirement (to test "another project").
type tcFixture struct {
	s            *Store
	projectID    int64
	req1, req2   int64
	otherProject int64
	otherReq     int64
}

// newTCFixture inserts the data through the store of the other parts, so the
// tests also prove that this part works with their tables.
func newTCFixture(t *testing.T) tcFixture {
	t.Helper()
	s := newTestStore(t)
	ctx := context.Background()
	mk := func(name string) (int64, int64) {
		p, err := s.CreateProject(ctx, ProjectInput{Name: name})
		if err != nil {
			t.Fatal(err)
		}
		e, err := s.CreateEpic(ctx, p.ID, EpicInput{Title: "Epic", Priority: PriorityMedium})
		if err != nil {
			t.Fatal(err)
		}
		return p.ID, e.ID
	}
	newReq := func(epicID int64, title string) int64 {
		q, err := s.CreateRequirement(ctx, epicID, RequirementInput{Title: title, Priority: PriorityMedium, State: StateDraft})
		if err != nil {
			t.Fatal(err)
		}
		return q.ID
	}
	f := tcFixture{s: s}
	var epic, otherEpic int64
	f.projectID, epic = mk("Main")
	f.otherProject, otherEpic = mk("Other")
	f.req1, f.req2 = newReq(epic, "R1"), newReq(epic, "R2")
	f.otherReq = newReq(otherEpic, "R3")
	return f
}

// newCase creates a test case with n steps called "action 1", "action 2"...
func (f tcFixture) newCase(t *testing.T, requirementID int64, n int) TestCase {
	t.Helper()
	in := TestCaseInput{Title: "Case"}
	for i := 1; i <= n; i++ {
		in.Steps = append(in.Steps, StepInput{Action: "action " + string(rune('0'+i)), ExpectedResult: "result " + string(rune('0'+i))})
	}
	tc, err := f.s.CreateTestCase(context.Background(), requirementID, in)
	if err != nil {
		t.Fatal(err)
	}
	return tc
}

// assertPositions checks the invariant: positions are exactly 1, 2, 3...
// and returns the steps. wantActions is the expected order of the texts.
func assertPositions(t *testing.T, s *Store, testCaseID int64, wantActions ...string) []TestStep {
	t.Helper()
	steps, err := s.StepsForTestCase(context.Background(), testCaseID)
	if err != nil {
		t.Fatal(err)
	}
	actions := []string{}
	for i, st := range steps {
		if st.Position != i+1 {
			t.Fatalf("step %d has position %d, want %d (positions must be 1..n with no gaps)", st.ID, st.Position, i+1)
		}
		actions = append(actions, st.Action)
	}
	if !reflect.DeepEqual(actions, append([]string{}, wantActions...)) {
		t.Fatalf("order = %v, want %v", actions, wantActions)
	}
	return steps
}

func TestCreateTestCaseWithSteps(t *testing.T) {
	f := newTCFixture(t)
	tc := f.newCase(t, f.req1, 3)
	if tc.CopiedFromID != nil {
		t.Errorf("copied_from_id = %v, want nil", tc.CopiedFromID)
	}
	assertPositions(t, f.s, tc.ID, "action 1", "action 2", "action 3")
}

// A step that cannot be saved must undo the test case too. A temporary
// trigger makes the insert of a step with the action "boom" fail.
func TestCreateTestCaseIsOneTransaction(t *testing.T) {
	f := newTCFixture(t)
	for _, q := range []string{
		`CREATE FUNCTION test_boom() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'boom'; END $$`,
		`CREATE TRIGGER test_boom BEFORE INSERT ON test_steps FOR EACH ROW WHEN (NEW.action = 'boom') EXECUTE FUNCTION test_boom()`,
	} {
		if _, err := f.s.db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		f.s.db.Exec(`DROP TRIGGER test_boom ON test_steps`)
		f.s.db.Exec(`DROP FUNCTION test_boom()`)
	})

	in := TestCaseInput{Title: "t", Steps: []StepInput{{Action: "fine", ExpectedResult: "r"}, {Action: "boom", ExpectedResult: "r"}}}
	if _, err := f.s.CreateTestCase(context.Background(), f.req1, in); err == nil {
		t.Fatal("expected an error from the second step")
	}
	var cases, steps int
	f.s.db.QueryRow(`SELECT count(*) FROM test_cases`).Scan(&cases)
	f.s.db.QueryRow(`SELECT count(*) FROM test_steps`).Scan(&steps)
	if cases != 0 || steps != 0 {
		t.Fatalf("%d test cases and %d steps were saved, want none", cases, steps)
	}
}

func TestStepsForTestCaseIsOrdered(t *testing.T) {
	f := newTCFixture(t)
	tc := f.newCase(t, f.req1, 3)
	// Write the positions in a different order than the ids on purpose.
	steps, _ := f.s.StepsForTestCase(context.Background(), tc.ID)
	ids := []int64{steps[2].ID, steps[0].ID, steps[1].ID}
	if _, err := f.s.ReorderSteps(context.Background(), tc.ID, ids); err != nil {
		t.Fatal(err)
	}
	assertPositions(t, f.s, tc.ID, "action 3", "action 1", "action 2")
	empty := f.newCase(t, f.req1, 0)
	if got, err := f.s.StepsForTestCase(context.Background(), empty.ID); err != nil || got == nil || len(got) != 0 {
		t.Errorf("a test case without steps must give an empty list, got %v, %v", got, err)
	}
}

func TestAddStepPositions(t *testing.T) {
	f := newTCFixture(t)
	ctx := context.Background()
	tc := f.newCase(t, f.req1, 0)
	add := func(action string, position *int) error {
		_, err := f.s.AddStep(ctx, tc.ID, StepInput{Action: action, ExpectedResult: "r", Position: position})
		return err
	}
	if err := add("a", nil); err != nil {
		t.Fatal(err)
	}
	if err := add("b", nil); err != nil {
		t.Fatal(err)
	}
	assertPositions(t, f.s, tc.ID, "a", "b")
	if err := add("first", intPtr(1)); err != nil {
		t.Fatal(err)
	}
	if err := add("middle", intPtr(3)); err != nil {
		t.Fatal(err)
	}
	if err := add("last", intPtr(5)); err != nil { // count+1 is allowed
		t.Fatal(err)
	}
	assertPositions(t, f.s, tc.ID, "first", "a", "middle", "b", "last")
	for _, bad := range []int{7, 100} {
		var inErr inputError
		if err := add("x", intPtr(bad)); !errors.As(err, &inErr) {
			t.Errorf("position %d: error = %v, want inputError", bad, err)
		}
	}
	assertPositions(t, f.s, tc.ID, "first", "a", "middle", "b", "last")
}

func TestDeleteStepClosesTheGap(t *testing.T) {
	f := newTCFixture(t)
	ctx := context.Background()
	tc := f.newCase(t, f.req1, 3)
	steps, _ := f.s.StepsForTestCase(ctx, tc.ID)

	gotCase, err := f.s.DeleteStep(ctx, steps[1].ID) // the middle one
	if err != nil || gotCase != tc.ID {
		t.Fatalf("delete: case %d, error %v", gotCase, err)
	}
	remaining := assertPositions(t, f.s, tc.ID, "action 1", "action 3")
	if remaining[1].ID != steps[2].ID {
		t.Errorf("the last step must keep its id after the shift")
	}
	if _, err := f.s.DeleteStep(ctx, steps[1].ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("deleting twice: error = %v, want ErrNotFound", err)
	}
	if _, err := f.s.DeleteStep(ctx, steps[0].ID); err != nil { // the first one
		t.Fatal(err)
	}
	assertPositions(t, f.s, tc.ID, "action 3")
	if _, err := f.s.DeleteStep(ctx, steps[2].ID); err != nil { // the only one
		t.Fatal(err)
	}
	assertPositions(t, f.s, tc.ID)
}

func TestReorderStepsReverse(t *testing.T) {
	f := newTCFixture(t)
	ctx := context.Background()
	tc := f.newCase(t, f.req1, 4)
	steps, _ := f.s.StepsForTestCase(ctx, tc.ID)
	reversed := []int64{steps[3].ID, steps[2].ID, steps[1].ID, steps[0].ID}

	got, err := f.s.ReorderSteps(ctx, tc.ID, reversed)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(stepIDs(got), reversed) {
		t.Errorf("answer order = %v, want %v", stepIDs(got), reversed)
	}
	assertPositions(t, f.s, tc.ID, "action 4", "action 3", "action 2", "action 1")

	// Wrong lists change nothing.
	other := f.newCase(t, f.req1, 1)
	foreign, _ := f.s.StepsForTestCase(ctx, other.ID)
	for name, ids := range map[string][]int64{
		"missing": reversed[:3], "repeated": {reversed[0], reversed[0], reversed[1], reversed[2]},
		"foreign": {reversed[0], reversed[1], reversed[2], foreign[0].ID}, "empty": {},
	} {
		var inErr inputError
		if _, err := f.s.ReorderSteps(ctx, tc.ID, ids); !errors.As(err, &inErr) {
			t.Errorf("%s list: error = %v, want inputError", name, err)
		}
	}
	assertPositions(t, f.s, tc.ID, "action 4", "action 3", "action 2", "action 1")
}

func TestMoveStepSwapsNeighbours(t *testing.T) {
	f := newTCFixture(t)
	ctx := context.Background()
	tc := f.newCase(t, f.req1, 3)
	steps, _ := f.s.StepsForTestCase(ctx, tc.ID)

	if _, err := f.s.MoveStep(ctx, steps[1].ID, "up"); err != nil {
		t.Fatal(err)
	}
	assertPositions(t, f.s, tc.ID, "action 2", "action 1", "action 3")
	if _, err := f.s.MoveStep(ctx, steps[1].ID, "up"); !errors.Is(err, ErrStepAtEdge) {
		t.Errorf("first step up: error = %v, want ErrStepAtEdge", err)
	}
	if _, err := f.s.MoveStep(ctx, steps[2].ID, "down"); !errors.Is(err, ErrStepAtEdge) {
		t.Errorf("last step down: error = %v, want ErrStepAtEdge", err)
	}
	if _, err := f.s.MoveStep(ctx, 9999, "up"); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing step: error = %v, want ErrNotFound", err)
	}
	assertPositions(t, f.s, tc.ID, "action 2", "action 1", "action 3")
}

// Many people adding steps at the same moment must still get 1..n.
func TestAddStepAtTheSameTime(t *testing.T) {
	f := newTCFixture(t)
	tc := f.newCase(t, f.req1, 0)
	const workers = 8
	var wg sync.WaitGroup
	errs := make(chan error, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := f.s.AddStep(context.Background(), tc.ID, StepInput{Action: "a", ExpectedResult: "r"})
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	steps := assertPositions(t, f.s, tc.ID, "a", "a", "a", "a", "a", "a", "a", "a")
	if len(steps) != workers {
		t.Fatalf("%d steps, want %d", len(steps), workers)
	}
}

func TestUpdateStepKeepsPosition(t *testing.T) {
	f := newTCFixture(t)
	ctx := context.Background()
	tc := f.newCase(t, f.req1, 3)
	steps, _ := f.s.StepsForTestCase(ctx, tc.ID)
	st, err := f.s.UpdateStep(ctx, steps[1].ID, StepInput{Action: "changed", ExpectedResult: "new"})
	if err != nil {
		t.Fatal(err)
	}
	if st.Position != 2 || st.Action != "changed" || st.ExpectedResult != "new" {
		t.Errorf("got %+v", st)
	}
	assertPositions(t, f.s, tc.ID, "action 1", "changed", "action 3")
	if _, err := f.s.UpdateStep(ctx, 9999, StepInput{Action: "a", ExpectedResult: "b"}); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing step: error = %v, want ErrNotFound", err)
	}
}

func TestCopyTestCase(t *testing.T) {
	f := newTCFixture(t)
	ctx := context.Background()
	orig, err := f.s.CreateTestCase(ctx, f.req1, TestCaseInput{
		Title: "Login", Description: "desc", Preconditions: "pre",
		Steps: []StepInput{{Action: "one", ExpectedResult: "1"}, {Action: "two", ExpectedResult: "2"}, {Action: "three", ExpectedResult: "3"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	// The original has a run with a result; the copy must not get them.
	origSteps, _ := f.s.StepsForTestCase(ctx, orig.ID)
	var runID int64
	if err := f.s.db.QueryRow(`INSERT INTO test_runs (test_case_id) VALUES ($1) RETURNING id`, orig.ID).Scan(&runID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.db.Exec(`INSERT INTO step_results (test_run_id, test_step_id, step_position, step_action, step_expected, status)
		VALUES ($1, $2, 1, 'one', '1', 'pass')`, runID, origSteps[0].ID); err != nil {
		t.Fatal(err)
	}

	cp, err := f.s.CopyTestCase(ctx, orig.ID, nil)
	if err != nil {
		t.Fatal(err)
	}
	if cp.ID == orig.ID || cp.Title != "Copy of Login" || cp.Description != "desc" || cp.Preconditions != "pre" {
		t.Errorf("copy = %+v", cp)
	}
	if cp.CopiedFromID == nil || *cp.CopiedFromID != orig.ID {
		t.Errorf("copied_from_id = %v, want %d", cp.CopiedFromID, orig.ID)
	}
	if cp.RequirementID != f.req1 {
		t.Errorf("requirement = %d, want %d (same requirement by default)", cp.RequirementID, f.req1)
	}
	copySteps := assertPositions(t, f.s, cp.ID, "one", "two", "three")
	for i, st := range copySteps {
		if st.ID == origSteps[i].ID || st.ExpectedResult != origSteps[i].ExpectedResult {
			t.Errorf("step %d: %+v vs original %+v (want new id, same text)", i, st, origSteps[i])
		}
	}
	var runs int
	f.s.db.QueryRow(`SELECT count(*) FROM test_runs WHERE test_case_id = $1`, cp.ID).Scan(&runs)
	if runs != 0 {
		t.Errorf("the copy has %d runs, want 0", runs)
	}
	assertPositions(t, f.s, orig.ID, "one", "two", "three") // original untouched

	// Another requirement of the same project works, another project does not.
	other, err := f.s.CopyTestCase(ctx, orig.ID, &f.req2)
	if err != nil || other.RequirementID != f.req2 {
		t.Fatalf("copy to req2: %+v, %v", other, err)
	}
	for _, target := range []int64{f.otherReq, 9999} {
		if _, err := f.s.CopyTestCase(ctx, orig.ID, &target); !errors.Is(err, ErrRequirementNotInProject) {
			t.Errorf("copy to requirement %d: error = %v, want ErrRequirementNotInProject", target, err)
		}
	}
	var total int
	f.s.db.QueryRow(`SELECT count(*) FROM test_cases`).Scan(&total)
	if total != 3 {
		t.Errorf("%d test cases exist, want 3 (the failed copies must leave nothing)", total)
	}
}

func TestUpdateTestCaseMovesOnlyInsideTheProject(t *testing.T) {
	f := newTCFixture(t)
	ctx := context.Background()
	tc := f.newCase(t, f.req1, 1)

	got, err := f.s.UpdateTestCase(ctx, tc.ID, TestCaseInput{Title: "New", Description: "d", Preconditions: "p", RequirementID: &f.req2})
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != "New" || got.RequirementID != f.req2 || !got.UpdatedAt.After(tc.UpdatedAt) {
		t.Errorf("got %+v", got)
	}
	for _, target := range []int64{f.otherReq, 9999, 0} {
		_, err := f.s.UpdateTestCase(ctx, tc.ID, TestCaseInput{Title: "Again", RequirementID: &target})
		if !errors.Is(err, ErrRequirementNotInProject) {
			t.Errorf("move to %d: error = %v, want ErrRequirementNotInProject", target, err)
		}
	}
	if kept, _ := f.s.GetTestCase(ctx, tc.ID); kept.Title != "New" || kept.RequirementID != f.req2 {
		t.Errorf("a refused move changed the test case: %+v", kept)
	}
}

// An archived project is read-only for every write of this part.
func TestArchivedProjectIsReadOnly(t *testing.T) {
	f := newTCFixture(t)
	ctx := context.Background()
	tc := f.newCase(t, f.req1, 2)
	steps, _ := f.s.StepsForTestCase(ctx, tc.ID)
	if _, err := f.s.ArchiveProject(ctx, f.projectID); err != nil {
		t.Fatal(err)
	}
	in := StepInput{Action: "a", ExpectedResult: "b"}
	writes := map[string]func() error{
		"create test case": func() error { _, err := f.s.CreateTestCase(ctx, f.req1, TestCaseInput{Title: "t"}); return err },
		"update test case": func() error { _, err := f.s.UpdateTestCase(ctx, tc.ID, TestCaseInput{Title: "t"}); return err },
		"add step":         func() error { _, err := f.s.AddStep(ctx, tc.ID, in); return err },
		"update step":      func() error { _, err := f.s.UpdateStep(ctx, steps[0].ID, in); return err },
		"delete step":      func() error { _, err := f.s.DeleteStep(ctx, steps[0].ID); return err },
		"move step":        func() error { _, err := f.s.MoveStep(ctx, steps[0].ID, "down"); return err },
		"reorder steps": func() error {
			_, err := f.s.ReorderSteps(ctx, tc.ID, []int64{steps[1].ID, steps[0].ID})
			return err
		},
		"copy": func() error { _, err := f.s.CopyTestCase(ctx, tc.ID, nil); return err },
	}
	for name, write := range writes {
		if err := write(); !errors.Is(err, ErrProjectArchived) {
			t.Errorf("%s: error = %v, want ErrProjectArchived", name, err)
		}
	}
	assertPositions(t, f.s, tc.ID, "action 1", "action 2")
}
