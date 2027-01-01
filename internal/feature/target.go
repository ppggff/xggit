package feature

import "xggit/internal/commandschema"

// A page can be required for availability without being a command argument
// (e.g. navigating back). A bound page is supplied from the captured form
// owner, including when the control is not editable.
type PageUse uint8

const (
	DefaultPage PageUse = iota
	NoPageAddress
	NamedPage
	BoundPage
	CurrentIfOmitted
)

// Subject is the additional live value a command consumes. The window owns
// its version and authority. A declaration can select it without either.
type Subject uint8

const (
	NoSubject Subject = iota
	ActiveNotice
	NoticeHistory
	NoticeText
	ExportNotice
	UsageReport
	CommandOutput
	OperationRecord
	SequenceRun
	ActiveTasks
)

func (s Subject) Fixed(CommandInput) Subject { return s }

// Interruption defines which in-flight operations a new command may
// displace. Where a value is persisted never conveys that authority.
type Interruption uint8

const (
	NormalInterruption Interruption = iota
	WithinRepository
	WithinPage
)

type TargetPolicy struct {
	Interrupt                  Interruption
	repositoryField, pageField bool // schema values, independent of contextual requirements
	IntentKey                  string
	Page                       PageUse
	WhenPage                   func(panel, scope, kind string) bool `json:"-"`
	Subject                    func(CommandInput) Subject           `json:"-"`
}

func ByPageScope(_, scope, _ string) bool { return scope == "page" }

func (p TargetPolicy) UsesPage(v CommandInput) bool {
	return v.NeedsPage(p.Page == NamedPage || p.Page == BoundPage, p.WhenPage)
}

func (p TargetPolicy) NeedsAddress(v CommandInput) bool {
	return p.UsesPage(v) && !(p.Page == CurrentIfOmitted && !v.Present["page"])
}

// A repository can supply candidates without taking a page address.
// An inactive conditional branch consumes neither part of the address.
func (p TargetPolicy) TracksRepository(v CommandInput) bool {
	return p.WhenPage == nil || p.UsesPage(v)
}
func (p TargetPolicy) TracksAddress(v CommandInput) bool {
	return p.Page != NoPageAddress && p.TracksRepository(v)
}

// AddressFields is the immutable part of the installed parameter schema.
// Controls need only two flags, never a full copy of the registered fields.
func (p TargetPolicy) AddressFields() (repository, page bool) { return p.repositoryField, p.pageField }

func (p TargetPolicy) ReadSelectors() bool {
	return p.WhenPage != nil || p.Subject != nil
}

// TargetParameters binds the declaration once and isolates nested metadata.
// Admission, gestures, forms and sequences then consult the same value.
func (d Definition) TargetParameters() (TargetPolicy, []Parameter, bool, bool) {
	t := d.Target
	if t.Interrupt > WithinPage {
		panic("invalid interruption scope: " + d.ID)
	}
	if t.Page == DefaultPage && t.WhenPage == nil && d.Needs == NeedsPage {
		t.Page = NamedPage
	}
	if t.Page > CurrentIfOmitted || t.Page == CurrentIfOmitted && t.WhenPage == nil || t.WhenPage != nil && t.Page != DefaultPage && t.Page != CurrentIfOmitted {
		panic("invalid conditional page declaration: " + d.ID)
	}
	params := commandschema.CloneParameters(d.Parameters)
	for _, p := range params {
		if p.IntentKey {
			if p.Name == "" || p.Type != "string" || p.Required || p.Conditional() || p.Provided || t.IntentKey != "" || len(p.Enum) != 0 {
				panic("invalid invocation identity: " + d.ID)
			}
			t.IntentKey = p.Name
		}
	}
	named := t.Page == NamedPage || t.Page == BoundPage
	if named {
		params = PageParameters(params)
		if t.Page == BoundPage {
			for i := range params {
				if params[i].Name == "page" {
					params[i].Provided = true
				}
			}
		}
	}
	t.repositoryField, t.pageField = AddressFields(params)
	if t.WhenPage != nil && !t.pageField {
		panic("conditional operation missing page: " + d.ID)
	}
	return t, params, named || d.Needs != NeedsNothing, named || d.Needs == NeedsPage
}
