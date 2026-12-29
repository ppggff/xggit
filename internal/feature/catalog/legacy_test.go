package catalog

import (
	"iter"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"xggit/internal/gitread"
	"xggit/internal/repocatalog"
)

func TestLegacyFilesAreBoundedBeforeMigration(t *testing.T) {
	home := t.TempDir()
	file := filepath.Join(home, "settings")
	if got, err := LegacyFiles(file, home, 8); err != nil || len(got) != 0 {
		t.Fatal(got, err)
	}
	write := func(path, body string) {
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if files, err := LegacyFiles(file+"\x00", home, 8); err == nil || files != nil {
		t.Fatal("unreadable settings yielded a partial backup", files, err)
	}
	write(file, "{}")
	write(filepath.Join(home, "session.json"), "[]")
	if files, err := LegacyFiles(file, home, 2); err != nil || string(files["settings.json"]) != "{}" || string(files["session.json"]) != "[]" {
		t.Fatal(files, err)
	}
	if _, err := LegacyFiles(file, home, 1); err == nil {
		t.Fatal("oversize")
	}
	write(file, "{")
	if _, err := LegacyFiles(file, home, 2); err == nil {
		t.Fatal("invalid input")
	}
	if _, err := LegacyFiles(home, home, 2); err == nil {
		t.Fatal("directory")
	}
}
func TestLegacyLocationsDistinguishObservedAliasesAndIdentityOnlyKeys(t *testing.T) {
	active := &gitread.Repo{Path: "/current", Common: "/shared"}
	v := LegacyInput{
		GitExecutable: "git", Locations: []string{"", "/old", "/current", "/old"},
		Identities: []iter.Seq[string]{slices.Values([]string{"/old", "/bookmark", "/bookmark"})},
		Open:       slices.Values([]*gitread.Repo{active}),
	}
	input, err := v.Snapshot(&gitread.Repo{Path: "/resolved", Common: "/shared"}, "/alias", "")
	if err != nil || len(input.Repositories) != 5 {
		t.Fatal(input, err)
	}
	a, k, o := input.Repositories[0], input.Repositories[1], input.Repositories[3]
	if a.Location != "/alias" || a.Path != "/resolved" || a.Identity != "/shared" || !a.Observed || k.Location != "/bookmark" || !k.IdentityOnly || o.Location != "/old" || o.IdentityOnly {
		t.Fatal(input)
	}
	if _, err := v.Snapshot(&gitread.Repo{Path: "/current", Common: "/other"}); err == nil {
		t.Fatal("identity conflict")
	}
	// The same address error must propagate from every source. No Git or
	// SSH connection is needed to validate a saved locator.
	const invalid = "ssh://host:0/project"
	for _, tc := range []struct {
		source  string
		input   LegacyInput
		aliases []string
	}{
		{"recent", LegacyInput{Locations: []string{invalid}}, nil},
		{"identity", LegacyInput{Identities: []iter.Seq[string]{slices.Values([]string{invalid})}}, nil},
		{"open", LegacyInput{Open: slices.Values([]*gitread.Repo{{Path: invalid}})}, nil},
		{"requested", v, []string{invalid}},
	} {
		if got, err := tc.input.Snapshot(active, tc.aliases...); err == nil || !strings.Contains(err.Error(), "invalid legacy repository") || len(got.Repositories) != 0 {
			t.Fatal(tc.source, got, err)
		}
	}
	v.GitExecutable = "relative/bad"
	if _, err := v.Snapshot(nil); err == nil {
		t.Fatal("executable")
	}
	v.GitExecutable = ""
	v.Profiles = map[string]gitread.SSHConfig{"mismatch": {Host: "host"}}
	if _, err := v.Snapshot(nil); err == nil {
		t.Fatal("profile")
	}
}
func TestLegacyRecencyAppliesOnceAndFolderPreservesPrograms(t *testing.T) {
	store, err := repocatalog.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	revision := store.Revision()
	invalid := repocatalog.LegacySnapshot{Repositories: []repocatalog.LegacyRepository{{Location: "/valid", Path: "/valid"}, {Location: "/missing-path"}}}
	if err := Import(store, invalid, nil, nil); err == nil || store.Revision() != revision || store.Snapshot().Managed {
		t.Fatal("partly imported invalid source list", err)
	}
	if _, ok := store.ResolveFirst("/valid"); ok {
		t.Fatal("failed import leaked a source")
	}
	input := repocatalog.LegacySnapshot{Repositories: []repocatalog.LegacyRepository{{Location: "/a", Path: "/a"}, {Location: "/b", Path: "/b"}}}
	for _, order := range [][]string{{"/b", "/a"}, {"/a", "/b"}} {
		if err := Import(store, input, nil, order); err != nil {
			t.Fatal(err)
		}
		c := store.Snapshot()
		ref, ok := c.Resolve("/b")
		if !ok || !c.Managed || c.Entries[ref.EntryID].LastOpened != 2 {
			t.Fatal(c)
		}
	}
	d := Draft{Kind: "local-git"}
	local := d.FolderFields("/a", "", gitread.SSHConfig{})
	if local.Git != nil || *local.Kind != "local-git" || *local.Path != "/a" || *local.Port != "" {
		t.Fatal(local)
	}
	remote := d.FolderFields("/dir", "profile", gitread.SSHConfig{Host: "server", Port: 2200, Git: "other"})
	if *remote.Connection != "profile" || *remote.Kind != "ssh-git" || *remote.Git != "other" || *remote.Port != "2200" {
		t.Fatal(remote)
	}
}
