package main

import (
	"context"
	"database/sql"
	"errors"
	"sort"
	"strings"
	"unicode/utf8"
)

// FR-18, FR-19, FR-24 test runs: rules and SQL. Owner: Murat.
//
// A run is one row in test_runs; each result entered in it is one row in
// step_results. A result keeps a copy of the step text, so the history stays
// correct when the step is edited or deleted later.

const maxNoteLength = 2000

var (
	// ErrNoSteps: there is nothing to run (409).
	ErrNoSteps = errors.New("This test case has no steps")
	// ErrSprintNotInProject: the chosen sprint is missing or belongs to
	// another project (400).
	ErrSprintNotInProject = inputError("sprint_id must be a sprint of the same project")
)

// StepResultInput is the result a QA analyst enters for one step.
type StepResultInput struct {
	StepID int64
	Status StepStatus
	Note   string
}

// RunRow is a run with the numbers and names that lists and the API show.
// PassedSteps, TotalSteps and Status are calculated on every read.
type RunRow struct {
	TestRun
	Status        TestStatus `json:"status"`
	PassedSteps   int        `json:"passed_steps"`
	TotalSteps    int        `json:"total_steps"`
	TestCaseTitle string     `json:"test_case_title"`
	SprintName    string     `json:"sprint_name"`
}

// RunStep is one line of the run screen: a step and its result, if there is
// one. A step that was deleted after the run has Step.ID 0.
type RunStep struct {
	Step   TestStep    `json:"step"`
	Result *StepResult `json:"result,omitempty"`
}

// validateStepResult trims the note in place and checks the result (FR-19).
func validateStepResult(in *StepResultInput) error {
	if in.Status != StepPass && in.Status != StepFail {
		return badInput("status must be one of pass, fail")
	}
	// Browsers send a line break in a text box as two characters (\r\n) but
	// count it as one for maxlength, so we make it one before counting.
	in.Note = strings.TrimSpace(strings.ReplaceAll(in.Note, "\r\n", "\n"))
	if utf8.RuneCountInString(in.Note) > maxNoteLength {
		return badInput("note must be at most %d characters", maxNoteLength)
	}
	return nil
}

// mergeRunSteps joins the current steps of a test case with the results of one
// run. A step with a result shows the copied text (what the tester saw); a
// step without one shows its current text. Results of deleted steps stay in
// the list.
func mergeRunSteps(steps []TestStep, results []StepResult) []RunStep {
	byStep := map[int64]*StepResult{}
	merged := []RunStep{}
	for i := range results {
		res := &results[i]
		if res.TestStepID != nil {
			byStep[*res.TestStepID] = res
			continue
		}
		merged = append(merged, RunStep{stepFromCopy(TestStep{}, res), res})
	}
	for _, st := range steps {
		res := byStep[st.ID]
		if res != nil {
			st = stepFromCopy(st, res)
		}
		merged = append(merged, RunStep{st, res})
	}
	sort.SliceStable(merged, func(i, j int) bool { return merged[i].Step.Position < merged[j].Step.Position })
	return merged
}

// stepFromCopy replaces the texts of a step with the copy kept in a result.
func stepFromCopy(st TestStep, res *StepResult) TestStep {
	st.Position, st.Action, st.ExpectedResult = res.StepPosition, res.StepAction, res.StepExpected
	return st
}

// --- reading ---

