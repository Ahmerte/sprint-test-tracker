package main

import (
	"context"
	"net/http"
)

// FR-09–13 test cases and steps. Owner: Umut.
// Register every route of this part here; app.go already calls this method.
// Example:
//
//	mux.HandleFunc("GET /testcases/{id}", a.testCaseDetail)
func (a *App) registerTestCaseRoutes(mux *http.ServeMux) {
}

// StepsForTestCase returns the steps of a test case ordered by position.
// Murat's run screen calls it.
// TODO(Umut): implement (move to testcases_store.go). Placeholder until then.
func (s *Store) StepsForTestCase(ctx context.Context, testCaseID int64) ([]TestStep, error) {
	return nil, nil
}
