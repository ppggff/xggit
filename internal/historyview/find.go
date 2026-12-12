package historyview

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"xggit/internal/viewui"
)

// FindMatcher is an immutable literal matcher shared by hit counting and row decoration.
type FindMatcher struct {
	query, lowerASCII string
	literalOnly       bool
	pattern           *regexp.Regexp
}

func NewFindMatcher(query string) FindMatcher {
	if query == "" {
		return FindMatcher{}
	}
	pattern, _ := regexp.Compile("(?i)" + regexp.QuoteMeta(query))
	matcher := FindMatcher{query: query, pattern: pattern, literalOnly: true}
	if utf8.RuneCountInString(query) == len(query) {
		matcher.lowerASCII = strings.ToLower(query)
	}
	for _, r := range query {
		if r == utf8.RuneError || unicode.SimpleFold(r) != r {
			matcher.literalOnly = false
			break
		}
	}
	return matcher
}

func (f FindMatcher) matches(text string) bool {
	if strings.Contains(text, f.query) {
		return true
	}
	if f.literalOnly {
		return false
	}
	if f.lowerASCII != "" && utf8.RuneCountInString(text) == len(text) {
		return strings.Contains(strings.ToLower(text), f.lowerASCII)
	}
	return f.pattern.MatchString(text)
}

func (f FindMatcher) Matches(message, author, committer, oid string) bool {
	return f.pattern != nil && (f.matches(message) || f.matches(author) || f.matches(committer) || f.matches(oid))
}

func (f FindMatcher) ranges(text string) []TextRange {
	var ranges []TextRange
	for _, match := range f.pattern.FindAllStringIndex(text, -1) {
		ranges = append(ranges, TextRange{Start: match[0], End: match[1]})
	}
	return ranges
}

func (f FindMatcher) decorate(row Row) Row {
	row.SubjectMatches, row.AuthorMatches, row.HashMatches = nil, nil, nil
	row.FindPreview, row.FindPreviewMatches = "", nil
	if f.pattern == nil {
		return row
	}
	row.SubjectMatches = f.ranges(row.Subject)
	row.AuthorMatches = f.ranges(row.Author)
	row.HashMatches = f.ranges(row.OID)
	if len(row.SubjectMatches) > 0 && utf8.RuneCountInString(row.Subject[:row.SubjectMatches[0].Start]) <= 28 {
		return row
	}
	for _, field := range []string{row.Subject, row.MessageTooltip, row.Author, row.Committer, row.OID} {
		if match := f.pattern.FindStringIndex(field); match != nil {
			return row.withMatch(field, match[0], match[1])
		}
	}
	return row
}

func (row Row) withMatch(field string, start, end int) Row {
	excerpt, span := viewui.MatchExcerpt(field, viewui.TextRange{Start: start, End: end})
	row.FindPreview = excerpt + " · " + row.Subject
	row.FindPreviewMatches = []TextRange{TextRange(span)}
	return row
}
