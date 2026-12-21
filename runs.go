package main

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
)

// FR-18–24 test runs, sprint board, run history: routes, screens and JSON API.
// Owner: Murat. The SQL is in runs_store.go, the derived status rules in
// status.go and the board in board.go.

// registerRunRoutes adds every route of this part. app.go calls it.
func (a *App) registerRunRoutes(mux *http.ServeMux) {
	// Screens
	mux.HandleFunc("GET /testcases/{id}/runs", a.runHistory)
	mux.HandleFunc("GET /testcases/{id}/runs/new", a.runNew)
	mux.HandleFunc("POST /testcases/{id}/runs", a.runStart)
	mux.HandleFunc("GET /runs/{id}", a.runDetail)
	mux.HandleFunc("POST /runs/{id}/results", a.runSaveResults)
	mux.HandleFunc("GET /sprints/{id}/board", a.sprintBoard)

	// JSON API
	mux.HandleFunc("POST /api/testcases/{id}/runs", a.apiRunStart)
	mux.HandleFunc("GET /api/testcases/{id}/runs", a.apiRunList)
	mux.HandleFunc("GET /api/runs/{id}", a.apiRunGet)
	mux.HandleFunc("PUT /api/runs/{id}/steps/{stepID}", a.apiRunSaveStep)
	mux.HandleFunc("GET /api/requirements/{id}/status", a.apiRequirementStatus)
	mux.HandleFunc("GET /api/sprints/{id}/board", a.apiSprintBoard)
}

// runFail answers a request that failed. It knows the one error of this part;
// sprintFail knows the rest (400, 404, completed sprint, archived project).
func (a *App) runFail(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, ErrNoSteps) {
		a.projectMessage(w, r, http.StatusConflict, err.Error())
		return
	}
	a.sprintFail(w, r, err)
}

// redirectToRun sends the browser to the run page (303: after a POST the
// browser must GET the page, so a reload does not post again).
func redirectToRun(w http.ResponseWriter, r *http.Request, id int64) {
	http.Redirect(w, r, fmt.Sprintf("/runs/%d", id), http.StatusSeeOther)
}

// --- screens: start a run (FR-18) ---

// runNewPage is the data of run_new.html.
type runNewPage struct {
	TestCasePath
	Sprints  []SprintRow // sprints of the project that are not completed
	ActiveID int64       // selected by default; 0 when no sprint is active
}

// runNew shows the form where the user picks the sprint of the new run.
func (a *App) runNew(w http.ResponseWriter, r *http.Request) {
	id, ok := a.itemID(w, r)
	if !ok {
		return
	}
	path, err := a.store.activeTestCase(r.Context(), id)
	if err != nil {
		a.runFail(w, r, err)
		return
	}
	sprints, err := a.store.ListSprints(r.Context(), path.Project.ID)
	if err != nil {
		a.runFail(w, r, err)
		return
	}
	page := runNewPage{TestCasePath: path}
	for _, sp := range sprints {
		if sp.Status == SprintCompleted {
			continue
		}
		if sp.Status == SprintActive {
			page.ActiveID = sp.ID
		}
		page.Sprints = append(page.Sprints, sp)
	}
	a.renderPage(w, r, "run_new", page)
}

// runStart creates the run and opens it. The form may send sprint_id:
//   - no field at all (the "Run this test" button): use the active sprint
//   - an empty value ("No sprint"): the run belongs to no sprint
//   - a number: that sprint
func (a *App) runStart(w http.ResponseWriter, r *http.Request) {
	id, ok := a.itemID(w, r)
	if !ok || !a.parseItemForm(w, r) {
		return
	}
	var sprintID *int64
	var err error
	if r.PostForm.Has("sprint_id") {
		sprintID, err = parseSprintChoice(r.PostForm.Get("sprint_id"))
	} else {
		sprintID, err = a.activeSprintID(r, id)
	}
	if err != nil {
		a.runFail(w, r, err)
		return
	}
	runID, err := a.store.StartRun(r.Context(), id, sprintID, a.currentUserName(r))
	if err != nil {
		a.runFail(w, r, err)
		return
	}
	redirectToRun(w, r, runID)
}

// parseSprintChoice reads the sprint field of the form; "" means no sprint.
func parseSprintChoice(value string) (*int64, error) {
	if value == "" {
		return nil, nil
	}
	id, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		return nil, ErrSprintNotInProject
	}
	return &id, nil
}

// activeSprintID returns the active sprint of the test case's project, or nil.
func (a *App) activeSprintID(r *http.Request, testCaseID int64) (*int64, error) {
	path, err := a.store.TestCasePath(r.Context(), testCaseID)
	if err != nil {
		return nil, err
	}
	sp, err := a.store.ActiveSprint(r.Context(), path.Project.ID)
	if err != nil || sp == nil {
		return nil, err
	}
	return &sp.ID, nil
}

