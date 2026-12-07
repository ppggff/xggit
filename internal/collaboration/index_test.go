package collaboration

import "testing"

func TestEntryActivityAcrossTodoAndCommentThreads(t *testing.T) {
	actor := func(name string) Actor { return Actor{Name: name} }
	state := State{
		Todos: map[string]Todo{
			"todo": {ID: "todo", Space: "repo", Actor: actor("creator"), Created: 10, Updated: 20, ThreadIDs: []string{"source", "foreign"}},
			"idle": {ID: "idle", Space: "repo", Created: 11, Updated: 21},
		},
		Threads: map[string]Thread{
			"source":  {ID: "source", Space: "repo", Anchor: Anchor{Kind: "commit"}, Created: 2},
			"topic":   {ID: "topic", Space: "repo", Anchor: Anchor{Kind: "todo", Todo: "todo"}, Root: "topic-root"},
			"foreign": {ID: "foreign", Space: "other", Root: "foreign-root"},
		},
		Comments: map[string]Comment{
			"source-root":  {ID: "source-root", Thread: "source", Body: "source", Actor: actor("original author"), Updated: 3},
			"early":        {ID: "early", Thread: "source", Body: "old", Actor: actor("edited reply"), Created: 9, Updated: 70},
			"late":         {ID: "late", Thread: "source", Parent: "source-root", Actor: actor("latest source reply"), Created: 40, Updated: 40},
			"withdrawn":    {ID: "withdrawn", Thread: "source", Parent: "late", Actor: actor("withdrawn reply"), Created: 55, Updated: 65, Retracted: true},
			"topic-root":   {ID: "topic-root", Thread: "topic", Actor: actor("latest Todo commenter"), Created: 50, Updated: 50},
			"foreign-root": {ID: "foreign-root", Thread: "foreign", Actor: actor("other repo"), Created: 100, Updated: 100},
		},
	}
	rows := Entries(state, "repo")
	got := map[string]Entry{}
	for _, row := range rows {
		got[row.ID] = row
	}
	if rows[0].ID != "thread:topic" || rows[1].ID != "idle" {
		t.Fatalf("activity changed the existing list order: %v", rows)
	}
	if e := got["todo"]; e.Created != 10 || e.Updated != 20 || e.LastActivity != 70 ||
		e.CreatedBy != "creator" || e.LastReplyBy != "latest Todo commenter" {
		t.Fatalf("Todo metadata: %+v", e)
	}
	if e := got["thread:source"]; e.Created != 2 || e.LastActivity != 70 ||
		e.CreatedBy != "original author" || e.LastReplyBy != "latest source reply" {
		t.Fatalf("source comment metadata: %+v", e)
	}
	if e := got["thread:topic"]; e.LastReplyBy != "" || e.LastActivity != 50 {
		t.Fatalf("discussion root counted as a reply to itself: %+v", e)
	}
	if e := got["idle"]; e.LastReplyBy != "" || e.LastActivity != 21 {
		t.Fatalf("Todo without a discussion: %+v", e)
	}
}
