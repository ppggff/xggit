package cli

// Workspace coordinates the ordered summary tables. Live owners are
// borrowed only while building one observation. The command-facing
// Observation never contains references to these frames or display targets.
type Workspace[R, P, T any] struct {
	repository, after Table[R]
	page, display     Table[P]
}
type WorkspaceEntries[R, P, T any] struct {
	Repository, After []Entry[R]
	Page, Display     []Entry[P]
}

func RegisterWorkspace[R, P, T any](v WorkspaceEntries[R, P, T]) Workspace[R, P, T] {
	return Workspace[R, P, T]{repository: Register(v.Repository...), after: Register(v.After...), page: Register(v.Page...), display: Register(v.Display...)}
}

// A negative page count means the tab has no repository yet. A valid
// repository with no pages still contributes its own summary.
type WorkspaceSource[R, P, T any] struct {
	Repositories int
	PageCount    func(int) int
	Repository   func(index, count int) *R
	Identity     func(*R) (string, bool)
	Page         func(index int) *P
	Result       func(*P) (string, bool, Collections, T)
}
type WorkspaceSummary[T any] struct {
	Repository, Page string
	Collections      []Collections
	targets          []T
}

// Preallocate exact page storage, preserve a nil collection when there are
// no pages, and never retain display targets for the token-only path.
func (w Workspace[R, P, T]) Collect(mode Mode, h WorkspaceSource[R, P, T]) WorkspaceSummary[T] {
	var out WorkspaceSummary[T]
	count := 0
	for i := range h.Repositories {
		count += max(0, h.PageCount(i))
	}
	if count > 0 {
		out.Collections = make([]Collections, 0, count)
		if mode != TokenOnly {
			out.targets = make([]T, 0, count)
		}
	}
	for i := range h.Repositories {
		pages := h.PageCount(i)
		if pages < 0 {
			continue
		}
		repo := h.Repository(i, pages)
		w.repository.Fill(repo)
		id, active := h.Identity(repo)
		if active {
			out.Repository = id
		}
		for j := range pages {
			page := h.Page(j)
			w.page.Fill(page)
			id, selected, keys, target := h.Result(page)
			out.Collections = append(out.Collections, keys)
			if mode != TokenOnly {
				out.targets = append(out.targets, target)
			}
			if active && selected {
				out.Page = id
			}
		}
		w.after.Fill(repo)
	}
	return out
}

// Display runs after restoring the masked fields. The exact page captured
// above supplies the remaining fields without another workspace lookup.
func (w Workspace[R, P, T]) Display(summary WorkspaceSummary[T], frame func(T) *P) {
	for _, target := range summary.targets {
		w.display.Fill(frame(target))
	}
}
