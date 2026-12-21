package main

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
)

// FR-14–17 sprints: screens and JSON API. Owner: Emirhan.
// The SQL is in sprints_store.go and the pure rules in sprints_logic.go.

// registerSprintRoutes adds every route of this part. app.go calls it.
// GET /sprints/{id}/board belongs to Murat (runs.go).
func (a *App) registerSprintRoutes(mux *http.ServeMux) {
	// Screens
	mux.HandleFunc("GET /projects/{id}/sprints", a.sprintList)
	mux.HandleFunc("GET /projects/{id}/sprints/new", a.sprintNew)
	mux.HandleFunc("POST /projects/{id}/sprints", a.sprintCreate)
	mux.HandleFunc("GET /sprints/{id}", a.sprintDetail)
	mux.HandleFunc("GET /sprints/{id}/edit", a.sprintEdit)
	mux.HandleFunc("POST /sprints/{id}/edit", a.sprintUpdate)
	mux.HandleFunc("POST /sprints/{id}/requirements", a.sprintAddRequirements)
	mux.HandleFunc("POST /sprints/{id}/requirements/{reqID}/remove", a.sprintRemoveRequirement)
	mux.HandleFunc("POST /sprints/{id}/start", a.sprintStart)
	mux.HandleFunc("POST /sprints/{id}/complete", a.sprintComplete)

	// JSON API
	mux.HandleFunc("GET /api/projects/{id}/sprints", a.apiSprintList)
	mux.HandleFunc("POST /api/projects/{id}/sprints", a.apiSprintCreate)
	mux.HandleFunc("GET /api/sprints/{id}", a.apiSprintGet)
	mux.HandleFunc("PUT /api/sprints/{id}", a.apiSprintUpdate)
	mux.HandleFunc("POST /api/sprints/{id}/requirements", a.apiSprintAddRequirement)
	mux.HandleFunc("DELETE /api/sprints/{id}/requirements/{reqID}", a.apiSprintRemoveRequirement)
	mux.HandleFunc("POST /api/sprints/{id}/status", a.apiSprintStatus)
}

// sprintFail answers a request that failed. It knows the errors of this part
// and leaves the rest (404, archived project, unexpected) to projectFail.
func (a *App) sprintFail(w http.ResponseWriter, r *http.Request, err error) {
	var bad inputError
	switch {
	case errors.As(err, &bad):
		a.projectMessage(w, r, http.StatusBadRequest, bad.Error())
	case errors.Is(err, ErrSprintNameTaken), errors.Is(err, ErrSprintCompleted),
		errors.Is(err, ErrAnotherSprintActive), errors.Is(err, ErrSprintEmpty),
		errors.Is(err, ErrAlreadyInSprint), errors.Is(err, ErrBadTransition):
		a.projectMessage(w, r, http.StatusConflict, err.Error())
	default:
		a.projectFail(w, r, err)
	}
}

// redirectToSprint sends the browser to the sprint page (303 See Other: after a
// POST the browser must GET the page, so a reload does not post again).
func redirectToSprint(w http.ResponseWriter, r *http.Request, id int64) {
	http.Redirect(w, r, fmt.Sprintf("/sprints/%d", id), http.StatusSeeOther)
}

// --- screens: data of the pages ---

// sprintListPage is the data of sprint_list.html.
type sprintListPage struct {
	Project Project
	Sprints []SprintRow
}

// sprintFormFields keeps what the user typed, so a form with a mistake is
// shown again with the same values.
type sprintFormFields struct {
	Name, StartDate, EndDate string
}

// sprintFormPage is the data of sprint_form.html. Sprint is nil for a new one.
type sprintFormPage struct {
	Project Project
	Sprint  *Sprint
	Input   sprintFormFields
	Error   string
}

// sprintDetailPage is the data of sprint_detail.html.
type sprintDetailPage struct {
	SprintPath
	Requirements []SprintRequirementRow
	Addable      []EpicGroup
	ReadOnly     bool // completed sprint or archived project: no buttons
}

// sprintConfirmPage is the data of sprint_complete_confirm.html.
type sprintConfirmPage struct {
	SprintPath
	NotVerified int
}

// sprintFieldsFromForm copies the form fields of a sprint.
func sprintFieldsFromForm(r *http.Request) sprintFormFields {
	return sprintFormFields{
		Name:      r.PostForm.Get("name"),
		StartDate: r.PostForm.Get("start_date"),
		EndDate:   r.PostForm.Get("end_date"),
	}
}

// sprintFieldsOf fills the edit form from a saved sprint.
func sprintFieldsOf(sp Sprint) sprintFormFields {
	return sprintFormFields{sp.Name, sp.StartDate.Format(DateLayout), sp.EndDate.Format(DateLayout)}
}

