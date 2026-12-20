package main

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

// Pure rules for test cases and steps (FR-09 to FR-13).
// Owner: Muhammed Umut Varol (220218040).
//
// Nothing here touches HTTP or the database, so the HTML forms and the JSON
// API share the same rules and every rule is easy to unit test.

const (
	maxPreconditionsLength = 5000
	maxStepTextLength      = 2000
	copyPrefix             = "Copy of "
)

// inputError is a problem with what the caller sent (HTTP 400). Store
// functions return it for rules that need the database, e.g. "this
// requirement belongs to another project".
type inputError string

func (e inputError) Error() string { return string(e) }

// badInput builds an inputError with a formatted message.
func badInput(format string, args ...any) error {
	return inputError(fmt.Sprintf(format, args...))
}

// ErrRequirementNotInProject means a test case would move (or be copied) to a
// requirement that does not exist or belongs to another project.
var ErrRequirementNotInProject = inputError("requirement_id must be a requirement of the same project")

// ErrStepAtEdge means the first step was moved up or the last one moved down.
// Handlers answer 409: the request is valid but there is nothing to do.
var ErrStepAtEdge = errors.New("the step is already at the edge of the list")

// StepInput is what a user sends to add or edit one step. Position is only
// used when adding a step in the middle of the list.
type StepInput struct {
	Action         string `json:"action"`
	ExpectedResult string `json:"expected_result"`
	Position       *int   `json:"position"`
}

// TestCaseInput is what a user sends to create or edit a test case. Steps is
// only used on create. RequirementID is only used on edit, to move the test
// case to another requirement of the same project.
type TestCaseInput struct {
	Title         string      `json:"title"`
	Description   string      `json:"description"`
	Preconditions string      `json:"preconditions"`
	Steps         []StepInput `json:"steps"`
	RequirementID *int64      `json:"requirement_id"`
}

// validateTestCaseInput trims the text fields and checks them. Steps given on
// create are checked too, with their number in the message.
func validateTestCaseInput(in *TestCaseInput) error {
	in.Title = strings.TrimSpace(in.Title)
	in.Description = strings.TrimSpace(in.Description)
	in.Preconditions = strings.TrimSpace(in.Preconditions)
	if err := validateTitle("title", in.Title); err != nil {
		return err
	}
	if err := validateDescription(in.Description); err != nil {
		return err
	}
	if utf8.RuneCountInString(in.Preconditions) > maxPreconditionsLength {
		return fmt.Errorf("preconditions must be at most %d characters", maxPreconditionsLength)
	}
	for i := range in.Steps {
		if in.Steps[i].Position != nil {
			return fmt.Errorf("step %d: position is not allowed here, steps are numbered in the order given", i+1)
		}
		if err := validateStepInput(&in.Steps[i]); err != nil {
			return fmt.Errorf("step %d: %w", i+1, err)
		}
	}
	return nil
}

// validateStepInput trims and checks one step: both texts are required and at
// most 2000 characters. A given position must be 1 or more; the upper limit
// depends on the current step count, so the store checks it.
func validateStepInput(in *StepInput) error {
	in.Action = strings.TrimSpace(in.Action)
	in.ExpectedResult = strings.TrimSpace(in.ExpectedResult)
	if err := validateStepText("action", in.Action); err != nil {
		return err
	}
	if err := validateStepText("expected_result", in.ExpectedResult); err != nil {
		return err
	}
	if in.Position != nil && *in.Position < 1 {
		return errors.New("position must be 1 or more")
	}
	return nil
}

// validateStepText checks one required step text (characters, not bytes).
func validateStepText(field, value string) error {
	if value == "" {
		return fmt.Errorf("%s is required", field)
	}
	if utf8.RuneCountInString(value) > maxStepTextLength {
		return fmt.Errorf("%s must be at most %d characters", field, maxStepTextLength)
	}
	return nil
}

// parseStepLines reads the "first steps" box of the create form. Every
// non-empty line is "action | expected result". Only the first "|" splits the
// line, so the expected result may contain more of them. Empty lines are
// skipped; a line without "|" is an error that names the line.
func parseStepLines(text string) ([]StepInput, error) {
	steps := []StepInput{}
	for i, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		action, expected, found := strings.Cut(line, "|")
		if !found {
			return nil, fmt.Errorf("line %d: write the step as \"action | expected result\"", i+1)
		}
		step := StepInput{Action: action, ExpectedResult: expected}
		if err := validateStepInput(&step); err != nil {
			return nil, fmt.Errorf("line %d: %w", i+1, err)
		}
		steps = append(steps, step)
	}
	return steps, nil
}

// validateStepOrder checks a full new order for the steps of one test case.
// proposed must contain every id of current exactly once: nothing missing,
// nothing extra, no repeats, no id of another test case.
func validateStepOrder(current []int64, proposed []int64) error {
	if len(proposed) == 0 {
		return badInput("step_ids must not be empty")
	}
	known := make(map[int64]bool, len(current))
	for _, id := range current {
		known[id] = true
	}
	seen := make(map[int64]bool, len(proposed))
	for _, id := range proposed {
		switch {
		case !known[id]:
			return badInput("step %d does not belong to this test case", id)
		case seen[id]:
			return badInput("step %d appears more than once", id)
		}
		seen[id] = true
	}
	if len(proposed) < len(current) {
		return badInput("step_ids must list all %d steps, got %d", len(current), len(proposed))
	}
	return nil
}

// moveStep returns a copy of ids with one step swapped with its neighbour.
// dir is "up" (towards position 1) or "down". Moving the first step up or the
// last step down is an error (ErrStepAtEdge) instead of a silent no-op, so a
// hand-made request gets an answer; the screen never offers those buttons.
// The input slice is not changed.
func moveStep(ids []int64, stepID int64, dir string) ([]int64, error) {
	if dir != "up" && dir != "down" {
		return nil, badInput("dir must be \"up\" or \"down\"")
	}
	at := -1
	for i, id := range ids {
		if id == stepID {
			at = i
		}
	}
	if at == -1 {
		return nil, ErrNotFound
	}
	other := at - 1
	if dir == "down" {
		other = at + 1
	}
	if other < 0 || other >= len(ids) {
		return nil, ErrStepAtEdge
	}
	moved := append([]int64(nil), ids...)
	moved[at], moved[other] = moved[other], moved[at]
	return moved, nil
}

// renumber gives each id its new position: 1, 2, 3... in the order given.
func renumber(ids []int64) map[int64]int {
	positions := make(map[int64]int, len(ids))
	for i, id := range ids {
		positions[id] = i + 1
	}
	return positions
}

// copyTitle is the title of a copy: "Copy of <title>", cut to 200 characters.
func copyTitle(title string) string {
	runes := []rune(copyPrefix + title)
	if len(runes) > maxTitleLength {
		runes = runes[:maxTitleLength]
	}
	return string(runes)
}
