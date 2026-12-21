package main

import (
	"context"
	"html/template"
	"slices"
)

// Derived status (FR-20, FR-21, FR-22). Owner: Murat.
//
// The signatures of DeriveTestStatus, DeriveRequirementStatus, TestCaseStatus
// and RequirementStatuses are a contract: Adnan, Umut and Emirhan call them.
//
// Rules (from the course slides):
//   - any step failed            -> test failed
//   - all steps passed           -> test passed
//   - otherwise                  -> test not_run
//   - any test failed            -> requirement failed
//   - all tests passed           -> requirement verified
//   - some test not run / no test-> requirement waiting_for_tests
//
// No derived status is ever stored. Every page load calculates it from
// step_results, so a saved result is visible everywhere on the next read and
// a stored copy can never become wrong (FR-22).

// --- pure rules: no database, no side effects ---

// DeriveTestStatus returns the status of one run. stepCount is how many steps
// the test case has now; results are the step results entered in that run.
func DeriveTestStatus(stepCount int, results []StepStatus) TestStatus {
	// One failed step is enough, even when other steps have no result yet.
	if slices.Contains(results, StepFail) {
		return TestFailed
	}
	// No fail here, so every result is a pass. The test passed only when each
	// step has one. A test case without steps can never pass.
	if stepCount > 0 && len(results) == stepCount {
		return TestPassed
	}
	return TestNotRun
}

// DeriveRequirementStatus returns a requirement's status from its tests.
func DeriveRequirementStatus(tests []TestStatus) RequirementStatus {
	// A failed test wins over a test that was not run.
	if slices.Contains(tests, TestFailed) {
		return ReqFailed
	}
	// Without tests nothing is proven, so the requirement is not verified.
	if len(tests) == 0 || slices.Contains(tests, TestNotRun) {
		return ReqWaitingForTests
	}
	return ReqVerified
}

// BoardSummary is the row of numbers on top of the sprint board.
type BoardSummary struct {
	Total           int `json:"total"`
	Verified        int `json:"verified"`
	Failed          int `json:"failed"`
	Waiting         int `json:"waiting"`
	VerifiedPercent int `json:"verified_percent"`
}

// SummarizeBoard counts the requirement statuses of a sprint. The percentage
// is rounded down, so 100 means that really everything is verified.
func SummarizeBoard(reqs []RequirementStatus) BoardSummary {
	sum := BoardSummary{Total: len(reqs)}
	for _, status := range reqs {
		switch status {
		case ReqVerified:
			sum.Verified++
		case ReqFailed:
			sum.Failed++
		default:
			sum.Waiting++
		}
	}
	if sum.Total > 0 { // an empty sprint would divide by zero
		sum.VerifiedPercent = sum.Verified * 100 / sum.Total
	}
	return sum
}

// --- reading from the database ---

// countedResults is the part of a SELECT that counts the passed and failed
// results (alias sr) of a run. A pass of a step that was deleted later
// (test_step_id is NULL) is not counted: it proves nothing about the steps the
// test case has now. A fail always counts, so deleting the failed step cannot
// turn a failed test green; the test must be run again.
const countedResults = `
	count(*) FILTER (WHERE sr.status = 'pass' AND sr.test_step_id IS NOT NULL),
	count(*) FILTER (WHERE sr.status = 'fail')`

// statusFromCounts turns the two counts of countedResults back into a list of
// results, so that DeriveTestStatus stays the only place with the rule.
func statusFromCounts(stepCount, passed, failed int) TestStatus {
	results := append(slices.Repeat([]StepStatus{StepPass}, passed),
		slices.Repeat([]StepStatus{StepFail}, failed)...)
	return DeriveTestStatus(stepCount, results)
}

// TestCaseState is a test case with its derived status.
type TestCaseState struct {
	TestCaseID    int64      `json:"test_case_id"`
	RequirementID int64      `json:"-"`
	Title         string     `json:"title"`
	Status        TestStatus `json:"status"`
}

