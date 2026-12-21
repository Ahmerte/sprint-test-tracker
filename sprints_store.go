package main

import (
	"context"
	"database/sql"
	"errors"
)

// FR-14–17 sprints: SQL. Owner: Emirhan.
// Every query uses parameters ($1, $2), so user input never becomes SQL text.
//
// Dates: start_date and end_date are SQL DATE (a calendar day, no time and no
// time zone). We write them as "YYYY-MM-DD" strings, and pgx reads a DATE into
// a time.Time at midnight UTC. Formatting that value with DateLayout always
// gives back the same day, so no time zone can move a sprint by one day.

// sprintColumns is the column list that scanSprint expects, in this order.
const sprintColumns = `id, project_id, name, start_date, end_date, status`

// SprintRow is one line of the sprint list.
type SprintRow struct {
	Sprint
	RequirementCount int
}

// SprintPath is a sprint with its project, for the breadcrumb and the
// "archived project" check.
type SprintPath struct {
	Project Project
	Sprint  Sprint
}

// SprintRequirementRow is one requirement inside a sprint, with its derived
// test status (verified / failed / waiting_for_tests).
type SprintRequirementRow struct {
	Requirement
	EpicTitle  string            `json:"epic_title"`
	TestStatus RequirementStatus `json:"test_status"`
}

// scanSprint reads one row in the order of sprintColumns.
func scanSprint(row interface{ Scan(...any) error }) (Sprint, error) {
	var sp Sprint
	err := row.Scan(&sp.ID, &sp.ProjectID, &sp.Name, &sp.StartDate, &sp.EndDate, &sp.Status)
	if errors.Is(err, sql.ErrNoRows) {
		return Sprint{}, ErrNotFound
	}
	return sp, err
}

