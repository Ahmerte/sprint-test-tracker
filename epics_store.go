package main

import (
	"context"
	"database/sql"
	"errors"
)

// SQL for epics (FR-04).

// byPriority sorts high, medium, low. The names alone would sort
// alphabetically (high, low, medium), so each one gets a number.
const byPriority = `CASE priority WHEN 'high' THEN 1 WHEN 'medium' THEN 2 ELSE 3 END`

const epicColumns = `id, project_id, title, description, priority, created_at, updated_at`

// EpicSummary is an epic with the number of requirements under it.
type EpicSummary struct {
	Epic
	RequirementCount int `json:"requirement_count"`
}

// scanEpic reads one row in the order of epicColumns.
func scanEpic(row *sql.Row) (Epic, error) {
	var e Epic
	err := row.Scan(&e.ID, &e.ProjectID, &e.Title, &e.Description, &e.Priority, &e.CreatedAt, &e.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Epic{}, ErrNotFound
	}
	return e, err
}

// ListEpics returns the epics of a project: high priority first, and in
// creation order inside the same priority.
func (s *Store) ListEpics(ctx context.Context, projectID int64) ([]EpicSummary, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+epicColumns+`,
		        (SELECT count(*) FROM requirements r WHERE r.epic_id = epics.id)
		 FROM epics
		 WHERE project_id = $1
		 ORDER BY `+byPriority+`, id`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	epics := []EpicSummary{}
	for rows.Next() {
		var e EpicSummary
		if err := rows.Scan(&e.ID, &e.ProjectID, &e.Title, &e.Description, &e.Priority,
			&e.CreatedAt, &e.UpdatedAt, &e.RequirementCount); err != nil {
			return nil, err
		}
		epics = append(epics, e)
	}
	return epics, rows.Err()
}

// GetEpic returns one epic, or ErrNotFound.
func (s *Store) GetEpic(ctx context.Context, id int64) (Epic, error) {
	return scanEpic(s.db.QueryRowContext(ctx,
		`SELECT `+epicColumns+` FROM epics WHERE id = $1`, id))
}

// CreateEpic saves a new epic in an active project.
func (s *Store) CreateEpic(ctx context.Context, projectID int64, in EpicInput) (Epic, error) {
	if _, err := s.ActiveProject(ctx, projectID); err != nil {
		return Epic{}, err
	}
	return scanEpic(s.db.QueryRowContext(ctx,
		`INSERT INTO epics (project_id, title, description, priority)
		 VALUES ($1, $2, $3, $4)
		 RETURNING `+epicColumns, projectID, in.Title, in.Description, in.Priority))
}

// UpdateEpic changes an epic of an active project.
func (s *Store) UpdateEpic(ctx context.Context, id int64, in EpicInput) (Epic, error) {
	e, err := s.GetEpic(ctx, id)
	if err != nil {
		return Epic{}, err
	}
	if _, err := s.ActiveProject(ctx, e.ProjectID); err != nil {
		return Epic{}, err
	}
	return scanEpic(s.db.QueryRowContext(ctx,
		`UPDATE epics SET title = $2, description = $3, priority = $4, updated_at = now()
		 WHERE id = $1
		 RETURNING `+epicColumns, id, in.Title, in.Description, in.Priority))
}