// --- screens: list, create, edit ---

// sprintList shows the sprints of a project (FR-14).
func (a *App) sprintList(w http.ResponseWriter, r *http.Request) {
	id, ok := a.itemID(w, r)
	if !ok {
		return
	}
	p, err := a.store.GetProject(r.Context(), id)
	if err != nil {
		a.sprintFail(w, r, err)
		return
	}
	list, err := a.store.ListSprints(r.Context(), id)
	if err != nil {
		a.sprintFail(w, r, err)
		return
	}
	a.renderPage(w, r, "sprint_list", sprintListPage{p, list})
}

// sprintNew shows the empty form. An archived project gets 409.
func (a *App) sprintNew(w http.ResponseWriter, r *http.Request) {
	id, ok := a.itemID(w, r)
	if !ok {
		return
	}
	p, err := a.store.GetProject(r.Context(), id)
	if err == nil && p.Archived {
		err = ErrProjectArchived
	}
	if err != nil {
		a.sprintFail(w, r, err)
		return
	}
	a.renderPage(w, r, "sprint_form", sprintFormPage{Project: p})
}

// sprintCreate saves the new sprint and redirects to it. A validation error
// shows the form again with the message and status 400.
func (a *App) sprintCreate(w http.ResponseWriter, r *http.Request) {
	id, ok := a.itemID(w, r)
	if !ok || !a.parseItemForm(w, r) {
		return
	}
	p, err := a.store.GetProject(r.Context(), id)
	if err != nil {
		a.sprintFail(w, r, err)
		return
	}
	fields := sprintFieldsFromForm(r)
	sp, err := a.saveSprint(r, p.ID, 0, fields)
	if err != nil {
		a.sprintFormFail(w, r, sprintFormPage{Project: p, Input: fields}, err)
		return
	}
	redirectToSprint(w, r, sp.ID)
}

// sprintEdit shows the form of a planned or active sprint.
func (a *App) sprintEdit(w http.ResponseWriter, r *http.Request) {
	id, ok := a.itemID(w, r)
	if !ok {
		return
	}
	path, err := a.editableSprintPath(r, id)
	if err != nil {
		a.sprintFail(w, r, err)
		return
	}
	a.renderPage(w, r, "sprint_form", sprintFormPage{Project: path.Project, Sprint: &path.Sprint, Input: sprintFieldsOf(path.Sprint)})
}

// sprintUpdate saves the edit form and redirects to the sprint.
func (a *App) sprintUpdate(w http.ResponseWriter, r *http.Request) {
	id, ok := a.itemID(w, r)
	if !ok || !a.parseItemForm(w, r) {
		return
	}
	path, err := a.store.SprintPath(r.Context(), id)
	if err != nil {
		a.sprintFail(w, r, err)
		return
	}
	fields := sprintFieldsFromForm(r)
	if _, err := a.saveSprint(r, path.Project.ID, id, fields); err != nil {
		a.sprintFormFail(w, r, sprintFormPage{Project: path.Project, Sprint: &path.Sprint, Input: fields}, err)
		return
	}
	redirectToSprint(w, r, id)
}

// saveSprint validates the fields, then creates (sprintID 0) or updates a sprint.
func (a *App) saveSprint(r *http.Request, projectID, sprintID int64, f sprintFormFields) (Sprint, error) {
	in, err := validateSprintInput(f.Name, f.StartDate, f.EndDate)
	if err != nil {
		return Sprint{}, err
	}
	if sprintID == 0 {
		return a.store.CreateSprint(r.Context(), projectID, in)
	}
	return a.store.UpdateSprint(r.Context(), sprintID, in)
}

// sprintFormFail shows the form again for mistakes the user can fix in it
// (400 bad field, 409 name taken). Other errors get the normal error page.
func (a *App) sprintFormFail(w http.ResponseWriter, r *http.Request, page sprintFormPage, err error) {
	var bad inputError
	status := http.StatusBadRequest
	switch {
	case errors.As(err, &bad):
	case errors.Is(err, ErrSprintNameTaken):
		status = http.StatusConflict
	default:
		a.sprintFail(w, r, err)
		return
	}
	page.Error = err.Error()
	a.renderPageStatus(w, r, "sprint_form", page, status)
}

// editableSprintPath reads a sprint that may still be changed: its project
// is not archived and it is not completed.
func (a *App) editableSprintPath(r *http.Request, id int64) (SprintPath, error) {
	path, err := a.store.SprintPath(r.Context(), id)
	switch {
	case err != nil:
		return path, err
	case path.Project.Archived:
		return path, ErrProjectArchived
	case path.Sprint.Status == SprintCompleted:
		return path, ErrSprintCompleted
	}
	return path, nil
}

// --- screens: detail, requirements, status ---

