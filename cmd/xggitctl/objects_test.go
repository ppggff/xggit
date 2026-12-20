package main

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"xggit/internal/address"
	"xggit/internal/automation"
)

func TestObjectCLIParse(t *testing.T) {
	for _, tc := range []struct {
		args        []string
		action, uri string
	}{
		{[]string{"--repo", "demo", "history", "latest"}, "open", "xggit://demo/ui/history/latest"},
		{[]string{"ui", "state", "--lines", "23-28", "--side", "old"}, "read", "xggit://ui/current/viewer/lines?side=old#L23-L28"},
		{[]string{"compare", "HEAD~1", "HEAD", "--path", "a b"}, "open", "xggit://git/diff/a%20b?new=HEAD&old=HEAD~1"},
		{[]string{"file", "read", "doc #1", "--rev", "refs/heads/dev/a"}, "read", "xggit://git/blob/doc%20%231?rev=refs%2Fheads%2Fdev%2Fa"},
		{[]string{"mark", "xggit://demo/git/blob/a?rev=HEAD#L2", "--label", "hi"}, "mark", "xggit://demo/git/blob/a?rev=HEAD#L2"},
	} {
		_, r, _, err := parseObjectWords(tc.args)
		if err != nil || r.URI != tc.uri || r.Action != tc.action {
			t.Errorf("%v: %+v %v", tc.args, r, err)
		}
		if _, err = address.Parse(r.URI); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{{"open", "xggit://demo/git/blob/a?revv=dev"}, {"read", "xggit://git/diff/a?commit=C&old=A&new=B"}, {"file", "open", "abc", "--version", "index", "--rev", "HEAD"}, {"history", "latest", "--repo", "demo", "--repo", "other"}, {"ui", "state", "--lines", "1-3", "--selection"}, {"open", "xggit://ui/history/latest#L42"}, {"mark", "xggit://git/blob/a"}, {"read", "xggit://demo/git/head", "--repo", "other"}} {
		if _, _, _, err := parseObjectWords(args); err == nil {
			t.Errorf("accepted %v", args)
		}
	}
}
func TestCLIHelpOfflineAndOldContextRejected(t *testing.T) {
	var out, diag bytes.Buffer
	if runCLI(context.Background(), []string{"--help"}, nil, &out, &diag) != 0 || !strings.Contains(out.String(), "history latest") {
		t.Fatal(out.String())
	}
	if runCLI(context.Background(), []string{"--context", "old", "status", "--json"}, nil, &out, &diag) == 0 || !strings.Contains(diag.String(), "context_removed") {
		t.Fatal(diag.String())
	}
}

func parseObjectWords(words []string) (options, automation.ObjectRequest, bool, error) {
	return parseObject(parseInvocation(words))
}
