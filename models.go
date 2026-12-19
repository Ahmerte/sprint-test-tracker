package main

import (
	"encoding/json"
	"time"
)

// Shared types for every part of the tracker. Field and JSON names match the
// columns in migrations/001_schema.sql. Ask Mert before changing this file.

// Priority of an epic or requirement.
type Priority string

const (
	PriorityHigh   Priority = "high"
	PriorityMedium Priority = "medium"
	PriorityLow    Priority = "low"
)

// RequirementState is the authoring state a business analyst picks by hand
// (column requirements.status). Not the same as the derived RequirementStatus.
type RequirementState string

const (
	StateDraft      RequirementState = "draft"
	StateApproved   RequirementState = "approved"
	StateDeprecated RequirementState = "deprecated"
)

// SprintStatus moves only forward: planned -> active -> completed.
type SprintStatus string

const (
	SprintPlanned   SprintStatus = "planned"
	SprintActive    SprintStatus = "active"
	SprintCompleted SprintStatus = "completed"
)

// StepStatus is what QA records for one step in a run.
type StepStatus string

const (
	StepPass StepStatus = "pass"
	StepFail StepStatus = "fail"
)

// TestStatus is derived from step results (never stored).
type TestStatus string

const (
	TestPassed TestStatus = "passed"
	TestFailed TestStatus = "failed"
	TestNotRun TestStatus = "not_run"
)

// RequirementStatus is derived from the statuses of its tests (never stored).
type RequirementStatus string

const (
	ReqVerified        RequirementStatus = "verified"
	ReqFailed          RequirementStatus = "failed"
	ReqWaitingForTests RequirementStatus = "waiting_for_tests"
)

type Project struct {
	ID          int64     `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Archived    bool      `json:"archived"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type Epic struct {
	ID          int64     `json:"id"`
	ProjectID   int64     `json:"project_id"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	Priority    Priority  `json:"priority"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type Requirement struct {
	ID          int64            `json:"id"`
	EpicID      int64            `json:"epic_id"`
	Title       string           `json:"title"`
	Description string           `json:"description"`
	Priority    Priority         `json:"priority"`
	State       RequirementState `json:"state"` // column: requirements.status
	CreatedAt   time.Time        `json:"created_at"`
	UpdatedAt   time.Time        `json:"updated_at"`
}

type AcceptanceCriterion struct {
	ID            int64  `json:"id"`
	RequirementID int64  `json:"requirement_id"`
	Position      int    `json:"position"`
	Text          string `json:"text"`
}

type TestCase struct {
	ID            int64     `json:"id"`
	RequirementID int64     `json:"requirement_id"`
	Title         string    `json:"title"`
	Description   string    `json:"description"`
	Preconditions string    `json:"preconditions"`
	CopiedFromID  *int64    `json:"copied_from_id"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

type TestStep struct {
	ID             int64  `json:"id"`
	TestCaseID     int64  `json:"test_case_id"`
	Position       int    `json:"position"`
	Action         string `json:"action"`
	ExpectedResult string `json:"expected_result"`
}

// Sprint dates are calendar days (SQL DATE). They are sent as "YYYY-MM-DD"
// in JSON; see MarshalJSON below.
type Sprint struct {
	ID        int64        `json:"id"`
	ProjectID int64        `json:"project_id"`
	Name      string       `json:"name"`
	StartDate time.Time    `json:"start_date"`
	EndDate   time.Time    `json:"end_date"`
	Status    SprintStatus `json:"status"`
}

// DateLayout is the only date format used in forms, JSON and screens.
const DateLayout = "2006-01-02"

// MarshalJSON writes start_date and end_date as "YYYY-MM-DD" instead of a
// full timestamp, so no time zone shift can show up in the API.
func (s Sprint) MarshalJSON() ([]byte, error) {
	type plain Sprint // same fields, without this method (avoids recursion)
	return json.Marshal(struct {
		plain
		StartDate string `json:"start_date"`
		EndDate   string `json:"end_date"`
	}{plain(s), s.StartDate.Format(DateLayout), s.EndDate.Format(DateLayout)})
}

type TestRun struct {
	ID         int64      `json:"id"`
	TestCaseID int64      `json:"test_case_id"`
	SprintID   *int64     `json:"sprint_id"`
	ExecutedBy string     `json:"executed_by"`
	StartedAt  time.Time  `json:"started_at"`
	FinishedAt *time.Time `json:"finished_at"`
}

// StepResult keeps a copy of the step text at the time of the run, so history
// stays correct when a step is later edited or deleted.
type StepResult struct {
	ID           int64      `json:"id"`
	TestRunID    int64      `json:"test_run_id"`
	TestStepID   *int64     `json:"test_step_id"`
	StepPosition int        `json:"step_position"`
	StepAction   string     `json:"step_action"`
	StepExpected string     `json:"step_expected"`
	Status       StepStatus `json:"status"`
	Note         string     `json:"note"`
	RecordedAt   time.Time  `json:"recorded_at"`
}
