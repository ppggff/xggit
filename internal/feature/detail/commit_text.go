package detail

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"xggit/internal/detailview"
	"xggit/internal/gitread"
	"xggit/internal/searchterm"
	"xggit/internal/viewui"
	"xggit/internal/workspacesnapshot"

	"github.com/egoist/mygo/ui"
)

// CommitText belongs to one details frame. Resolve the current search once
// across the two sides of a comparison, only if visible text needs it.
type CommitText struct {
	Source                        func() (gitread.Query, workspacesnapshot.AppListFind)
	Text                          func(string) string
	Font                          string
	Size                          float32
	Background, Foreground, Muted ui.Color
	field                         string
	locate, filter                *regexp.Regexp
}

func (m *CommitText) matchers() (string, *regexp.Regexp, *regexp.Regexp) {
	if m.Source == nil {
		return m.field, m.locate, m.filter
	}
	query, find := m.Source()
	m.Source = nil
	var locate, filter *regexp.Regexp
	if find.Enabled {
		locate = searchterm.Matcher(strings.TrimSpace(find.Query), false)
	}
	filter = searchterm.Matcher(query.Text, query.Regexp)
	if query.Kind == gitread.ExpressionKind {
		filter = searchterm.Highlights(query.Terms())["subject"]
		query.Kind = "提交信息"
	}
	if find.Enabled && (find.Pinned != "" || find.Kind != "" || find.Regexp) {
		locate = searchterm.Highlights(searchterm.Of(find))["subject"]
	}
	m.field, m.locate, m.filter = query.Kind, locate, filter
	return m.field, locate, filter
}

// BodyMatches reports a match that the one-line subject does not show.
func (m *CommitText) BodyMatches(commit gitread.Commit) bool {
	_, body, ok := strings.Cut(commit.Message, "\n")
	if !ok {
		return false
	}
	field, locate, filter := m.matchers()
	if locate != nil && locate.MatchString(body) {
		return true
	}
	return filter != nil && field == "提交信息" && filter.MatchString(body)
}

func (m *CommitText) Info(commit gitread.Commit, id string) detailview.CommitInfo {
	font, size := m.Font, m.Size
	if commit.OID == "" {
		return detailview.CommitInfo{Font: font, FontSize: size, OID: []ui.Span{{Text: id}}}
	}
	background, foreground := m.Background, m.Foreground
	field, locate, filter := m.matchers()
	spans := func(text string, applied bool) []ui.Span {
		var ranges []viewui.TextRange
		for _, matcher := range []*regexp.Regexp{locate, filter} {
			if matcher == nil || matcher == filter && !applied {
				continue
			}
			for _, match := range matcher.FindAllStringIndex(text, -1) {
				if match[0] != match[1] {
					ranges = append(ranges, viewui.TextRange{Start: match[0], End: match[1]})
				}
			}
		}
		slices.SortFunc(ranges, func(a, b viewui.TextRange) int { return a.Start - b.Start })
		merged := ranges[:0]
		for _, match := range ranges {
			if last := len(merged) - 1; last >= 0 && match.Start < merged[last].End {
				merged[last].End = max(merged[last].End, match.End)
			} else {
				merged = append(merged, match)
			}
		}
		return viewui.HighlightedSpans(text, merged, background, foreground)
	}
	identity := func(label, name, email string, unix int64, filtered bool) []ui.Span {
		text := fmt.Sprintf("%s <%s>", name, email)
		values := []ui.Span{{Text: m.Text(label) + "  ", Color: m.Muted}}
		values = append(values, spans(text, filtered)...)
		values = append(values, ui.Span{Text: "  ·  ", Color: m.Muted})
		return append(values, spans(time.Unix(unix, 0).Format(time.RFC3339), field == "提交")...)
	}
	combined := field == "提交"
	metadata := commit.Identity()
	line := func(role, name, email string, unix int64, filtered bool) detailview.IdentityLine {
		stamp := time.Unix(unix, 0)
		date := spans(stamp.Format("2006-01-02 15:04"), combined)
		// Show the seconds and zone only when the search matches there.
		if full := spans(stamp.Format(time.RFC3339), combined); len(date) == 1 && len(full) > 1 {
			date = full
		}
		text := strings.TrimSpace(fmt.Sprintf("%s <%s>", name, email))
		plain, address := viewui.SplitSpans(spans(text, filtered), len(text)-len(email)-2)
		for i := range plain {
			plain[i].Weight = 600
		}
		for i := range address {
			address[i].Size = 11
			if address[i].Background.A == 0 {
				address[i].Color = m.Muted
			}
		}
		return detailview.IdentityLine{Role: m.Text(role), Name: name, Email: email, Full: text + " · " + stamp.Format(time.RFC3339), Text: append(plain, address...), Date: date}
	}
	compact := [2]detailview.IdentityLine{
		line("作者", commit.Author, metadata.Email, commit.Time, combined || field == "作者"),
		line("提交者", metadata.Committer, metadata.CommitterEmail, metadata.CommitTime, combined || field == "提交者"),
	}
	message := spans(commit.Message, combined || field == "提交信息")
	subject, body := viewui.SplitSpans(message, len(strings.SplitN(commit.Message, "\n", 2)[0]))
	for i := range subject {
		subject[i].Weight = 600
	}
	return detailview.CommitInfo{
		Compact: compact, Combined: commit.Author == metadata.Committer && metadata.Email == metadata.CommitterEmail && commit.Time == metadata.CommitTime,
		Font: font, FontSize: size,
		OID:       spans(commit.OID, combined),
		Author:    identity("作者", commit.Author, metadata.Email, commit.Time, combined || field == "作者"),
		Committer: identity("提交者", metadata.Committer, metadata.CommitterEmail, metadata.CommitTime, combined || field == "提交者"),
		Message:   append(subject, body...),
	}
}
