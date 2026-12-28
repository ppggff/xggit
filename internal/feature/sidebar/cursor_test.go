package sidebar

import (
	"testing"
)

func TestPageActivationRequiresAnExactLeaf(t *testing.T) {
	row := Row{Group: "x:a", Kind: "file", Target: "n:1", Path: "a/b:c"}
	key := RowKey(row)
	folder := row
	folder.Folder = true
	header := row
	header.Header = true
	read := func() []Row { return []Row{folder, header, row} }
	if _, _, ok := (Navigate{Direction: "next"}).PageRow(nil, nil); ok {
		t.Fatal("move opened page")
	}
	if _, _, ok := (Navigate{Direction: "activate", Target: key + "?"}).PageRow(nil, read); ok {
		t.Fatal("stale row")
	}
	if _, _, ok := (Navigate{Direction: "activate", Target: key}).PageRow(nil, func() []Row { return []Row{header, folder} }); ok {
		t.Fatal("container")
	}
	for _, target := range []string{"", key} {
		got, k, ok := (Navigate{Direction: "activate", Target: target}).PageRow(func() string { return key }, read)
		if !ok || got != row || k != key {
			t.Error(got, k)
		}
	}
}
