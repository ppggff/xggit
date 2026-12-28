package app

// Native mount. Bind reported actions to the rendered editor.

import (
	"fmt"
	"xggit/internal/feature/discussion"

	"xggit/internal/collaboration"
	"xggit/internal/collaborationui"
)

// Captured by the host before rendering. Navigation and editor lifetimes are
// checked even when two changes complete between consecutive native frames.
type collaborationMountIdentity struct {
	owner                                             *session
	page                                              *page
	repositorySelection, pageSelection, editorVersion uint64
	base, repository, document, editing, panel        string
}

type collaborationMount struct {
	collaborationMountIdentity
	scene, publish, scroll, startTarget string
	inline                              bool
	draft                               collaboration.Request
}

func (a *App) bindCollaborationMount(s *session, p *page, m *collaborationui.Model, inline bool) collaborationMount {
	b := collaborationMount{
		collaborationMountIdentity: collaborationMountIdentity{
			owner: s, page: p, repositorySelection: a.sessions.Selection(), pageSelection: s.pages.Selection(),
			editorVersion: p.notes.Mount(), repository: m.Repository, editing: p.notes.Editing(), base: m.Scene, panel: m.PanelKey,
		},
		inline: inline, startTarget: m.NewTarget, scroll: m.ScrollKey, publish: m.Publish, draft: m.Draft,
	}
	if m.Compact {
		b.document = a.fileBodyDocumentIdentity(p)
	}
	previous := a.collaborationInputMount
	if inline {
		previous = a.inlineCommentMounts[b.base]
	}
	if previous.collaborationMountIdentity == b.collaborationMountIdentity {
		b.scene = previous.scene
	} else {
		a.collaborationMountSerial++
		b.scene = fmt.Sprintf("%s/%d", m.Scene, a.collaborationMountSerial)
	}
	m.Scene = b.scene
	return b
}

func (b collaborationMount) live(a *App) bool {
	installed := a.collaborationInputMount
	if b.inline {
		installed = a.inlineCommentMounts[b.base]
	}
	return installed.scene == b.scene && b.owner != nil && b.page != nil && !a.closing && a.current() == b.owner && b.owner.current() == b.page &&
		a.sessions.Selection() == b.repositorySelection && b.owner.pages.Selection() == b.pageSelection &&
		b.page.notes.Mount() == b.editorVersion && b.page.notes.Editing() == b.editing &&
		a.repositoryCommandKey(b.owner) == b.repository && (b.document == "" || b.document == a.fileBodyDocumentIdentity(b.page))
}

func commentMountForScene(mounts map[string]collaborationMount, scene string) collaborationMount {
	for _, m := range mounts {
		if m.scene == scene {
			return m
		}
	}
	return collaborationMount{}
}

// A second writer can update this same draft without changing the mounted
// editor. Preserve untouched fields and reject conflicting input. Publishing
// also requires that every field being published was visible in this frame.
func (a *App) reconcileComposerInput(b collaborationMount, action string, r *collaboration.Request) bool {
	state := discussion.ReadContext(a.collaboration.store, "collaboration.draft", b.draft, b.page.ID())
	current, _, err := discussion.DraftRequest(state, a.collaborationSpace(b.owner), b.page.ID(), b.editing)
	if err != nil || current.DraftID != b.draft.DraftID {
		return false
	}
	return discussion.ReconcileInput(a.collaboration.local, b.draft, current, action, r)
}

// The native composer returns just the two text values. Only the host holds
// the draft ID, parent, base revision, publish command and original anchor.
func (b collaborationMount) command(action collaborationui.Action) (string, collaboration.Request, bool) {
	in := action.Input
	r := collaboration.Request{Repository: b.repository, Page: b.page.ID(), Target: in.Target, Source: in.Source, Kind: in.Kind, Title: in.Title, Body: in.Body, Status: in.Status, ExpectedRevision: in.ExpectedRevision, Reading: in.Reading}
	switch action.ID {
	case "composer.start":
		if b.startTarget == "" {
			return "", collaboration.Request{}, false
		}
		return "collaboration.view", collaboration.Request{Repository: b.repository, Page: b.page.ID(), Kind: "edit", Target: b.startTarget}, true
	case "composer.publish", "collaboration.draft":
		if b.publish == "" || b.draft.DraftID == "" {
			return "", collaboration.Request{}, false
		}
		r = b.draft
		r.Repository, r.Page, r.Title, r.Body = b.repository, b.page.ID(), in.Title, in.Body
		if action.ID == "composer.publish" {
			return b.publish, r, true
		}
	case "collaboration.view":
		switch in.Kind {
		case "scroll":
			r.Target = b.scroll
			if in.Reading != nil {
				r.Source = b.panel
			}
		case "expand":
			r.Target = b.panel
		case "edit", "select", "filter", "tag", "branch", "split", "collapse", "history-toggle", "history-cancel", "history-confirm", "history-thread", "rebase", "find-mode", "find-query", "find-move":
		default:
			return "", collaboration.Request{}, false
		}
	case "clipboard.copy":
		switch in.Kind {
		case "todo-number", "thread-number", "comment-number":
		default:
			return "", collaboration.Request{}, false
		}
	case "todo.update":
		if in.ItemChange == nil {
			return "", collaboration.Request{}, false
		}
		change := in.ItemChange
		r.ItemChanges = []collaboration.TodoItemChange{{Action: change.Action, ID: change.ID, Position: change.Position,
			Item: collaboration.TodoItem{Kind: change.Kind, Target: change.Target}}}
	case "todo.status", "todo.archive", "todo.restore", "thread.reopen", "thread.resolve", "thread.delete", "comment.retract", "comment.restore", "todo.open", "comment.locate", "todo.item.open":
	default:
		return "", collaboration.Request{}, false
	}
	return action.ID, r, true
}

func (a *App) beginDiscussionMount() { a.collaborationInputRendered = false }

func (a *App) releaseHiddenDiscussion() {
	if !a.collaborationInputRendered {
		a.collaborationUI.Clear()
		a.collaborationInputMount = collaborationMount{}
	}
}

func (a *App) installInlineComments(mounts map[string]collaborationMount) {
	a.inlineCommentMounts = mounts
}

func (a *App) pendingDiscussionSearch(p *page) bool {
	mount := a.collaborationInputMount
	return mount.page == p && mount.live(a) && a.collaborationUI.SearchPending(mount.scene)
}