// ListSprints returns the sprints of a project with their requirement count:
// the active sprint first, then planned, then completed; by start date inside
// each group.
func (s *Store) ListSprints(ctx context.Context, projectID int64) ([]SprintRow, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT s.id, s.project_id, s.name, s.start_date, s.end_date, s.status,
		        (SELECT count(*) FROM sprint_requirements sr WHERE sr.sprint_id = s.id)
		 FROM sprints s
		 WHERE s.project_id = $1
		 ORDER BY CASE s.status WHEN 'active' THEN 0 WHEN 'planned' THEN 1 ELSE 2 END,
		          s.start_date, s.id`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []SprintRow
	for rows.Next() {
		var r SprintRow
		if err := rows.Scan(&r.ID, &r.ProjectID, &r.Name, &r.StartDate, &r.EndDate, &r.Status, &r.RequirementCount); err != nil {
			return nil, err
		}
		list = append(list, r)
	}
	return list, rows.Err()
}

// GetSprint reads one sprint. Returns ErrNotFound when it does not exist.
func (s *Store) GetSprint(ctx context.Context, id int64) (Sprint, error) {
	return scanSprint(s.db.QueryRowContext(ctx, `SELECT `+sprintColumns+` FROM sprints WHERE id = $1`, id))
}

// SprintPath reads a sprint and its project.
func (s *Store) SprintPath(ctx context.Context, id int64) (SprintPath, error) {
	sp, err := s.GetSprint(ctx, id)
	if err != nil {
		return SprintPath{}, err
	}
	p, err := s.GetProject(ctx, sp.ProjectID)
	return SprintPath{p, sp}, err
}

// checkSprintName returns ErrSprintNameTaken when another sprint of the
// project has this name, ignoring upper and lower case. exceptID is the sprint
// being edited (0 for a new sprint), so it does not conflict with itself.
func checkSprintName(ctx context.Context, tx *sql.Tx, projectID int64, name string, exceptID int64) error {
	var taken bool
	err := tx.QueryRowContext(ctx,
		`SELECT EXISTS (
		   SELECT 1 FROM sprints
		   WHERE project_id = $1 AND lower(name) = lower($2) AND id <> $3)`,
		projectID, name, exceptID).Scan(&taken)
	if err != nil {
		return err
	}
	if taken {
		return ErrSprintNameTaken
	}
	return nil
}

// lockProject locks the project row until the transaction ends and returns
// ErrProjectArchived if it is archived. Holding this lock makes two sprint
// writes of the same project wait for each other, so the name check and the
// "one active sprint" check cannot both pass at the same moment.
func lockProject(ctx context.Context, tx *sql.Tx, projectID int64) error {
	var archived bool
	err := tx.QueryRowContext(ctx, `SELECT archived FROM projects WHERE id = $1 FOR UPDATE`, projectID).Scan(&archived)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if archived {
		return ErrProjectArchived
	}
	return nil
}

// lockSprint reads a sprint inside a transaction and locks its project (see
// lockProject). It fails for a missing sprint or an archived project.
func lockSprint(ctx context.Context, tx *sql.Tx, id int64) (Sprint, error) {
	sp, err := scanSprint(tx.QueryRowContext(ctx, `SELECT `+sprintColumns+` FROM sprints WHERE id = $1`, id))
	if err != nil {
		return Sprint{}, err
	}
	if err := lockProject(ctx, tx, sp.ProjectID); err != nil {
		return Sprint{}, err
	}
	// Read again: another request may have changed the sprint while we waited
	// for the lock.
	return scanSprint(tx.QueryRowContext(ctx, `SELECT `+sprintColumns+` FROM sprints WHERE id = $1`, id))
}

// lockEditableSprint is lockSprint plus the rule that a completed sprint is
// read-only (no edit, no add, no remove).
func lockEditableSprint(ctx context.Context, tx *sql.Tx, id int64) (Sprint, error) {
	sp, err := lockSprint(ctx, tx, id)
	if err == nil && sp.Status == SprintCompleted {
		err = ErrSprintCompleted
	}
	return sp, err
}

// inTx runs fn in one transaction: commit when fn returns nil, otherwise
// roll back. Every write of this part goes through it.
func (s *Store) inTx(ctx context.Context, fn func(tx *sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		tx.Rollback() //nolint:errcheck // the first error is the one that matters
		return err
	}
	return tx.Commit()
}

// CreateSprint adds a planned sprint to a project (FR-14).
func (s *Store) CreateSprint(ctx context.Context, projectID int64, in SprintInput) (Sprint, error) {
	var sp Sprint
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		if err := lockProject(ctx, tx, projectID); err != nil {
			return err
		}
		if err := checkSprintName(ctx, tx, projectID, in.Name, 0); err != nil {
			return err
		}
		var err error
		sp, err = scanSprint(tx.QueryRowContext(ctx,
			`INSERT INTO sprints (project_id, name, start_date, end_date, status)
			 VALUES ($1, $2, $3, $4, 'planned')
			 RETURNING `+sprintColumns,
			projectID, in.Name, in.StartDate.Format(DateLayout), in.EndDate.Format(DateLayout)))
		return err
	})
	return sp, err
}

// UpdateSprint changes the name and dates of a planned or active sprint
// (FR-14). A completed sprint answers ErrSprintCompleted.
func (s *Store) UpdateSprint(ctx context.Context, id int64, in SprintInput) (Sprint, error) {
	var sp Sprint
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		cur, err := lockEditableSprint(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := checkSprintName(ctx, tx, cur.ProjectID, in.Name, id); err != nil {
			return err
		}
		sp, err = scanSprint(tx.QueryRowContext(ctx,
			`UPDATE sprints SET name = $2, start_date = $3, end_date = $4, updated_at = now()
			 WHERE id = $1
			 RETURNING `+sprintColumns,
			id, in.Name, in.StartDate.Format(DateLayout), in.EndDate.Format(DateLayout)))
		return err
	})
	return sp, err
}

// AddRequirementsToSprint puts requirements into a sprint (FR-15), all or
// none. Each one must be in the sprint's project (else 400) and not already in
// the sprint (else 409). A requirement may also be in other sprints.
func (s *Store) AddRequirementsToSprint(ctx context.Context, sprintID int64, requirementIDs []int64) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		sp, err := lockEditableSprint(ctx, tx, sprintID)
		if err != nil {
			return err
		}
		for _, reqID := range requirementIDs {
			if err := addRequirement(ctx, tx, sp, reqID); err != nil {
				return err
			}
		}
		return nil
	})
}

// addRequirement inserts one sprint_requirements row after the project check.
func addRequirement(ctx context.Context, tx *sql.Tx, sp Sprint, reqID int64) error {
	// requirements -> epics gives the project of the requirement.
	var projectID int64
	err := tx.QueryRowContext(ctx,
		`SELECT e.project_id FROM requirements r JOIN epics e ON e.id = r.epic_id WHERE r.id = $1`,
		reqID).Scan(&projectID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if projectID != sp.ProjectID {
		return ErrRequirementNotInProject
	}
	// ON CONFLICT DO NOTHING: when the pair already exists nothing is inserted
	// and RowsAffected is 0, which we report as "already in this sprint".
	res, err := tx.ExecContext(ctx,
		`INSERT INTO sprint_requirements (sprint_id, requirement_id) VALUES ($1, $2)
		 ON CONFLICT (sprint_id, requirement_id) DO NOTHING`, sp.ID, reqID)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return ErrAlreadyInSprint
	}
	return nil
}

// RemoveRequirementFromSprint takes a requirement out of a sprint (FR-16).
// Only the sprint_requirements row is deleted: the requirement, its test cases
// and its run history stay. ErrNotFound when it was not in the sprint.
func (s *Store) RemoveRequirementFromSprint(ctx context.Context, sprintID, requirementID int64) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := lockEditableSprint(ctx, tx, sprintID); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx,
			`DELETE FROM sprint_requirements WHERE sprint_id = $1 AND requirement_id = $2`,
			sprintID, requirementID)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil {
			return err
		} else if n == 0 {
			return ErrNotFound
		}
		return nil
	})
}

// SetSprintStatus moves a sprint to a new status (FR-17). The rules:
// only planned -> active -> completed; an empty sprint cannot start; a
// project has at most one active sprint.
func (s *Store) SetSprintStatus(ctx context.Context, id int64, to SprintStatus) (Sprint, error) {
	var sp Sprint
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		cur, err := lockSprint(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := canTransition(cur.Status, to); err != nil {
			return err
		}
		if to == SprintActive {
			if err := checkCanStart(ctx, tx, cur); err != nil {
				return err
			}
		}
		sp, err = scanSprint(tx.QueryRowContext(ctx,
			`UPDATE sprints SET status = $2, updated_at = now() WHERE id = $1 RETURNING `+sprintColumns,
			id, to))
		// The partial unique index one_active_sprint_per_project is the last
		// guard. The project lock above already stops two starts at once, but
		// if the index still fires, the user gets the same clear message.
		if isUniqueViolation(err) {
			return ErrAnotherSprintActive
		}
		return err
	})
	return sp, err
}

// checkCanStart checks the two rules of starting a sprint: it has at least
// one requirement, and no other sprint of the project is active.
func checkCanStart(ctx context.Context, tx *sql.Tx, sp Sprint) error {
	var hasRequirements, otherActive bool
	err := tx.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM sprint_requirements WHERE sprint_id = $1),
		        EXISTS (SELECT 1 FROM sprints WHERE project_id = $2 AND status = 'active' AND id <> $1)`,
		sp.ID, sp.ProjectID).Scan(&hasRequirements, &otherActive)
	if err != nil {
		return err
	}
	if !hasRequirements {
		return ErrSprintEmpty
	}
	if otherActive {
		return ErrAnotherSprintActive
	}
	return nil
}

