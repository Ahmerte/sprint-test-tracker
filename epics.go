package main

import (
	"context"
	"fmt"
	"net/http"
)

// Screens and API for epics (FR-04). Owner: Adnan.

// registerEpicRoutes is called by registerProjectRoutes.
func (a *App) registerEpicRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /projects/{id}/epics/new", a.epicNew)
	mux.HandleFunc("POST /projects/{id}/epics", a.epicCreate)
	mux.HandleFunc("GET /epics/{id}", a.epicDetail)
	mux.HandleFunc("GET /epics/{id}/edit", a.epicEdit)
	mux.HandleFunc("POST /epics/{id}/edit", a.epicUpdate)

	mux.HandleFunc("GET /api/projects/{id}/epics", a.apiEpicList)
	mux.HandleFunc("POST /api/projects/{id}/epics", a.apiEpicCreate)
	mux.HandleFunc("GET /api/epics/{id}", a.apiEpicGet)
	mux.HandleFunc("PUT /api/epics/{id}", a.apiEpicUpdate)
}

// --- screens ---

// epicDetailPage is the data of epic_detail.html.
type epicDetailPage struct {
	Project      Project
	Epic         Epic
	Requirements []RequirementRow
}

// epicFormPage is the data of epic_form.html. Epic is nil for a new epic.
type epicFormPage struct {
	Project Project
	Epic    *Epic
	Input   EpicInput
	Error   string
}

// epicWithProject reads an epic and the project it belongs to.
func (s *Store) epicWithProject(ctx context.Context, epicID int64) (Project, Epic, error) {
	e, err := s.GetEpic(ctx, epicID)
	if err != nil {
		return Project{}, Epic{}, err
	}
	p, err := s.GetProject(ctx, e.ProjectID)
	return p, e, err
}

// epicInputFromForm copies the form fields of an epic.
func epicInputFromForm(r *http.Request) EpicInput {
	return EpicInput{
		Title:       r.PostForm.Get("title"),
		Description: r.PostForm.Get("description"),
		Priority:    Priority(r.PostForm.Get("priority")),
	}
}

// epicNew shows the empty form.
func (a *App) epicNew(w http.ResponseWriter, r *http.Request) {
	id, ok := a.itemID(w, r)
	if !ok {
		return
	}
	p, err := a.store.ActiveProject(r.Context(), id)
	if err != nil {
		a.projectFail(w, r, err)
		return
	}
	a.renderPage(w, r, "epic_form", epicFormPage{Project: p, Input: EpicInput{Priority: PriorityMedium}})
}

// epicCreate saves the form and redirects to the new epic.
func (a *App) epicCreate(w http.ResponseWriter, r *http.Request) {
	id, ok := a.itemID(w, r)
	if !ok || !a.parseItemForm(w, r) {
		return
	}
	p, err := a.store.ActiveProject(r.Context(), id)
	if err != nil {
		a.projectFail(w, r, err)
		return
	}
	in := epicInputFromForm(r)
	in.setDefaults()
	if err := validateEpicInput(&in); err != nil {
		a.renderPageStatus(w, r, "epic_form", epicFormPage{p, nil, in, err.Error()}, http.StatusBadRequest)
		return
	}
	e, err := a.store.CreateEpic(r.Context(), id, in)
	if err != nil {
		a.projectFail(w, r, err)
		return
	}
	redirectToEpic(w, r, e.ID)
}

// redirectToEpic sends the browser to the epic page (Post/Redirect/Get).
func redirectToEpic(w http.ResponseWriter, r *http.Request, id int64) {
	http.Redirect(w, r, fmt.Sprintf("/epics/%d", id), http.StatusSeeOther)
}

// epicDetail shows an epic and its requirements.
func (a *App) epicDetail(w http.ResponseWriter, r *http.Request) {
	id, ok := a.itemID(w, r)
	if !ok {
		return
	}
	p, e, err := a.store.epicWithProject(r.Context(), id)
	if err != nil {
		a.projectFail(w, r, err)
		return
	}
	requirements, err := a.store.ListRequirements(r.Context(), p.ID, RequirementFilter{EpicID: id})
	if err != nil {
		a.projectFail(w, r, err)
		return
	}
	a.renderPage(w, r, "epic_detail", epicDetailPage{p, e, requirements})
}

// epicEdit shows the form filled with the current values.
func (a *App) epicEdit(w http.ResponseWriter, r *http.Request) {
	id, ok := a.itemID(w, r)
	if !ok {
		return
	}
	p, e, err := a.store.epicWithProject(r.Context(), id)
	if err == nil && p.Archived {
		err = ErrProjectArchived
	}
	if err != nil {
		a.projectFail(w, r, err)
		return
	}
	in := EpicInput{Title: e.Title, Description: e.Description, Priority: e.Priority}
	a.renderPage(w, r, "epic_form", epicFormPage{Project: p, Epic: &e, Input: in})
}

// epicUpdate saves the edit form and redirects to the epic.
func (a *App) epicUpdate(w http.ResponseWriter, r *http.Request) {
	id, ok := a.itemID(w, r)
	if !ok || !a.parseItemForm(w, r) {
		return
	}
	p, e, err := a.store.epicWithProject(r.Context(), id)
	if err == nil && p.Archived {
		err = ErrProjectArchived
	}
	if err != nil {
		a.projectFail(w, r, err)
		return
	}
	in := epicInputFromForm(r)
	if err := validateEpicInput(&in); err != nil {
		a.renderPageStatus(w, r, "epic_form", epicFormPage{p, &e, in, err.Error()}, http.StatusBadRequest)
		return
	}
	if _, err := a.store.UpdateEpic(r.Context(), id, in); err != nil {
		a.projectFail(w, r, err)
		return
	}
	redirectToEpic(w, r, id)
}

// --- JSON API ---

// apiEpicList answers GET /api/projects/{id}/epics, most important first.
func (a *App) apiEpicList(w http.ResponseWriter, r *http.Request) {
	id, ok := a.itemID(w, r)
	if !ok {
		return
	}
	// Without this check a missing project would look like an empty one.
	if _, err := a.store.GetProject(r.Context(), id); err != nil {
		a.projectFail(w, r, err)
		return
	}
	epics, err := a.store.ListEpics(r.Context(), id)
	a.sendItem(w, r, epics, err)
}

// apiEpicCreate answers POST /api/projects/{id}/epics.
func (a *App) apiEpicCreate(w http.ResponseWriter, r *http.Request) {
	id, ok := a.itemID(w, r)
	if !ok {
		return
	}
	var in EpicInput
	err := decodeJSON(w, r, &in)
	if err == nil {
		in.setDefaults()
		err = validateEpicInput(&in)
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	e, err := a.store.CreateEpic(r.Context(), id, in)
	if err != nil {
		a.projectFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, e)
}

// apiEpicGet answers GET /api/epics/{id}.
func (a *App) apiEpicGet(w http.ResponseWriter, r *http.Request) {
	id, ok := a.itemID(w, r)
	if !ok {
		return
	}
	e, err := a.store.GetEpic(r.Context(), id)
	a.sendItem(w, r, e, err)
}

// apiEpicUpdate answers PUT /api/epics/{id}.
func (a *App) apiEpicUpdate(w http.ResponseWriter, r *http.Request) {
	id, ok := a.itemID(w, r)
	if !ok {
		return
	}
	var in EpicInput
	err := decodeJSON(w, r, &in)
	if err == nil {
		err = validateEpicInput(&in)
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	e, err := a.store.UpdateEpic(r.Context(), id, in)
	a.sendItem(w, r, e, err)
}
