package main

import (
	"context"
	"errors"
	"testing"
)

// These tests need TEST_DATABASE_URL; without it newTestStore skips them.

func TestProjectStoreArchiveRules(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()

	old, err := s.CreateProject(ctx, ProjectInput{Name: "Tracker"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateProject(ctx, ProjectInput{Name: "TRACKER"}); !errors.Is(err, ErrProjectNameTaken) {
		t.Fatalf("same name in capitals: err = %v, want ErrProjectNameTaken", err)
	}
	if _, err := s.ArchiveProject(ctx, old.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UpdateProject(ctx, old.ID, ProjectInput{Name: "New"}); !errors.Is(err, ErrProjectArchived) {
		t.Fatalf("edit archived: err = %v, want ErrProjectArchived", err)
	}

	// An archived project does not block its name...
	if _, err := s.CreateProject(ctx, ProjectInput{Name: "tracker"}); err != nil {
		t.Fatalf("name of an archived project should be free: %v", err)
	}
	// ...but then it cannot come back with the same name.
	if _, err := s.UnarchiveProject(ctx, old.ID); !errors.Is(err, ErrProjectNameTaken) {
		t.Fatalf("unarchive: err = %v, want ErrProjectNameTaken", err)
	}
}

func TestProjectStoreUpdate(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	p, err := s.CreateProject(ctx, ProjectInput{Name: "Tracker"})
	if err != nil {
		t.Fatal(err)
	}
	// Keeping its own name is allowed.
	got, err := s.UpdateProject(ctx, p.ID, ProjectInput{Name: "Tracker", Description: "new"})
	if err != nil {
		t.Fatal(err)
	}
	if got.Description != "new" || !got.UpdatedAt.After(p.UpdatedAt) {
		t.Errorf("update was not saved: %+v", got)
	}
	if _, err := s.UpdateProject(ctx, p.ID+100, ProjectInput{Name: "X"}); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing project: err = %v, want ErrNotFound", err)
	}
}
