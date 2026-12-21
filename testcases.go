package main

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
)

// FR-09–13 test cases and steps: screens and JSON API.
// Owner: Muhammed Umut Varol (220218040).

// registerTestCaseRoutes adds every route of this part. app.go calls it.
// GET /api/requirements/{id}/testcases belongs to Adnan (requirements.go):
// registering it twice would make the app panic at start.
func (a *App) registerTestCaseRoutes(mux *http.ServeMux) {
	// Screens
	mux.HandleFunc("GET /requirements/{id}/testcases/new", a.testCaseNew)
	mux.HandleFunc("POST /requirements/{id}/testcases", a.testCaseCreate)
	mux.HandleFunc("GET /testcases/{id}", a.testCaseDetail)
	mux.HandleFunc("GET /testcases/{id}/edit", a.testCaseEdit)
	mux.HandleFunc("POST /testcases/{id}/edit", a.testCaseUpdate)
	mux.HandleFunc("POST /testcases/{id}/steps", a.stepCreate)
	mux.HandleFunc("GET /steps/{id}/edit", a.stepEdit)
	mux.HandleFunc("POST /steps/{id}/edit", a.stepUpdate)
	mux.HandleFunc("POST /steps/{id}/delete", a.stepDelete)
	mux.HandleFunc("POST /steps/{id}/move", a.stepMove)
	mux.HandleFunc("GET /testcases/{id}/copy", a.testCaseCopyForm)
	mux.HandleFunc("POST /testcases/{id}/copy", a.testCaseCopy)

	// JSON API
	mux.HandleFunc("POST /api/requirements/{id}/testcases", a.apiTestCaseCreate)
	mux.HandleFunc("GET /api/testcases/{id}", a.apiTestCaseGet)
	mux.HandleFunc("PUT /api/testcases/{id}", a.apiTestCaseUpdate)
	mux.HandleFunc("GET /api/testcases/{id}/steps", a.apiStepList)
	mux.HandleFunc("POST /api/testcases/{id}/steps", a.apiStepCreate)
	mux.HandleFunc("PUT /api/steps/{id}", a.apiStepUpdate)
	mux.HandleFunc("DELETE /api/steps/{id}", a.apiStepDelete)
	mux.HandleFunc("PUT /api/testcases/{id}/steps/order", a.apiStepOrder)
	mux.HandleFunc("POST /api/testcases/{id}/copy", a.apiTestCaseCopy)
}

// testCaseFail answers a request that failed. It knows the errors of this
// part and leaves the rest (404, archived, unexpected) to projectFail.
func (a *App) testCaseFail(w http.ResponseWriter, r *http.Request, err error) {
	var bad inputError
	switch {
	case errors.As(err, &bad):
		a.projectMessage(w, r, http.StatusBadRequest, bad.Error())
	case errors.Is(err, ErrStepAtEdge):
		a.projectMessage(w, r, http.StatusConflict, err.Error())
	default:
		a.projectFail(w, r, err)
	}
}

// redirectToTestCase sends the browser to the test case page (303: after a
// POST the browser must GET the page, so a reload does not post again).
func redirectToTestCase(w http.ResponseWriter, r *http.Request, id int64) {
	http.Redirect(w, r, fmt.Sprintf("/testcases/%d", id), http.StatusSeeOther)
}

// --- screens: data of the pages ---

// testCaseFormPage is the data of testcase_form.html. TestCase is nil for a
// new one. Requirements is the "move to" list and is used only when editing.
type testCaseFormPage struct {
	RequirementPath
	TestCase      *TestCase
	Requirements  []RequirementOption
	RequirementID int64
	Input         TestCaseInput
	StepsText     string
	Error         string
}

// stepRow is a step plus what the Up and Down buttons need to know.
type stepRow struct {
	TestStep
	First, Last bool
}

// testCaseDetailPage is the data of testcase_detail.html. StepError and
// StepInput keep what the user typed in the "new step" form after a mistake.
type testCaseDetailPage struct {
	TestCasePath
	Steps        []stepRow
	Status       TestStatus
	CopiedFromID int64
	StepInput    StepInput
	StepPosition string
	StepError    string
	NoStepsToRun bool
}

// testCaseStepPage is the data of testcase_step_form.html.
type testCaseStepPage struct {
	TestCasePath
	Step  TestStep
	Input StepInput
	Error string
}

// testCaseCopyPage is the data of testcase_copy.html.
type testCaseCopyPage struct {
	TestCasePath
	Requirements []RequirementOption
	Error        string
}

// --- screens: create and read ---

