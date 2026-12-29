// Package managementview contains the value rows shared by the dialog and discussion projection.
package managementview

type DraftRow struct{ ID, Target, Origin, Title, Body, Preview, Updated, Version, RepoName, RepoLocation string }
type GrantRow struct {
	ID, Name, Mode, CLIAccess, Repositories, Version string
	Disabled                                         bool
}
type RepositoryRow struct{ ID, Name, Location string }
