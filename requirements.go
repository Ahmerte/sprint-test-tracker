package main

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
)

// Screens and API for requirements (FR-05 to FR-08). Owner: Adnan.

// registerRequirementRoutes is called by registerProjectRoutes.
func (a *App) registerRequirementRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /projects/{id}/requirements", a.requirementList)
	mux.HandleFunc("GET /epics/{id}/requirements/new", a.requirementNew)
	mux.HandleFunc("POST /epics/{id}/requirements", a.requirementCreate)
	mux.HandleFunc("GET /requirements/{id}", a.requirementDetail)
	mux.HandleFunc("GET /requirements/{id}/edit", a.requirementEdit)
	mux.HandleFunc("POST /requirements/{id}/edit", a.requirementUpdate)
	mux.HandleFunc("POST /requirements/{id}/criteria", a.criterionCreate)
	mux.HandleFunc("POST /criteria/{id}/delete", a.criterionDelete)

	mux.HandleFunc("GET /api/projects/{id}/requirements", a.apiRequirementList)
	mux.HandleFunc("POST /api/epics/{id}/requirements", a.apiRequirementCreate)
	mux.HandleFunc("GET /api/requirements/{id}", a.apiRequirementGet)
	mux.HandleFunc("PUT /api/requirements/{id}", a.apiRequirementUpdate)
	mux.HandleFunc("POST /api/requirements/{id}/criteria", a.apiCriterionCreate)
	mux.HandleFunc("DELETE /api/criteria/{id}", a.apiCriterionDelete)
	mux.HandleFunc("GET /api/requirements/{id}/testcases", a.apiRequirementTestCases)
}

// errCriterionEmpty is shown when a single criterion has no text.
var errCriterionEmpty = errors.New("text is required")

// --- screens ---

// requirementListPage is the data of requirement_list.html.
type requirementListPage struct {
	Project      Project
	Epics        []EpicSummary
	Filter       RequirementFilter
	Warning      string
	Requirements []RequirementRow
}

// requirementFormPage is the data of requirement_form.html. Requirement is nil
// for a new one. Epics is filled only when editing: it is the "move to" list.
type requirementFormPage struct {
	Project      Project
	Epic         Epic
	Requirement  *Requirement
	Epics        []EpicSummary
	EpicID       int64
	Input        RequirementInput
	CriteriaText string
	Error        string
}

// requirementDetailPage is the data of requirement_detail.html.
type requirementDetailPage struct {
	RequirementPath
	Criteria   []AcceptanceCriterion
	TestStatus RequirementStatus
	TestCases  []TestCaseRow
}

// requirementList shows the filtered list. Invalid filter values are ignored
// and shown as a warning.
func (a *App) requirementList(w http.ResponseWriter, r *http.Request) {
	id, ok := a.itemID(w, r)
	if !ok {
		return
	}
	page := requirementListPage{}
	var err error
	if page.Project, err = a.store.GetProject(r.Context(), id); err != nil {
		a.projectFail(w, r, err)
		return
	}
	if page.Epics, err = a.store.ListEpics(r.Context(), id); err != nil {
		a.projectFail(w, r, err)
		return
	}
	filter, filterErr := parseRequirementFilter(r.URL.Query())
	if filterErr != nil {
		page.Warning = "Some filters were ignored: " + filterErr.Error()
	}
	page.Filter = filter
	if page.Requirements, err = a.store.ListRequirements(r.Context(), id, filter); err != nil {
		a.projectFail(w, r, err)
		return
	}
	a.renderPage(w, r, "requirement_list", page)
}

// requirementInputFromForm copies the form fields. The criteria box has one
// criterion per line.
func requirementInputFromForm(r *http.Request) RequirementInput {
	return RequirementInput{
		Title:              r.PostForm.Get("title"),
		Description:        r.PostForm.Get("description"),
		Priority:           Priority(r.PostForm.Get("priority")),
		State:              RequirementState(r.PostForm.Get("state")),
		AcceptanceCriteria: parseCriteriaLines(r.PostForm.Get("criteria")),
	}
}

// requirementNew shows the empty form.
func (a *App) requirementNew(w http.ResponseWriter, r *http.Request) {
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
	var in RequirementInput
	in.setDefaults()
	a.renderPage(w, r, "requirement_form", requirementFormPage{Project: p, Epic: e, Input: in})
}

// requirementCreate saves the form and redirects to the new requirement.
func (a *App) requirementCreate(w http.ResponseWriter, r *http.Request) {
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
	in := requirementInputFromForm(r)
	in.setDefaults()
	if err := validateRequirementInput(&in); err != nil {
		a.renderPageStatus(w, r, "requirement_form", requirementFormPage{
			Project: p, Epic: e, Input: in,
			CriteriaText: r.PostForm.Get("criteria"), Error: err.Error(),
		}, http.StatusBadRequest)
		return
	}
	q, err := a.store.CreateRequirement(r.Context(), id, in)
	if err != nil {
		a.projectFail(w, r, err)
		return
	}
	redirectToRequirement(w, r, q.ID)
}

