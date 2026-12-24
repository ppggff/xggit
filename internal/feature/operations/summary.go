package operations

import "xggit/internal/operation"

// Summary is what queries report. It lists the records only while the window is
// open, and not all of them.
type Summary struct {
	Open                bool        `json:"open"`
	Query               string      `json:"query"`
	Scope               string      `json:"scope"`
	Result              string      `json:"result"`
	Expanded            string      `json:"expanded"`
	Token               string      `json:"token"`
	Recording           bool        `json:"recording"`
	Failure             string      `json:"failure,omitempty"`
	Retained            int         `json:"retainedCount"`
	CandidatesAvailable bool        `json:"candidatesAvailable"`
	Visible             int         `json:"visibleCount"`
	Candidates          []Candidate `json:"candidates"`
	Omitted             int         `json:"omitted"`
}

type Candidate struct {
	Receipts   operation.ReceiptSummary `json:"receipts"`
	ID         string                   `json:"id"`
	Kind       string                   `json:"kind"`
	Target     string                   `json:"target"`
	Repository string                   `json:"repository"`
	Status     string                   `json:"status"`
	TaskCount  int                      `json:"taskCount"`
	Tasks      []CandidateTask          `json:"tasks"`
	Omitted    int                      `json:"tasksOmitted"`
}

type CandidateTask struct {
	Key    string `json:"key"`
	Kind   string `json:"kind"`
	Result string `json:"result"`
}

const (
	listedRecords = 128
	listedTasks   = 16
)

func (l *Engine) Summary(h Host) Summary {
	s := l.State
	v := Summary{Open: s.open, Query: s.query, Scope: s.Scope(), Result: s.Result(), Expanded: s.expanded, Token: l.Token(h), Candidates: []Candidate{}}
	_, v.Retained, v.Recording, v.Failure = h.Store().Metadata()
	if !v.Open {
		return v
	}
	l.Refresh(h)
	if _, ok := l.Listed(s.expanded); !ok {
		v.Expanded = ""
	}
	rows := l.visible(h)
	v.CandidatesAvailable, v.Visible = true, len(rows)
	for _, r := range rows[:min(listedRecords, len(rows))] {
		c := Candidate{ID: r.ID, Kind: r.Kind, Target: r.Target, Repository: r.RepositoryPath, Status: r.Status, TaskCount: len(r.Tasks), Tasks: []CandidateTask{}, Receipts: r.Receipts.Summary()}
		for _, t := range r.Tasks[:min(listedTasks, len(r.Tasks))] {
			c.Tasks = append(c.Tasks, CandidateTask{TaskKey(t), t.Kind, t.Result})
		}
		c.Omitted = len(r.Tasks) - len(c.Tasks)
		v.Candidates = append(v.Candidates, c)
	}
	v.Omitted = len(rows) - len(v.Candidates)
	return v
}

// Choices is the part of a summary that follows only from what the user has
// chosen, so that a new record does not change it.
func (l *Engine) Choices(v Summary) Summary {
	return Summary{Open: v.Open, Query: v.Query, Scope: v.Scope, Result: v.Result, Expanded: l.State.expanded, Recording: v.Recording}
}

// Receipts are what a command has recorded about its effects.
type Receipts struct {
	OperationID string                    `json:"operationId"`
	Summary     operation.ReceiptSummary  `json:"summary"`
	History     *operation.ReceiptHistory `json:"history"`
}
