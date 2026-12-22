package app

import (
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"xggit/internal/gitread"
	"xggit/internal/historyrow"
)

var appIcons = map[string]*ui.SVG{}

func init() {
	paths := map[string]string{
		"bell":              `<path d="M18 8a6 6 0 0 0-12 0c0 7-3 7-3 9h18c0-2-3-2-3-9M10 21h4"/>`,
		"activity":          `<ellipse cx="12" cy="12" rx="10" ry="4" transform="rotate(-35 12 12)"/><circle cx="12" cy="12" r="2"/><circle cx="4" cy="17" r="1.5" fill="currentColor"/>`,
		"check":             `<path d="m5 12 4 4L19 6"/>`,
		"update":            `<circle cx="12" cy="12" r="9"/><path d="M12 17V7m-4 4 4-4 4 4"/>`,
		"update-arrow":      `<path d="M12 20V4m-6 6 6-6 6 6"/>`,
		"blame":             `<path d="M5 9a7 7 0 0 1 14 0v5M8 10a4 4 0 0 1 8 0v7M11 11a1 1 0 0 1 2 0v6m-8-4v4m3-4v5m3 2v-3m5 3v-1m3-3v2"/>`,
		"compare":           `<path d="M7 3v18m-3-3 3 3 3-3M17 21V3m-3 3 3-3 3 3"/>`,
		"discussion":        `<path d="M21 11.5a8.4 8.4 0 0 1-.9 3.8 8.5 8.5 0 0 1-7.6 4.7 8.4 8.4 0 0 1-3.8-.9L3 21l1.9-5.7a8.4 8.4 0 0 1-.9-3.8 8.5 8.5 0 0 1 4.7-7.6 8.4 8.4 0 0 1 3.8-.9h.5a8.5 8.5 0 0 1 8 8v.5z"/>`,
		"more":              `<circle cx="5" cy="12" r="1.5" fill="currentColor" stroke="none"/><circle cx="12" cy="12" r="1.5" fill="currentColor" stroke="none"/><circle cx="19" cy="12" r="1.5" fill="currentColor" stroke="none"/>`,
		"disclosure-open":   `<path d="m6 9 6 6 6-6z" fill="currentColor" stroke="none"/>`,
		"disclosure-closed": `<path d="m9 6 6 6-6 6z" fill="currentColor" stroke="none"/>`,
		"export":            `<path d="M12 3v12m-5-5 5 5 5-5M4 16v5h16v-5"/>`,
		"new-tab":           `<rect x="3" y="7" width="14" height="14" rx="1"/><path d="M8 7V3h13v13h-4M11 11v6m-3-3h6"/>`,
		"sort":              `<path d="M3 5h12M3 11h9M3 17h6M18 8v13m-3-3 3 3 3-3"/>`,
		"clock":             `<circle cx="12" cy="12" r="9"/><path d="M12 6v6l4 2"/>`,
		"regex":             `<circle cx="5" cy="18" r="1.5" fill="currentColor"/><path d="M15 3v12M10 6l10 6M20 6l-10 6"/>`,
		"search":            `<circle cx="10" cy="10" r="7"/><path d="m15 15 6 6"/>`,
		"refresh":           `<path d="M20 8a8 8 0 1 0 0 8M20 3v5h-5"/>`,
		"close":             `<path d="m6 6 12 12M6 18 18 6"/>`,
		"eye":               `<path d="M5.3 12.75Q12 4.2 18.7 12.75"/><circle cx="12" cy="14.25" r="1.5" fill="currentColor" stroke="none"/>`,
		"eye-off":           `<path d="M5.3 12.75Q6.8 10.8 8.4 9.81M11 8.58Q15 7.88 18.7 12.75M6.4 5.33l11.5 13.8"/>`,
		"stop":              `<rect x="6" y="6" width="12" height="12" rx="2"/>`,
		"plus":              `<path d="M12 4v16M4 12h16"/>`,
		"minus":             `<path d="M4 12h16"/>`,
		"back":              `<path d="m14 5-7 7 7 7"/>`,
		"forward":           `<path d="m10 5 7 7-7 7"/>`,
		"up":                `<path d="m5 14 7-7 7 7"/>`,
		"down":              `<path d="m5 10 7 7 7-7"/>`,
		"expand":            `<path d="M4 9V4h5m6 0h5v5M4 15v5h5m6 0h5v-5"/>`,
		"diff-single":       `<rect x="4" y="3" width="16" height="18" rx="2"/><path d="M7 8h10M7 12h10M7 16h10"/>`,
		"diff-double":       `<rect x="3" y="3" width="18" height="18" rx="2"/><path d="M12 3v18M6 8h3M15 8h3M6 12h3M15 12h3M6 16h3M15 16h3"/>`,
		"diff-full":         `<path d="M5 3h10l4 4v14H5zM14 3v5h5M8 11h8M8 15h8M8 18h8"/>`,
		"diff-all-above":    `<path d="M5 3h14M7 14l5-5 5 5M7 20l5-5 5 5"/>`,
		"diff-all-below":    `<path d="M5 21h14M7 10l5 5 5-5M7 4l5 5 5-5"/>`,
		"diff-gap":          `<path d="M12 5v14m-4-10 4-4 4 4m-8 6 4 4 4-4"/>`,
		"diff-collapse":     `<path d="M4 8h16M4 16h16M8 2l4 4 4-4M8 22l4-4 4 4"/>`,
		"restore-detail":    `<rect x="3" y="3" width="18" height="18" rx="1"/><path d="M3 11h18M12 6v2m-2-1 2 2 2-2"/>`,
		"toc":               `<path d="M9 5h12M9 12h12M9 19h12M3 5h1M3 12h1M3 19h1"/>`,
		"collapse":          `<path d="M9 4v5H4m11-5v5h5M4 15h5v5m6 0v-5h5"/>`,
		"panel":             `<rect x="3" y="4" width="18" height="16" rx="1"/><path d="M9 4v16"/>`,
		"settings":          `<path d="M4 7h16M4 17h16"/><circle cx="9" cy="7" r="3"/><circle cx="15" cy="17" r="3"/>`,
		"terminal":          `<rect x="3" y="4" width="18" height="16" rx="2"/><path d="m7 9 3 3-3 3m6 0h4"/>`,
		"gear":              `<circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.7 1.7 0 0 0 .3 1.8l.1.1a2 2 0 1 1-2.8 2.8l-.1-.1a1.7 1.7 0 0 0-2.9 1.2v.2a2 2 0 1 1-4 0v-.1a1.7 1.7 0 0 0-2.9-1.2l-.1.1a2 2 0 1 1-2.8-2.8l.1-.1a1.7 1.7 0 0 0-1.2-2.9H3a2 2 0 1 1 0-4h.1a1.7 1.7 0 0 0 1.2-2.9l-.1-.1A2 2 0 1 1 7 4.2l.1.1a1.7 1.7 0 0 0 2.9-1.2V3a2 2 0 1 1 4 0v.1a1.7 1.7 0 0 0 2.9 1.2l.1-.1a2 2 0 1 1 2.8 2.8l-.1.1a1.7 1.7 0 0 0 1.2 2.9h.2a2 2 0 1 1 0 4h-.1a1.7 1.7 0 0 0-1.5 1Z"/>`,
		"info":              `<circle cx="12" cy="12" r="9"/><path d="M12 11v6m0-10v1"/>`,
		"folder":            `<path d="M3 7h7l2 2h9v11H3z"/><path d="M3 7V4h7l2 3"/>`,
		"file":              `<path d="M6 3h8l4 4v14H6zM14 3v5h4"/>`,
		"run":               `<path d="m8 5 11 7-11 7Z"/>`,
		"code":              `<path d="m8 7-5 5 5 5m8-10 5 5-5 5m-3-13-2 20"/>`,
		"image":             `<rect x="3" y="3" width="18" height="18" rx="2"/><circle cx="8" cy="8" r="2"/><path d="m3 17 5-5 4 4 4-6 5 7"/>`,
		"branch":            `<circle cx="6" cy="5" r="2"/><circle cx="6" cy="19" r="2"/><circle cx="18" cy="5" r="2"/><path d="M6 7v10m12-10c0 7-12 3-12 10"/>`,
		"remote":            `<circle cx="12" cy="12" r="9"/><path d="M3 12h18M12 3c6 5 6 13 0 18-6-5-6-13 0-18"/>`,
		"tag":               `<path d="M3 3h8l10 10-8 8L3 11z"/><circle cx="7.5" cy="7.5" r="1"/>`,
		"commit":            `<circle cx="12" cy="12" r="4"/><path d="M2 12h6m8 0h6"/>`,
		"worktree":          `<rect x="3" y="3" width="7" height="7"/><rect x="14" y="14" width="7" height="7"/><path d="M7 10v8h7m3-4V6h-7"/>`,
		"working":           `<path d="M5 3h10l4 4v14H5zM14 3v5h5m-11 8h8m-4-4v8"/>`,
		"stash":             `<path d="M3 5h18v5H3zm2 5v11h14V10m-10 5h6"/>`,
		"recent":            `<circle cx="12" cy="12" r="9"/><path d="M12 6v6l4 2"/>`,
		"trash":             `<path d="M3 6h18M9 6V3h6v3M5 6l1 15h12l1-15M10 10v7m4-7v7"/>`,
		"star":              `<path d="m12 2 3 6 7 1-5 5 1 7-6-3-6 3 1-7-5-5 7-1z"/>`,
		"current":           `<circle cx="12" cy="12" r="7"/><circle cx="12" cy="12" r="2" fill="currentColor"/><path d="M12 2v3m0 14v3M2 12h3m14 0h3"/>`,
		"copy":              `<rect x="8" y="8" width="12" height="13" rx="1"/><path d="M16 8V3H3v13h5"/>`,
		"detail":            `<rect x="3" y="4" width="18" height="16" rx="2"/><path d="M3 13h18"/>`,
		"hash":              `<path d="m9 3-2 18m10-18-2 18M3 8h18M2 16h18"/>`,
	}
	for name, path := range paths {
		appIcons[name] = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round">` + path + `</svg>`))
	}
}

