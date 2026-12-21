package main

import (
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

// FR-14–17 sprints: pure rules. Owner: Emirhan.
// Nothing here touches HTTP or the database, so the HTML forms and the JSON
// API share the same rules and the rules are easy to test.

// Errors of the sprint part. inputError values become 400, the others 409
// (see sprintFail in sprints.go).
var (
	ErrSprintNameTaken     = errors.New("A sprint with this name already exists in this project")
	ErrSprintCompleted     = errors.New("The sprint is completed and read-only")
	ErrAnotherSprintActive = errors.New("Another sprint is already active in this project")
	ErrSprintEmpty         = errors.New("Add at least one requirement before starting the sprint")
	ErrAlreadyInSprint     = errors.New("The requirement is already in this sprint")
	// ErrBadTransition is wrapped by canTransition, so errors.Is finds it.
	ErrBadTransition = errors.New("invalid sprint status change")
)

// SprintInput is a sprint after validation: a clean name and two calendar days.
type SprintInput struct {
	Name      string
	StartDate time.Time
	EndDate   time.Time
}

// sprintRequest is the JSON body of POST and PUT. Dates stay strings here
// and are checked by validateSprintInput, like the HTML form fields.
type sprintRequest struct {
	Name      string `json:"name"`
	StartDate string `json:"start_date"`
	EndDate   string `json:"end_date"`
}

// validateSprintInput checks the fields of a sprint (FR-14). The name is
// required and at most 200 characters. Dates must be YYYY-MM-DD and the end
// may be the same day as the start, but not before it.
func validateSprintInput(name, start, end string) (SprintInput, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return SprintInput{}, badInput("name is required")
	}
	if utf8.RuneCountInString(name) > maxTitleLength {
		return SprintInput{}, badInput("name must be at most %d characters", maxTitleLength)
	}
	startDate, err := parseDate("start_date", start)
	if err != nil {
		return SprintInput{}, err
	}
	endDate, err := parseDate("end_date", end)
	if err != nil {
		return SprintInput{}, err
	}
	if endDate.Before(startDate) {
		return SprintInput{}, badInput("End date must be on or after the start date")
	}
	return SprintInput{Name: name, StartDate: startDate, EndDate: endDate}, nil
}

// parseDate reads one "YYYY-MM-DD" field. time.Parse without a time zone
// gives midnight UTC, so the day never shifts when it is formatted again.
func parseDate(field, value string) (time.Time, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return time.Time{}, badInput("%s is required", field)
	}
	d, err := time.Parse(DateLayout, value)
	if err != nil {
		return time.Time{}, badInput("%s must be a date in YYYY-MM-DD format", field)
	}
	return d, nil
}

// parseSprintStatus checks a status sent to the API. An unknown word is 400;
// a known one that is not allowed now is decided later by canTransition (409).
func parseSprintStatus(s string) (SprintStatus, error) {
	switch st := SprintStatus(s); st {
	case SprintPlanned, SprintActive, SprintCompleted:
		return st, nil
	}
	return "", badInput("status must be one of planned, active, completed")
}

// canTransition reports whether a sprint may move from one status to another
// (FR-17). Only two moves exist: planned -> active and active -> completed.
// There is no way back, no skipping and no move to the same status.
func canTransition(from, to SprintStatus) error {
	if (from == SprintPlanned && to == SprintActive) ||
		(from == SprintActive && to == SprintCompleted) {
		return nil
	}
	return fmt.Errorf("%w: a %s sprint cannot become %s", ErrBadTransition, from, to)
}

// countNotVerified counts the requirements whose derived status is not
// verified. The "Complete sprint" screen uses it to warn the user.
func countNotVerified(rows []SprintRequirementRow) int {
	n := 0
	for _, r := range rows {
		if r.TestStatus != ReqVerified {
			n++
		}
	}
	return n
}

// EpicGroup is one epic with its requirements, for the "add to sprint" list.
type EpicGroup struct {
	EpicID       int64
	EpicTitle    string
	Requirements []Requirement
}

// requirementWithEpic is a requirement and the title of its epic, as the
// store reads it before grouping.
type requirementWithEpic struct {
	Requirement
	EpicTitle string
}

// groupByEpic puts requirements under their epic, keeping the input order.
// The input must already be sorted by epic, so equal epics are neighbours.
func groupByEpic(list []requirementWithEpic) []EpicGroup {
	var groups []EpicGroup
	for _, r := range list {
		last := len(groups) - 1
		if last < 0 || groups[last].EpicID != r.EpicID {
			groups = append(groups, EpicGroup{EpicID: r.EpicID, EpicTitle: r.EpicTitle})
			last++
		}
		groups[last].Requirements = append(groups[last].Requirements, r.Requirement)
	}
	return groups
}

// sprintJSON is a sprint as the API sends it. It is needed only where a sprint
// is embedded in a bigger answer: embedding Sprint itself would promote its
// MarshalJSON method and the extra fields (requirement_count...) would be lost.
type sprintJSON struct {
	ID        int64        `json:"id"`
	ProjectID int64        `json:"project_id"`
	Name      string       `json:"name"`
	StartDate string       `json:"start_date"`
	EndDate   string       `json:"end_date"`
	Status    SprintStatus `json:"status"`
}

// toSprintJSON copies a sprint and writes its dates as "YYYY-MM-DD".
func toSprintJSON(s Sprint) sprintJSON {
	return sprintJSON{s.ID, s.ProjectID, s.Name, s.StartDate.Format(DateLayout), s.EndDate.Format(DateLayout), s.Status}
}
