package gitread

import (
	"context"
	"errors"
	"testing"
)

func TestCanceledRepositoryListingDoesNotPublishFolder(t *testing.T) {
	dir := t.TempDir()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	got, err := NewBinding(Executor{}).RepositoryDirectories(ctx, dir)
	if !errors.Is(err, context.Canceled) || got.Path != "" || len(got.Entries) != 0 {
		t.Fatalf("canceled listing returned %+v, %v", got, err)
	}
}
