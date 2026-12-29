package navigator

import (
	"path/filepath"
	"strings"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/refname"
)

// Collection is a transient builder for one capture. Live session and page
// handles are opaque. Only detached search fields and IDs reach the model.
type Collection[O, P comparable] struct {
	builder     Builder[O, P]
	active      O
	owners      map[O]origin
	open        map[string]bool
	text, short func(string) string
	id          func(Candidate[O, P]) string
}

type origin struct{ common, worktree, source, name, context string }

func Collect[O, P comparable](builder Builder[O, P], active O, text, short func(string) string, id func(Candidate[O, P]) string) Collection[O, P] {
	return Collection[O, P]{builder: builder, active: active, text: text, short: short, id: id, owners: map[O]origin{}, open: map[string]bool{}}
}
func (b Collection[O, P]) add(v Candidate[O, P]) {
	var absent O
	if v.Owner != absent {
		o := b.owners[v.Owner]
		v.Common, v.Worktree, v.SourceID = o.common, o.worktree, o.source
	}
	if v.ID == "" {
		v.ID = b.id(v)
	}
	b.builder.Add(v)
}

func (v Candidate[O, P]) SourceKey(owner func(O) (string, string), page func(P) (string, string)) string {
	var noOwner O
	var noPage P
	if v.Owner != noOwner {
		v.Common, v.Worktree = owner(v.Owner)
	}
	if v.Page != noPage {
		return v.Key(page(v.Page))
	}
	return v.Key("", "")
}

func (b Collection[O, P]) Session(owner O, repo *gitread.Repo, trees []gitread.Worktree, name, source string) {
	location := repo.Location()
	b.owners[owner] = origin{repo.Identity(), repo.Path, source, name, name + " · " + repo.Path}
	b.open[location] = true
	for _, w := range trees {
		b.open[repo.At(w.Path)] = true
	}
	b.add(Candidate[O, P]{Kind: "repo", Title: name, Detail: repo.Path + b.text(" · 已打开"), Target: location, Owner: owner, Default: true, Current: owner == b.active, Rank: 100})
}

type PageRow struct {
	Title, Worktree, Path, Revision, Commit string
	Kind                                    pagekind.Kind
}

func (b Collection[O, P]) Page(owner O, page, current P, v PageRow) {
	o := b.owners[owner]
	detail := o.name + " · " + v.Worktree + " · " + b.text(v.Kind.Traits().Name)
	if v.Path != "" {
		detail += " · " + v.Path
	}
	if v.Revision != "" {
		detail += " @ " + b.short(v.Revision)
	} else if v.Commit != "" {
		detail += " @ " + b.short(v.Commit)
	}
	b.add(Candidate[O, P]{Kind: "page", Title: v.Title, Detail: detail, Owner: owner, Page: page, Default: true, Current: owner == b.active && page == current, Rank: 150})
}
func (b Collection[O, P]) Catalog(i int, title, location, group string, star, recent bool) {
	b.add(Candidate[O, P]{Kind: "repo", Title: title, Detail: location + " · " + group, Target: location, Star: star, Recent: recent, Rank: 90 - i})
}
func (b Collection[O, P]) RecentPaths(paths []string) {
	for i, path := range paths {
		canonical := path
		if !strings.HasPrefix(path, "ssh:") {
			canonical = filepath.Clean(path)
			if resolved, err := filepath.EvalSymlinks(path); err == nil {
				canonical = resolved
			}
		}
		if !b.open[canonical] {
			b.add(Candidate[O, P]{Kind: "repo", Title: filepath.Base(path), Detail: path + b.text(" · 最近仓库"), Target: path, Recent: true, Rank: 90 - i})
		}
	}
}

func (b Collection[O, P]) References(trees []gitread.Worktree, refs []gitread.Ref, visibility func(string) (hidden, limited, included bool)) {
	s := b.active
	o := b.owners[s]
	for _, w := range trees {
		b.add(Candidate[O, P]{Kind: "worktree", Title: filepath.Base(w.Path), Detail: o.context + " · " + w.Path + " · " + w.Branch + " @ " + b.short(w.Head), Target: w.Path, Owner: s, Current: w.Path == o.worktree})
	}
	for _, r := range refs {
		state := ""
		if hidden, limited, included := visibility(r.Name); hidden {
			state = b.text(" · 已隐藏")
		} else if limited && !included {
			state = b.text(" · 范围外")
		}
		b.add(Candidate[O, P]{Kind: r.Kind, Title: refname.Label(r.Name), Detail: o.context + " · " + r.Name + " @ " + b.short(r.OID) + state, Target: r.Name, Owner: s})
	}
}
func (b Collection[O, P]) Commits(count, short int, saved map[string]bool, read func(int) (oid, subject, author string, messageBytes int)) {
	s := b.active
	o := b.owners[s]
	if saved != nil {
		b.builder.BeginCommits(s, o.common, o.worktree, o.source, o.context+" · ", short, count)
	}
	for i := range count {
		oid, subject, author, messageBytes := read(i)
		if saved != nil && !saved[oid] && IsHash(oid) {
			b.builder.AddCommit(oid, subject, author, messageBytes)
			continue
		}
		b.add(Candidate[O, P]{Kind: "commit", Title: b.short(oid) + " " + subject, Detail: o.context + " · " + oid + " · " + author, Target: oid, Owner: s})
	}
}

func CommandVisible(id string, versions, diagnostics bool) bool {
	if strings.HasPrefix(id, "navigation.files.") && id != "navigation.files.open" && !versions {
		return false
	}
	if strings.HasPrefix(id, "diagnostics.") && id != "diagnostics.open" && !diagnostics {
		return false
	}
	if id == "ui.commands" || id == "ui.result" {
		return false
	}

	return true
}

// CommandKeywords preserves the canonical ID and both titles independently
// of the display language. Built-ins can keep this string for their lifetime.
func CommandKeywords(id, local, english string) string {
	return id + " " + local + " " + english
}

func (b Collection[O, P]) Command(id, title, disabled, keywords string, repository bool) {
	var owner O
	if repository {
		owner = b.active
	}
	detail := id
	var absent O
	if owner != absent {
		detail += " · " + b.owners[owner].name
	}
	b.add(Candidate[O, P]{Kind: "command", Title: title, Keywords: keywords, Detail: detail, Command: CommandName(id), Owner: owner, Default: true, Rank: 10, Disabled: disabled})
}
