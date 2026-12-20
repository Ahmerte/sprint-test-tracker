package main

import (
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"
)

// This file holds the pure rules for projects, epics and requirements
// (FR-01 to FR-07). Nothing here touches HTTP or the database, so the HTML
// forms and the JSON API share the same rules and they are easy to test.

const (
	maxTitleLength       = 200
	maxDescriptionLength = 5000
)

// ProjectInput is what a user sends to create or edit a project.
type ProjectInput struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

// EpicInput is what a user sends to create or edit an epic.
type EpicInput struct {
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Priority    Priority `json:"priority"`
}

// RequirementInput is what a user sends to create or edit a requirement.
// EpicID is only used when editing, to move the requirement to another epic.
type RequirementInput struct {
	Title              string           `json:"title"`
	Description        string           `json:"description"`
	Priority           Priority         `json:"priority"`
	State              RequirementState `json:"state"`
	AcceptanceCriteria []string         `json:"acceptance_criteria"`
	EpicID             *int64           `json:"epic_id"`
}

// setDefaults fills the optional fields of a new epic.
// It is called only on create, so an edit can never reset a value silently.
func (in *EpicInput) setDefaults() {
	if in.Priority == "" {
		in.Priority = PriorityMedium
	}
}

// setDefaults fills the optional fields of a new requirement (create only).
func (in *RequirementInput) setDefaults() {
	if in.Priority == "" {
		in.Priority = PriorityMedium
	}
	if in.State == "" {
		in.State = StateDraft
	}
}

// validateProjectInput trims the fields in place and checks them.
func validateProjectInput(in *ProjectInput) error {
	in.Name = strings.TrimSpace(in.Name)
	in.Description = strings.TrimSpace(in.Description)
	if err := validateTitle("name", in.Name); err != nil {
		return err
	}
	return validateDescription(in.Description)
}

// validateEpicInput trims the fields in place and checks them.
func validateEpicInput(in *EpicInput) error {
	in.Title = strings.TrimSpace(in.Title)
	in.Description = strings.TrimSpace(in.Description)
	if err := validateTitle("title", in.Title); err != nil {
		return err
	}
	if err := validateDescription(in.Description); err != nil {
		return err
	}
	return validatePriority(in.Priority)
}

// validateRequirementInput trims the fields in place, drops blank acceptance
// criteria and checks the rest.
func validateRequirementInput(in *RequirementInput) error {
	in.Title = strings.TrimSpace(in.Title)
	in.Description = strings.TrimSpace(in.Description)
	if in.AcceptanceCriteria != nil { // nil means "not sent", see UpdateRequirement
		in.AcceptanceCriteria = cleanCriteria(in.AcceptanceCriteria)
	}
	if err := validateTitle("title", in.Title); err != nil {
		return err
	}
	if err := validateDescription(in.Description); err != nil {
		return err
	}
	if err := validatePriority(in.Priority); err != nil {
		return err
	}
	return validateRequirementState(in.State)
}

// validateTitle checks a required short text. The field name is used in the
// message. Characters are counted, not bytes, so "ş" counts as one.
func validateTitle(field, value string) error {
	if value == "" {
		return fmt.Errorf("%s is required", field)
	}
	if utf8.RuneCountInString(value) > maxTitleLength {
		return fmt.Errorf("%s must be at most %d characters", field, maxTitleLength)
	}
	return nil
}

// validateDescription checks the optional long text.
func validateDescription(value string) error {
	if utf8.RuneCountInString(value) > maxDescriptionLength {
		return fmt.Errorf("description must be at most %d characters", maxDescriptionLength)
	}
	return nil
}

// validatePriority accepts only the values allowed by the database.
func validatePriority(p Priority) error {
	switch p {
	case PriorityHigh, PriorityMedium, PriorityLow:
		return nil
	}
	return errors.New("priority must be high, medium or low")
}

