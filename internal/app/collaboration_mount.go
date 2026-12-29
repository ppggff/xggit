package app

// Native mount. Bind reported actions to the rendered editor.

import (
	"xggit/internal/collaboration"
	"xggit/internal/collaborationui"
	"xggit/internal/feature/discussion"
)

// Captured by the host before rendering. Navigation and editor lifetimes are
// checked even when two changes complete between consecutive native frames.
type collaborationMountIdentity struct {
	owner                              *session
	page                               *page
	repositorySelection, pageSelection uint64
	repository, document               string
	editor                             discussion.EditorStamp
}

type collaborationMount struct {
	collaborationMountIdentity
	scene    string
	inline   bool
	controls discussion.Controls
}

func (a *App) bindCollaborationMount(s *session, p *page, m *collaborationui.Model, inline bool) collaborationMount {
	editor, controls := discussion.MountEditor(p.notes, m)
	b := collaborationMount{
		collaborationMountIdentity: collaborationMountIdentity{
			owner: s, page: p, repositorySelection: a.sessions.Selection(), pageSelection: s.pages.Selection(),
			editor: editor, repository: m.Repository,
		},
		inline: inline, controls: controls,
	}
	if m.Compact {
		b.document = a.fileBodyDocumentIdentity(p)
	}
	previous := a.collaborationInputMount
	if inline {
		previous = a.inlineCommentMounts[b.editor.Base]
	}
	b.scene, a.collaborationMountSerial = b.editor.Scene(previous.collaborationMountIdentity == b.collaborationMountIdentity, previous.scene, a.collaborationMountSerial)
	m.Scene = b.scene
	return b
}

func (b collaborationMount) live(a *App) bool {
	installed := a.collaborationInputMount
	if b.inline {
		installed = a.inlineCommentMounts[b.editor.Base]
	}
	return installed.scene == b.scene && b.owner != nil && b.page != nil && !a.closing && a.current() == b.owner && b.owner.current() == b.page &&
		a.sessions.Selection() == b.repositorySelection && b.owner.pages.Selection() == b.pageSelection &&
		b.page.notes.Mount() == b.editor.EditorVersion && b.page.notes.Editing() == b.editor.Editing &&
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
	state := discussion.ReadContext(a.collaboration.store, "collaboration.draft", b.controls.Draft, b.page.ID())
	current, _, err := discussion.DraftRequest(state, a.collaborationSpace(b.owner), b.page.ID(), b.editor.Editing)
	if err != nil || current.DraftID != b.controls.Draft.DraftID {
		return false
	}
	return discussion.ReconcileInput(a.collaboration.local, b.controls.Draft, current, action, r)
}

// The native composer returns just the two text values. Only the host holds
// the draft ID, parent, base revision, publish command and original anchor.
func (b collaborationMount) command(action collaborationui.Action) (string, collaboration.Request, bool) {
	id, r, ok := b.controls.Command(b.editor.Panel, action)
	if ok {
		r.Repository, r.Page = b.repository, b.page.ID()
	}
	return id, r, ok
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
