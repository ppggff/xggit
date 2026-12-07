package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestRegisteredContractDocumentationMatchesSource(t *testing.T) {
	state := t.TempDir()
	t.Setenv("XGGIT_STATE_DIR", state)
	root := filepath.Join("..", "..")
	generated, err := render(root)
	if err != nil {
		t.Fatal(err)
	}
	saved, err := os.ReadFile(filepath.Join(root, "docs/command-contracts.md"))
	if err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(state)
	if err != nil || len(entries) != 0 {
		t.Fatal("metadata documentation touched application state", entries, err)
	}
	if !bytes.Equal(generated, saved) {
		t.Fatal("run ./scripts/go.sh run ./scripts/command-contracts -write")
	}
}