// testCaseNew shows the empty form for a requirement.
func (a *App) testCaseNew(w http.ResponseWriter, r *http.Request) {
	id, ok := a.itemID(w, r)
	if !ok {
		return
	}
	path, err := a.store.RequirementPath(r.Context(), id)
	if err == nil && path.Project.Archived {
		err = ErrProjectArchived
	}
	if err != nil {
		a.projectFail(w, r, err)
		return
	}
	a.renderPage(w, r, "testcase_form", testCaseFormPage{RequirementPath: path})
}

// testCaseCreate saves the form and redirects to the new test case. The "first
// steps" box has one step per line: action | expected result.
func (a *App) testCaseCreate(w http.ResponseWriter, r *http.Request) {
	id, ok := a.itemID(w, r)
	if !ok || !a.parseItemForm(w, r) {
		return
	}
	path, err := a.store.RequirementPath(r.Context(), id)
	if err == nil && path.Project.Archived {
		err = ErrProjectArchived
	}
	if err != nil {
		a.projectFail(w, r, err)
		return
	}
	in := TestCaseInput{
		Title:         r.PostForm.Get("title"),
		Description:   r.PostForm.Get("description"),
		Preconditions: r.PostForm.Get("preconditions"),
	}
	stepsText := r.PostForm.Get("steps")
	in.Steps, err = parseStepLines(stepsText)
	if err == nil {
		err = validateTestCaseInput(&in)
	}
	if err != nil {
		a.renderPageStatus(w, r, "testcase_form", testCaseFormPage{
			RequirementPath: path, Input: in, StepsText: stepsText, Error: err.Error(),
		}, http.StatusBadRequest)
		return
	}
	t, err := a.store.CreateTestCase(r.Context(), id, in)
	if err != nil {
		a.testCaseFail(w, r, err)
		return
	}
	redirectToTestCase(w, r, t.ID)
}

// loadTestCaseDetail reads everything the test case page shows.
func (a *App) loadTestCaseDetail(r *http.Request, id int64) (testCaseDetailPage, error) {
	var page testCaseDetailPage
	var err error
	if page.TestCasePath, err = a.store.TestCasePath(r.Context(), id); err != nil {
		return page, err
	}
	steps, err := a.store.StepsForTestCase(r.Context(), id)
	if err != nil {
		return page, err
	}
	for i, st := range steps {
		page.Steps = append(page.Steps, stepRow{st, i == 0, i == len(steps)-1})
	}
	page.NoStepsToRun = len(steps) == 0
	if page.TestCase.CopiedFromID != nil {
		page.CopiedFromID = *page.TestCase.CopiedFromID
	}
	// Derived by Murat's code from the latest run; never stored.
	page.Status, err = a.store.TestCaseStatus(r.Context(), id)
	return page, err
}

// testCaseDetail shows the test case with its numbered steps.
func (a *App) testCaseDetail(w http.ResponseWriter, r *http.Request) {
	id, ok := a.itemID(w, r)
	if !ok {
		return
	}
	page, err := a.loadTestCaseDetail(r, id)
	if err != nil {
		a.testCaseFail(w, r, err)
		return
	}
	a.renderPage(w, r, "testcase_detail", page)
}

// --- screens: edit ---

// loadTestCaseForm prepares the edit form with the saved values.
func (a *App) loadTestCaseForm(r *http.Request, id int64) (testCaseFormPage, error) {
	path, err := a.store.activeTestCase(r.Context(), id)
	if err != nil {
		return testCaseFormPage{}, err
	}
	options, err := a.store.ProjectRequirements(r.Context(), path.Project.ID)
	if err != nil {
		return testCaseFormPage{}, err
	}
	t := path.TestCase
	return testCaseFormPage{
		RequirementPath: path.RequirementPath, TestCase: &t, Requirements: options,
		RequirementID: t.RequirementID,
		Input:         TestCaseInput{Title: t.Title, Description: t.Description, Preconditions: t.Preconditions},
	}, nil
}

// testCaseEdit shows the form filled with the current values.
func (a *App) testCaseEdit(w http.ResponseWriter, r *http.Request) {
	id, ok := a.itemID(w, r)
	if !ok {
		return
	}
	page, err := a.loadTestCaseForm(r, id)
	if err != nil {
		a.testCaseFail(w, r, err)
		return
	}
	a.renderPage(w, r, "testcase_form", page)
}

