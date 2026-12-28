package files

import (
	"slices"
	"xggit/internal/pagekind"
)

type ListStatus struct {
	Count              int
	Visible, Collapsed bool
}

func DescribeList(s State) ListStatus {
	return ListStatus{Count: s.Len(), Visible: !s.Hidden(), Collapsed: s.Collapsed()}
}

// Expanded paths use lexical order independent of the displayed sort and
// preserve an empty JSON array when no folders are expanded.
func ExpandedFolders(s State) []string {
	folders := []string{}
	for dir := range s.OpenFolders() {
		folders = append(folders, dir)
	}
	slices.Sort(folders)
	return folders
}

type DirectoryStatus struct {
	Paused         bool
	Folders        []Folder
	Count, Omitted int
	Token          string
}

func DescribeDirectories(s State, kind pagekind.Kind, token func() string) DirectoryStatus {
	folders := s.Folders()
	count := s.Tree().FolderCount()
	v := DirectoryStatus{Paused: s.reading.Paused, Folders: folders, Count: count, Omitted: count - len(folders)}
	if kind.Traits().Reading {
		v.Token = token()
	}
	return v
}

// SuggestPaths uses the original unfiltered list, like Files, but does not
// clone metadata for a menu that can show only the path.
func SuggestPaths(s State, add func(string)) {
	for i := range s.files {
		add(s.files[i].Path)
	}
}