func fileIconName(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".svg":
		return "image"
	case ".go", ".c", ".h", ".cpp", ".rs", ".py", ".js", ".ts", ".tsx", ".java", ".sh", ".json", ".toml", ".yaml", ".yml":
		return "code"
	default:
		return "file"
	}
}
func sidebarIcon(r sideRow) string {
	if r.Folder {
		return "folder"
	}
	if !r.Header {
		if r.Kind == "submodule" {
			return "worktree"
		}
		return r.Kind
	}
	switch {
	case r.Target == "BRANCHES":
		return "branch"
	case strings.HasPrefix(r.Target, "REMOTE"):
		return "remote"
	case r.Target == "TAGS":
		return "tag"
	case r.Target == "WORKTREES":
		return "worktree"
	case r.Target == "收藏":
		return "star"
	case r.Target == "最近":
		return "recent"
	case r.Target == "STASHES":
		return "stash"
	default:
		return "folder"
	}
}
func sideDisplayLabel(r sideRow, locale ...string) string {
	label := r.Label
	if r.Header || r.Folder {
		label = strings.TrimPrefix(strings.TrimPrefix(label, "▾ "), "▸ ")
		label = sideGroupLabel(label)
		if r.Header {
			t := localeText(locale)
			for _, key := range []string{"子模块 · 工作区 HEAD", "工作区", "本地分支", "远程 / ", "标签", "暂存栈", "收藏", "最近"} {
				if strings.HasPrefix(label, key) {
					return t(key) + strings.TrimPrefix(label, key)
				}
			}
		}
		return label
	}
	for _, prefix := range []string{"✓ ", "隐藏 · ", "HEAD · ", "★ "} {
		label = strings.TrimPrefix(label, prefix)
	}
	if r.Kind == "working" {
		return localeText(locale)(label)
	}
	return label
}
func hashLength(n int) int {
	if n == 0 {
		return 9
	}
	return max(7, min(64, n))
}
func (a *App) short(id string) string { return id[:min(len(id), hashLength(a.prefs.HashLength))] }
func hasHistory(p *page) bool         { return p.kind == "history" || p.kind == "file" || p.kind == "revision" }
func historyTextFormat(locale ...string) historyrow.Format {
	t := localeText(locale)
	return historyrow.Format{English: len(locale) > 0 && language(locale[0]) == "en", Missing: t("未记录"), Author: t("作者："), Committer: t("\n提交者："), AuthorTime: t("作者时间："), CommitTime: t("\n提交时间："), OrderHint: t("\n历史保留父子顺序，不保证作者日期递减")}
}
func relativeTime(stamp int64, now time.Time, locale ...string) string {
	return historyTextFormat(locale...).RelativeTime(stamp, now)
}
func personTooltip(co gitread.Commit, locale ...string) string {
	return historyTextFormat(locale...).Person(co)
}
func dateTooltip(co gitread.Commit, now time.Time, locale ...string) string {
	return historyTextFormat(locale...).Date(co, now)
}

