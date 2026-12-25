package avatar

import (
	"path/filepath"
	"slices"
)

const (
	Rounded = "rounded"
	Circle  = "circle"
)

// Settings are the saved choices, which may come from another version.
type Settings struct{ Source, Directory, Shape string }

// Known replaces choices this version does not know with the defaults.
func (s Settings) Known() Settings {
	if !slices.Contains(Sources(), s.Source) {
		s.Source = Letters
	}
	if s.Shape != Circle {
		s.Shape = Rounded
	}
	return s
}

// DirectoryValid reports whether the folder can be used with the source.
func (s Settings) DirectoryValid() bool {
	return s.Source != Local || s.Directory == "" || filepath.IsAbs(s.Directory)
}

// Pictures reports whether the source has pictures to read.
func (s Settings) Pictures() bool {
	source := s.Known().Source
	return source != None && source != Letters
}
