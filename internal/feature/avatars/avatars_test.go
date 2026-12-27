package avatars

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"xggit/internal/avatar"
	"xggit/internal/gitread"
	"xggit/internal/viewui"
)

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
	if known.Emails().Len() != 1 || more.Emails().Len() != 2 || more.Host() != "example.org" || known.Emails().Get("Cy") != "" || more.Emails().Get("Cy") != "cy@example.org" {
		t.Fatal(known.Emails(), more.Emails(), more.Host())
	}
	if other := more.At("/other"); other.emails != nil || other.Host() != "" {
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
