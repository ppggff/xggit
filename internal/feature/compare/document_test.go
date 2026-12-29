package compare

import (
	"testing"
	"xggit/internal/cmdkernel"
)

func TestComparisonDocumentNamesTheDisplayedPair(t *testing.T) {
	p := fixed()
	if got, want := p.InfoDocument(), cmdkernel.Key(p.Commits())+oidA+" → "+oidB; got != want {
		t.Fatal(got, want)
	}
	p.Fixed = false
	p.Target.Old = ""
	if p.InfoDocument() != cmdkernel.Key(p.Commit) || Identity(p.Target) != oidB {
		t.Fatal("single commit document")
	}
}