// redirectToRequirement sends the browser to the requirement page.
func redirectToRequirement(w http.ResponseWriter, r *http.Request, id int64) {
	http.Redirect(w, r, fmt.Sprintf("/requirements/%d", id), http.StatusSeeOther)
}

// requirementDetail shows criteria, derived status and linked test cases.
func (a *App) requirementDetail(w http.ResponseWriter, r *http.Request) {
	id, ok := a.itemID(w, r)
	if !ok {
		return
	}
	page, err := a.loadRequirementDetail(r, id)
	if err != nil {
		a.projectFail(w, r, err)
		return
	}
	a.renderPage(w, r, "requirement_detail", page)
}

// loadRequirementDetail reads everything the requirement page shows.
func (a *App) loadRequirementDetail(r *http.Request, id int64) (requirementDetailPage, error) {
	var page requirementDetailPage
	var err error
	if page.RequirementPath, err = a.store.RequirementPath(r.Context(), id); err != nil {
		return page, err
	}
	if page.Criteria, err = a.store.ListCriteria(r.Context(), id); err != nil {
		return page, err
	}
	if page.TestCases, err = a.store.RequirementTestCases(r.Context(), id); err != nil {
		return page, err
	}
	statuses, err := a.store.RequirementStatuses(r.Context(), []int64{id})
	page.TestStatus = statuses[id]
	return page, err
}

// requirementEdit shows the form filled with the current values.
func (a *App) requirementEdit(w http.ResponseWriter, r *http.Request) {
	id, ok := a.itemID(w, r)
	if !ok {
		return
	}
	page, err := a.loadRequirementForm(r, id)
	if err != nil {
		a.projectFail(w, r, err)
		return
	}
	a.renderPage(w, r, "requirement_form", page)
}

// loadRequirementForm prepares the edit form with the saved values.
func (a *App) loadRequirementForm(r *http.Request, id int64) (requirementFormPage, error) {
	path, err := a.store.RequirementPath(r.Context(), id)
	if err == nil && path.Project.Archived {
		err = ErrProjectArchived
	}
	if err != nil {
		return requirementFormPage{}, err
	}
	epics, err := a.store.ListEpics(r.Context(), path.Project.ID)
	if err != nil {
		return requirementFormPage{}, err
	}
	criteria, err := a.store.ListCriteria(r.Context(), id)
	if err != nil {
		return requirementFormPage{}, err
	}
	lines := []string{}
	for _, c := range criteria {
		lines = append(lines, c.Text)
	}
	q := path.Requirement
	return requirementFormPage{
		Project: path.Project, Epic: path.Epic, Requirement: &q, Epics: epics, EpicID: q.EpicID,
		Input:        RequirementInput{Title: q.Title, Description: q.Description, Priority: q.Priority, State: q.State},
		CriteriaText: strings.Join(lines, "\n"),
	}, nil
}

// requirementUpdate saves the edit form and redirects to the requirement.
func (a *App) requirementUpdate(w http.ResponseWriter, r *http.Request) {
	id, ok := a.itemID(w, r)
	if !ok || !a.parseItemForm(w, r) {
		return
	}
	page, err := a.loadRequirementForm(r, id)
	if err != nil {
		a.projectFail(w, r, err)
		return
	}
	in := requirementInputFromForm(r)
	// A value that is not a number becomes 0, which is no epic, so
	// UpdateRequirement rejects it.
	epicID, _ := strconv.ParseInt(r.PostForm.Get("epic_id"), 10, 64)
	in.EpicID = &epicID

	err = validateRequirementInput(&in)
	if err == nil {
		_, err = a.store.UpdateRequirement(r.Context(), id, in)
		if err != nil && !errors.Is(err, ErrEpicNotInProject) {
			a.projectFail(w, r, err)
			return
		}
	}
	if err != nil {
		// Show the form again with what the user typed.
		page.Input, page.EpicID = in, epicID
		page.CriteriaText, page.Error = r.PostForm.Get("criteria"), err.Error()
		a.renderPageStatus(w, r, "requirement_form", page, http.StatusBadRequest)
		return
	}
	redirectToRequirement(w, r, id)
}

// criterionCreate adds one criterion from the small form on the detail page.
func (a *App) criterionCreate(w http.ResponseWriter, r *http.Request) {
	id, ok := a.itemID(w, r)
	if !ok || !a.parseItemForm(w, r) {
		return
	}
	lines := cleanCriteria([]string{r.PostForm.Get("text")})
	if len(lines) == 0 {
		a.projectMessage(w, r, http.StatusBadRequest, errCriterionEmpty.Error())
		return
	}
	if _, err := a.store.AddCriterion(r.Context(), id, lines[0]); err != nil {
		a.projectFail(w, r, err)
		return
	}
	redirectToRequirement(w, r, id)
}

