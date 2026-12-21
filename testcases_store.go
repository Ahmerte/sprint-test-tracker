package main

import (
	"context"
	"database/sql"
	"errors"
)

// SQL for test cases and steps (FR-09 to FR-13).
// Owner: Muhammed Umut Varol (220218040).
//
// Step positions are always 1, 2, 3... with no gaps. Every function that adds,
// deletes or moves a step keeps this true before it commits.
//
// The table has UNIQUE (test_case_id, position) DEFERRABLE INITIALLY DEFERRED.
// "Deferred" means PostgreSQL checks the rule when the transaction COMMITS, not
// after each row. So inside one transaction two steps may briefly have the same
// position (for example while swapping them, or while shifting every position by
// one). If the final result still has a duplicate, the commit fails.

const testCaseColumns = `id, requirement_id, title, description, preconditions, copied_from_id, created_at, updated_at`

// TestCasePath is a test case with its parents. Screens use it for the
// breadcrumb, and writes use it to check that the project is not archived.
type TestCasePath struct {
	RequirementPath
	TestCase TestCase
}

// RequirementOption is one requirement in a "move to" or "copy to" list.
type RequirementOption struct {
	ID        int64
	Title     string
	EpicTitle string
}

// scanTestCase reads one row in the order of testCaseColumns.
func scanTestCase(row *sql.Row) (TestCase, error) {
	var t TestCase
	err := row.Scan(&t.ID, &t.RequirementID, &t.Title, &t.Description, &t.Preconditions,
		&t.CopiedFromID, &t.CreatedAt, &t.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return TestCase{}, ErrNotFound
	}
	return t, err
}

// GetTestCase returns one test case, or ErrNotFound.
func (s *Store) GetTestCase(ctx context.Context, id int64) (TestCase, error) {
	return scanTestCase(s.db.QueryRowContext(ctx,
		`SELECT `+testCaseColumns+` FROM test_cases WHERE id = $1`, id))
}

// TestCasePath reads a test case, its requirement, epic and project.
func (s *Store) TestCasePath(ctx context.Context, id int64) (TestCasePath, error) {
	t, err := s.GetTestCase(ctx, id)
	if err != nil {
		return TestCasePath{}, err
	}
	path, err := s.RequirementPath(ctx, t.RequirementID)
	return TestCasePath{path, t}, err
}

// activeTestCase is TestCasePath that fails with ErrProjectArchived when the
// project is read-only. Every write starts with it.
func (s *Store) activeTestCase(ctx context.Context, id int64) (TestCasePath, error) {
	path, err := s.TestCasePath(ctx, id)
	if err == nil && path.Project.Archived {
		err = ErrProjectArchived
	}
	return path, err
}

// StepsForTestCase returns the steps of a test case ordered by position.
// Murat's run screen calls it: do not change the name or the signature.
func (s *Store) StepsForTestCase(ctx context.Context, testCaseID int64) ([]TestStep, error) {
	return stepsOf(ctx, s.db, testCaseID)
}