// --- screens: enter results (FR-19) and history (FR-24) ---

// runDetailPage is the data of run_detail.html.
type runDetailPage struct {
	TestCasePath
	Run               RunRow
	Steps             []RunStep
	RequirementStatus RequirementStatus
	LatestRunID       int64
	ReadOnly          bool // archived project or completed sprint: no form
}

// runDetail shows a run: a form while results may be entered, else a table.
func (a *App) runDetail(w http.ResponseWriter, r *http.Request) {
	id, ok := a.itemID(w, r)
	if !ok {
		return
	}
	page, err := a.loadRunDetail(r, id)
	if err != nil {
		a.runFail(w, r, err)
		return
	}
	a.renderPage(w, r, "run_detail", page)
}

// loadRunDetail reads everything the run page shows.
func (a *App) loadRunDetail(r *http.Request, runID int64) (runDetailPage, error) {
	ctx := r.Context()
	var page runDetailPage
	var err error
	if page.Run, err = a.store.GetRun(ctx, runID); err != nil {
		return page, err
	}
	if page.TestCasePath, err = a.store.TestCasePath(ctx, page.Run.TestCaseID); err != nil {
		return page, err
	}
	if page.Steps, err = a.store.RunSteps(ctx, page.Run.TestRun); err != nil {
		return page, err
	}
	if page.RequirementStatus, err = a.requirementStatus(r, page.Requirement.ID); err != nil {
		return page, err
	}
	// Only the latest run decides the status, so the page warns on older ones.
	runs, err := a.store.RunsForTestCase(ctx, page.Run.TestCaseID)
	if err != nil {
		return page, err
	}
	page.LatestRunID = runs[0].ID // the list has at least this run
	page.ReadOnly = page.Project.Archived
	if page.Run.SprintID != nil {
		sp, err := a.store.GetSprint(ctx, *page.Run.SprintID)
		if err != nil {
			return page, err
		}
		page.ReadOnly = page.ReadOnly || sp.Status == SprintCompleted
	}
	return page, nil
}

// requirementStatus returns the derived status of one requirement.
func (a *App) requirementStatus(r *http.Request, id int64) (RequirementStatus, error) {
	statuses, err := a.store.RequirementStatuses(r.Context(), []int64{id})
	return statuses[id], err
}

// runSaveResults saves the results form and shows the run again.
func (a *App) runSaveResults(w http.ResponseWriter, r *http.Request) {
	id, ok := a.itemID(w, r)
	if !ok || !a.parseItemForm(w, r) {
		return
	}
	inputs, err := parseResultsForm(r.PostForm)
	if err == nil {
		err = a.store.SaveResults(r.Context(), id, inputs)
	}
	if err != nil {
		a.runFail(w, r, err)
		return
	}
	redirectToRun(w, r, id)
}

// parseResultsForm reads the fields status_<stepID> and note_<stepID>. A step
// without a pass/fail choice sends no status field, so it is skipped.
func parseResultsForm(form url.Values) ([]StepResultInput, error) {
	var inputs []StepResultInput
	for field := range form {
		idText, isStatus := strings.CutPrefix(field, "status_")
		if !isStatus {
			continue
		}
		stepID, err := strconv.ParseInt(idText, 10, 64)
		if err != nil {
			return nil, badInput("invalid step id: %q", idText)
		}
		in := StepResultInput{StepID: stepID, Status: StepStatus(form.Get(field)), Note: form.Get("note_" + idText)}
		if err := validateStepResult(&in); err != nil {
			return nil, err
		}
		inputs = append(inputs, in)
	}
	// A map has no fixed order; sorting makes every save run the same way.
	sort.Slice(inputs, func(i, j int) bool { return inputs[i].StepID < inputs[j].StepID })
	return inputs, nil
}

// runHistoryPage is the data of run_history.html.
type runHistoryPage struct {
	TestCasePath
	Runs     []RunRow
	HasSteps bool
}

// runHistory lists all runs of a test case, newest first.
func (a *App) runHistory(w http.ResponseWriter, r *http.Request) {
	id, ok := a.itemID(w, r)
	if !ok {
		return
	}
	path, err := a.store.TestCasePath(r.Context(), id)
	if err != nil {
		a.runFail(w, r, err)
		return
	}
	steps, err := a.store.StepsForTestCase(r.Context(), id)
	if err != nil {
		a.runFail(w, r, err)
		return
	}
	runs, err := a.store.RunsForTestCase(r.Context(), id)
	if err != nil {
		a.runFail(w, r, err)
		return
	}
	a.renderPage(w, r, "run_history", runHistoryPage{path, runs, len(steps) > 0})
}

