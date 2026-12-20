package main

import (
	"context"
	"database/sql"
	"errors"
)

// SQL for requirements and acceptance criteria (FR-05 to FR-08).

// ErrEpicNotInProject means a requirement would move to an epic that does not
// exist or belongs to another project. Handlers answer 400.
var ErrEpicNotInProject = errors.New("epic_id must be an epic of the same project")

const requirementColumns = `id, epic_id, title, description, priority, status, created_at, updated_at`

// RequirementRow is one line of the requirement list.
type RequirementRow struct {
	Requirement
	EpicTitle     string            `json:"epic_title"`
	TestCaseCount int               `json:"test_case_count"`
	TestStatus    RequirementStatus `json:"test_status"`
}

// TestCaseRow is one linked test case on the requirement page (FR-08).
type TestCaseRow struct {
	TestCase
	StepCount int        `json:"step_count"`
	Status    TestStatus `json:"status"`
}

// scanRequirement reads one row in the order of requirementColumns. The column
// "status" goes into State: it is the writing state, not the test status.
func scanRequirement(row *sql.Row) (Requirement, error) {
	var q Requirement
	err := row.Scan(&q.ID, &q.EpicID, &q.Title, &q.Description, &q.Priority, &q.State, &q.CreatedAt, &q.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Requirement{}, ErrNotFound
	}
	return q, err
}

// ListRequirements returns the requirements of a project that match the
// filter. Stored fields are filtered in SQL. The test status is derived, so it
// is read for all rows with one call and then filtered in Go.
func (s *Store) ListRequirements(ctx context.Context, projectID int64, filter RequirementFilter) ([]RequirementRow, error) {
	where, args := requirementWhere(projectID, filter)
	rows, err := s.db.QueryContext(ctx,
		`SELECT r.id, r.epic_id, r.title, r.description, r.priority, r.status,
		        r.created_at, r.updated_at, e.title,
		        (SELECT count(*) FROM test_cases t WHERE t.requirement_id = r.id)
		 FROM requirements r
		 JOIN epics e ON e.id = r.epic_id
		 WHERE `+where+`
		 ORDER BY r.id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []RequirementRow{}
	ids := []int64{}
	for rows.Next() {
		var q RequirementRow
		if err := rows.Scan(&q.ID, &q.EpicID, &q.Title, &q.Description, &q.Priority, &q.State,
			&q.CreatedAt, &q.UpdatedAt, &q.EpicTitle, &q.TestCaseCount); err != nil {
			return nil, err
		}
		list = append(list, q)
		ids = append(ids, q.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	statuses, err := s.RequirementStatuses(ctx, ids)
	if err != nil {
		return nil, err
	}
	for i := range list {
		list[i].TestStatus = statuses[list[i].ID]
	}
	return filterByTestStatus(list, filter.TestStatus), nil
}

// filterByTestStatus keeps the rows with the wanted status; "" keeps all.
func filterByTestStatus(list []RequirementRow, want RequirementStatus) []RequirementRow {
	if want == "" {
		return list
	}
	kept := []RequirementRow{}
	for _, q := range list {
		if q.TestStatus == want {
			kept = append(kept, q)
		}
	}
	return kept
}

// GetRequirement returns one requirement, or ErrNotFound.
func (s *Store) GetRequirement(ctx context.Context, id int64) (Requirement, error) {
	return scanRequirement(s.db.QueryRowContext(ctx,
		`SELECT `+requirementColumns+` FROM requirements WHERE id = $1`, id))
}

// CreateRequirement saves a requirement and its criteria in one transaction:
// either everything is saved or nothing is.
func (s *Store) CreateRequirement(ctx context.Context, epicID int64, in RequirementInput) (Requirement, error) {
	e, err := s.GetEpic(ctx, epicID)
	if err != nil {
		return Requirement{}, err
	}
	if _, err := s.ActiveProject(ctx, e.ProjectID); err != nil {
		return Requirement{}, err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Requirement{}, err
	}
	defer tx.Rollback() //nolint:errcheck // does nothing after Commit

	q, err := scanRequirement(tx.QueryRowContext(ctx,
		`INSERT INTO requirements (epic_id, title, description, priority, status)
		 VALUES ($1, $2, $3, $4, $5)
		 RETURNING `+requirementColumns, epicID, in.Title, in.Description, in.Priority, in.State))
	if err != nil {
		return Requirement{}, err
	}
	if err := insertCriteria(ctx, tx, q.ID, in.AcceptanceCriteria); err != nil {
		return Requirement{}, err
	}
	return q, tx.Commit()
}

// UpdateRequirement changes a requirement in one transaction.
//   - AcceptanceCriteria: a list replaces all old criteria; nil keeps them.
//   - EpicID: moves the requirement to another epic of the same project; nil
//     keeps the epic.
func (s *Store) UpdateRequirement(ctx context.Context, id int64, in RequirementInput) (Requirement, error) {
	path, err := s.RequirementPath(ctx, id)
	if err != nil {
		return Requirement{}, err
	}
	if path.Project.Archived {
		return Requirement{}, ErrProjectArchived
	}
	epicID := path.Epic.ID
	if in.EpicID != nil {
		target, err := s.GetEpic(ctx, *in.EpicID)
		if err != nil && !errors.Is(err, ErrNotFound) {
			return Requirement{}, err
		}
		// A missing epic has ProjectID 0, so it fails this check too.
		if target.ProjectID != path.Project.ID {
			return Requirement{}, ErrEpicNotInProject
		}
		epicID = target.ID
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Requirement{}, err
	}
	defer tx.Rollback() //nolint:errcheck // does nothing after Commit

	q, err := scanRequirement(tx.QueryRowContext(ctx,
		`UPDATE requirements
		 SET epic_id = $2, title = $3, description = $4, priority = $5, status = $6, updated_at = now()
		 WHERE id = $1
		 RETURNING `+requirementColumns, id, epicID, in.Title, in.Description, in.Priority, in.State))
	if err != nil {
		return Requirement{}, err
	}
	if in.AcceptanceCriteria != nil {
		if _, err := tx.ExecContext(ctx,
			`DELETE FROM acceptance_criteria WHERE requirement_id = $1`, id); err != nil {
			return Requirement{}, err
		}
		if err := insertCriteria(ctx, tx, id, in.AcceptanceCriteria); err != nil {
			return Requirement{}, err
		}
	}
	return q, tx.Commit()
}

// insertCriteria writes the criteria with positions 1, 2, 3...
func insertCriteria(ctx context.Context, tx *sql.Tx, requirementID int64, criteria []string) error {
	for i, text := range criteria {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO acceptance_criteria (requirement_id, position, text) VALUES ($1, $2, $3)`,
			requirementID, i+1, text); err != nil {
			return err
		}
	}
	return nil
}

