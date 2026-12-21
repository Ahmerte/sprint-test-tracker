package main

import (
	"context"
	"errors"
	"sync"
	"testing"
)

// Database tests of sprints. Owner: Emirhan.
// They need TEST_DATABASE_URL and are skipped without it.

// sprintFixture is two projects, each with one epic; the main project has two
// requirements and the other one has one.
type sprintFixture struct {
	s                  *Store
	projectID, otherID int64
	req1, req2         int64
	otherReq           int64
}

// newSprintFixture inserts the data through the store of the other parts.
func newSprintFixture(t *testing.T) sprintFixture {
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
	f := sprintFixture{s: s}
	var epic, otherEpic int64
	f.projectID, epic = mk("Main")
	f.otherID, otherEpic = mk("Other")
	f.req1, f.req2 = newReq(epic, "R1"), newReq(epic, "R2")
	f.otherReq = newReq(otherEpic, "R3")
	return f
}

// newSprint creates a sprint; with requirements it also adds them.
func (f sprintFixture) newSprint(t *testing.T, projectID int64, name string, reqs ...int64) Sprint {
	t.Helper()
	in, err := validateSprintInput(name, "2026-12-21", "2027-01-03")
	if err != nil {
		t.Fatal(err)
	}
	sp, err := f.s.CreateSprint(context.Background(), projectID, in)
	if err != nil {
		t.Fatal(err)
	}
	if len(reqs) > 0 {
		if err := f.s.AddRequirementsToSprint(context.Background(), sp.ID, reqs); err != nil {
			t.Fatal(err)
		}
	}
	return sp
}

// wantErr fails when err is not target.
func wantErr(t *testing.T, err, target error) {
	t.Helper()
	if !errors.Is(err, target) {
		t.Fatalf("got error %v, want %v", err, target)
	}
}

func TestCreateSprintKeepsTheDates(t *testing.T) {
	f := newSprintFixture(t)
	sp := f.newSprint(t, f.projectID, "S1")
	got, err := f.s.GetSprint(context.Background(), sp.ID)
	if err != nil {
		t.Fatal(err)
	}
	// The same calendar days must come back, with no time zone shift.
	if s, e := got.StartDate.Format(DateLayout), got.EndDate.Format(DateLayout); s != "2026-12-21" || e != "2027-01-03" {
		t.Fatalf("dates = %s .. %s", s, e)
	}
	if got.Status != SprintPlanned {
		t.Fatalf("status = %s, want planned", got.Status)
	}
}

func TestSprintNameIsUniqueInAProject(t *testing.T) {
	f := newSprintFixture(t)
	ctx := context.Background()
	f.newSprint(t, f.projectID, "Sprint 1")
	in, _ := validateSprintInput("SPRINT 1", "2026-12-21", "2026-12-22")
	_, err := f.s.CreateSprint(ctx, f.projectID, in)
	wantErr(t, err, ErrSprintNameTaken)
	// Another project may use the same name.
	if _, err := f.s.CreateSprint(ctx, f.otherID, in); err != nil {
		t.Fatal(err)
	}
	// Editing a sprint without changing its name is not a conflict.
	sp := f.newSprint(t, f.projectID, "Sprint 2")
	in2, _ := validateSprintInput("Sprint 2", "2026-12-21", "2026-12-31")
	if _, err := f.s.UpdateSprint(ctx, sp.ID, in2); err != nil {
		t.Fatal(err)
	}
}

func TestStartEmptySprint(t *testing.T) {
	f := newSprintFixture(t)
	sp := f.newSprint(t, f.projectID, "S1")
	_, err := f.s.SetSprintStatus(context.Background(), sp.ID, SprintActive)
	wantErr(t, err, ErrSprintEmpty)
}

