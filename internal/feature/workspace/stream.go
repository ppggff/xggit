package workspace

import (
	"xggit/internal/workspacecodec"
	"xggit/internal/workspacesnapshot"
)

// SessionWriter is bound once to the original session and page tables.
// It only holds wire conversions and field selectors, never the latest
// session or a live owner. In particular it cannot apply a checkpoint.
type SessionWriter[S, P, Q any] struct {
	session   func(*S, *workspacesnapshot.AppSavedSession)
	page      func(*P, *workspacesnapshot.AppSavedPage)
	visits    func(*S) *[]P
	applied   func(*P) *[]string
	request   func(*P) **Q
	requested func(*Q) *[]string
}

func NewSessionWriter[L, M, S, P, Q any](
	session Table[L, S, workspacesnapshot.AppSavedSession],
	page Table[M, P, workspacesnapshot.AppSavedPage],
	visits func(*S) *[]P, applied func(*P) *[]string, request func(*P) **Q, requested func(*Q) *[]string,
) SessionWriter[S, P, Q] {
	return SessionWriter[S, P, Q]{session.Encode, page.Encode, visits, applied, request, requested}
}

func (w *SessionWriter[S, P, Q]) Session(v S, streaming bool) (out workspacesnapshot.AppSavedSession) {
	if streaming {
		w.stream(&v, &out)
	} else {
		w.session(&v, &out)
	}
	return out
}
func (w *SessionWriter[S, P, Q]) Sessions(v []S, streaming bool) []workspacesnapshot.AppSavedSession {
	if streaming {
		return workspacecodec.Records(v, w.stream)
	}
	return workspacecodec.Records(v, w.session)
}
func (w *SessionWriter[S, P, Q]) stream(src *S, out *workspacesnapshot.AppSavedSession) {
	visits := *w.visits(src)
	if len(visits) == 0 {
		w.session(src, out)
		return
	}
	detached := *src
	*w.visits(&detached) = nil
	w.session(&detached, out)
	// Reuse two scratch records for this synchronous operation. No borrowed
	// fields escape the encoder and no earlier output points at either scratch.
	tmp := visitEncoder[S, P, Q]{writer: w}
	out.Trail.Visits = workspacecodec.Records(visits, tmp.encode)
}

type visitEncoder[S, P, Q any] struct {
	writer  *SessionWriter[S, P, Q]
	page    P
	request Q
}

func (t *visitEncoder[S, P, Q]) encode(src *P, out *workspacesnapshot.AppSavedPage) {
	w := t.writer
	ids := *w.applied(src)
	if len(ids) < LargeVisitTips {
		w.page(src, out)
		return
	}
	t.page = *src
	*w.applied(&t.page) = nil
	var requested []string
	if slot := w.request(&t.page); *slot != nil {
		t.request = **slot
		tips := w.requested(&t.request)
		requested = *tips
		*tips = nil
		*slot = &t.request
	}
	w.page(&t.page, out)
	out.Query.Tips = ids
	if out.RequestedQuery != nil {
		out.RequestedQuery.Query.Tips = requested
	}
}

func (w *SessionWriter[S, P, Q]) Sources(v map[string]S, streaming bool) map[string]workspacesnapshot.AppSavedSession {
	return workspacecodec.Map(v, func(s S) workspacesnapshot.AppSavedSession { return w.Session(s, streaming) })
}
