package app

func navIcon(kind string) string {
	switch kind {
	case "repo", "worktree", "page":
		return "worktree"
	case "command":
		return "recent"
	case "blame", "file", "version-files":
		return "file"
	default:
		return kind
	}
}
