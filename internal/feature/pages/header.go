package pages

import (
	"encoding/json"
	"fmt"
	"path"
	"strings"

	"xggit/internal/cmdexec"
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/pageview"
	"xggit/internal/pathlabel"
)

type HeaderInput struct {
	cmdexec.Empty
	ProjectionToken string `json:"projectionToken,omitempty"`
	Mode            string `json:"mode,omitempty"`
	Repository      string `json:"repository,omitempty"`
	Page            string `json:"page,omitempty"`
	Target          string `json:"target,omitempty"`
	Revision        string `json:"revision,omitempty"`
}

// The original query path and tip survive a rename in an older commit.
func (p State) TabFile(original func() (path, revision string)) (string, string) {
	if p.Kind().Traits().ByPath {
		path, key := original()
		if path == "" {
			path = p.CurrentPath()
		}
		return path, key
	}
	if p.Kind() == pagekind.Compare && (p.Comparison().Old == "" || p.Comparison().Old == p.Comparison().New) {
		return p.CurrentPath(), p.Comparison().New
	}
	return "", ""
}

// Preserve the first distinguishing directory and the actual basename.
func shortPathHint(hint string) string {
	dir, rest, ok := strings.Cut(hint, "/")
	if ok && strings.Contains(rest, "/") {
		return dir + "/…/" + path.Base(hint)
	}
	return hint
}

type HeaderTab struct {
	ID, Title, Notice, Name, Revision, Scope string
	Kind                                     pagekind.Kind
	Incarnation                              uint64
	Index                                    int
	Top                                      bool
}

// Buttons resolves the registered command's scope and style in the host.
// Bind only records arguments on the frame. Neither submits a command.
type Buttons func(label, icon, id string, args HeaderInput, disabled bool) pageview.Control
type TabFormat struct {
	Short, ScopeLabel func(string) string
	Compared          func(index int) (gitread.Comparison, bool)
	CloseReason       func(index, count int, mode string) string
}

func (v TabFormat) Tabs(items []HeaderTab, control Buttons, bind func(key, id string, data json.RawMessage)) []pageview.Tab {
	tabs := make([]pageview.Tab, 0, len(items))
	counts := map[string]int{}
	type fileKey struct {
		kind pagekind.Kind
		path string
	}
	files := map[fileKey]int{}
	paths := map[pagekind.Kind][]string{}
	for _, tab := range items {
		if name := tab.Name; name != "" {
			key := fileKey{tab.Kind, name}
			if files[key] == 0 {
				paths[tab.Kind] = append(paths[tab.Kind], name)
			}
			files[key]++
		}
		if tab.Kind == pagekind.Working {
			counts[tab.Title]++
		}
	}
	hints := map[pagekind.Kind]map[string]string{}
	for kind, names := range paths {
		hints[kind] = pathlabel.Hints(names)
	}
	occurrence := map[string]int{}
	for index, tab := range items {
		key := "activate:" + tab.ID
		bind(key, "page.activate", cmdexec.EncodeArgs(HeaderInput{Page: tab.ID}))
		item := pageview.Tab{Incarnation: tab.Incarnation, ID: tab.ID, Title: tab.Title, Notice: tab.Notice, ActivateKey: key}
		if name, revision := tab.Name, tab.Revision; name != "" {
			item.Tooltip = name
			if revision != "" {
				item.Tooltip += " @ " + revision
			}
			if hint := hints[tab.Kind][name]; hint != "" {
				if prefix, _, ok := strings.Cut(item.Title, " · "); ok {
					item.Title = prefix + " · " + shortPathHint(hint)
				}
			}
			if files[fileKey{tab.Kind, name}] > 1 && revision != "" {
				item.Title += " @ " + v.Short(revision)
			}
		} else if tab.Kind == pagekind.Compare {
			if pair, paired := v.Compared(index); paired {
				item.Tooltip = pair.Old + " → " + pair.New
			}
		}
		if tab.Kind == pagekind.Working && counts[item.Title] > 1 {
			item.Title += " · " + v.ScopeLabel(tab.Scope)
		}
		occurrence[item.Title]++
		if n := occurrence[item.Title]; n > 1 {
			item.Title += fmt.Sprintf(" (%d)", n)
		}
		for i, entry := range [...]struct{ label, mode string }{
			{"关闭其他标签", "others"}, {"关闭右侧所有标签", "right"}, {"关闭左侧所有标签", "left"},
		} {
			item.CloseMenu[i] = control(entry.label, "", "page.close", HeaderInput{Page: tab.ID, Mode: entry.mode}, v.CloseReason(tab.Index, len(items), entry.mode) != "")
		}
		if tab.Top {
			item.TopKey = "top:" + tab.ID
			bind(item.TopKey, "page.top", cmdexec.EncodeArgs(HeaderInput{Page: tab.ID}))
		}
		tabs = append(tabs, item)
	}

	return tabs
}
func HeaderNavigation(v pageview.HeaderValues, index int, back, forward, busy bool, tr func(string) string, control Buttons) pageview.HeaderValues {
	v.Back = control("后退", "back", "navigation.back", HeaderInput{}, !back)
	v.Back.Tooltip = tr("后退：页面与提交")
	v.Forward = control("前进", "forward", "navigation.forward", HeaderInput{}, !forward)
	v.Forward.Tooltip = tr("前进：页面与提交")
	v.Close = control("关闭当前页面", "close", "page.close", HeaderInput{Page: v.ActiveID}, index <= 0)
	v.Task = control("刷新", "refresh", "page.refresh", HeaderInput{}, busy)
	return v
}
func (args HeaderInput) Addressed(parameters []feature.Parameter, repository, page string) HeaderInput {
	hasRepository, hasPage := feature.AddressFields(parameters)
	if hasRepository && args.Repository == "" {
		args.Repository = repository
	}
	if hasPage && args.Page == "" {
		args.Page = page
	}
	return args
}

// TabIdentity is the tab's part of the original header token. Keep
// non-file tabs short and preserve the legacy field order and types.
func (s State) TabIdentity(instance uint64, name, revision string) []any {
	n := 7
	if name != "" {
		n += 2
	}
	fields := make([]any, n)
	fields[0], fields[1], fields[2] = s.ID(), instance, s.Title()
	fields[3], fields[4] = s.Scope(), s.Notice()
	comparison := s.Comparison()
	fields[5], fields[6] = comparison.Old, comparison.New
	if name != "" {
		fields[7], fields[8] = name, revision
	}
	return fields
}