// sprintDetail shows a sprint, its requirements with their derived status,
// the requirements that can be added, and the status buttons.
func (a *App) sprintDetail(w http.ResponseWriter, r *http.Request) {
	id, ok := a.itemID(w, r)
	if !ok {
		return
	}
	path, err := a.store.SprintPath(r.Context(), id)
	if err != nil {
		a.sprintFail(w, r, err)
		return
	}
	page := sprintDetailPage{SprintPath: path}
	page.ReadOnly = path.Project.Archived || path.Sprint.Status == SprintCompleted
	if page.Requirements, err = a.store.SprintRequirements(r.Context(), id); err == nil && !page.ReadOnly {
		page.Addable, err = a.store.AddableRequirements(r.Context(), path.Sprint)
	}
	if err != nil {
		a.sprintFail(w, r, err)
		return
	}
	a.renderPage(w, r, "sprint_detail", page)
}

// sprintAddRequirements adds the checked requirements (form field
// requirement_id, one or more) and goes back to the sprint (FR-15).
func (a *App) sprintAddRequirements(w http.ResponseWriter, r *http.Request) {
	id, ok := a.itemID(w, r)
	if !ok || !a.parseItemForm(w, r) {
		return
	}
	var ids []int64
	for _, raw := range r.PostForm["requirement_id"] {
		reqID, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || reqID <= 0 {
			a.sprintFail(w, r, badInput("invalid requirement_id: %q", raw))
			return
		}
		ids = append(ids, reqID)
	}
	if len(ids) == 0 {
		a.sprintFail(w, r, badInput("select at least one requirement"))
		return
	}
	if err := a.store.AddRequirementsToSprint(r.Context(), id, ids); err != nil {
		a.sprintFail(w, r, err)
		return
	}
	redirectToSprint(w, r, id)
}

// sprintRemoveRequirement takes one requirement out of the sprint (FR-16).
func (a *App) sprintRemoveRequirement(w http.ResponseWriter, r *http.Request) {
	id, reqID, ok := a.sprintAndRequirementID(w, r)
	if !ok {
		return
	}
	if err := a.store.RemoveRequirementFromSprint(r.Context(), id, reqID); err != nil {
		a.sprintFail(w, r, err)
		return
	}
	redirectToSprint(w, r, id)
}

// sprintStart moves a planned sprint to active (FR-17).
func (a *App) sprintStart(w http.ResponseWriter, r *http.Request) {
	id, ok := a.itemID(w, r)
	if !ok {
		return
	}
	if _, err := a.store.SetSprintStatus(r.Context(), id, SprintActive); err != nil {
		a.sprintFail(w, r, err)
		return
	}
	redirectToSprint(w, r, id)
}

// sprintComplete moves an active sprint to completed (FR-17). When some
// requirements are not verified it first shows a confirm page; the form there
// posts again with confirm=yes. This is a warning, not a rule.
func (a *App) sprintComplete(w http.ResponseWriter, r *http.Request) {
	id, ok := a.itemID(w, r)
	if !ok || !a.parseItemForm(w, r) {
		return
	}
	if r.PostForm.Get("confirm") != "yes" {
		path, err := a.store.SprintPath(r.Context(), id)
		if err != nil {
			a.sprintFail(w, r, err)
			return
		}
		// Only an active sprint can be completed; for any other status we skip
		// the warning and let SetSprintStatus answer with the real error.
		if path.Sprint.Status == SprintActive && !path.Project.Archived {
			reqs, err := a.store.SprintRequirements(r.Context(), id)
			if err != nil {
				a.sprintFail(w, r, err)
				return
			}
			if n := countNotVerified(reqs); n > 0 {
				a.renderPage(w, r, "sprint_complete_confirm", sprintConfirmPage{path, n})
				return
			}
		}
	}
	if _, err := a.store.SetSprintStatus(r.Context(), id, SprintCompleted); err != nil {
		a.sprintFail(w, r, err)
		return
	}
	redirectToSprint(w, r, id)
}

// sprintAndRequirementID reads {id} and {reqID} from the path. When it
// returns false the answer (400 or 503) was already sent.
func (a *App) sprintAndRequirementID(w http.ResponseWriter, r *http.Request) (int64, int64, bool) {
	id, ok := a.itemID(w, r)
	if !ok {
		return 0, 0, false
	}
	reqID, err := pathID(r, "reqID")
	if err != nil {
		a.projectMessage(w, r, http.StatusBadRequest, err.Error())
		return 0, 0, false
	}
	return id, reqID, true
}

// --- JSON API ---

// sprintListItem is one sprint in GET /api/projects/{id}/sprints.
type sprintListItem struct {
	sprintJSON
	RequirementCount int `json:"requirement_count"`
}

