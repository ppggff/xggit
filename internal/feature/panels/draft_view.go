package panels

import (
	"slices"
	"strings"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/connectionform"
	"xggit/internal/feature"
)

type DraftForm struct {
	Target string   `json:"target"`
	Token  string   `json:"token"`
	Key    string   `json:"key"`
	Fields []string `json:"fields"`
}

func draftForm(run, panel, target string, value any, fields []string) DraftForm {
	return DraftForm{target, feature.DraftToken(run, panel, target, value), cmdkernel.Key(value), slices.Clone(fields)}
}

// Reader supplies only the owning values for draft projection. Resolve one
// at a time so a single token check need not read the other forms.
type DraftReader[SSH, Entry any] interface {
	Run() string
	Theme() (target, token, key string)
	Local() string
	SSH() SSH
	Entry(string) (string, Entry)
	Profile(kind, id string) connectionform.Draft
}
type DraftSources[SSH, Entry any] struct {
	DraftReader[SSH, Entry]
	ThemeFields, EntryFields, ProfileFields []string
}

func (s DraftSources[S, E]) Read(panel, target string) DraftForm {
	switch panel {
	case "theme":
		target, token, key := s.Theme()
		return DraftForm{target, token, key, slices.Clone(s.ThemeFields)}
	case "repository":
		return draftForm(s.Run(), panel, "local", s.Local(), LocalFields())
	case "ssh":
		return draftForm(s.Run(), panel, "ssh", s.SSH(), SSHFields())
	case "catalog":
		key, d := s.Entry(target)
		return draftForm(s.Run(), panel, key, d, s.EntryFields)
	case "profile":
		kind, id, _ := strings.Cut(target, "/")
		return draftForm(s.Run(), panel, target, s.Profile(kind, id), s.ProfileFields)
	}
	return DraftForm{}
}
func (s DraftSources[S, E]) All(selected, profile string) map[string]DraftForm {
	return map[string]DraftForm{
		"theme": s.Read("theme", ""), "repository": s.Read("repository", ""), "ssh": s.Read("ssh", ""),
		"catalog": s.Read("catalog", selected), "profile": s.Read("profile", profile),
	}
}

// DraftEdit is prepared after field and token validation. The command
// coordinator binds the replacement to the corresponding live owner.
type DraftEdit[S any] struct {
	Local         bool
	Path          string
	Form          S
	Before, After cmdkernel.Target
	Modified      bool
}

func PrepareDraft[S interface {
	With([]cmdexec.FormField) (S, error)
}](args DraftRequest, path string, empty bool, form S, visible func(S) bool) (DraftEdit[S], error) {
	v := DraftEdit[S]{Local: args.Target == "local"}
	var before, after *feature.PanelSummary
	if v.Local {
		v.Path = args.Fields[0].Value
		before = DraftFact("repository", args.Target, path, empty)
		after = DraftFact("repository", args.Target, v.Path, empty)
	} else {
		next, err := form.With(args.Fields)
		if err != nil {
			return v, err
		}
		v.Form = next
		open := visible(next)
		before = DraftFact("ssh", args.Target, form, open)
		after = DraftFact("ssh", args.Target, next, open)
	}
	v.Modified = before.Key != after.Key
	feature.PanelFact.Set(&v.Before, before)
	feature.PanelFact.Set(&v.After, after)
	return v, nil
}