// --- JSON API ---

// apiRunStart answers POST /api/testcases/{id}/runs with 201. The body is {}
// or {"sprint_id": 3}. Unlike the button on the screen, the API never picks a
// sprint by itself: without sprint_id the run belongs to no sprint.
func (a *App) apiRunStart(w http.ResponseWriter, r *http.Request) {
	id, ok := a.itemID(w, r)
	if !ok {
		return
	}
	var body struct {
		SprintID *int64 `json:"sprint_id"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	runID, err := a.store.StartRun(r.Context(), id, body.SprintID, a.currentUserName(r))
	if err != nil {
		a.runFail(w, r, err)
		return
	}
	run, err := a.store.GetRun(r.Context(), runID)
	if err != nil {
		a.runFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, run)
}

// apiRunList answers GET /api/testcases/{id}/runs, newest first.
func (a *App) apiRunList(w http.ResponseWriter, r *http.Request) {
	id, ok := a.itemID(w, r)
	if !ok {
		return
	}
	if _, err := a.store.GetTestCase(r.Context(), id); err != nil {
		a.runFail(w, r, err)
		return
	}
	runs, err := a.store.RunsForTestCase(r.Context(), id)
	if err != nil {
		a.runFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, runs)
}

// runDetailJSON is a run with its steps.
type runDetailJSON struct {
	RunRow
	Steps []RunStep `json:"steps"`
}

// apiRunGet answers GET /api/runs/{id}.
func (a *App) apiRunGet(w http.ResponseWriter, r *http.Request) {
	id, ok := a.itemID(w, r)
	if !ok {
		return
	}
	run, err := a.store.GetRun(r.Context(), id)
	if err != nil {
		a.runFail(w, r, err)
		return
	}
	steps, err := a.store.RunSteps(r.Context(), run.TestRun)
	if err != nil {
		a.runFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, runDetailJSON{run, steps})
}

// runSavedJSON is a run after a result was saved, with the new status of the
// requirement.
type runSavedJSON struct {
	RunRow
	RequirementStatus RequirementStatus `json:"requirement_status"`
}

// apiRunSaveStep answers PUT /api/runs/{id}/steps/{stepID}. The answer has the
// new requirement_status, which shows that a result changes it at once (FR-22).
func (a *App) apiRunSaveStep(w http.ResponseWriter, r *http.Request) {
	id, ok := a.itemID(w, r)
	if !ok {
		return
	}
	stepID, err := pathID(r, "stepID")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	var body struct {
		Status StepStatus `json:"status"`
		Note   string     `json:"note"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	in := StepResultInput{StepID: stepID, Status: body.Status, Note: body.Note}
	if err := validateStepResult(&in); err != nil {
		a.runFail(w, r, err)
		return
	}
	if err := a.store.SaveResults(r.Context(), id, []StepResultInput{in}); err != nil {
		a.runFail(w, r, err)
		return
	}
	a.sendSavedRun(w, r, id)
}

// sendSavedRun reads a run and its requirement status again and sends both.
func (a *App) sendSavedRun(w http.ResponseWriter, r *http.Request, runID int64) {
	run, err := a.store.GetRun(r.Context(), runID)
	if err != nil {
		a.runFail(w, r, err)
		return
	}
	t, err := a.store.GetTestCase(r.Context(), run.TestCaseID)
	if err != nil {
		a.runFail(w, r, err)
		return
	}
	status, err := a.requirementStatus(r, t.RequirementID)
	if err != nil {
		a.runFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, runSavedJSON{run, status})
}

// requirementStatusJSON is the answer of GET /api/requirements/{id}/status.
type requirementStatusJSON struct {
	RequirementID int64             `json:"requirement_id"`
	Status        RequirementStatus `json:"status"`
	Tests         []TestCaseState   `json:"tests"`
}

// apiRequirementStatus answers GET /api/requirements/{id}/status: the derived
// status and the tests it comes from.
func (a *App) apiRequirementStatus(w http.ResponseWriter, r *http.Request) {
	id, ok := a.itemID(w, r)
	if !ok {
		return
	}
	if _, err := a.store.GetRequirement(r.Context(), id); err != nil {
		a.runFail(w, r, err)
		return
	}
	groups, err := a.store.testsByRequirement(r.Context(), []int64{id})
	if err != nil {
		a.runFail(w, r, err)
		return
	}
	tests := groups[id]
	if tests == nil {
		tests = []TestCaseState{} // [] instead of null
	}
	writeJSON(w, http.StatusOK, requirementStatusJSON{id, requirementStatusOf(tests), tests})
}