// testCaseUpdate saves the edit form and redirects to the test case.
func (a *App) testCaseUpdate(w http.ResponseWriter, r *http.Request) {
	id, ok := a.itemID(w, r)
	if !ok || !a.parseItemForm(w, r) {
		return
	}
	page, err := a.loadTestCaseForm(r, id)
	if err != nil {
		a.testCaseFail(w, r, err)
		return
	}
	// A value that is not a number becomes 0, which is no requirement, so
	// UpdateTestCase rejects it.
	requirementID, _ := strconv.ParseInt(r.PostForm.Get("requirement_id"), 10, 64)
	in := TestCaseInput{
		Title:         r.PostForm.Get("title"),
		Description:   r.PostForm.Get("description"),
		Preconditions: r.PostForm.Get("preconditions"),
		RequirementID: &requirementID,
	}
	formErr := validateTestCaseInput(&in)
	if formErr == nil {
		_, err = a.store.UpdateTestCase(r.Context(), id, in)
		var bad inputError
		switch {
		case err == nil:
			redirectToTestCase(w, r, id)
			return
		case errors.As(err, &bad):
			formErr = bad // e.g. the requirement is in another project
		default:
			a.testCaseFail(w, r, err)
			return
		}
	}
	// A mistake in the form: show it again with what the user typed.
	page.Input, page.RequirementID, page.Error = in, requirementID, formErr.Error()
	a.renderPageStatus(w, r, "testcase_form", page, http.StatusBadRequest)
}

// --- screens: steps ---

// stepInputFromForm reads the "new step" form. The position box is optional;
// when it is filled it must be a number.
func stepInputFromForm(r *http.Request) (in StepInput, positionText string, err error) {
	in = StepInput{Action: r.PostForm.Get("action"), ExpectedResult: r.PostForm.Get("expected_result")}
	positionText = strings.TrimSpace(r.PostForm.Get("position"))
	if positionText != "" {
		n, convErr := strconv.Atoi(positionText)
		if convErr != nil {
			return in, positionText, errors.New("position must be a number")
		}
		in.Position = &n
	}
	return in, positionText, validateStepInput(&in)
}

// stepCreate adds one step from the form on the test case page.
func (a *App) stepCreate(w http.ResponseWriter, r *http.Request) {
	id, ok := a.itemID(w, r)
	if !ok || !a.parseItemForm(w, r) {
		return
	}
	in, positionText, formErr := stepInputFromForm(r)
	if formErr == nil {
		_, err := a.store.AddStep(r.Context(), id, in)
		var bad inputError
		switch {
		case err == nil:
			redirectToTestCase(w, r, id)
			return
		case errors.As(err, &bad):
			formErr = bad // e.g. the position is too large
		default:
			a.testCaseFail(w, r, err)
			return
		}
	}
	// A mistake in the form: show the test case page again, keeping the input.
	page, err := a.loadTestCaseDetail(r, id)
	if err != nil {
		a.testCaseFail(w, r, err)
		return
	}
	page.StepInput, page.StepPosition, page.StepError = in, positionText, formErr.Error()
	a.renderPageStatus(w, r, "testcase_detail", page, http.StatusBadRequest)
}

// loadStepPage prepares the step edit form.
func (a *App) loadStepPage(r *http.Request, stepID int64) (testCaseStepPage, error) {
	st, err := a.store.GetStep(r.Context(), stepID)
	if err != nil {
		return testCaseStepPage{}, err
	}
	path, err := a.store.activeTestCase(r.Context(), st.TestCaseID)
	if err != nil {
		return testCaseStepPage{}, err
	}
	return testCaseStepPage{
		TestCasePath: path, Step: st,
		Input: StepInput{Action: st.Action, ExpectedResult: st.ExpectedResult},
	}, nil
}

// stepEdit shows the form of one step.
func (a *App) stepEdit(w http.ResponseWriter, r *http.Request) {
	id, ok := a.itemID(w, r)
	if !ok {
		return
	}
	page, err := a.loadStepPage(r, id)
	if err != nil {
		a.testCaseFail(w, r, err)
		return
	}
	a.renderPage(w, r, "testcase_step_form", page)
}

// stepUpdate saves the step form and goes back to the test case.
func (a *App) stepUpdate(w http.ResponseWriter, r *http.Request) {
	id, ok := a.itemID(w, r)
	if !ok || !a.parseItemForm(w, r) {
		return
	}
	page, err := a.loadStepPage(r, id)
	if err != nil {
		a.testCaseFail(w, r, err)
		return
	}
	in := StepInput{Action: r.PostForm.Get("action"), ExpectedResult: r.PostForm.Get("expected_result")}
	if err := validateStepInput(&in); err != nil {
		page.Input, page.Error = in, err.Error()
		a.renderPageStatus(w, r, "testcase_step_form", page, http.StatusBadRequest)
		return
	}
	if _, err := a.store.UpdateStep(r.Context(), id, in); err != nil {
		a.testCaseFail(w, r, err)
		return
	}
	redirectToTestCase(w, r, page.Step.TestCaseID)
}

