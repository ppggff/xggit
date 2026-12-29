package cli

import (
	"errors"
	"testing"

	"xggit/internal/automation"
)

func TestSourceIdentityChecksInstanceBeforeReadingRuntime(t *testing.T) {
	req := automation.Request{Protocol: automation.CLIProtocol, Instance: "here", Run: "now"}
	here := func() (string, error) { return "here", nil }
	missing := func() (string, error) { return "", errors.New("instance error") }
	if r := SourceIdentity(req, missing, nil); r.Error == nil || r.Error.Code != "instance_unavailable" {
		t.Fatal(r)
	}
	if r := SourceIdentity(req, here, func() string { return "now" }); r.Error != nil {
		t.Fatal(r)
	}
	if r := SourceIdentity(req, here, func() string { return "earlier" }); r.Error == nil || r.Error.Code != "connection_changed" {
		t.Fatal(r)
	}
	req.Instance = "another"
	if r := SourceIdentity(req, here, nil); r.Error == nil || r.Error.Code != "connection_changed" {
		t.Fatal(r)
	}
}