// criterionDelete removes one criterion and goes back to its requirement.
func (a *App) criterionDelete(w http.ResponseWriter, r *http.Request) {
	id, ok := a.itemID(w, r)
	if !ok {
		return
	}
	requirementID, err := a.store.DeleteCriterion(r.Context(), id)
	if err != nil {
		a.projectFail(w, r, err)
		return
	}
	redirectToRequirement(w, r, requirementID)
}

// --- JSON API ---

// requirementJSON is the API answer for one requirement.
type requirementJSON struct {
	Requirement
	AcceptanceCriteria []AcceptanceCriterion `json:"acceptance_criteria"`
	TestStatus         RequirementStatus     `json:"test_status"`
}

// sendRequirement reads a requirement again and sends it, so create, read and
// update all answer with the same fields.
func (a *App) sendRequirement(w http.ResponseWriter, r *http.Request, status int, id int64) {
	page, err := a.loadRequirementDetail(r, id)
	if err != nil {
		a.projectFail(w, r, err)
		return
	}
	writeJSON(w, status, requirementJSON{page.Requirement, page.Criteria, page.TestStatus})
}

// apiRequirementList answers GET /api/projects/{id}/requirements. Unlike the
// screen, an invalid filter is an error (400).
func (a *App) apiRequirementList(w http.ResponseWriter, r *http.Request) {
	id, ok := a.itemID(w, r)
	if !ok {
		return
	}
	filter, err := parseRequirementFilter(r.URL.Query())
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if _, err := a.store.GetProject(r.Context(), id); err != nil {
		a.projectFail(w, r, err)
		return
	}
	list, err := a.store.ListRequirements(r.Context(), id, filter)
	a.sendItem(w, r, list, err)
}

// apiRequirementCreate answers POST /api/epics/{id}/requirements.
func (a *App) apiRequirementCreate(w http.ResponseWriter, r *http.Request) {
	id, ok := a.itemID(w, r)
	if !ok {
		return
	}
	var in RequirementInput
	err := decodeJSON(w, r, &in)
	if err == nil && in.EpicID != nil {
		err = errors.New("epic_id comes from the path and must not be in the body")
	}
	if err == nil {
		in.setDefaults()
		err = validateRequirementInput(&in)
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	q, err := a.store.CreateRequirement(r.Context(), id, in)
	if err != nil {
		a.projectFail(w, r, err)
		return
	}
	a.sendRequirement(w, r, http.StatusCreated, q.ID)
}

// apiRequirementGet answers GET /api/requirements/{id}.
func (a *App) apiRequirementGet(w http.ResponseWriter, r *http.Request) {
	id, ok := a.itemID(w, r)
	if !ok {
		return
	}
	a.sendRequirement(w, r, http.StatusOK, id)
}

// apiRequirementUpdate answers PUT /api/requirements/{id}.
func (a *App) apiRequirementUpdate(w http.ResponseWriter, r *http.Request) {
	id, ok := a.itemID(w, r)
	if !ok {
		return
	}
	var in RequirementInput
	err := decodeJSON(w, r, &in)
	if err == nil {
		err = validateRequirementInput(&in)
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if _, err := a.store.UpdateRequirement(r.Context(), id, in); err != nil {
		a.projectFail(w, r, err)
		return
	}
	a.sendRequirement(w, r, http.StatusOK, id)
}

// apiCriterionCreate answers POST /api/requirements/{id}/criteria.
func (a *App) apiCriterionCreate(w http.ResponseWriter, r *http.Request) {
	id, ok := a.itemID(w, r)
	if !ok {
		return
	}
	var in struct {
		Text string `json:"text"`
	}
	err := decodeJSON(w, r, &in)
	lines := cleanCriteria([]string{in.Text})
	if err == nil && len(lines) == 0 {
		err = errCriterionEmpty
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	c, err := a.store.AddCriterion(r.Context(), id, lines[0])
	if err != nil {
		a.projectFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, c)
}

// apiCriterionDelete answers DELETE /api/criteria/{id} with 204 and no body.
func (a *App) apiCriterionDelete(w http.ResponseWriter, r *http.Request) {
	id, ok := a.itemID(w, r)
	if !ok {
		return
	}
	if _, err := a.store.DeleteCriterion(r.Context(), id); err != nil {
		a.projectFail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// apiRequirementTestCases answers GET /api/requirements/{id}/testcases.
func (a *App) apiRequirementTestCases(w http.ResponseWriter, r *http.Request) {
	id, ok := a.itemID(w, r)
	if !ok {
		return
	}
	if _, err := a.store.GetRequirement(r.Context(), id); err != nil {
		a.projectFail(w, r, err)
		return
	}
	list, err := a.store.RequirementTestCases(r.Context(), id)
	a.sendItem(w, r, list, err)
}
