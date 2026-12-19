package main

import (
	"context"
	"net/http"
)

// FR-14–17 sprints. Owner: Emirhan.
// Register every route of this part here; app.go already calls this method.
// Example:
//
//	mux.HandleFunc("GET /projects/{id}/sprints", a.sprintList)
func (a *App) registerSprintRoutes(mux *http.ServeMux) {
}

// RequirementIDsInSprint returns the ids of the requirements in a sprint.
// Murat's sprint board calls it.
// TODO(Emirhan): implement (move to sprints_store.go). Placeholder until then.
func (s *Store) RequirementIDsInSprint(ctx context.Context, sprintID int64) ([]int64, error) {
	return nil, nil
}

// ActiveSprint returns the active sprint of a project, or nil, nil if none.
// Murat's run screen offers it as the default sprint.
// TODO(Emirhan): implement (move to sprints_store.go). Placeholder until then.
func (s *Store) ActiveSprint(ctx context.Context, projectID int64) (*Sprint, error) {
	return nil, nil
}
