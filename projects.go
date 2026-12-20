package main

import (
	"errors"
	"fmt"
	"net/http"
)

// FR-01–08 projects, epics, requirements. Owner: Adnan.

// registerProjectRoutes adds every route of this part. app.go calls it.
func (a *App) registerProjectRoutes(mux *http.ServeMux) {
	// Screens
	mux.HandleFunc("GET /projects", a.projectList)
	mux.HandleFunc("GET /projects/new", a.projectNew)
	mux.HandleFunc("POST /projects", a.projectCreate)
	mux.HandleFunc("GET /projects/{id}", a.projectDetail)
	mux.HandleFunc("GET /projects/{id}/edit", a.projectEdit)
	mux.HandleFunc("POST /projects/{id}/edit", a.projectUpdate)
	mux.HandleFunc("POST /projects/{id}/archive", a.projectArchive)
	mux.HandleFunc("POST /projects/{id}/unarchive", a.projectUnarchive)

	// JSON API
	mux.HandleFunc("GET /api/projects", a.apiProjectList)
	mux.HandleFunc("POST /api/projects", a.apiProjectCreate)
	mux.HandleFunc("GET /api/projects/{id}", a.apiProjectGet)
	mux.HandleFunc("PUT /api/projects/{id}", a.apiProjectUpdate)
	mux.HandleFunc("POST /api/projects/{id}/archive", a.apiProjectArchive)
	mux.HandleFunc("POST /api/projects/{id}/unarchive", a.apiProjectUnarchive)

	a.registerEpicRoutes(mux)        // epics.go
	a.registerRequirementRoutes(mux) // requirements.go
}

// --- shared by the screens and the API ---

// projectErrorStatus maps an error to a status code and a message that is safe
// to show. ok is false for an unexpected error, which must not be shown.
func projectErrorStatus(err error) (status int, message string, ok bool) {
	switch {
	case errors.Is(err, ErrNotFound):
		return http.StatusNotFound, "not found", true
	case errors.Is(err, ErrProjectArchived), errors.Is(err, ErrProjectNameTaken):
		return http.StatusConflict, err.Error(), true
	case errors.Is(err, ErrEpicNotInProject):
		return http.StatusBadRequest, err.Error(), true
	}
	return http.StatusInternalServerError, "", false
}

// projectFail answers a request that failed: JSON for the API, a page for the
// screens. Unexpected errors are logged and only a generic text is sent.
func (a *App) projectFail(w http.ResponseWriter, r *http.Request, err error) {
	status, message, ok := projectErrorStatus(err)
	if !ok {
		writeInternal(w, r, err)
		return
	}
	a.projectMessage(w, r, status, message)
}

// projectMessage sends an error with a known status and a safe text.
func (a *App) projectMessage(w http.ResponseWriter, r *http.Request, status int, message string) {
	if isAPI(r) {
		writeError(w, status, message)
		return
	}
	a.renderPageStatus(w, r, "project_error", projectErrorPage{status, message}, status)
}

// itemID checks the database and reads {id} from the path. When it returns
// false the answer was already sent and the handler must stop.
func (a *App) itemID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	if !a.needStore(w, r) {
		return 0, false
	}
	id, err := pathID(r, "id")
	if err != nil {
		a.projectMessage(w, r, http.StatusBadRequest, err.Error())
		return 0, false
	}
	return id, true
}

// --- screens ---

// projectErrorPage is the data of project_error.html.
type projectErrorPage struct {
	Status  int
	Message string
}

// projectListPage is the data of project_list.html.
type projectListPage struct {
	Projects     []Project
	ShowArchived bool
}

// projectFormPage is the data of project_form.html. The same form creates a
// project (Project is nil) and edits one.
type projectFormPage struct {
	Project *Project
	Input   ProjectInput
	Error   string
}

// projectList shows active projects; ?archived=1 also shows archived ones.
func (a *App) projectList(w http.ResponseWriter, r *http.Request) {
	if !a.needStore(w, r) {
		return
	}
	showArchived := r.URL.Query().Get("archived") == "1"
	projects, err := a.store.ListProjects(r.Context(), showArchived)
	if err != nil {
		a.projectFail(w, r, err)
		return
	}
	a.renderPage(w, r, "project_list", projectListPage{projects, showArchived})
}

