package avatar

import (
	"path/filepath"
	"slices"
	"testing"
)

func TestSettingsKeepWhatThisVersionKnows(t *testing.T) {
	if v := (Settings{Source: "later-version", Directory: "/faces", Shape: "star"}).Known(); v != (Settings{Letters, "/faces", Rounded}) {
		t.Fatal(v)
	}
	for _, source := range Sources() {
		v := Settings{Source: source, Shape: Circle}
		if v.Known() != v || v.Pictures() != slices.Contains([]string{Local, Gravatar, Platform}, source) {
			t.Fatal(source, v.Known(), v.Pictures())
		}
	}
	if (Settings{Source: "later-version"}).Pictures() {
		t.Fatal("an unknown source reads pictures")
	}
	relative := Settings{Source: Local, Directory: "~/faces"}
	if relative.DirectoryValid() || !(Settings{Source: Gravatar, Directory: "~/faces"}).DirectoryValid() || !(Settings{Source: Local}).DirectoryValid() || !(Settings{Source: Local, Directory: filepath.Join(t.TempDir(), "faces")}).DirectoryValid() {
		t.Fatal("wrong folders accepted")
	}
}
