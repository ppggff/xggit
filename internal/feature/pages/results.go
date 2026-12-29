package pages

import (
	"fmt"

	"xggit/internal/cmdexec"
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/rowset"
)

type codeRequest struct {
	cmdexec.Address
	Query  *string `json:"query,omitempty"`
	Regexp *bool   `json:"regexp,omitempty"`
}

func findCode(h Host, r codeRequest) (feature.Intent[Host], error) {
	return h.Read(Code(r.Address, r.Query, r.Regexp))
}

// Code uses the draft only when the caller left the regular-expression
// choice unspecified. Capture its current value before the worker starts.
func Code(owner cmdexec.Address, query *string, regexp *bool) Request {
	return Request{Command: "code.search", Owner: owner, Prepare: func(s Source) (Step, error) {
		c := s.Conditions()
		if c.RestorePending {
			return Step{}, waiting()
		}
		if query == nil || *query == "" {
			return Step{}, fmt.Errorf("请输入要查找的代码文本")
		}
		text, pattern := *query, c.Regexp
		if regexp != nil {
			pattern = *regexp
		}
		return Step{LeavesPage: true, Apply: func(d Destination) error { d.Code(text, pattern); return nil }}, nil
	}}
}

type matchRequest struct {
	cmdexec.Address
	Path string `json:"path,omitempty"`
	Line string `json:"line,omitempty"`
}

func openMatch(h Host, r matchRequest) (feature.Intent[Host], error) {
	return h.Read(Request{Command: "search.open", Owner: r.Address, Prepare: func(s Source) (Step, error) {
		c := s.Conditions()
		if c.Reading || c.RestorePending {
			return Step{}, waiting()
		}
		if c.Search {
			if err := s.Locations().Match(r.Path, r.Line); err != nil {
				return Step{}, err
			}
			return Step{LeavesPage: true, Apply: func(d Destination) error { return d.Match(r.Path, r.Line) }}, nil
		}
		if !c.History || !c.HistoryRow {
			return Step{}, fmt.Errorf("请先选择历史结果")
		}
		if err := s.CaptureMessage(); err != nil {
			return Step{}, err
		}
		return Step{Apply: func(Destination) error { return fmt.Errorf("缺少历史结果消息准备合同") }}, nil
	}})
}
func replay(h Host, r targetRequest) (feature.Intent[Host], error) {
	return h.Read(Request{Command: "search.replay", Owner: r.Address, Prepare: func(s Source) (Step, error) {
		if err := s.CaptureRecord(r.Target); err != nil {
			return Step{}, err
		}
		return Step{LeavesPage: true, Apply: func(d Destination) error { d.Replay(); return nil }}, nil
	}})
}
func selection(s Source) (Step, error) {
	c := s.Conditions()
	if c.Reading || c.RestorePending {
		return Step{}, waiting()
	}
	if !(c.Search || c.History) || !c.Marked {
		return Step{}, fmt.Errorf("请先选择搜索结果")
	}
	return Step{LeavesPage: true, Apply: func(d Destination) error { d.Results(); return nil }}, nil
}
func openResults(h Host, r cmdexec.Address) (feature.Intent[Host], error) {
	return h.Read(Request{Command: "results.open", Owner: r, Prepare: selection})
}
func pin(s Source) (Step, error) {
	c := s.Conditions()
	if c.RestorePending {
		return Step{}, waiting()
	}
	if !c.Pair {
		return Step{}, fmt.Errorf("请选择恰好两个提交进行比较")
	}
	return Step{LeavesPage: true, Apply: func(d Destination) error { d.Pin(); return nil }}, nil
}
func pinComparison(h Host, r cmdexec.Address) (feature.Intent[Host], error) {
	return h.Read(Request{Command: "comparison.pin", Owner: r, Prepare: pin})
}

type artifactRequest struct {
	cmdexec.Address
	Kind   string `json:"kind,omitempty"`
	Target string `json:"target,omitempty"`
}

func (r artifactRequest) prepare(s Source) (Step, error) {
	if s.Conditions().RestorePending {
		return Step{}, waiting()
	}
	if err := s.CaptureArtifact(r.Target); err != nil {
		return Step{}, err
	}
	return Step{LeavesPage: true, Apply: func(d Destination) error { return d.Artifact(r.Kind) }}, nil
}
func openArtifact(h Host, r artifactRequest) (feature.Intent[Host], error) {
	return h.Read(Request{Command: "artifact.open", Owner: r.Address, Prepare: r.prepare})
}

// The three questions about a selection use the exact preparation check
// on an unbound snapshot. They do not open pages or capture an execution.
func creationUnavailable(h Host, q feature.Question) string {
	var err error
	switch q.Command {
	case "comparison.pin":
		_, err = pin(h.Current())
	case "results.open":
		_, err = selection(h.Current())
	case "artifact.open":
		var r artifactRequest
		r, err = feature.Decode[artifactRequest](q.Arguments)
		if err == nil {
			_, err = r.prepare(h.Current())
		}
	}
	if err != nil {
		return err.Error()
	}
	return ""
}

// ResultRows describes a published search or blame list. Changing only
// the cursor or marks invalidates the selection but preserves list identity.
type ResultRows struct {
	Blame             rowset.Identity[gitread.BlameLine]
	Match             rowset.Identity[gitread.Match]
	Kind              pagekind.Kind
	Revision, Path    string
	Count, Row        int
	Generation, Marks uint64
}

// Versions returns whether a fresh code-selection summary is needed. The
// cache binds both versions to the live page incarnation when queried.
func (r ResultRows) Versions(old ResultRows, projection, selection uint64) (uint64, uint64, bool) {
	if projection == 0 || r.Blame != old.Blame || r.Match != old.Match || r.Kind != old.Kind || r.Revision != old.Revision || r.Path != old.Path || r.Count != old.Count || r.Generation != old.Generation {
		projection++
		selection = 0
	}
	if selection == 0 || r.Row != old.Row || r.Marks != old.Marks {
		return projection, selection + 1, r.Kind != pagekind.Blame
	}
	return projection, selection, false
}

// ResultCache belongs to the live page. The identity sent to a consumer
// is detached, so a later selection cannot revise an earlier observation.
type ResultCache struct {
	rows    ResultRows
	current ResultIdentity
}
type ResultIdentity struct {
	projection, selection uint64
	value                 feature.SelectionSummary
}

func (c *ResultCache) Observe(rows ResultRows, summarize func(string) feature.SelectionSummary) ResultIdentity {
	current := &c.current
	projection, selection, refresh := rows.Versions(c.rows, current.projection, current.selection)
	if projection != current.projection || selection != current.selection {
		c.rows, current.projection, current.selection = rows, projection, selection
		if refresh {
			current.value = summarize(rows.Revision)
		}
	}
	return *current
}
func (v ResultIdentity) Summary() feature.SelectionSummary { return v.value }
func (v ResultIdentity) ProjectionToken(page uint64) string {
	return fmt.Sprintf("result:%d:%d", page, v.projection)
}
func (v ResultIdentity) SelectionToken(page uint64) string {
	return fmt.Sprintf("result-selection:%d:%d:%d", page, v.projection, v.selection)
}
