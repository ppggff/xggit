package gitread

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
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

func TestCommitIdentityTimeRangeAndReplacement(t *testing.T) {
	if reflect.TypeFor[int]().Size() == 8 && reflect.TypeFor[Commit]().Size() > 96 {
		t.Fatal("summary rows grew when adding full identity reuse")
	}
	for _, stamp := range []int64{math.MinInt64, -1, 0, 1, 2147483648, math.MaxUint32, math.MaxUint32 + 1, math.MaxInt64} {
		for _, id := range []CommitIdentity{
			{CommitTime: stamp},
			{Email: "a@test", Committer: "C", CommitterEmail: "c@test", CommitTime: stamp},
		} {
			c := Commit{OID: strings.Repeat("a", 40), Time: stamp}.WithIdentity(id)
			c.Time = 77
			if c.Identity() != id {
				t.Fatal("changed committer timestamp", stamp, c.Identity())
			}
			data, err := json.Marshal(c)
			if err != nil {
				t.Fatal(err)
			}
			var copy Commit
			if err = json.Unmarshal(data, &copy); err != nil || copy.Identity() != id || !reflect.DeepEqual(copy, c) {
				t.Fatal("lost identity on round trip", stamp, err)
			}
			updated := c.WithIdentity(CommitIdentity{Committer: "other"})
			if c.Identity() != id || updated.Identity() != (CommitIdentity{Committer: "other"}) || updated.WithIdentity(CommitIdentity{}).Identity() != (CommitIdentity{}) {
				t.Fatal("replacement inherited a timestamp or changed a prior record", stamp)
			}
		}
	}
}

func TestHistoryIdentityReuseChecksFullNamesAndTimes(t *testing.T) {
	var data strings.Builder
	first := CommitIdentity{Email: "author@test", Committer: "A", CommitterEmail: "person@test", CommitTime: 1}
	ids := []CommitIdentity{first, first, first, first, first, first, first, first}
	ids[1].CommitTime = 500
	ids[2].Committer = "B"
	ids[3].CommitterEmail = "different@test"
	ids[4].CommitTime = -1
	ids[5].CommitTime = math.MaxUint32 + 1
	ids[6].Email = "different@test"
	ids[7].CommitTime = math.MaxUint32
	for i, id := range ids {
		fmt.Fprintf(&data, "%040x\x00\x00Author\x00%s\x00123\x00%s\x00%d\x00%s\x00message\x00", i+1, id.Email, id.Committer, id.CommitTime, id.CommitterEmail)
	}
	got, err := parseHistoryStream(strings.NewReader(data.String()))
	if err != nil || len(got) != len(ids) {
		t.Fatal(len(got), err)
	}
	for i, c := range got {
		if c.Identity() != ids[i] {
			t.Fatal(i, c.Identity(), ids[i])
		}
	}
	if got[0].identity == nil || got[0].identity != got[1].identity || got[0].identity == got[2].identity || got[0].identity == got[3].identity {
		t.Fatal("shared incomplete or mismatching identities")
	}
	changed := got[1].WithIdentity(ids[2])
	if changed.Identity() != ids[2] || got[0].Identity() != first || got[1].Identity() != ids[1] {
		t.Fatal("replaced shared identity")
	}
}

func TestHistoryIdentityPoolIsBounded(t *testing.T) {
	pool := make(historyIdentityPool)
	for i := range 1500 {
		id := CommitIdentity{Email: fmt.Sprint(i), CommitTime: int64(i + 1)}
		var c Commit
		c.setIdentity(id, pool)
		if c.Identity() != id {
			t.Fatal(i)
		}
	}
	if len(pool) != 1024 {
		t.Fatal("pool size", len(pool))
	}
	other := make(historyIdentityPool)
	for _, id := range []CommitIdentity{
		{Email: strings.Repeat("x", 513)},
		{Email: "author", CommitTime: -1},
		{Email: "author", CommitTime: math.MaxUint32 + 1},
	} {
		var c Commit
		c.setIdentity(id, other)
		if c.Identity() != id {
			t.Fatal("uncached value changed")
		}
	}
	if len(other) != 0 {
		t.Fatal("retained a large or exceptional record")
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