// validateRequirementState checks the writing state that a user picks by hand.
// It is not the derived test status.
func validateRequirementState(s RequirementState) error {
	switch s {
	case StateDraft, StateApproved, StateDeprecated:
		return nil
	}
	return errors.New("state must be draft, approved or deprecated")
}

// validateTestStatusFilter checks the derived status used as a list filter.
func validateTestStatusFilter(s RequirementStatus) error {
	switch s {
	case ReqVerified, ReqFailed, ReqWaitingForTests:
		return nil
	}
	return errors.New("test_status must be verified, failed or waiting_for_tests")
}

// parseCriteriaLines turns the multi-line form field into a list: every
// non-empty line is one acceptance criterion, in the order it was typed.
func parseCriteriaLines(text string) []string {
	return cleanCriteria(strings.Split(text, "\n"))
}

// cleanCriteria puts each criterion on a single line and drops blank ones.
// One line matters because the edit form shows one criterion per line: a
// criterion with a line break would become two after the next save.
func cleanCriteria(items []string) []string {
	cleaned := []string{}
	for _, item := range items {
		// Fields splits on any whitespace, including \r and \n.
		line := strings.Join(strings.Fields(item), " ")
		if line != "" {
			cleaned = append(cleaned, line)
		}
	}
	return cleaned
}

// RequirementFilter holds the filters of the requirement list (FR-07).
// A zero value means "do not filter by this field".
type RequirementFilter struct {
	EpicID     int64
	State      RequirementState
	Priority   Priority
	TestStatus RequirementStatus
}

// parseRequirementFilter reads the filters from the query string. The HTML
// page sends "epic" and the API sends "epic_id"; both are accepted.
//
// On an invalid value it returns an error together with the filters that were
// valid. The API answers 400; the HTML page shows the error as a warning and
// still uses the valid filters.
func parseRequirementFilter(q url.Values) (RequirementFilter, error) {
	var filter RequirementFilter
	var problems []string

	epic := q.Get("epic_id")
	if epic == "" {
		epic = q.Get("epic")
	}
	if epic != "" {
		id, err := strconv.ParseInt(epic, 10, 64)
		if err != nil || id < 1 {
			problems = append(problems, "epic must be a positive number")
		} else {
			filter.EpicID = id
		}
	}

	if state := RequirementState(q.Get("state")); state != "" {
		if err := validateRequirementState(state); err != nil {
			problems = append(problems, err.Error())
		} else {
			filter.State = state
		}
	}

	if priority := Priority(q.Get("priority")); priority != "" {
		if err := validatePriority(priority); err != nil {
			problems = append(problems, err.Error())
		} else {
			filter.Priority = priority
		}
	}

	if status := RequirementStatus(q.Get("test_status")); status != "" {
		if err := validateTestStatusFilter(status); err != nil {
			problems = append(problems, err.Error())
		} else {
			filter.TestStatus = status
		}
	}

	if len(problems) > 0 {
		return filter, errors.New(strings.Join(problems, "; "))
	}
	return filter, nil
}

// requirementWhere builds the WHERE condition of the requirement list and its
// arguments. The query must name the tables "e" (epics) and "r" (requirements).
// User values only go into args, never into the SQL text, so SQL injection is
// not possible. TestStatus is not here because it is derived, not stored; it
// is filtered in Go after the query.
func requirementWhere(projectID int64, filter RequirementFilter) (string, []any) {
	conditions := []string{"e.project_id = $1"}
	args := []any{projectID}

	if filter.EpicID != 0 {
		args = append(args, filter.EpicID)
		conditions = append(conditions, fmt.Sprintf("r.epic_id = $%d", len(args)))
	}
	if filter.State != "" {
		args = append(args, string(filter.State))
		conditions = append(conditions, fmt.Sprintf("r.status = $%d", len(args)))
	}
	if filter.Priority != "" {
		args = append(args, string(filter.Priority))
		conditions = append(conditions, fmt.Sprintf("r.priority = $%d", len(args)))
	}
	return strings.Join(conditions, " AND "), args
}
