package discussion

import (
	"testing"
)

func TestDiscussionVisitsSeparateItemsFromPageNavigation(t *testing.T) {
	for id, want := range map[string]VisitKind{"todo.open": VisitTodo, "todo.item.open": VisitItem, "comment.locate": VisitComment, "other": UnsupportedVisit} {
		p := Plan{Command: id}
		if p.VisitKind() != want {
			t.Fatal(id, p.VisitKind())
		}
		_, err := p.Visit(nil, func() string { return "space" }, func() bool { return false })
		if (err == nil) != (want == VisitTodo || want == VisitComment) {
			t.Fatal(id, err)
		}
	}
}
