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
	foldExtras        string
	literalOnly       bool
	pattern           *regexp.Regexp
}

func NewFindMatcher(query string) FindMatcher {
	if query == "" {
		return FindMatcher{}
	}
	pattern, err := regexp.Compile("(?i)" + regexp.QuoteMeta(query))
	if err != nil {
		return FindMatcher{}
	}
	matcher := FindMatcher{query: query, pattern: pattern, literalOnly: true}
	if utf8.RuneCountInString(query) == len(query) {
		matcher.lowerASCII = strings.ToLower(query)
		// Some ASCII letters also match longer UTF-8 encodings (e.g. K, ſ).
		// Only those runes can invalidate a fixed-width candidate search.
		for _, r := range matcher.lowerASCII {
			for next := unicode.SimpleFold(r); next >= utf8.RuneSelf; next = unicode.SimpleFold(next) {
				if !strings.ContainsRune(matcher.foldExtras, next) {
					matcher.foldExtras += string(next)
				}
			}
		}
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
	q := f.lowerASCII
	if q == "" {
		return f.pattern.MatchString(text)
	}
	if len(text) < len(q) {
		return false
	}
	for _, r := range f.foldExtras {
		if strings.ContainsRune(text, r) {
			return f.pattern.MatchString(text)
		}
	}
	// Reject a missing final byte before looking at repeated prefixes.
	tail, last := text[len(q)-1:], q[len(q)-1]
	if strings.IndexByte(tail, last) < 0 && (last < 'a' || last > 'z' || strings.IndexByte(tail, last-('a'-'A')) < 0) {
		return false
	}
	if len(q) == 1 {
		return true
	}
	// The dense-candidate search uses one bit per byte of the query.
	if len(q) > 64 {
		if utf8.RuneCountInString(text) == len(text) {
			return strings.Contains(strings.ToLower(text), q)
		}
		return f.pattern.MatchString(text)
	}
	first := q[0]
	return containsASCIIFold(text, q, first) || first >= 'a' && first <= 'z' && containsASCIIFold(text, q, first-('a'-'A'))
}

func containsASCIIFold(text, query string, first byte) bool {
	size, misses := len(text), 0
	for len(text) >= len(query) {
		i := strings.IndexByte(text[:len(text)-len(query)+1], first)
		if i < 0 {
			return false
		}
		if strings.EqualFold(text[i:i+len(query)], query) {
			return true
		}
		text = text[i+1:]
		misses++
		// Allow a few false starts, then switch if a candidate occurs
		// more than once per eight bytes. Repeated prefixes can overlap.
		if misses > 4+(size-len(text))/8 {
			return containsDenseASCIIFold(text, query)
		}
	}
	return false
}

// Shift-And for a lowercase ASCII query of at most 64 bytes. Bit i records
// whether the prefix through query[i] ends at the current byte. Each step
// extends every matching prefix and tries a new one, without copying text.
func containsDenseASCIIFold(text, query string) bool {
	var positions [256]uint64
	for i := range len(query) {
		c := query[i]
		positions[c] |= 1 << i
		if c >= 'a' && c <= 'z' {
			positions[c-('a'-'A')] = positions[c]
		}
	}
	end := uint64(1) << (len(query) - 1)
	var active uint64
	for i := range len(text) {
		active = (active<<1 | 1) & positions[text[i]]
		if active&end != 0 {
			return true
		}
	}
	return false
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
	if row.Author != row.Committer {
		row.CommitterMatches = f.ranges(row.Committer)
	}
	row.HashMatches = f.ranges(row.OID)
	if len(row.SubjectMatches) > 0 && utf8.RuneCountInString(row.Subject[:row.SubjectMatches[0].Start]) <= 28 {
		return row
	}
	for _, field := range []string{row.Subject, row.MessageTooltip, row.Author, row.Committer, row.OID} {
		if match := f.pattern.FindStringIndex(field); match != nil {
			row.BodyMatch = field == row.MessageTooltip && len(row.SubjectMatches) == 0
			return row.withMatch(field, match[0], match[1]).revealHash()
		}
	}
	return row
}

func (row Row) withMatch(field string, start, end int) Row {
	excerpt, span := viewui.MatchExcerptAround(field, viewui.TextRange{Start: start, End: end}, 12, 80)
	row.FindPreview = excerpt
	row.FindPreviewMatches = []TextRange{TextRange(span)}
	return row
}

// MessageMatches returns every visible match in a full commit message.
func (s Snapshot) MessageMatches(row Row) []TextRange {
	if s.values.LocateMode && s.find.pattern != nil {
		return s.find.ranges(row.MessageTooltip)
	}
	return nonemptyRanges(s.doc.Matches(row.MessageTooltip, true))
}

func (row Row) revealHash() Row {
	if len(row.HashMatches) > 0 && row.HashMatches[0].End > len(row.Hash) && len(row.Hash) > 0 {
		span := row.HashMatches[0]
		end := min(len(row.OID), span.Start+len(row.Hash))
		row.Hash = row.OID[span.Start:end]
		row.HashMatches = []TextRange{{Start: 0, End: min(span.End, end) - span.Start}}
		if span.Start > 0 {
			row.Hash = "…" + row.Hash
			row.HashMatches[0].Start += len("…")
			row.HashMatches[0].End += len("…")
		}
	}
	return row
}