// sprintDetailJSON is the answer of GET /api/sprints/{id}.
type sprintDetailJSON struct {
	sprintJSON
	Requirements []SprintRequirementRow `json:"requirements"`
}

// apiSprintList: GET /api/projects/{id}/sprints -> 200 list.
func (a *App) apiSprintList(w http.ResponseWriter, r *http.Request) {
	id, ok := a.itemID(w, r)
	if !ok {
		return
	}
	if _, err := a.store.GetProject(r.Context(), id); err != nil {
		a.sprintFail(w, r, err)
		return
	}
	list, err := a.store.ListSprints(r.Context(), id)
	if err != nil {
		a.sprintFail(w, r, err)
		return
	}
	out := make([]sprintListItem, 0, len(list)) // [] instead of null when empty
	for _, row := range list {
		out = append(out, sprintListItem{toSprintJSON(row.Sprint), row.RequirementCount})
	}
	writeJSON(w, http.StatusOK, out)
}

// apiSprintCreate: POST /api/projects/{id}/sprints -> 201 Sprint.
func (a *App) apiSprintCreate(w http.ResponseWriter, r *http.Request) {
	a.apiSprintSave(w, r, true)
}

// apiSprintUpdate: PUT /api/sprints/{id} -> 200 Sprint.
func (a *App) apiSprintUpdate(w http.ResponseWriter, r *http.Request) {
	a.apiSprintSave(w, r, false)
}

// apiSprintSave is the shared body of create and update. For create {id} is
// the project; for update it is the sprint.
func (a *App) apiSprintSave(w http.ResponseWriter, r *http.Request, create bool) {
	id, ok := a.itemID(w, r)
	if !ok {
		return
	}
	var body sprintRequest
	if err := decodeJSON(w, r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	in, err := validateSprintInput(body.Name, body.StartDate, body.EndDate)
	if err != nil {
		a.sprintFail(w, r, err)
		return
	}
	var sp Sprint
	status := http.StatusOK
	if create {
		sp, err = a.store.CreateSprint(r.Context(), id, in)
		status = http.StatusCreated
	} else {
		sp, err = a.store.UpdateSprint(r.Context(), id, in)
	}
	if err != nil {
		a.sprintFail(w, r, err)
		return
	}
	writeJSON(w, status, sp)
}

// apiSprintGet: GET /api/sprints/{id} -> 200 sprint with its requirements.
func (a *App) apiSprintGet(w http.ResponseWriter, r *http.Request) {
	id, ok := a.itemID(w, r)
	if !ok {
		return
	}
	sp, err := a.store.GetSprint(r.Context(), id)
	if err != nil {
		a.sprintFail(w, r, err)
		return
	}
	reqs, err := a.store.SprintRequirements(r.Context(), id)
	if err != nil {
		a.sprintFail(w, r, err)
		return
	}
	if reqs == nil {
		reqs = []SprintRequirementRow{} // [] instead of null
	}
	writeJSON(w, http.StatusOK, sprintDetailJSON{toSprintJSON(sp), reqs})
}

// apiSprintAddRequirement: POST /api/sprints/{id}/requirements
// {"requirement_id": 5} -> 201.
func (a *App) apiSprintAddRequirement(w http.ResponseWriter, r *http.Request) {
	id, ok := a.itemID(w, r)
	if !ok {
		return
	}
	var body struct {
		RequirementID int64 `json:"requirement_id"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if body.RequirementID <= 0 {
		writeError(w, http.StatusBadRequest, "requirement_id is required")
		return
	}
	if err := a.store.AddRequirementsToSprint(r.Context(), id, []int64{body.RequirementID}); err != nil {
		a.sprintFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]int64{"sprint_id": id, "requirement_id": body.RequirementID})
}

// apiSprintRemoveRequirement: DELETE /api/sprints/{id}/requirements/{reqID} -> 204.
func (a *App) apiSprintRemoveRequirement(w http.ResponseWriter, r *http.Request) {
	id, reqID, ok := a.sprintAndRequirementID(w, r)
	if !ok {
		return
	}
	if err := a.store.RemoveRequirementFromSprint(r.Context(), id, reqID); err != nil {
		a.sprintFail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// apiSprintStatus: POST /api/sprints/{id}/status {"status":"active"} -> 200 Sprint.
// An unknown status is 400; a known one that is not allowed now is 409.
func (a *App) apiSprintStatus(w http.ResponseWriter, r *http.Request) {
	id, ok := a.itemID(w, r)
	if !ok {
		return
	}
	var body struct {
		Status string `json:"status"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	to, err := parseSprintStatus(body.Status)
	if err != nil {
		a.sprintFail(w, r, err)
		return
	}
	sp, err := a.store.SetSprintStatus(r.Context(), id, to)
	if err != nil {
		a.sprintFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, sp)
}
