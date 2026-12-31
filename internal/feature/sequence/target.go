package sequence

import (
	"encoding/json"
	"fmt"
	"xggit/internal/feature"
)

// Owners bridges the invocation's captured handles to the live workspace.
// Handles are opaque identities. Only the host can inspect live objects.
type Owners[R, P comparable, C any] struct {
	Owner             R
	Page              P
	Sources           map[R]C
	Pages             map[P]uint64
	Original          func(C) P
	RepositoryMatches func(R, string) bool
	PageMatches       func(R, P, string) bool
	Available         func(R, C) bool
	Present           func(R, P, uint64) bool
	RepositoryKey     func(R) string
	PageKey           func(P) string
	Current           func(R, P) (bool, bool)
}
type Scope struct {
	Repository, Inverse bool
	Parameters          []feature.Parameter
	NeedsPage           func(panel, scope, kind string) bool
}

func (s Scope) pageScoped(values map[string]json.RawMessage) (bool, error) {
	var target struct {
		Panel string `json:"panel"`
		Scope string `json:"scope"`
		Kind  string `json:"kind"`
	}
	raw, err := json.Marshal(values)
	if err != nil {
		return false, err
	}
	if err := json.Unmarshal(raw, &target); err != nil {
		return false, err
	}
	return s.NeedsPage(target.Panel, target.Scope, target.Kind), nil
}

// Resolve fills only the declared ownership parameters. An implicit owner
// must still be current unless an inverse owns only its repository.
func (o Owners[R, P, C]) Resolve(s Scope, values map[string]json.RawMessage) (R, P, error) {
	var noOwner R
	var noPage P
	scoped, err := s.pageScoped(values)
	if err != nil {
		return noOwner, noPage, err
	}
	if !s.Repository && !scoped {
		return noOwner, noPage, nil
	}
	owner, p := o.Owner, o.Page
	text := func(k string) string { var s string; _ = json.Unmarshal(values[k], &s); return s }
	repository, pageID := text("repository"), text("page")
	if values["repository"] != nil && repository == "" || values["page"] != nil && pageID == "" {
		return noOwner, noPage, fmt.Errorf("组合显式目标不能为空")
	}
	if repository != "" || pageID != "" {
		owner, p = noOwner, noPage
		matches := 0
		for candidate, source := range o.Sources {
			if repository != "" && !o.RepositoryMatches(candidate, repository) {
				continue
			}
			if pageID == "" {
				owner, p = candidate, o.Original(source)
				if candidate == o.Owner {
					p = o.Page
				}
				matches++
				continue
			}
			for q := range o.Pages {
				if o.PageMatches(candidate, q, pageID) {
					owner, p = candidate, q
					matches++
				}
			}
		}
		if matches > 1 {
			return noOwner, noPage, fmt.Errorf("组合目标不唯一，请指定页面")
		}
	}
	if owner == noOwner || p == noPage {
		return noOwner, noPage, fmt.Errorf("组合的仓库或页面上下文不可用")
	}
	source, ok := o.Sources[owner]
	if !ok || !o.Available(owner, source) || !o.Present(owner, p, o.Pages[p]) {
		return noOwner, noPage, fmt.Errorf("组合的仓库或页面上下文已变化")
	}
	repoField, pageField := feature.AddressFields(s.Parameters)
	if repoField && repository == "" {
		values["repository"], _ = JSON(o.RepositoryKey(owner))
	}
	if pageField && pageID == "" {
		values["page"], _ = JSON(o.PageKey(p))
	}
	if !repoField || scoped && !pageField {
		sameOwner, samePage := o.Current(owner, p)
		if !sameOwner || !samePage && !(s.Inverse && !scoped) {
			return noOwner, noPage, fmt.Errorf("组合的当前页面已切换，请显式指定目标")
		}
	}
	return owner, p, nil
}

func CheckGroup[R comparable](group, owner R, values map[string]json.RawMessage, check func(map[string]json.RawMessage) error) error {
	var none R
	if group == none {
		return nil
	}
	if check != nil {
		if err := check(values); err != nil {
			return err
		}
	}
	if owner != none && owner != group {
		return fmt.Errorf("可逆组合只能操作同一仓库")
	}
	return nil
}
