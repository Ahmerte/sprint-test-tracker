package main

import (
	"context"
	"html/template"
)

// Derived status: owned by Murat (FR-20, FR-21, FR-22).
//
// The signatures below are a contract: Adnan, Umut and Emirhan already call
// them. Murat replaces the bodies; nobody changes the signatures.
//
// Rules (from the course slides):
//   - any step failed            -> test failed
//   - all steps passed           -> test passed
//   - otherwise                  -> test not_run
//   - any test failed            -> requirement failed
//   - all tests passed           -> requirement verified
//   - some test not run / no test-> requirement waiting_for_tests

// DeriveTestStatus returns the status of one run.
// TODO(Murat): real rules + table tests. Placeholder until then.
func DeriveTestStatus(stepCount int, results []StepStatus) TestStatus {
	return TestNotRun
}

// DeriveRequirementStatus returns a requirement's status from its tests.
// TODO(Murat): real rules + table tests. Placeholder until then.
func DeriveRequirementStatus(tests []TestStatus) RequirementStatus {
	return ReqWaitingForTests
}

// TestCaseStatus is the status of the latest run of a test case.
// TODO(Murat): read the latest run and its step results. Placeholder until then.
func (s *Store) TestCaseStatus(ctx context.Context, testCaseID int64) (TestStatus, error) {
	return TestNotRun, nil
}

// RequirementStatuses returns the status of each requested requirement, in one
// query (no N+1). Every id in the input is a key in the result.
// TODO(Murat): real query. Placeholder until then.
func (s *Store) RequirementStatuses(ctx context.Context, requirementIDs []int64) (map[int64]RequirementStatus, error) {
	out := make(map[int64]RequirementStatus, len(requirementIDs))
	for _, id := range requirementIDs {
		out[id] = ReqWaitingForTests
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