// stepDelete removes a step; the steps after it move up by one.
func (a *App) stepDelete(w http.ResponseWriter, r *http.Request) {
	id, ok := a.itemID(w, r)
	if !ok {
		return
	}
	testCaseID, err := a.store.DeleteStep(r.Context(), id)
	if err != nil {
		a.testCaseFail(w, r, err)
		return
	}
	redirectToTestCase(w, r, testCaseID)
}

// stepMove moves a step one place up or down: POST /steps/{id}/move?dir=up.
func (a *App) stepMove(w http.ResponseWriter, r *http.Request) {
	id, ok := a.itemID(w, r)
	if !ok {
		return
	}
	testCaseID, err := a.store.MoveStep(r.Context(), id, r.URL.Query().Get("dir"))
	if err != nil {
		a.testCaseFail(w, r, err)
		return
	}
	redirectToTestCase(w, r, testCaseID)
}

// --- screens: copy ---

// loadCopyPage prepares the copy form with the requirements of the project.
func (a *App) loadCopyPage(r *http.Request, id int64) (testCaseCopyPage, error) {
	path, err := a.store.activeTestCase(r.Context(), id)
	if err != nil {
		return testCaseCopyPage{}, err
	}
	options, err := a.store.ProjectRequirements(r.Context(), path.Project.ID)
	return testCaseCopyPage{TestCasePath: path, Requirements: options}, err
}

// testCaseCopyForm lets the user pick the requirement that gets the copy.
func (a *App) testCaseCopyForm(w http.ResponseWriter, r *http.Request) {
	id, ok := a.itemID(w, r)
	if !ok {
		return
	}
	page, err := a.loadCopyPage(r, id)
	if err != nil {
		a.testCaseFail(w, r, err)
		return
	}
	a.renderPage(w, r, "testcase_copy", page)
}

// testCaseCopy makes the copy and opens it.
func (a *App) testCaseCopy(w http.ResponseWriter, r *http.Request) {
	id, ok := a.itemID(w, r)
	if !ok || !a.parseItemForm(w, r) {
		return
	}
	// A value that is not a number becomes 0, which is no requirement, so
	// CopyTestCase rejects it with a 400.
	requirementID, _ := strconv.ParseInt(r.PostForm.Get("requirement_id"), 10, 64)
	t, err := a.store.CopyTestCase(r.Context(), id, &requirementID)
	var bad inputError
	if errors.As(err, &bad) {
		page, loadErr := a.loadCopyPage(r, id)
		if loadErr != nil {
			a.testCaseFail(w, r, loadErr)
			return
		}
		page.Error = bad.Error()
		a.renderPageStatus(w, r, "testcase_copy", page, http.StatusBadRequest)
		return
	}
	if err != nil {
		a.testCaseFail(w, r, err)
		return
	}
	redirectToTestCase(w, r, t.ID)
}

// --- JSON API ---

// testCaseJSON is the API answer for one test case.
type testCaseJSON struct {
	TestCase
	Steps  []TestStep `json:"steps"`
	Status TestStatus `json:"status"`
}

// sendTestCase reads a test case again and sends it, so create, read, update
// and copy all answer with the same fields.
func (a *App) sendTestCase(w http.ResponseWriter, r *http.Request, status int, id int64) {
	t, err := a.store.GetTestCase(r.Context(), id)
	if err != nil {
		a.testCaseFail(w, r, err)
		return
	}
	steps, err := a.store.StepsForTestCase(r.Context(), id)
	if err != nil {
		a.testCaseFail(w, r, err)
		return
	}
	testStatus, err := a.store.TestCaseStatus(r.Context(), id)
	if err != nil {
		a.testCaseFail(w, r, err)
		return
	}
	writeJSON(w, status, testCaseJSON{t, steps, testStatus})
}

