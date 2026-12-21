package main

import (
	"context"
	"net/http"
)

// FR-23 sprint board: data, screen and API. Owner: Murat.
//
// Note: a requirement's status comes from the latest run of each of its test
// cases, no matter for which sprint that run was started. A requirement that
// is in two sprints therefore has the same status on both boards.

// recentRunsLimit is how many runs the board lists under the columns.
const recentRunsLimit = 10

// boardJSVersion is added to the address of board.js, so browsers load the new
// file after a release (static files are cached for a day; see cssVersion).
var boardJSVersion = fileVersion("web/static/js/board.js")

// BoardCard is one requirement on the board.
type BoardCard struct {
	RequirementID int64             `json:"requirement_id"`
	Title         string            `json:"title"`
	EpicTitle     string            `json:"epic_title"`
	Priority      Priority          `json:"priority"`
	Status        RequirementStatus `json:"status"`
	PassedTests   int               `json:"passed_tests"`
	TotalTests    int               `json:"total_tests"`
}

// BoardColumns are the three columns of the board.
type BoardColumns struct {
	Waiting  []BoardCard `json:"waiting_for_tests"`
	Failed   []BoardCard `json:"failed"`
	Verified []BoardCard `json:"verified"`
}

// Board is everything the board shows. The screen and the API use the same
// value, so they can never disagree.
type Board struct {
	Sprint     Sprint       `json:"sprint"`
	Summary    BoardSummary `json:"summary"`
	Columns    BoardColumns `json:"columns"`
	RecentRuns []RunRow     `json:"recent_runs"`
}

// SprintBoard calculates the board of a sprint. The number of queries is
// fixed; it does not grow with the number of requirements (no N+1).
func (s *Store) SprintBoard(ctx context.Context, sprintID int64) (Board, error) {
	sp, err := s.GetSprint(ctx, sprintID)
	if err != nil {
		return Board{}, err
	}
	ids, err := s.RequirementIDsInSprint(ctx, sprintID)
	if err != nil {
		return Board{}, err
	}
	cards, err := s.boardCards(ctx, ids)
	if err != nil {
		return Board{}, err
	}
	runs, err := s.RecentRunsInSprint(ctx, sprintID, recentRunsLimit)
	if err != nil {
		return Board{}, err
	}
	statuses := make([]RequirementStatus, len(cards))
	for i, c := range cards {
		statuses[i] = c.Status
	}
	return Board{Sprint: sp, Summary: SummarizeBoard(statuses), Columns: splitColumns(cards), RecentRuns: runs}, nil
}

// boardCards reads the requirements and adds their status and test counts.
func (s *Store) boardCards(ctx context.Context, requirementIDs []int64) ([]BoardCard, error) {
	tests, err := s.testsByRequirement(ctx, requirementIDs)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT r.id, r.title, e.title, r.priority
		 FROM requirements r JOIN epics e ON e.id = r.epic_id
		 WHERE r.id = ANY($1)
		 ORDER BY CASE r.priority WHEN 'high' THEN 0 WHEN 'medium' THEN 1 ELSE 2 END, r.id`, requirementIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	cards := []BoardCard{}
	for rows.Next() {
		var c BoardCard
		if err := rows.Scan(&c.RequirementID, &c.Title, &c.EpicTitle, &c.Priority); err != nil {
			return nil, err
		}
		own := tests[c.RequirementID]
		c.Status, c.PassedTests, c.TotalTests = requirementStatusOf(own), countPassed(own), len(own)
		cards = append(cards, c)
	}
	return cards, rows.Err()
}

// countPassed counts the test cases whose latest run passed.
func countPassed(tests []TestCaseState) int {
	n := 0
	for _, t := range tests {
		if t.Status == TestPassed {
			n++
		}
	}
	return n
}

// splitColumns puts each card into the column of its status, keeping the
// order. Empty columns are empty lists, so the API sends [] and not null.
func splitColumns(cards []BoardCard) BoardColumns {
	cols := BoardColumns{Waiting: []BoardCard{}, Failed: []BoardCard{}, Verified: []BoardCard{}}
	for _, c := range cards {
		switch c.Status {
		case ReqVerified:
			cols.Verified = append(cols.Verified, c)
		case ReqFailed:
			cols.Failed = append(cols.Failed, c)
		default:
			cols.Waiting = append(cols.Waiting, c)
		}
	}
	return cols
}

// boardColumnView is one column as board.html draws it. Key is the name of the
// column in the API; board.js uses it to find the column again.
type boardColumnView struct {
	Key, Title string
	Cards      []BoardCard
}

// boardPage is the data of board.html.
type boardPage struct {
	Project   Project
	Board     Board
	Columns   []boardColumnView
	JSVersion string
}

// sprintBoard shows the board: GET /sprints/{id}/board. The page is complete
// without JavaScript; board.js only refreshes it every 5 seconds.
func (a *App) sprintBoard(w http.ResponseWriter, r *http.Request) {
	id, ok := a.itemID(w, r)
	if !ok {
		return
	}
	board, err := a.store.SprintBoard(r.Context(), id)
	if err != nil {
		a.runFail(w, r, err)
		return
	}
	project, err := a.store.GetProject(r.Context(), board.Sprint.ProjectID)
	if err != nil {
		a.runFail(w, r, err)
		return
	}
	a.renderPage(w, r, "board", boardPage{
		Project: project, Board: board, JSVersion: boardJSVersion,
		Columns: []boardColumnView{
			{"waiting_for_tests", "Waiting for tests", board.Columns.Waiting},
			{"failed", "Failed", board.Columns.Failed},
			{"verified", "Verified", board.Columns.Verified},
		},
	})
}

// apiSprintBoard answers GET /api/sprints/{id}/board.
func (a *App) apiSprintBoard(w http.ResponseWriter, r *http.Request) {
	id, ok := a.itemID(w, r)
	if !ok {
		return
	}
	board, err := a.store.SprintBoard(r.Context(), id)
	if err != nil {
		a.runFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, board)
}