// queryer is what both *sql.DB and *sql.Tx can do, so stepsOf works inside a
// transaction (it sees the changes made so far) and outside one.
type queryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// stepsOf reads the steps of a test case in position order.
func stepsOf(ctx context.Context, q queryer, testCaseID int64) ([]TestStep, error) {
	rows, err := q.QueryContext(ctx,
		`SELECT id, test_case_id, position, action, expected_result
		 FROM test_steps WHERE test_case_id = $1 ORDER BY position`, testCaseID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	steps := []TestStep{}
	for rows.Next() {
		var st TestStep
		if err := rows.Scan(&st.ID, &st.TestCaseID, &st.Position, &st.Action, &st.ExpectedResult); err != nil {
			return nil, err
		}
		steps = append(steps, st)
	}
	return steps, rows.Err()
}

// GetStep returns one step, or ErrNotFound.
func (s *Store) GetStep(ctx context.Context, id int64) (TestStep, error) {
	var st TestStep
	err := s.db.QueryRowContext(ctx,
		`SELECT id, test_case_id, position, action, expected_result FROM test_steps WHERE id = $1`, id).
		Scan(&st.ID, &st.TestCaseID, &st.Position, &st.Action, &st.ExpectedResult)
	if errors.Is(err, sql.ErrNoRows) {
		return TestStep{}, ErrNotFound
	}
	return st, err
}

// ProjectRequirements lists every requirement of a project, for the "move to"
// and "copy to" lists.
func (s *Store) ProjectRequirements(ctx context.Context, projectID int64) ([]RequirementOption, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT r.id, r.title, e.title FROM requirements r
		 JOIN epics e ON e.id = r.epic_id
		 WHERE e.project_id = $1 ORDER BY e.id, r.id`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []RequirementOption{}
	for rows.Next() {
		var o RequirementOption
		if err := rows.Scan(&o.ID, &o.Title, &o.EpicTitle); err != nil {
			return nil, err
		}
		list = append(list, o)
	}
	return list, rows.Err()
}

// sameProjectRequirement checks that requirementID is a requirement of
// projectID. A missing requirement counts as "not in the project" (400).
func (s *Store) sameProjectRequirement(ctx context.Context, requirementID, projectID int64) error {
	target, err := s.RequirementPath(ctx, requirementID)
	if errors.Is(err, ErrNotFound) || (err == nil && target.Project.ID != projectID) {
		return ErrRequirementNotInProject
	}
	return err
}

// lockTestCase locks the test case row until the transaction ends and marks it
// as changed (updated_at). Two people editing the steps of the same test case
// wait for each other here, so they cannot both pick the same position.
func lockTestCase(ctx context.Context, tx *sql.Tx, testCaseID int64) error {
	res, err := tx.ExecContext(ctx, `UPDATE test_cases SET updated_at = now() WHERE id = $1`, testCaseID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// insertSteps writes steps with positions start, start+1, ...
func insertSteps(ctx context.Context, tx *sql.Tx, testCaseID int64, start int, steps []StepInput) error {
	for i, st := range steps {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO test_steps (test_case_id, position, action, expected_result) VALUES ($1, $2, $3, $4)`,
			testCaseID, start+i, st.Action, st.ExpectedResult); err != nil {
			return err
		}
	}
	return nil
}

// CreateTestCase saves a test case and its first steps in one transaction:
// either everything is saved or nothing is (FR-09).
func (s *Store) CreateTestCase(ctx context.Context, requirementID int64, in TestCaseInput) (TestCase, error) {
	path, err := s.RequirementPath(ctx, requirementID)
	if err != nil {
		return TestCase{}, err
	}
	if path.Project.Archived {
		return TestCase{}, ErrProjectArchived
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return TestCase{}, err
	}
	defer tx.Rollback() //nolint:errcheck // does nothing after Commit

	t, err := scanTestCase(tx.QueryRowContext(ctx,
		`INSERT INTO test_cases (requirement_id, title, description, preconditions)
		 VALUES ($1, $2, $3, $4) RETURNING `+testCaseColumns,
		requirementID, in.Title, in.Description, in.Preconditions))
	if err != nil {
		return TestCase{}, err
	}
	if err := insertSteps(ctx, tx, t.ID, 1, in.Steps); err != nil {
		return TestCase{}, err
	}
	return t, tx.Commit()
}

// UpdateTestCase changes title, description and preconditions (FR-10). A
// RequirementID moves the test case to another requirement of the same
// project; nil keeps the requirement.
func (s *Store) UpdateTestCase(ctx context.Context, id int64, in TestCaseInput) (TestCase, error) {
	path, err := s.activeTestCase(ctx, id)
	if err != nil {
		return TestCase{}, err
	}
	requirementID := path.TestCase.RequirementID
	if in.RequirementID != nil && *in.RequirementID != requirementID {
		if err := s.sameProjectRequirement(ctx, *in.RequirementID, path.Project.ID); err != nil {
			return TestCase{}, err
		}
		requirementID = *in.RequirementID
	}
	return scanTestCase(s.db.QueryRowContext(ctx,
		`UPDATE test_cases
		 SET requirement_id = $2, title = $3, description = $4, preconditions = $5, updated_at = now()
		 WHERE id = $1 RETURNING `+testCaseColumns,
		id, requirementID, in.Title, in.Description, in.Preconditions))
}