// SprintRequirements returns the requirements in a sprint with their derived
// status. All statuses come from one RequirementStatuses call (no N+1).
func (s *Store) SprintRequirements(ctx context.Context, sprintID int64) ([]SprintRequirementRow, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT r.id, r.epic_id, r.title, r.description, r.priority, r.status,
		        r.created_at, r.updated_at, e.title
		 FROM sprint_requirements sr
		 JOIN requirements r ON r.id = sr.requirement_id
		 JOIN epics e ON e.id = r.epic_id
		 WHERE sr.sprint_id = $1
		 ORDER BY e.title, e.id, r.id`, sprintID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []SprintRequirementRow
	var ids []int64
	for rows.Next() {
		var r SprintRequirementRow
		if err := rows.Scan(&r.ID, &r.EpicID, &r.Title, &r.Description, &r.Priority, &r.State,
			&r.CreatedAt, &r.UpdatedAt, &r.EpicTitle); err != nil {
			return nil, err
		}
		list = append(list, r)
		ids = append(ids, r.ID)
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
	return list, nil
}

// AddableRequirements lists the requirements of the sprint's project that are
// not in this sprint yet and not deprecated, grouped by epic (FR-15 screen).
func (s *Store) AddableRequirements(ctx context.Context, sp Sprint) ([]EpicGroup, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT r.id, r.epic_id, r.title, r.description, r.priority, r.status,
		        r.created_at, r.updated_at, e.title
		 FROM requirements r
		 JOIN epics e ON e.id = r.epic_id
		 WHERE e.project_id = $1
		   AND r.status <> 'deprecated'
		   AND NOT EXISTS (SELECT 1 FROM sprint_requirements sr
		                   WHERE sr.sprint_id = $2 AND sr.requirement_id = r.id)
		 ORDER BY e.title, e.id, r.id`, sp.ProjectID, sp.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []requirementWithEpic
	for rows.Next() {
		var r requirementWithEpic
		if err := rows.Scan(&r.ID, &r.EpicID, &r.Title, &r.Description, &r.Priority, &r.State,
			&r.CreatedAt, &r.UpdatedAt, &r.EpicTitle); err != nil {
			return nil, err
		}
		list = append(list, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return groupByEpic(list), nil
}

// RequirementIDsInSprint returns the ids of the requirements in a sprint.
// Murat's sprint board calls it. An unknown sprint gives an empty list.
func (s *Store) RequirementIDsInSprint(ctx context.Context, sprintID int64) ([]int64, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT requirement_id FROM sprint_requirements WHERE sprint_id = $1 ORDER BY requirement_id`, sprintID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// ActiveSprint returns the active sprint of a project, or nil, nil if none.
// Murat's run screen offers it as the default sprint.
func (s *Store) ActiveSprint(ctx context.Context, projectID int64) (*Sprint, error) {
	sp, err := scanSprint(s.db.QueryRowContext(ctx,
		`SELECT `+sprintColumns+` FROM sprints WHERE project_id = $1 AND status = 'active'`, projectID))
	if errors.Is(err, ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &sp, nil
}