// Keep state independent from the range check and outside the label columns.
func sidebarContextMarker(s *session, r sideRow) string {
	if r.Kind == "worktree" && r.Path != "" && s.repo.Path != "" && filepath.Clean(r.Path) == filepath.Clean(s.repo.Path) {
		return "当前"
	}
	if r.Kind == "branch" && s.repo.Branch != "" && r.Target == "refs/heads/"+s.repo.Branch {
		return "HEAD"
	}
	return ""
}

// Preserve a distinguishing suffix using native flex shrink/ellipsis, so fitting
// names remain intact and no approximate pixel measurement is required.
func branchNameParts(label string) (string, string) {
	if len(label) <= 18 || utf8.RuneCountInString(label) <= 18 {
		return label, ""
	}
	// The previous rune split normalized malformed bytes in long labels.
	if !utf8.ValidString(label) {
		label = string([]rune(label))
	}
	cells, start := 0, len(label)
	for start > 0 {
		r, width := utf8.DecodeLastRuneInString(label[:start])
		cost := 1
		if r > 255 {
			cost = 2
		}
		if cells+cost > 14 {
			break
		}
		cells += cost
		start -= width
	}
	return label[:start], label[start:]
}

func branchPrefixRunes(a, b string, limit int) int {
	count := 0
	for _, r := range a {
		if count == limit || b == "" {
			break
		}
		next, width := utf8.DecodeRuneInString(b)
		if r != next {
			break
		}
		b = b[width:]
		count++
	}
	return count
}