// testCaseStates reads test cases with their status in one query. condition is
// a fixed text from this file (never user input) that uses $1 for arg.
//
// The LATERAL part runs once per test case and picks its latest run: the one
// started last, and the higher id when two started at the same moment. LEFT
// JOIN keeps test cases that have no run; their counts are 0 (= not run).
func (s *Store) testCaseStates(ctx context.Context, condition string, arg any) ([]TestCaseState, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT t.id, t.requirement_id, t.title,
		        (SELECT count(*) FROM test_steps st WHERE st.test_case_id = t.id),`+countedResults+`
		 FROM test_cases t
		 LEFT JOIN LATERAL (
		   SELECT r.id FROM test_runs r WHERE r.test_case_id = t.id
		   ORDER BY r.started_at DESC, r.id DESC LIMIT 1
		 ) latest ON TRUE
		 LEFT JOIN step_results sr ON sr.test_run_id = latest.id
		 WHERE `+condition+`
		 GROUP BY t.id
		 ORDER BY t.id`, arg)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []TestCaseState{}
	for rows.Next() {
		var t TestCaseState
		var steps, passed, failed int
		if err := rows.Scan(&t.TestCaseID, &t.RequirementID, &t.Title, &steps, &passed, &failed); err != nil {
			return nil, err
		}
		t.Status = statusFromCounts(steps, passed, failed)
		list = append(list, t)
	}
	return list, rows.Err()
}

// TestCaseStatus is the status of the latest run of a test case, or not_run
// when it was never run. Returns ErrNotFound for a missing test case.
func (s *Store) TestCaseStatus(ctx context.Context, testCaseID int64) (TestStatus, error) {
	list, err := s.testCaseStates(ctx, `t.id = $1`, testCaseID)
	if err != nil {
		return "", err
	}
	if len(list) == 0 {
		return "", ErrNotFound
	}
	return list[0].Status, nil
}

// testsByRequirement reads the test cases of many requirements in one query
// and groups them. A requirement without test cases has no key in the map.
func (s *Store) testsByRequirement(ctx context.Context, requirementIDs []int64) (map[int64][]TestCaseState, error) {
	list, err := s.testCaseStates(ctx, `t.requirement_id = ANY($1)`, requirementIDs)
	if err != nil {
		return nil, err
	}
	groups := map[int64][]TestCaseState{}
	for _, t := range list {
		groups[t.RequirementID] = append(groups[t.RequirementID], t)
	}
	return groups, nil
}

// requirementStatusOf applies the requirement rule to a list of test cases.
func requirementStatusOf(tests []TestCaseState) RequirementStatus {
	statuses := make([]TestStatus, len(tests))
	for i, t := range tests {
		statuses[i] = t.Status
	}
	return DeriveRequirementStatus(statuses)
}

// RequirementStatuses returns the status of each requested requirement, in one
// query (no N+1). Every id in the input is a key in the result; a requirement
// without test cases is waiting_for_tests.
func (s *Store) RequirementStatuses(ctx context.Context, requirementIDs []int64) (map[int64]RequirementStatus, error) {
	groups, err := s.testsByRequirement(ctx, requirementIDs)
	if err != nil {
		return nil, err
	}
	out := make(map[int64]RequirementStatus, len(requirementIDs))
	for _, id := range requirementIDs {
		out[id] = requirementStatusOf(groups[id])
	}
	return out, nil
}

// statusPill renders a status as a coloured label. Available in every
// template as {{statusPill .Status}}. It accepts TestStatus,
// RequirementStatus, SprintStatus or a plain string.
func statusPill(v any) template.HTML {
	var s string
	switch t := v.(type) {
	case TestStatus:
		s = string(t)
	case RequirementStatus:
		s = string(t)
	case SprintStatus:
		s = string(t)
	case string:
		s = t
	}
	label, class := "Unknown", "pill-off"
	switch s {
	case "passed":
		label, class = "Passed", "pill-pass"
	case "verified":
		label, class = "Verified", "pill-pass"
	case "failed":
		label, class = "Failed", "pill-fail"
	case "not_run":
		label, class = "Not run", "pill-off"
	case "waiting_for_tests":
		label, class = "Waiting for tests", "pill-off"
	case "planned":
		label, class = "Planned", "pill-off"
	case "active":
		label, class = "Active", "pill-on"
	case "completed":
		label, class = "Completed", "pill-pass"
	}
	// label and class come only from the constants above, never from user
	// input, so returning template.HTML here is safe.
	return template.HTML(`<span class="pill ` + class + `">` + label + `</span>`)
}