// apiTestCaseCreate answers POST /api/requirements/{id}/testcases.
func (a *App) apiTestCaseCreate(w http.ResponseWriter, r *http.Request) {
	id, ok := a.itemID(w, r)
	if !ok {
		return
	}
	var in TestCaseInput
	err := decodeJSON(w, r, &in)
	if err == nil && in.RequirementID != nil {
		err = errors.New("requirement_id comes from the path and must not be in the body")
	}
	if err == nil {
		err = validateTestCaseInput(&in)
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	t, err := a.store.CreateTestCase(r.Context(), id, in)
	if err != nil {
		a.testCaseFail(w, r, err)
		return
	}
	a.sendTestCase(w, r, http.StatusCreated, t.ID)
}

// apiTestCaseGet answers GET /api/testcases/{id}.
func (a *App) apiTestCaseGet(w http.ResponseWriter, r *http.Request) {
	id, ok := a.itemID(w, r)
	if !ok {
		return
	}
	a.sendTestCase(w, r, http.StatusOK, id)
}

// apiTestCaseUpdate answers PUT /api/testcases/{id}.
func (a *App) apiTestCaseUpdate(w http.ResponseWriter, r *http.Request) {
	id, ok := a.itemID(w, r)
	if !ok {
		return
	}
	var in TestCaseInput
	err := decodeJSON(w, r, &in)
	if err == nil && in.Steps != nil {
		err = errors.New("steps cannot be changed here, use /api/testcases/{id}/steps")
	}
	if err == nil {
		err = validateTestCaseInput(&in)
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if _, err := a.store.UpdateTestCase(r.Context(), id, in); err != nil {
		a.testCaseFail(w, r, err)
		return
	}
	a.sendTestCase(w, r, http.StatusOK, id)
}

// apiStepList answers GET /api/testcases/{id}/steps.
func (a *App) apiStepList(w http.ResponseWriter, r *http.Request) {
	id, ok := a.itemID(w, r)
	if !ok {
		return
	}
	if _, err := a.store.GetTestCase(r.Context(), id); err != nil {
		a.testCaseFail(w, r, err)
		return
	}
	steps, err := a.store.StepsForTestCase(r.Context(), id)
	a.sendItem(w, r, steps, err)
}

// apiStepCreate answers POST /api/testcases/{id}/steps.
func (a *App) apiStepCreate(w http.ResponseWriter, r *http.Request) {
	id, ok := a.itemID(w, r)
	if !ok {
		return
	}
	var in StepInput
	err := decodeJSON(w, r, &in)
	if err == nil {
		err = validateStepInput(&in)
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	st, err := a.store.AddStep(r.Context(), id, in)
	if err != nil {
		a.testCaseFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, st)
}

// apiStepUpdate answers PUT /api/steps/{id}.
func (a *App) apiStepUpdate(w http.ResponseWriter, r *http.Request) {
	id, ok := a.itemID(w, r)
	if !ok {
		return
	}
	var in StepInput
	err := decodeJSON(w, r, &in)
	if err == nil && in.Position != nil {
		err = errors.New("position cannot be changed here, use PUT /api/testcases/{id}/steps/order")
	}
	if err == nil {
		err = validateStepInput(&in)
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	st, err := a.store.UpdateStep(r.Context(), id, in)
	a.sendStep(w, r, st, err)
}

// sendStep sends one step (200), or the error.
func (a *App) sendStep(w http.ResponseWriter, r *http.Request, st TestStep, err error) {
	if err != nil {
		a.testCaseFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

// apiStepDelete answers DELETE /api/steps/{id} with 204 and no body.
func (a *App) apiStepDelete(w http.ResponseWriter, r *http.Request) {
	id, ok := a.itemID(w, r)
	if !ok {
		return
	}
	if _, err := a.store.DeleteStep(r.Context(), id); err != nil {
		a.testCaseFail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// apiStepOrder answers PUT /api/testcases/{id}/steps/order with the whole new
// order: {"step_ids": [5, 3, 4]}.
func (a *App) apiStepOrder(w http.ResponseWriter, r *http.Request) {
	id, ok := a.itemID(w, r)
	if !ok {
		return
	}
	var in struct {
		StepIDs []int64 `json:"step_ids"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	steps, err := a.store.ReorderSteps(r.Context(), id, in.StepIDs)
	if err != nil {
		a.testCaseFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, steps)
}

// apiTestCaseCopy answers POST /api/testcases/{id}/copy. The body is optional:
// {"requirement_id": 7} picks another requirement of the same project.
func (a *App) apiTestCaseCopy(w http.ResponseWriter, r *http.Request) {
	id, ok := a.itemID(w, r)
	if !ok {
		return
	}
	var in struct {
		RequirementID *int64 `json:"requirement_id"`
	}
	if r.ContentLength != 0 {
		if err := decodeJSON(w, r, &in); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	t, err := a.store.CopyTestCase(r.Context(), id, in.RequirementID)
	if err != nil {
		a.testCaseFail(w, r, err)
		return
	}
	a.sendTestCase(w, r, http.StatusCreated, t.ID)
}