// listRuns reads runs, newest first. condition is a fixed text from this file
// (never user input) that uses $1 for id. limit 0 means no limit.
func (s *Store) listRuns(ctx context.Context, condition string, id int64, limit int) ([]RunRow, error) {
	// LIMIT NULL means "no limit" in PostgreSQL, and NULLIF turns 0 into NULL.
	rows, err := s.db.QueryContext(ctx,
		`SELECT r.id, r.test_case_id, r.sprint_id, r.executed_by, r.started_at, r.finished_at,
		        t.title, COALESCE(sp.name, ''),
		        (SELECT count(*) FROM test_steps st WHERE st.test_case_id = r.test_case_id),`+countedResults+`
		 FROM test_runs r
		 JOIN test_cases t ON t.id = r.test_case_id
		 LEFT JOIN sprints sp ON sp.id = r.sprint_id
		 LEFT JOIN step_results sr ON sr.test_run_id = r.id
		 WHERE `+condition+`
		 GROUP BY r.id, t.id, sp.id
		 ORDER BY r.started_at DESC, r.id DESC
		 LIMIT NULLIF($2, 0)`, id, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []RunRow{}
	for rows.Next() {
		var r RunRow
		var failed int
		if err := rows.Scan(&r.ID, &r.TestCaseID, &r.SprintID, &r.ExecutedBy, &r.StartedAt, &r.FinishedAt,
			&r.TestCaseTitle, &r.SprintName, &r.TotalSteps, &r.PassedSteps, &failed); err != nil {
			return nil, err
		}
		r.Status = statusFromCounts(r.TotalSteps, r.PassedSteps, failed)
		list = append(list, r)
	}
	return list, rows.Err()
}

// RunsForTestCase returns every run of a test case, newest first (FR-24).
func (s *Store) RunsForTestCase(ctx context.Context, testCaseID int64) ([]RunRow, error) {
	return s.listRuns(ctx, `r.test_case_id = $1`, testCaseID, 0)
}

// RecentRunsInSprint returns the last runs that were started for a sprint.
func (s *Store) RecentRunsInSprint(ctx context.Context, sprintID int64, limit int) ([]RunRow, error) {
	return s.listRuns(ctx, `r.sprint_id = $1`, sprintID, limit)
}

// GetRun returns one run, or ErrNotFound.
func (s *Store) GetRun(ctx context.Context, id int64) (RunRow, error) {
	list, err := s.listRuns(ctx, `r.id = $1`, id, 1)
	if err != nil {
		return RunRow{}, err
	}
	if len(list) == 0 {
		return RunRow{}, ErrNotFound
	}
	return list[0], nil
}

// RunSteps returns the steps of a run with the results entered so far.
func (s *Store) RunSteps(ctx context.Context, run TestRun) ([]RunStep, error) {
	steps, err := s.StepsForTestCase(ctx, run.TestCaseID)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, test_run_id, test_step_id, step_position, step_action, step_expected, status, note, recorded_at
		 FROM step_results WHERE test_run_id = $1 ORDER BY step_position, id`, run.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var results []StepResult
	for rows.Next() {
		var r StepResult
		if err := rows.Scan(&r.ID, &r.TestRunID, &r.TestStepID, &r.StepPosition, &r.StepAction, &r.StepExpected,
			&r.Status, &r.Note, &r.RecordedAt); err != nil {
			return nil, err
		}
		results = append(results, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return mergeRunSteps(steps, results), nil
}

// --- writing ---

// StartRun creates an empty run of a test case (FR-18). sprintID nil means the
// run belongs to no sprint.
//
// lockProject (Emirhan's) fails for an archived project and makes us wait for
// a sprint change that is in progress, so a run cannot slip into a sprint at
// the moment it is completed.
func (s *Store) StartRun(ctx context.Context, testCaseID int64, sprintID *int64, executedBy string) (int64, error) {
	path, err := s.TestCasePath(ctx, testCaseID)
	if err != nil {
		return 0, err
	}
	var runID int64
	err = s.inTx(ctx, func(tx *sql.Tx) error {
		if err := lockProject(ctx, tx, path.Project.ID); err != nil {
			return err
		}
		steps, err := stepsOf(ctx, tx, testCaseID)
		if err != nil {
			return err
		}
		if len(steps) == 0 {
			return ErrNoSteps
		}
		if sprintID != nil {
			if err := checkRunSprint(ctx, tx, *sprintID, path.Project.ID); err != nil {
				return err
			}
		}
		return tx.QueryRowContext(ctx,
			`INSERT INTO test_runs (test_case_id, sprint_id, executed_by) VALUES ($1, $2, $3) RETURNING id`,
			testCaseID, sprintID, executedBy).Scan(&runID)
	})
	return runID, err
}

// checkRunSprint checks that a run may be started for this sprint: it is in
// the same project (else 400) and not completed (else 409).
func checkRunSprint(ctx context.Context, tx *sql.Tx, sprintID, projectID int64) error {
	sp, err := scanSprint(tx.QueryRowContext(ctx, `SELECT `+sprintColumns+` FROM sprints WHERE id = $1`, sprintID))
	if errors.Is(err, ErrNotFound) || (err == nil && sp.ProjectID != projectID) {
		return ErrSprintNotInProject
	}
	if err == nil && sp.Status == SprintCompleted {
		return ErrSprintCompleted
	}
	return err
}

// SaveResults stores step results of a run (FR-19), all or none. The inputs
// must be validated. Only the results are saved: the statuses of the test, the
// requirement and the sprint follow from them on the next read (FR-22).
func (s *Store) SaveResults(ctx context.Context, runID int64, inputs []StepResultInput) error {
	run, err := s.GetRun(ctx, runID)
	if err != nil {
		return err
	}
	path, err := s.TestCasePath(ctx, run.TestCaseID)
	if err != nil {
		return err
	}
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if err := lockProject(ctx, tx, path.Project.ID); err != nil {
			return err
		}
		// The results of a completed sprint are final.
		if run.SprintID != nil {
			if err := checkRunSprint(ctx, tx, *run.SprintID, path.Project.ID); err != nil {
				return err
			}
		}
		for _, in := range inputs {
			if err := upsertResult(ctx, tx, run.TestRun, in); err != nil {
				return err
			}
		}
		return finishRun(ctx, tx, run.TestRun)
	})
}

// upsertResult inserts the result of one step, or changes it when the step
// already has one in this run ("update or insert"). INSERT ... SELECT copies
// the step text and also checks the step: when it does not belong to the test
// case of the run, the SELECT finds no row and nothing is written.
func upsertResult(ctx context.Context, tx *sql.Tx, run TestRun, in StepResultInput) error {
	res, err := tx.ExecContext(ctx,
		`INSERT INTO step_results (test_run_id, test_step_id, step_position, step_action, step_expected, status, note)
		 SELECT $1, st.id, st.position, st.action, st.expected_result, $4, $5
		 FROM test_steps st WHERE st.id = $2 AND st.test_case_id = $3
		 ON CONFLICT (test_run_id, test_step_id)
		 DO UPDATE SET status = EXCLUDED.status, note = EXCLUDED.note, recorded_at = now()`,
		run.ID, in.StepID, run.TestCaseID, in.Status, in.Note)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return ErrNotFound
	}
	return nil
}

// finishRun sets finished_at when no step of the test case is left without a
// result. A run that is already finished keeps its first finish time.
func finishRun(ctx context.Context, tx *sql.Tx, run TestRun) error {
	_, err := tx.ExecContext(ctx,
		`UPDATE test_runs SET finished_at = now()
		 WHERE id = $1 AND finished_at IS NULL
		   AND EXISTS (SELECT 1 FROM step_results WHERE test_run_id = $1)
		   AND NOT EXISTS (
		     SELECT 1 FROM test_steps st
		     WHERE st.test_case_id = $2
		       AND NOT EXISTS (SELECT 1 FROM step_results sr WHERE sr.test_run_id = $1 AND sr.test_step_id = st.id))`,
		run.ID, run.TestCaseID)
	return err
}
