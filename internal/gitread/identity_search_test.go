package gitread

import (
	"context"
	"testing"
)

func TestLiteralIdentitySearchSeparatesSameNameEmails(t *testing.T) {
	d, g := fixture(t)
	var ids []string
	for _, email := range []string{"a+b@example.test", "axb@example.test"} {
		write(t, d, "a", email)
		g("add", ".")
		g("commit", "--author=Same <"+email+">", "-m", email)
		ids = append(ids, g("rev-parse", "HEAD"))
	}
	r, e := Open(context.Background(), d)
	if e != nil {
		t.Fatal(e)
	}
	h, e := r.History(context.Background(), Query{Tips: []string{ids[1]}, Kind: "作者", Text: "<a+b@example.test>", Limit: 20})
	if e != nil || len(h) != 1 || h[0].OID != ids[0] {
		t.Fatal(h, e)
	}
}
