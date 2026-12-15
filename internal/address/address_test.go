package address

import "testing"

func TestRoundTrip(t *testing.T) {
	for _, repo := range []string{"demo", "/tmp/工作 副本", "ssh://someone@my-box:2200/work/app", "app", ""} {
		a := Address{Repo: repo, Space: "git", Path: "blob/docs/#1? &+%.md", Start: 12, End: 18}.With("rev", "refs/heads/topic/a+b")
		b, err := Parse(a.String())
		if err != nil || a.String() != b.String() || a.Repo != b.Repo || a.Path != b.Path || a.Get("rev") != b.Get("rev") || b.Start != 12 || b.End != 18 {
			t.Fatal(a.String(), b, err)
		}
	}
}
func TestRejectAmbiguousAddresses(t *testing.T) {
	for _, v := range []string{"xggit://demo/app/info", "xggit://demo/git?repo=other", "xggit://git/blob/%2e%2e/file", "xggit://git/blob/a%2Fb", "xggit://git/blob/a#L5-L2", "xggit://git/blob/a#L0", "xggit://git/blob/a?rev=a&rev=b", "xggit://git?repo=ssh://name:secret@host/path", "xggit://user@demo/ui", "https://git/head"} {
		if _, err := Parse(v); err == nil {
			t.Errorf("accepted %s", v)
		}
	}
}
