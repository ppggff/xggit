package keyboard

import (
	"fmt"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
)

// Host is what moving the focus needs from the application. It is bound to the
// page that the command names.
type Host interface {
	feature.Host
	Page() Page
	// Place is what is in front.
	Place() Place
	// Identity tells what a region shows now, or is "" when there is none.
	Identity(target, key string) string
	State() State
	Layout() Layout
	// Show lays the window out and keeps the request, in one receipt with the
	// effects. The form of a command makes way for it.
	Show(*cmdexec.Execution, Layout, State, []cmdkernel.Effect) error
}

// Page is the page that a command names, as it is now.
type Page struct {
	Front       bool
	Unavailable bool   // its repository cannot be reached
	Reopening   bool   // it waits for another working tree, so nothing belongs to it yet
	Location    string // of its repository
	Guard       cmdkernel.Guard
}

// Layout is which parts of the window and of the page are shown.
type Layout struct {
	Sidebar        bool // the user has it shown
	SidebarVisible bool // the detail does not cover it
	Details, Files bool
	DetailOnly     bool // the detail takes the place of the list
}

// revealing is the layout in which a target can be seen.
func (l Layout) revealing(target string) Layout {
	switch target {
	case "sidebar", "sidebar-filter":
		l.Sidebar, l.SidebarVisible, l.DetailOnly = true, true, false
	case "history", "history-search":
		l.SidebarVisible, l.DetailOnly = l.Sidebar, false
	case "files", "file-filter":
		l.Details, l.Files = true, true
	case "content":
		l.Details = true
	}
	return l
}

// Feature is everything that the keyboard adds to the application.
func Feature() feature.Feature[Host] {
	return feature.Feature[Host]{
		Name: "keyboard",
		Commands: []feature.Command[Host]{
			feature.NewCommand(feature.Definition{
				ID: "ui.focus", Outcomes: feature.Publishes("focus.requested").Closes("commands"), Title: "聚焦区域", Action: "focus",
				Parameters: []feature.Parameter{
					{Name: "target", Title: "焦点区域", Type: "string", Required: true, Enum: names()},
					{Name: "repository", Title: "仓库身份", Type: "string"},
					{Name: "page", Title: "页面 ID", Type: "string", Required: true},
				},
				Needs: feature.NeedsPage, Admission: feature.AdmitResolved, Availability: feature.AvailableObservation,
				State: feature.StateWorkspace, Result: feature.ResultReading, ApplicationControl: true,
			}, prepareFocus),
		},
	}
}

func names() []string {
	var ids []string
	for _, t := range targets {
		ids = append(ids, t.id)
	}
	return ids
}

// FocusRequest is the arguments of ui.focus. The application has already used
// Repository and Page to find the page.
type FocusRequest struct {
	Target     string `json:"target"`
	Repository string `json:"repository,omitempty"`
	Page       string `json:"page,omitempty"`
}

type focusing struct {
	page   Page
	next   State
	layout Layout
	effect cmdkernel.Effect
}

var errMoved = fmt.Errorf("焦点目标已变化，请重新选择")

func prepareFocus(h Host, args FocusRequest) (feature.Intent[Host], error) {
	place, page := h.Place(), h.Page()
	switch {
	case place.Covered:
		return nil, fmt.Errorf("请先关闭当前面板")
	case page.Unavailable:
		return nil, fmt.Errorf("仓库暂不可用，请重试")
	case !page.Front:
		return nil, fmt.Errorf("焦点目标不是当前可见页面")
	}
	key, err := place.Key(args.Target)
	if err != nil {
		return nil, err
	}
	if page.Reopening {
		page.Guard = cmdkernel.Guard{}
	}
	now, layout := h.State(), h.Layout()
	v := &focusing{page: page, layout: layout.revealing(args.Target), next: now.asked(Request{Target: args.Target, Key: key, Identity: h.Identity(args.Target, key)})}
	owner := page.Guard.Owner
	v.effect = cmdkernel.Effect{
		Kind:   "focus.requested",
		Before: cmdkernel.Target{Owner: owner, Facts: cmdkernel.Facts{feature.PresentationFact.Of(now.receipt(layout))}},
		After:  cmdkernel.Target{Owner: owner, Facts: cmdkernel.Facts{feature.PresentationFact.Of(v.next.receipt(v.layout))}},
	}
	return v, nil
}

func (s State) receipt(l Layout) *feature.PresentationSummary {
	return &feature.PresentationSummary{Kind: "focus-request", Field: s.waiting.Key, Value: s.waiting.Target, Serial: s.serial, Visible: l.SidebarVisible, DetailsVisible: l.Details, FilesVisible: l.Files, Focused: l.DetailOnly}
}

func (v *focusing) Start(Host) (feature.Start, error) {
	target := v.effect.After.Clone()
	feature.LifecycleFact.Set(&target, &feature.LifecycleSummary{Operation: "ui.focus", Phase: "requested", Location: v.page.Location})
	return feature.Start{Target: target, Guard: v.page.Guard}, nil
}

func (v *focusing) Apply(h Host, e *cmdexec.Execution) error {
	want := v.next.waiting
	if !e.Kernel.CheckContext() {
		return errMoved
	}
	if page := h.Page(); h.Closing() || !page.Front || !v.page.Guard.Matches(page.Guard) {
		return errMoved
	}
	if key, err := h.Place().Key(want.Target); err != nil || key != want.Key || h.Identity(want.Target, key) != want.Identity {
		return errMoved
	}
	if err := e.Kernel.RequireEffects(v.effect.Kind); err != nil {
		return err
	}
	return h.Show(e, v.layout, v.next, []cmdkernel.Effect{v.effect})
}