// AddStep adds a step (FR-11). Without a position it goes to the end. With a
// position it goes there and the steps from that place on move down by one.
func (s *Store) AddStep(ctx context.Context, testCaseID int64, in StepInput) (TestStep, error) {
	if _, err := s.activeTestCase(ctx, testCaseID); err != nil {
		return TestStep{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return TestStep{}, err
	}
	defer tx.Rollback() //nolint:errcheck // does nothing after Commit
	if err := lockTestCase(ctx, tx, testCaseID); err != nil {
		return TestStep{}, err
	}

	var count int
	if err := tx.QueryRowContext(ctx,
		`SELECT count(*) FROM test_steps WHERE test_case_id = $1`, testCaseID).Scan(&count); err != nil {
		return TestStep{}, err
	}
	// Positions are 1..count, so the next free place is count+1.
	position := count + 1
	if in.Position != nil {
		if *in.Position > count+1 {
			return TestStep{}, badInput("position must be between 1 and %d", count+1)
		}
		position = *in.Position
		// Make room: every step from this position on moves one place down.
		// Both steps may have the same position for a moment; the deferred
		// constraint is checked at commit, when the gap is closed.
		if _, err := tx.ExecContext(ctx,
			`UPDATE test_steps SET position = position + 1 WHERE test_case_id = $1 AND position >= $2`,
			testCaseID, position); err != nil {
			return TestStep{}, err
		}
	}
	st := TestStep{TestCaseID: testCaseID, Position: position, Action: in.Action, ExpectedResult: in.ExpectedResult}
	err = tx.QueryRowContext(ctx,
		`INSERT INTO test_steps (test_case_id, position, action, expected_result)
		 VALUES ($1, $2, $3, $4) RETURNING id`,
		testCaseID, position, in.Action, in.ExpectedResult).Scan(&st.ID)
	if err != nil {
		return TestStep{}, err
	}
	return st, tx.Commit()
}

// UpdateStep changes the texts of a step; its position stays (FR-12).
func (s *Store) UpdateStep(ctx context.Context, stepID int64, in StepInput) (TestStep, error) {
	st, err := s.GetStep(ctx, stepID)
	if err != nil {
		return TestStep{}, err
	}
	if _, err := s.activeTestCase(ctx, st.TestCaseID); err != nil {
		return TestStep{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return TestStep{}, err
	}
	defer tx.Rollback() //nolint:errcheck // does nothing after Commit
	if err := lockTestCase(ctx, tx, st.TestCaseID); err != nil {
		return TestStep{}, err
	}
	err = tx.QueryRowContext(ctx,
		`UPDATE test_steps SET action = $2, expected_result = $3 WHERE id = $1
		 RETURNING id, test_case_id, position, action, expected_result`,
		stepID, in.Action, in.ExpectedResult).
		Scan(&st.ID, &st.TestCaseID, &st.Position, &st.Action, &st.ExpectedResult)
	if errors.Is(err, sql.ErrNoRows) {
		return TestStep{}, ErrNotFound // deleted by someone else a moment ago
	}
	if err != nil {
		return TestStep{}, err
	}
	return st, tx.Commit()
}

// DeleteStep removes a step and moves the later steps up by one, so there is
// no gap (FR-12). It returns the id of the test case. Old run results keep
// their own copy of the step text, so history is not changed.
func (s *Store) DeleteStep(ctx context.Context, stepID int64) (int64, error) {
	st, err := s.GetStep(ctx, stepID)
	if err != nil {
		return 0, err
	}
	if _, err := s.activeTestCase(ctx, st.TestCaseID); err != nil {
		return 0, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback() //nolint:errcheck // does nothing after Commit
	if err := lockTestCase(ctx, tx, st.TestCaseID); err != nil {
		return 0, err
	}
	// Read the position again inside the lock: another request may have moved it.
	err = tx.QueryRowContext(ctx,
		`DELETE FROM test_steps WHERE id = $1 RETURNING position`, stepID).Scan(&st.Position)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNotFound
	}
	if err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE test_steps SET position = position - 1 WHERE test_case_id = $1 AND position > $2`,
		st.TestCaseID, st.Position); err != nil {
		return 0, err
	}
	return st.TestCaseID, tx.Commit()
}

// applyOrder writes the positions 1..n for the given ids. It must run inside a
// transaction: while it runs, two steps may share a position for a moment, and
// the deferred UNIQUE rule is checked only at commit.
func applyOrder(ctx context.Context, tx *sql.Tx, testCaseID int64, ids []int64) error {
	for id, position := range renumber(ids) {
		if _, err := tx.ExecContext(ctx,
			`UPDATE test_steps SET position = $1 WHERE id = $2 AND test_case_id = $3`,
			position, id, testCaseID); err != nil {
			return err
		}
	}
	return nil
}

// stepIDs returns just the ids of steps, in their order.
func stepIDs(steps []TestStep) []int64 {
	ids := make([]int64, len(steps))
	for i, st := range steps {
		ids[i] = st.ID
	}
	return ids
}

// reorder runs one change of the step order in one transaction: it locks the
// test case, reads the current order, asks plan for the new order, writes it
// and returns the steps as they are after the change.
func (s *Store) reorder(ctx context.Context, testCaseID int64, plan func(current []int64) ([]int64, error)) ([]TestStep, error) {
	if _, err := s.activeTestCase(ctx, testCaseID); err != nil {
		return nil, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback() //nolint:errcheck // does nothing after Commit
	if err := lockTestCase(ctx, tx, testCaseID); err != nil {
		return nil, err
	}
	current, err := stepsOf(ctx, tx, testCaseID)
	if err != nil {
		return nil, err
	}
	next, err := plan(stepIDs(current))
	if err != nil {
		return nil, err
	}
	if err := applyOrder(ctx, tx, testCaseID, next); err != nil {
		return nil, err
	}
	steps, err := stepsOf(ctx, tx, testCaseID)
	if err != nil {
		return nil, err
	}
	return steps, tx.Commit()
}

// ReorderSteps sets the whole order at once (API). ids must list every step of
// the test case exactly once (FR-12).
func (s *Store) ReorderSteps(ctx context.Context, testCaseID int64, ids []int64) ([]TestStep, error) {
	return s.reorder(ctx, testCaseID, func(current []int64) ([]int64, error) {
		if err := validateStepOrder(current, ids); err != nil {
			return nil, err
		}
		return ids, nil
	})
}

// MoveStep swaps a step with its upper or lower neighbour (the Up and Down
// buttons). It returns the id of the test case.
func (s *Store) MoveStep(ctx context.Context, stepID int64, dir string) (int64, error) {
	st, err := s.GetStep(ctx, stepID)
	if err != nil {
		return 0, err
	}
	_, err = s.reorder(ctx, st.TestCaseID, func(current []int64) ([]int64, error) {
		return moveStep(current, stepID, dir)
	})
	return st.TestCaseID, err
}

// CopyTestCase makes a new test case from an old one, with all its steps in
// the same order (FR-13). Runs and results are not copied, so the copy is
// "not run". requirementID nil copies into the same requirement; otherwise the
// target must be in the same project. All in one transaction.
func (s *Store) CopyTestCase(ctx context.Context, id int64, requirementID *int64) (TestCase, error) {
	path, err := s.activeTestCase(ctx, id)
	if err != nil {
		return TestCase{}, err
	}
	target := path.TestCase.RequirementID
	if requirementID != nil && *requirementID != target {
		if err := s.sameProjectRequirement(ctx, *requirementID, path.Project.ID); err != nil {
			return TestCase{}, err
		}
		target = *requirementID
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return TestCase{}, err
	}
	defer tx.Rollback() //nolint:errcheck // does nothing after Commit

	t, err := scanTestCase(tx.QueryRowContext(ctx,
		`INSERT INTO test_cases (requirement_id, title, description, preconditions, copied_from_id)
		 VALUES ($1, $2, $3, $4, $5) RETURNING `+testCaseColumns,
		target, copyTitle(path.TestCase.Title), path.TestCase.Description, path.TestCase.Preconditions, id))
	if err != nil {
		return TestCase{}, err
	}
	// One statement copies all steps with their positions: new ids, same text, same order.
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO test_steps (test_case_id, position, action, expected_result)
		 SELECT $1, position, action, expected_result FROM test_steps WHERE test_case_id = $2`,
		t.ID, id); err != nil {
		return TestCase{}, err
	}
	return t, tx.Commit()
}
