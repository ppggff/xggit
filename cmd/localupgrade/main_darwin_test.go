package main

import (
	"testing"
	"xggit/internal/selfupdate"
)

func TestCandidateCompatibility(t *testing.T) {
	old := signedBundle{Bundle: selfupdate.Bundle{Identifier: "dev.xggit.desktop", Target: "darwin-arm64", Channel: "development", Build: "323"}, team: "not set"}
	candidate := old
	candidate.Build = "324"
	if err := compatible(old, candidate, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	for _, change := range []func(*signedBundle){
		func(b *signedBundle) { b.Build = "323" }, func(b *signedBundle) { b.Build = "322" }, func(b *signedBundle) { b.Build = "dev" },
		func(b *signedBundle) { b.Identifier = "another" }, func(b *signedBundle) { b.Target = "darwin-amd64" },
		func(b *signedBundle) { b.team = "another" }, func(b *signedBundle) { b.Channel = "beta" },
		func(b *signedBundle) { b.Feed = "other" }, func(b *signedBundle) { b.StateDirectory = t.TempDir() },
	} {
		bad := candidate
		change(&bad)
		if err := compatible(old, bad, t.TempDir()); err == nil {
			t.Fatal("accepted incompatible candidate", bad)
		}
	}
}
