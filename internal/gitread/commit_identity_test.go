package gitread

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"
)

func TestCompactCommitRetainsWireFormatAndDetachedIdentity(t *testing.T) {
	id := CommitIdentity{Email: "a@x", Committer: "C", CommitterEmail: "c@x", CommitTime: 42}
	full := Commit{OID: "abc", Parents: []string{"parent"}, Author: "A", Time: 12, Message: "title\n<body>"}.WithIdentity(id)
	summary := Commit{OID: "abc", SummaryOnly: true, originalSummary: true, Shallow: true, Author: "A", Message: "title"}
	if summary.identity != nil || summary.Identity() != (CommitIdentity{}) {
		t.Fatal("summary allocated full metadata")
	}
	changed := full.Identity()
	changed.Email = "changed"
	if full.Identity() != id || EqualCommitWindows([]Commit{full}, []Commit{full.WithIdentity(changed)}) {
		t.Fatal("identity mutation changed a published commit or escaped comparison")
	}
	data, err := json.Marshal([]Commit{summary, full})
	const want = `[{"SummaryOnly":true,"Shallow":true,"OID":"abc","Parents":null,"Author":"A","Email":"","Committer":"","CommitterEmail":"","Message":"title","Time":0,"CommitTime":0},{"Shallow":false,"OID":"abc","Parents":["parent"],"Author":"A","Email":"a@x","Committer":"C","CommitterEmail":"c@x","Message":"title\n\u003cbody\u003e","Time":12,"CommitTime":42}]`
	if err != nil || string(data) != want {
		t.Fatalf("changed JSON: %s (%v)", data, err)
	}
	got := []Commit{summary, {}}
	summary.originalSummary = false
	if err := json.Unmarshal(data, &got); err != nil || !reflect.DeepEqual(got, []Commit{summary, full}) {
		t.Fatalf("restore retained authority or lost data: %+v (%v)", got, err)
	}
	copy := full
	if err := json.Unmarshal([]byte(`{"Parents":["other"]}`), &copy); err != nil || copy.Parents[0] != "other" || full.Parents[0] != "parent" || copy.Identity() != id {
		t.Fatal("a partial update overwrote shared parents or lost identity", err)
	}
}

func TestFullHistoryStreamKeepsIdentitiesAndVerifiesOrder(t *testing.T) {
	a, b := strings.Repeat("a", 40), strings.Repeat("b", 40)
	email := strings.Repeat("x", 257) + "@test"
	raw := strings.Join([]string{
		a, b, "甲", email, "11", "乙", "12", "c@test", "first\n\nbody\n",
		b, "", "乙", "c@test", "22", "甲", "33", email, "second", "",
	}, "\x00")
	binding := NewBinding(Executor{})
	ctx := WithBinding(t.Context(), binding)
	var commandErr error
	binding.runner = fakeGitRunner{stream: func(_ context.Context, _ gitQuery, parse func(io.Reader) error) gitResult {
		if err := parse(strings.NewReader(raw)); err != nil {
			return gitResult{Err: err}
		}
		return gitResult{Err: commandErr}
	}}
	got, err := readHistoryObjectBatch(ctx, "/repo", []string{a, b})
	if err != nil || len(got) != 2 || got[0].Message != "first\n\nbody" || got[0].Parents[0] != b ||
		got[0].Author != "甲" || got[0].Identity() != (CommitIdentity{Email: email, Committer: "乙", CommitterEmail: "c@test", CommitTime: 12}) ||
		got[1].Author != "乙" || got[1].Identity() != (CommitIdentity{Email: "c@test", Committer: "甲", CommitterEmail: email, CommitTime: 33}) {
		t.Fatal("full Git history changed", got, err)
	}
	for _, ids := range [][]string{{a}, {b, a}, {a, b, a}} {
		if rows, err := readHistoryObjectBatch(ctx, "/repo", ids); err == nil || rows != nil {
			t.Fatal("accepted mismatched object history", ids)
		}
	}
	raw = ""
	commandErr = errors.New("Git command failed")
	if rows, err := readHistoryObjectBatch(ctx, "/repo", []string{a}); !errors.Is(err, commandErr) || rows != nil {
		t.Fatal("short output masked Git command failure", rows, err)
	}
}
