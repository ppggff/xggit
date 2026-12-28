package catalog

import (
	"strconv"
	"strings"
	"xggit/internal/connectionform"
	"xggit/internal/repocatalog"
)

// A full catalog form starts with the selected entry. Editing its label
// keeps execution overrides separate from the SSH window draft.
func EntryDefaults(v map[string]string, selected string) {
	v["kind"], v["path"], v["git"] = localGit, "", ""
	if selected != "" {
		v["repository"] = selected
	}
}

func EditDefaults(v map[string]string, draft Draft) {
	v["name"], v["group"], v["favorite"] = draft.Name, draft.Group, strconv.FormatBool(draft.Favorite)
	v["direction"], v["git"], v["python"], v["projectionToken"] = "", "", "", ""
}

// A source form must not inherit the current file, search or an unrelated
// connection. Unspecified fields retain their applied values in the resolver.
func SourceDefaults(v map[string]string, c repocatalog.Catalog) {
	key := v["repository"]
	if ref, ok := c.Resolve(key); ok {
		key = ref.SourceID
	}
	draft := newDraft(c, key)
	for _, field := range []string{"kind", "path", "host", "user", "port", "git", "python", "adapter", "connection", "execution", "projectionToken"} {
		v[field] = ""
	}
	v["repository"], v["target"] = key, key
	v["name"], v["group"], v["favorite"] = draft.Name, draft.Group, strconv.FormatBool(draft.Favorite)
}

func ProfileDefaults(v map[string]string, selected, kind string, chooseKind bool, lookup func(string, string) connectionform.Draft) {
	target := "new"
	if group, name, ok := strings.Cut(selected, "/"); ok && group == kind {
		target = name
	}
	draft := lookup(kind, target)
	v["target"] = target
	v["kind"], v["name"], v["git"], v["python"], v["host"], v["user"], v["port"], v["connection"] = draft.Backend, draft.Name, draft.Git, draft.Python, draft.Host, draft.User, draft.Port, draft.Connection
	v["adapter"] = draft.Adapter
	if draft.Backend == localGit {
		v["adapter"] = "local"
	}
	if chooseKind {
		v["kind"] = kind
	}
}