// projectNew shows the empty form.
func (a *App) projectNew(w http.ResponseWriter, r *http.Request) {
	if !a.needStore(w, r) {
		return
	}
	a.renderPage(w, r, "project_form", projectFormPage{})
}

// parseItemForm reads an HTML form of at most 1 MB into r.PostForm. When it
// returns false the answer (400) was already sent.
func (a *App) parseItemForm(w http.ResponseWriter, r *http.Request) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBody)
	if err := r.ParseForm(); err != nil {
		a.projectMessage(w, r, http.StatusBadRequest, "the form could not be read")
		return false
	}
	return true
}

// projectInputFromForm copies the form fields of a project.
func projectInputFromForm(r *http.Request) ProjectInput {
	return ProjectInput{
		Name:        r.PostForm.Get("name"),
		Description: r.PostForm.Get("description"),
	}
}

// projectCreate saves the form and redirects to the new project.
func (a *App) projectCreate(w http.ResponseWriter, r *http.Request) {
	if !a.needStore(w, r) {
		return
	}
	if !a.parseItemForm(w, r) {
		return
	}
	in := projectInputFromForm(r)
	if err := validateProjectInput(&in); err != nil {
		a.projectFormError(w, r, nil, in, http.StatusBadRequest, err)
		return
	}
	p, err := a.store.CreateProject(r.Context(), in)
	if errors.Is(err, ErrProjectNameTaken) {
		a.projectFormError(w, r, nil, in, http.StatusConflict, err)
		return
	}
	if err != nil {
		a.projectFail(w, r, err)
		return
	}
	redirectToProject(w, r, p.ID)
}

// projectFormError shows the form again with the typed values and a message.
func (a *App) projectFormError(w http.ResponseWriter, r *http.Request, p *Project, in ProjectInput, status int, err error) {
	a.renderPageStatus(w, r, "project_form", projectFormPage{p, in, err.Error()}, status)
}

// redirectToProject sends the browser to the project page with 303, so that
// refreshing the page does not send the form again (Post/Redirect/Get).
func redirectToProject(w http.ResponseWriter, r *http.Request, id int64) {
	http.Redirect(w, r, fmt.Sprintf("/projects/%d", id), http.StatusSeeOther)
}

// projectDetailPage is the data of project_detail.html and the API answer of
// GET /api/projects/{id}: the project fields plus "epics".
type projectDetailPage struct {
	Project
	Epics []EpicSummary `json:"epics"`
}

// loadProjectDetail reads a project with its epics, most important first.
func (a *App) loadProjectDetail(r *http.Request, id int64) (projectDetailPage, error) {
	p, err := a.store.GetProject(r.Context(), id)
	if err != nil {
		return projectDetailPage{}, err
	}
	epics, err := a.store.ListEpics(r.Context(), id)
	return projectDetailPage{p, epics}, err
}

// projectDetail shows one project and its epics.
func (a *App) projectDetail(w http.ResponseWriter, r *http.Request) {
	id, ok := a.itemID(w, r)
	if !ok {
		return
	}
	page, err := a.loadProjectDetail(r, id)
	if err != nil {
		a.projectFail(w, r, err)
		return
	}
	a.renderPage(w, r, "project_detail", page)
}

// projectEdit shows the form filled with the current values.
func (a *App) projectEdit(w http.ResponseWriter, r *http.Request) {
	id, ok := a.itemID(w, r)
	if !ok {
		return
	}
	p, err := a.store.ActiveProject(r.Context(), id)
	if err != nil {
		a.projectFail(w, r, err)
		return
	}
	a.renderPage(w, r, "project_form", projectFormPage{
		Project: &p,
		Input:   ProjectInput{Name: p.Name, Description: p.Description},
	})
}