// Compute display anchors once per set of filtered rows. Equal suffixes can
// consume most of a narrow sidebar, hiding the only meaningful difference.
func branchLabelFocus(rows []sideRow, filter string) map[int]int {
	type group struct{ kind, parent, tail string }
	type prefix struct {
		first  string
		common int
		count  int
	}
	groups := make(map[group]prefix)
	result := map[int]int{}
	needle := strings.ToLower(strings.TrimSpace(filter))
	groupFor := func(row sideRow) group {
		_, tail := branchNameParts(row.Label)
		return group{row.Kind, filepath.Dir(row.Target), tail}
	}
	for i, row := range rows {
		if !isReference(row) || row.Folder || row.Header {
			continue
		}
		if needle != "" {
			lower := strings.ToLower(row.Label)
			if at := strings.Index(lower, needle); at >= 0 {
				result[i] = utf8.RuneCountInString(lower[:at]) + 1
				continue
			}
		}
		if len(row.Label) <= 18 {
			continue
		}
		g := groupFor(row)
		if g.tail == "" {
			continue
		}
		p := groups[g]
		if p.count == 0 {
			p.first = row.Label
			p.common = utf8.RuneCountInString(row.Label)
		} else {
			p.common = branchPrefixRunes(p.first, row.Label, p.common)
		}
		p.count++
		groups[g] = p
	}
	if len(groups) != 0 {
		for i, row := range rows {
			if !isReference(row) || row.Folder || row.Header || result[i] > 0 || len(row.Label) <= 18 {
				continue
			}
			p := groups[groupFor(row)]
			if p.count > 1 && p.common < utf8.RuneCountInString(row.Label) {
				result[i] = p.common + 1
			}
		}
	}
	return result
}
