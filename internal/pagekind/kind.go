// Package pagekind names the kinds of page and lists what each kind consists of.
package pagekind

// Kind is stored in the workspace file and reported by queries, so its values
// never change.
type Kind string

const (
	History  Kind = "history"
	File     Kind = "file"     // the history of one file
	Revision Kind = "revision" // the history from fixed starting points
	Working  Kind = "working"
	Compare  Kind = "compare"
	Stash    Kind = "stash"
	Artifact Kind = "artifact"
	Search   Kind = "search"
	Blame    Kind = "blame"
	Tag      Kind = "tag"
	Todo     Kind = "todo"
	Commit   Kind = "commit" // Only in old workspace files. Nothing opens one.
)