// projectUpdate saves the edit form and redirects to the project.
func (a *App) projectUpdate(w http.ResponseWriter, r *http.Request) {
	id, ok := a.itemID(w, r)
	if !ok {
		return
	}
	if !a.parseItemForm(w, r) {
		return
	}
	in := projectInputFromForm(r)
	// The current project is needed for the breadcrumb if the form is shown again.
	current, err := a.store.ActiveProject(r.Context(), id)
	if err != nil {
		a.projectFail(w, r, err)
		return
	}
	if err := validateProjectInput(&in); err != nil {
		a.projectFormError(w, r, &current, in, http.StatusBadRequest, err)
		return
	}
	_, err = a.store.UpdateProject(r.Context(), id, in)
	if errors.Is(err, ErrProjectNameTaken) {
		a.projectFormError(w, r, &current, in, http.StatusConflict, err)
		return
	}
	if err != nil {
		a.projectFail(w, r, err)
		return
	}
	redirectToProject(w, r, id)
}

// projectArchive makes the project read-only.
func (a *App) projectArchive(w http.ResponseWriter, r *http.Request) {
	id, ok := a.itemID(w, r)
	if !ok {
		return
	}
	if _, err := a.store.ArchiveProject(r.Context(), id); err != nil {
		a.projectFail(w, r, err)
		return
	}
	redirectToProject(w, r, id)
}

// projectUnarchive makes the project editable again.
func (a *App) projectUnarchive(w http.ResponseWriter, r *http.Request) {
	id, ok := a.itemID(w, r)
	if !ok {
		return
	}
	if _, err := a.store.UnarchiveProject(r.Context(), id); err != nil {
		a.projectFail(w, r, err)
		return
	}
	redirectToProject(w, r, id)
}

// --- JSON API ---

// apiProjectList answers GET /api/projects.
func (a *App) apiProjectList(w http.ResponseWriter, r *http.Request) {
	if !a.needStore(w, r) {
		return
	}
	projects, err := a.store.ListProjects(r.Context(), r.URL.Query().Get("archived") == "1")
	if err != nil {
		a.projectFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, projects)
}

// readProjectJSON reads and validates the body. When it returns false the
// answer (400) was already sent.
func readProjectJSON(w http.ResponseWriter, r *http.Request) (ProjectInput, bool) {
	var in ProjectInput
	err := decodeJSON(w, r, &in)
	if err == nil {
		err = validateProjectInput(&in)
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return ProjectInput{}, false
	}
	return in, true
}

// apiProjectCreate answers POST /api/projects.
func (a *App) apiProjectCreate(w http.ResponseWriter, r *http.Request) {
	if !a.needStore(w, r) {
		return
	}
	in, ok := readProjectJSON(w, r)
	if !ok {
		return
	}
	p, err := a.store.CreateProject(r.Context(), in)
	if err != nil {
		a.projectFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, p)
}

// apiProjectGet answers GET /api/projects/{id}.
func (a *App) apiProjectGet(w http.ResponseWriter, r *http.Request) {
	id, ok := a.itemID(w, r)
	if !ok {
		return
	}
	detail, err := a.loadProjectDetail(r, id)
	a.sendItem(w, r, detail, err)
}

// apiProjectUpdate answers PUT /api/projects/{id}.
func (a *App) apiProjectUpdate(w http.ResponseWriter, r *http.Request) {
	id, ok := a.itemID(w, r)
	if !ok {
		return
	}
	in, ok := readProjectJSON(w, r)
	if !ok {
		return
	}
	p, err := a.store.UpdateProject(r.Context(), id, in)
	a.sendItem(w, r, p, err)
}

// apiProjectArchive answers POST /api/projects/{id}/archive.
func (a *App) apiProjectArchive(w http.ResponseWriter, r *http.Request) {
	id, ok := a.itemID(w, r)
	if !ok {
		return
	}
	p, err := a.store.ArchiveProject(r.Context(), id)
	a.sendItem(w, r, p, err)
}

// apiProjectUnarchive answers POST /api/projects/{id}/unarchive.
func (a *App) apiProjectUnarchive(w http.ResponseWriter, r *http.Request) {
	id, ok := a.itemID(w, r)
	if !ok {
		return
	}
	p, err := a.store.UnarchiveProject(r.Context(), id)
	a.sendItem(w, r, p, err)
}

// sendItem answers 200 with the item as JSON, or the error.
func (a *App) sendItem(w http.ResponseWriter, r *http.Request, item any, err error) {
	if err != nil {
		a.projectFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}
