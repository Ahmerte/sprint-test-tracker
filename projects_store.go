package main

import (
	"context"
	"database/sql"
	"errors"
)

// SQL for projects (FR-01 to FR-03). Every query uses parameters ($1, $2), so
// user input never becomes part of the SQL text.

var (
	// ErrProjectArchived means the project is read-only. Handlers answer 409.
	ErrProjectArchived = errors.New("project is archived and read-only")
	// ErrProjectNameTaken means another active project has this name (409).
	ErrProjectNameTaken = errors.New("A project with this name already exists")
)

// projectColumns is the column list that scanProject expects, in this order.
const projectColumns = `id, name, description, archived, created_at, updated_at`

// scanProject reads one row into a Project. Both *sql.Row and *sql.Rows have a
// Scan method, so the same function works for one row and for a list.
func scanProject(row interface{ Scan(...any) error }) (Project, error) {
	var p Project
	err := row.Scan(&p.ID, &p.Name, &p.Description, &p.Archived, &p.CreatedAt, &p.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Project{}, ErrNotFound
	}
	return p, err
}

// ListProjects returns active projects, newest first. With includeArchived it
// also returns archived ones, after the active ones.
func (s *Store) ListProjects(ctx context.Context, includeArchived bool) ([]Project, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+projectColumns+` FROM projects
		 WHERE NOT archived OR $1
		 ORDER BY archived, id DESC`, includeArchived)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	projects := []Project{} // not nil, so the API sends [] and not null
	for rows.Next() {
		p, err := scanProject(rows)
		if err != nil {
			return nil, err
		}
		projects = append(projects, p)
	}
	return projects, rows.Err()
}

// GetProject returns one project, or ErrNotFound.
func (s *Store) GetProject(ctx context.Context, id int64) (Project, error) {
	return scanProject(s.db.QueryRowContext(ctx,
		`SELECT `+projectColumns+` FROM projects WHERE id = $1`, id))
}

// ActiveProject returns a project that may be changed. It is the check before
// every write below a project: ErrProjectArchived when it is read-only.
func (s *Store) ActiveProject(ctx context.Context, id int64) (Project, error) {
	p, err := s.GetProject(ctx, id)
	if err != nil {
		return Project{}, err
	}
	if p.Archived {
		return Project{}, ErrProjectArchived
	}
	return p, nil
}

// CreateProject saves a new project. The input must already be validated.
func (s *Store) CreateProject(ctx context.Context, in ProjectInput) (Project, error) {
	if err := s.checkProjectName(ctx, in.Name, 0); err != nil {
		return Project{}, err
	}
	p, err := scanProject(s.db.QueryRowContext(ctx,
		`INSERT INTO projects (name, description) VALUES ($1, $2)
		 RETURNING `+projectColumns, in.Name, in.Description))
	if isUniqueViolation(err) {
		return Project{}, ErrProjectNameTaken
	}
	return p, err
}

// UpdateProject changes the name and description of an active project.
func (s *Store) UpdateProject(ctx context.Context, id int64, in ProjectInput) (Project, error) {
	if _, err := s.ActiveProject(ctx, id); err != nil {
		return Project{}, err
	}
	if err := s.checkProjectName(ctx, in.Name, id); err != nil {
		return Project{}, err
	}
	p, err := scanProject(s.db.QueryRowContext(ctx,
		`UPDATE projects SET name = $2, description = $3, updated_at = now()
		 WHERE id = $1 AND NOT archived
		 RETURNING `+projectColumns, id, in.Name, in.Description))
	if errors.Is(err, ErrNotFound) {
		// The project existed above, so it was archived in between.
		return Project{}, ErrProjectArchived
	}
	if isUniqueViolation(err) {
		return Project{}, ErrProjectNameTaken
	}
	return p, err
}

// ArchiveProject makes a project read-only. Archiving twice is not an error.
func (s *Store) ArchiveProject(ctx context.Context, id int64) (Project, error) {
	return scanProject(s.db.QueryRowContext(ctx,
		`UPDATE projects SET archived = TRUE, updated_at = now()
		 WHERE id = $1
		 RETURNING `+projectColumns, id))
}

// UnarchiveProject makes a project editable again. It fails with
// ErrProjectNameTaken when an active project got the same name meanwhile.
func (s *Store) UnarchiveProject(ctx context.Context, id int64) (Project, error) {
	p, err := s.GetProject(ctx, id)
	if err != nil {
		return Project{}, err
	}
	if err := s.checkProjectName(ctx, p.Name, id); err != nil {
		return Project{}, err
	}
	p, err = scanProject(s.db.QueryRowContext(ctx,
		`UPDATE projects SET archived = FALSE, updated_at = now()
		 WHERE id = $1
		 RETURNING `+projectColumns, id))
	if isUniqueViolation(err) {
		return Project{}, ErrProjectNameTaken
	}
	return p, err
}

// checkProjectName returns ErrProjectNameTaken when another active project has
// this name, ignoring upper and lower case. exceptID is the project being
// edited, so it does not conflict with itself; use 0 for a new project.
func (s *Store) checkProjectName(ctx context.Context, name string, exceptID int64) error {
	var taken bool
	err := s.db.QueryRowContext(ctx,
		`SELECT EXISTS (
		   SELECT 1 FROM projects
		   WHERE NOT archived AND lower(name) = lower($1) AND id <> $2)`,
		name, exceptID).Scan(&taken)
	if err != nil {
		return err
	}
	if taken {
		return ErrProjectNameTaken
	}
	return nil
}