// RequirementPath is a requirement with its parents. Screens use it for the
// breadcrumb, and writes use it to check that the project is not archived.
type RequirementPath struct {
	Project     Project
	Epic        Epic
	Requirement Requirement
}

// RequirementPath reads a requirement, its epic and its project.
func (s *Store) RequirementPath(ctx context.Context, requirementID int64) (RequirementPath, error) {
	q, err := s.GetRequirement(ctx, requirementID)
	if err != nil {
		return RequirementPath{}, err
	}
	p, e, err := s.epicWithProject(ctx, q.EpicID)
	return RequirementPath{p, e, q}, err
}

// ListCriteria returns the acceptance criteria of a requirement in order.
func (s *Store) ListCriteria(ctx context.Context, requirementID int64) ([]AcceptanceCriterion, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, requirement_id, position, text FROM acceptance_criteria
		 WHERE requirement_id = $1 ORDER BY position, id`, requirementID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	criteria := []AcceptanceCriterion{}
	for rows.Next() {
		var c AcceptanceCriterion
		if err := rows.Scan(&c.ID, &c.RequirementID, &c.Position, &c.Text); err != nil {
			return nil, err
		}
		criteria = append(criteria, c)
	}
	return criteria, rows.Err()
}

// AddCriterion adds one criterion at the end of the list.
func (s *Store) AddCriterion(ctx context.Context, requirementID int64, text string) (AcceptanceCriterion, error) {
	path, err := s.RequirementPath(ctx, requirementID)
	if err != nil {
		return AcceptanceCriterion{}, err
	}
	if path.Project.Archived {
		return AcceptanceCriterion{}, ErrProjectArchived
	}
	c := AcceptanceCriterion{RequirementID: requirementID, Text: text}
	err = s.db.QueryRowContext(ctx,
		`INSERT INTO acceptance_criteria (requirement_id, position, text)
		 SELECT $1, COALESCE(MAX(position), 0) + 1, $2
		 FROM acceptance_criteria WHERE requirement_id = $1
		 RETURNING id, position`, requirementID, text).Scan(&c.ID, &c.Position)
	return c, err
}

// DeleteCriterion removes one criterion and returns the id of its requirement.
// The other positions keep their values: only their order matters.
func (s *Store) DeleteCriterion(ctx context.Context, id int64) (int64, error) {
	var requirementID int64
	err := s.db.QueryRowContext(ctx,
		`SELECT requirement_id FROM acceptance_criteria WHERE id = $1`, id).Scan(&requirementID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNotFound
	}
	if err != nil {
		return 0, err
	}
	path, err := s.RequirementPath(ctx, requirementID)
	if err != nil {
		return 0, err
	}
	if path.Project.Archived {
		return 0, ErrProjectArchived
	}
	_, err = s.db.ExecContext(ctx, `DELETE FROM acceptance_criteria WHERE id = $1`, id)
	return requirementID, err
}

// RequirementTestCases returns the test cases linked to a requirement, with
// the number of steps and the derived status of each one (FR-08).
func (s *Store) RequirementTestCases(ctx context.Context, requirementID int64) ([]TestCaseRow, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT t.id, t.requirement_id, t.title, t.description, t.preconditions,
		        t.copied_from_id, t.created_at, t.updated_at,
		        (SELECT count(*) FROM test_steps st WHERE st.test_case_id = t.id)
		 FROM test_cases t
		 WHERE t.requirement_id = $1
		 ORDER BY t.id`, requirementID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []TestCaseRow{}
	for rows.Next() {
		var t TestCaseRow
		if err := rows.Scan(&t.ID, &t.RequirementID, &t.Title, &t.Description, &t.Preconditions,
			&t.CopiedFromID, &t.CreatedAt, &t.UpdatedAt, &t.StepCount); err != nil {
			return nil, err
		}
		list = append(list, t)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range list {
		if list[i].Status, err = s.TestCaseStatus(ctx, list[i].ID); err != nil {
			return nil, err
		}
	}
	return list, nil
}