func TestOnlyOneActiveSprintPerProject(t *testing.T) {
	f := newSprintFixture(t)
	ctx := context.Background()
	a := f.newSprint(t, f.projectID, "A", f.req1)
	b := f.newSprint(t, f.projectID, "B", f.req1)
	if _, err := f.s.SetSprintStatus(ctx, a.ID, SprintActive); err != nil {
		t.Fatal(err)
	}
	_, err := f.s.SetSprintStatus(ctx, b.ID, SprintActive)
	wantErr(t, err, ErrAnotherSprintActive)

	// A sprint of another project may be active at the same time.
	other := f.newSprint(t, f.otherID, "C", f.otherReq)
	if _, err := f.s.SetSprintStatus(ctx, other.ID, SprintActive); err != nil {
		t.Fatalf("other project: %v", err)
	}

	got, err := f.s.ActiveSprint(ctx, f.projectID)
	if err != nil || got == nil || got.ID != a.ID {
		t.Fatalf("ActiveSprint = %+v, %v; want sprint %d", got, err, a.ID)
	}
}

// TestStartTwoSprintsAtTheSameTime: two users press "Start" on two sprints of
// one project at the same moment. Exactly one must win.
func TestStartTwoSprintsAtTheSameTime(t *testing.T) {
	f := newSprintFixture(t)
	ids := []int64{f.newSprint(t, f.projectID, "A", f.req1).ID, f.newSprint(t, f.projectID, "B", f.req1).ID}
	errs := make([]error, len(ids))
	var wg sync.WaitGroup
	for i, id := range ids {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = f.s.SetSprintStatus(context.Background(), id, SprintActive)
		}()
	}
	wg.Wait()
	ok, busy := 0, 0
	for _, err := range errs {
		switch {
		case err == nil:
			ok++
		case errors.Is(err, ErrAnotherSprintActive):
			busy++
		default:
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if ok != 1 || busy != 1 {
		t.Fatalf("ok = %d, busy = %d; want 1 and 1", ok, busy)
	}
}

func TestActiveSprintNone(t *testing.T) {
	f := newSprintFixture(t)
	f.newSprint(t, f.projectID, "planned only")
	got, err := f.s.ActiveSprint(context.Background(), f.projectID)
	if err != nil || got != nil {
		t.Fatalf("got %+v, %v; want nil, nil", got, err)
	}
}

func TestAddRequirementRules(t *testing.T) {
	f := newSprintFixture(t)
	ctx := context.Background()
	sp := f.newSprint(t, f.projectID, "S1", f.req1)

	wantErr(t, f.s.AddRequirementsToSprint(ctx, sp.ID, []int64{f.req1}), ErrAlreadyInSprint)
	wantErr(t, f.s.AddRequirementsToSprint(ctx, sp.ID, []int64{f.otherReq}), ErrRequirementNotInProject)
	wantErr(t, f.s.AddRequirementsToSprint(ctx, sp.ID, []int64{999}), ErrNotFound)
	wantErr(t, f.s.AddRequirementsToSprint(ctx, 999, []int64{f.req1}), ErrNotFound)

	// All or none: req2 is fine but otherReq is not, so req2 is not added.
	wantErr(t, f.s.AddRequirementsToSprint(ctx, sp.ID, []int64{f.req2, f.otherReq}), ErrRequirementNotInProject)
	ids, err := f.s.RequirementIDsInSprint(ctx, sp.ID)
	if err != nil || len(ids) != 1 || ids[0] != f.req1 {
		t.Fatalf("ids = %v, %v; want [%d]", ids, err, f.req1)
	}

	// The same requirement may be in another sprint.
	f.newSprint(t, f.projectID, "S2", f.req1)
}

func TestRemoveKeepsTheRequirement(t *testing.T) {
	f := newSprintFixture(t)
	ctx := context.Background()
	sp := f.newSprint(t, f.projectID, "S1", f.req1, f.req2)
	if err := f.s.RemoveRequirementFromSprint(ctx, sp.ID, f.req2); err != nil {
		t.Fatal(err)
	}
	wantErr(t, f.s.RemoveRequirementFromSprint(ctx, sp.ID, f.req2), ErrNotFound)
	if _, err := f.s.GetRequirement(ctx, f.req2); err != nil {
		t.Fatalf("requirement was deleted: %v", err)
	}
	ids, _ := f.s.RequirementIDsInSprint(ctx, sp.ID)
	if len(ids) != 1 || ids[0] != f.req1 {
		t.Fatalf("ids = %v", ids)
	}
}

func TestCompletedSprintIsReadOnly(t *testing.T) {
	f := newSprintFixture(t)
	ctx := context.Background()
	sp := f.newSprint(t, f.projectID, "S1", f.req1)
	for _, to := range []SprintStatus{SprintActive, SprintCompleted} {
		if _, err := f.s.SetSprintStatus(ctx, sp.ID, to); err != nil {
			t.Fatal(err)
		}
	}
	wantErr(t, f.s.AddRequirementsToSprint(ctx, sp.ID, []int64{f.req2}), ErrSprintCompleted)
	wantErr(t, f.s.RemoveRequirementFromSprint(ctx, sp.ID, f.req1), ErrSprintCompleted)
	in, _ := validateSprintInput("New name", "2026-12-21", "2026-12-22")
	_, err := f.s.UpdateSprint(ctx, sp.ID, in)
	wantErr(t, err, ErrSprintCompleted)
	_, err = f.s.SetSprintStatus(ctx, sp.ID, SprintActive)
	wantErr(t, err, ErrBadTransition)
}

func TestArchivedProjectHasReadOnlySprints(t *testing.T) {
	f := newSprintFixture(t)
	ctx := context.Background()
	sp := f.newSprint(t, f.projectID, "S1", f.req1)
	if _, err := f.s.ArchiveProject(ctx, f.projectID); err != nil {
		t.Fatal(err)
	}
	in, _ := validateSprintInput("S2", "2026-12-21", "2026-12-22")
	_, err := f.s.CreateSprint(ctx, f.projectID, in)
	wantErr(t, err, ErrProjectArchived)
	_, err = f.s.SetSprintStatus(ctx, sp.ID, SprintActive)
	wantErr(t, err, ErrProjectArchived)
	wantErr(t, f.s.AddRequirementsToSprint(ctx, sp.ID, []int64{f.req2}), ErrProjectArchived)
}

func TestListAndAddableRequirements(t *testing.T) {
	f := newSprintFixture(t)
	ctx := context.Background()
	done := f.newSprint(t, f.projectID, "Old", f.req1)
	for _, to := range []SprintStatus{SprintActive, SprintCompleted} {
		if _, err := f.s.SetSprintStatus(ctx, done.ID, to); err != nil {
			t.Fatal(err)
		}
	}
	planned := f.newSprint(t, f.projectID, "Next")
	active := f.newSprint(t, f.projectID, "Now", f.req1)
	if _, err := f.s.SetSprintStatus(ctx, active.ID, SprintActive); err != nil {
		t.Fatal(err)
	}

	list, err := f.s.ListSprints(ctx, f.projectID)
	if err != nil {
		t.Fatal(err)
	}
	var order []string
	for _, r := range list {
		order = append(order, r.Name)
	}
	if len(order) != 3 || order[0] != "Now" || order[1] != "Next" || order[2] != "Old" {
		t.Fatalf("order = %v, want [Now Next Old]", order)
	}
	if list[0].RequirementCount != 1 {
		t.Fatalf("count = %d, want 1", list[0].RequirementCount)
	}

	// Deprecated requirements are not offered; req1 is already in "Now".
	if _, err := f.s.db.ExecContext(ctx, `UPDATE requirements SET status = 'deprecated' WHERE id = $1`, f.req2); err != nil {
		t.Fatal(err)
	}
	groups, err := f.s.AddableRequirements(ctx, active)
	if err != nil || len(groups) != 0 {
		t.Fatalf("groups = %+v, %v; want none", groups, err)
	}
	groups, err = f.s.AddableRequirements(ctx, planned)
	if err != nil || len(groups) != 1 || len(groups[0].Requirements) != 1 || groups[0].Requirements[0].ID != f.req1 {
		t.Fatalf("groups = %+v, %v; want only req1", groups, err)
	}
}
