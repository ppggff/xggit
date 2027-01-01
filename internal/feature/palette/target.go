package palette

import "xggit/internal/feature"

// FormAccess checks a registered definition against the draft's actual
// target. The application resolves live owners and supplies command reasons.
type FormAccess[A any] struct {
	Known, PageForm, Foreground bool
	Restarting                  func() bool
	Decode                      func() (A, error)
	NeedsPage                   func(A) bool
	Page                        func(A) (instance uint64, reason func() string, err error)
	Repository                  func(A) (string, error)
	Current                     func(draft bool) string
}

func (v FormAccess[A]) Disabled(p State, tr func(string) string) string {
	if !v.Known {
		return tr("所选命令已不可用")
	}
	draft := !v.PageForm
	named := p.Value("page") != "" || draft && p.Value("repository") != ""
	if !v.Foreground && named && !v.Restarting() {
		args, err := v.Decode()
		if err != nil {
			return tr(err.Error())
		}
		if v.NeedsPage(args) {
			instance, reason, err := v.Page(args)
			if err != nil {
				return tr(err.Error())
			}
			if !p.MatchesPage(instance) {
				return tr("原页面已关闭或重建，请重新选择命令目标")
			}
			return reason()
		}
		if draft {
			reason, err := v.Repository(args)
			if err != nil {
				return tr(err.Error())
			}
			return reason
		}
	}
	return v.Current(draft)
}

// Owners is borrowed for one menu call. Explicit pages are resolved before
// repository aliases. Preference changes require an unambiguous repository.
type Owners[O comparable] struct {
	Count   int
	At      func(int) O
	Matches func(O, string) bool
}

func (h Owners[O]) Context(p State, policy feature.TargetPolicy, page func(repo, id string) O) O {
	var zero O
	input := feature.TargetValues(p.Value)
	if !policy.TracksRepository(input) {
		return zero
	}
	repo := input.Repository
	if input.Page != "" && policy.TracksAddress(input) {
		return page(repo, input.Page)
	}
	if policy.UsesPage(input) {
		return zero
	}
	for i := range h.Count {
		if s := h.At(i); h.Matches(s, repo) {
			return s
		}
	}
	return zero
}
func (h Owners[O]) Preference(p State, preferPage bool, current, page func() O) O {
	if preferPage {
		return page()
	}
	key := p.Value("repository")
	if key == "" {
		return current()
	}
	var owner, zero O
	found := false
	for i := range h.Count {
		s := h.At(i)
		if h.Matches(s, key) {
			if found {
				return zero
			}
			owner, found = s, true
		}
	}
	return owner
}
