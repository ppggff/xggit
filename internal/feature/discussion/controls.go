package discussion

import (
	"fmt"
	"iter"

	"xggit/internal/collaboration"
	"xggit/internal/collaborationview"
)

// EditorStamp records only the identity-bearing part of a rendered editor.
// The host compares this together with the live document, tab and activation.
type EditorStamp struct {
	EditorVersion        uint64
	Base, Editing, Panel string
}
type Controls struct {
	Publish, Scroll, StartTarget string
	Draft                        collaboration.Request
}

func MountEditor(notes State, m *collaborationview.Model) (EditorStamp, Controls) {
	return EditorStamp{EditorVersion: notes.Mount(), Editing: notes.Editing(), Base: m.Scene, Panel: m.PanelKey},
		Controls{Publish: m.Publish, Scroll: m.ScrollKey, StartTarget: m.NewTarget, Draft: m.Draft}
}
func (v EditorStamp) Scene(same bool, last string, serial uint64) (string, uint64) {
	if same {
		return last, serial
	}
	serial++
	return fmt.Sprintf("%s/%d", v.Base, serial), serial
}

// Command accepts the proposal, never an owner from the widget. The host
// always supplies the repository and page after translation.
func (b *Controls) Command(panel string, action collaborationview.Action) (string, collaboration.Request, bool) {
	in := action.Input
	r := collaboration.Request{Target: in.Target, Source: in.Source, Kind: in.Kind, Title: in.Title, Body: in.Body, Status: in.Status, ExpectedRevision: in.ExpectedRevision, Reading: in.Reading}
	switch action.ID {
	case "composer.start":
		if b.StartTarget == "" {
			return "", collaboration.Request{}, false
		}
		return "collaboration.view", collaboration.Request{Kind: "edit", Target: b.StartTarget}, true
	case "composer.publish", "collaboration.draft":
		if b.Publish == "" || b.Draft.DraftID == "" {
			return "", collaboration.Request{}, false
		}
		r = b.Draft
		r.Title, r.Body = in.Title, in.Body
		if action.ID == "composer.publish" {
			return b.Publish, r, true
		}
	case "collaboration.view":
		switch in.Kind {
		case "scroll":
			r.Target = b.Scroll
			if in.Reading != nil {
				r.Source = panel
			}
		case "expand":
			r.Target = panel
		case "edit", "select", "filter", "tag", "branch", "split", "collapse", "history-toggle", "history-cancel", "history-confirm", "history-thread", "rebase", "find-mode", "find-query", "find-move":
		default:
			return "", collaboration.Request{}, false
		}
	case "clipboard.copy":
		switch in.Kind {
		case "todo-number", "thread-number", "comment-number":
		default:
			return "", collaboration.Request{}, false
		}
	case "todo.update":
		if in.ItemChange == nil {
			return "", collaboration.Request{}, false
		}
		change := in.ItemChange
		r.ItemChanges = []collaboration.TodoItemChange{{Action: change.Action, ID: change.ID, Position: change.Position,
			Item: collaboration.TodoItem{Kind: change.Kind, Target: change.Target}}}
	case "todo.status", "todo.archive", "todo.restore", "thread.reopen", "thread.resolve", "thread.delete", "comment.retract", "comment.restore", "todo.open", "comment.locate", "todo.item.open":
	default:
		return "", collaboration.Request{}, false
	}
	return action.ID, r, true
}

// Actions visits saves before clicks without copying the whole report.
// The host revalidates the mounted editor between any two proposals.
func Actions(events []collaborationview.Action) iter.Seq[collaborationview.Action] {
	return func(yield func(collaborationview.Action) bool) {
		for _, drafts := range []bool{true, false} {
			for _, e := range events {
				if (e.ID == "collaboration.draft") == drafts && !yield(e) {
					return
				}
			}
		}
	}
}
func Composer(action string) bool {
	return action == "composer.publish" || action == "collaboration.draft"
}

type ControlTarget struct {
	Settings, Page                 bool
	Kind, Target, Source, Revision string
}

func Route(action, id string, r collaboration.Request) ControlTarget {
	switch {
	case id == "collaboration.view" && r.Kind == "edit" && (r.Target == "drafts" || r.Target == "grants"):
		return ControlTarget{Settings: true, Target: r.Target}
	case action == "todo.item.open":
		return ControlTarget{Page: true, Target: r.Target, Source: r.Source, Revision: fmt.Sprint(r.ExpectedRevision)}
	case action == "todo.open" || action == "comment.locate":
		return ControlTarget{Page: true, Target: r.Target}
	case id == "clipboard.copy":
		return ControlTarget{Page: true, Target: r.Target, Kind: r.Kind}
	}
	return ControlTarget{}
}
