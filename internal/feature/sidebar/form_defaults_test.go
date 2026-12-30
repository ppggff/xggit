package sidebar

import (
	"slices"
	"testing"
)

func TestSidebarFormKeepsGroupOverridesSeparate(t *testing.T) {
	v := map[string]string{"sort": "folders-recent", "group": "branches"}
	NormalizeForm(v)
	if v["sort"] != "folders-recent" {
		t.Fatal(v)
	}
	CommandDefaults(v, State{}, false)
	NormalizeForm(v)
	if v["sort"] != "recent" || v["foldersFirst"] != "true" {
		t.Fatal(v)
	}
	CommandDefaults(v, State{}.WithFilter("work"), true)
	if v["query"] != "work" || v["sort"] != "name" || v["reset"] != "false" {
		t.Fatal(v)
	}
}

func TestFormChoicesUseTheVisibleGroupAndFolders(t *testing.T) {
	var ids []string
	add := func(v string) { ids = append(ids, v) }
	SuggestGroups(State{}, []string{"remote:one"}, add)
	if !slices.Contains(ids, "remote:one") {
		t.Fatal(ids)
	}
	ids = nil
	SuggestOrders("tags", add)
	if !slices.Equal(ids, []string{"name", OrderID(ByUpdate)}) {
		t.Fatal(ids)
	}
	ids = nil
	SuggestOrders("", add)
	if !slices.Equal(ids, []string{"name", "recent"}) {
		t.Fatal(ids)
	}
	ids = nil
	SuggestModes(func(v ...string) { ids = v })
	if !slices.Equal(ids, []string{"all", "references", "selected", "hidden"}) {
		t.Fatal(ids)
	}
	ids = nil
	rows := []Row{{Header: true, Group: "aa"}, {Kind: "tag"}, {Folder: true, Path: "dir"}}
	SuggestFolders(rows, add)
	if !slices.Equal(ids, []string{RowKey(rows[0]), RowKey(rows[2])}) {
		t.Fatal(ids)
	}
}
