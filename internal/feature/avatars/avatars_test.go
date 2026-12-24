package avatars

import (
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"xggit/internal/avatar"
	"xggit/internal/gitread"
	"xggit/internal/viewui"
)

func TestSettingsKeepWhatThisVersionKnows(t *testing.T) {
	if v := (Settings{Source: "later-version", Directory: "/faces", Shape: "star"}).Known(); v != (Settings{avatar.Letters, "/faces", Rounded}) {
		t.Fatal(v)
	}
	for _, source := range avatar.Sources() {
		v := Settings{Source: source, Shape: Circle}
		if v.Known() != v || v.Pictures() != slices.Contains([]string{avatar.Local, avatar.Gravatar, avatar.Platform}, source) {
			t.Fatal(source, v.Known(), v.Pictures())
		}
	}
	if (Settings{Source: "later-version"}).Pictures() {
		t.Fatal("an unknown source reads pictures")
	}
	relative := Settings{Source: avatar.Local, Directory: "~/faces"}
	if relative.DirectoryValid() || !(Settings{Source: avatar.Gravatar, Directory: "~/faces"}).DirectoryValid() || !(Settings{Source: avatar.Local}).DirectoryValid() || !(Settings{Source: avatar.Local, Directory: filepath.Join(t.TempDir(), "faces")}).DirectoryValid() {
		t.Fatal("wrong folders accepted")
	}
}

func TestFieldsShowTheFolderForLocalPictures(t *testing.T) {
	text := func(s string) string { return "<" + s + ">" }
	fields := Settings{Source: avatar.Local, Directory: "faces", Shape: Circle}.Fields(text)
	if len(fields) != 3 || fields[0].Name != "avatarSource" || fields[1].Name != "avatarShape" || fields[2].Name != "avatarDirectory" {
		t.Fatal(fields)
	}
	if f := fields[0]; f.Value != avatar.Local || f.Caption != "<本地图片>" || len(f.Options) != len(avatar.Sources()) {
		t.Fatal(f)
	}
	if f := fields[1]; f.AccessibleLabel != "<头像形状> · <圆形>" || f.Options[0].Disabled {
		t.Fatal(f)
	}
	if f := fields[2]; f.Hidden || !f.Invalid || f.Tooltip != "<请填写头像文件夹的绝对路径>" || f.InputKey != "settings/avatar-directory" {
		t.Fatal(f)
	}
	fields = Settings{Source: avatar.None, Directory: "faces"}.Fields(text)
	if !fields[1].Options[0].Disabled || !fields[1].Options[1].Disabled || !fields[2].Hidden || fields[2].Invalid {
		t.Fatal(fields)
	}
}

func commit(oid, author, email string) *gitread.Commit {
	c := gitread.Commit{OID: oid, Author: author}.WithIdentity(gitread.CommitIdentity{Email: email})
	return &c
}

func TestAuthorsAreLookedUpOnceAtATime(t *testing.T) {
	now := time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)
	rows := slices.Values([]*gitread.Commit{commit("1", "Ann", ""), commit("2", "Ann", ""), commit("3", "Bob", "bob@example.org"), commit("", "Gone", "")})
	fresh := Authors{}.At("/repo")
	if fresh.At("/repo").Location() != "/repo" {
		t.Fatal(fresh)
	}
	asked, people, lookup, start := fresh.Next(now, rows, false)
	if !start || len(people) != 0 || !slices.Equal(lookup.commits, []string{"1"}) || !lookup.host || fresh.asked != nil {
		t.Fatal(start, people, lookup)
	}
	if _, _, _, again := asked.Next(now, rows, true); again {
		t.Fatal("two lookups at once")
	}
	others := slices.Values([]*gitread.Commit{commit("4", "Dee", "")})
	if busy, _, _, _ := asked.Next(now, others, true); len(busy.asked) != 1 {
		t.Fatal("an author waits for a lookup that did not start")
	}
	if more, _, lookup, _ := asked.Next(now, others, false); len(asked.asked) != 1 || len(more.asked) != 2 || !slices.Equal(lookup.commits, []string{"4"}) {
		t.Fatal("asking for one more author changed the earlier value")
	}
	if _, _, _, again := asked.Next(now, rows, false); again {
		t.Fatal("a failed lookup was repeated at once")
	}
	if _, _, retry, again := asked.Next(now.Add(avatar.RetryAfter+1), rows, false); !again || len(retry.commits) != 1 {
		t.Fatal("a failed lookup was never repeated")
	}
	if _, _, retry, again := asked.Stopped().Next(now, rows, false); !again || len(retry.commits) != 1 {
		t.Fatal("a stopped lookup has to wait")
	}
	known := asked.With(Answer{commits: []gitread.Commit{*commit("1", "Ann", "ann@example.org")}, host: "example.org", withHost: true})
	next, people, _, start := known.Next(now, rows, false)
	if start || next.Host() != "example.org" || !slices.Equal(people, []avatar.Person{{Email: "ann@example.org", Host: "example.org"}, {Email: "ann@example.org", Host: "example.org"}, {Email: "bob@example.org", Host: "example.org"}}) {
		t.Fatal(start, people)
	}
	more := known.With(Answer{commits: []gitread.Commit{*commit("9", "Cy", "cy@example.org")}, host: "ignored"})
	if len(known.Emails()) != 1 || len(more.Emails()) != 2 || more.Host() != "example.org" {
		t.Fatal(known.Emails(), more.Emails(), more.Host())
	}
	if other := more.At("/other"); other.Emails() != nil || other.Host() != "" {
		t.Fatal("another repository starts with the authors of the last one")
	}
}

func TestColorsStayReadable(t *testing.T) {
	for _, gray := range []uint8{0, 118, 128, 255} {
		color := ui.RGB(gray, gray, gray)
		for _, v := range Colors(&ui.Theme{Background: color}, [5]ui.Color{color, color, color, color, color}) {
			if ratio := viewui.Contrast(v.Text, v.Background); ratio < 4.5 {
				t.Error(gray, ratio)
			}
		}
	}
}
