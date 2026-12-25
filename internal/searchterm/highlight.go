package searchterm

import (
	"regexp"
	"regexp/syntax"
	"strings"
	"xggit/internal/gitread"
)

// Matcher finds what to mark in shown text; Git alone selects commits. An ERE
// that Go does not support, such as a backreference, marks nothing.
func Matcher(text string, ere bool) *regexp.Regexp {
	if text == "" {
		return nil
	}
	expression := regexp.QuoteMeta(text)
	if ere {
		tree, err := syntax.Parse(text, syntax.POSIX|syntax.FoldCase)
		if err != nil {
			return nil
		}
		expression = tree.String()
	} else {
		expression = "(?i)" + expression
	}
	r, err := regexp.Compile(expression)
	if err != nil {
		return nil
	}
	r.Longest()
	return r
}

// Highlights are the matchers of each field that the conditions ask to contain
// something; a negated condition marks nothing.
func Highlights(terms []gitread.HistoryTerm) map[string]*regexp.Regexp {
	parts := map[string][]string{}
	negated := false
	var parents []bool
	for _, t := range terms {
		for _, mark := range t.Open {
			parents = append(parents, negated)
			if mark == '!' {
				negated = !negated
			}
		}
		skip := negated != t.Exclude
		for i := 0; i < t.Close && len(parents) > 0; i++ {
			negated = parents[len(parents)-1]
			parents = parents[:len(parents)-1]
		}
		if skip {
			continue
		}
		var fields []string
		switch t.Kind {
		case "提交":
			fields = []string{"subject", "author", "committer", "hash", "date", "ref"}
		case "提交信息":
			fields = []string{"subject"}
		case "作者":
			fields = []string{"author"}
		case "提交者":
			fields = []string{"committer"}
		case "提交 ID":
			fields = []string{"hash"}
		case "分支或标签":
			fields = []string{"ref"}
		case "日期范围":
			parts["date"] = append(parts["date"], ".+")
			continue
		}
		if re := Matcher(t.Text, t.Regexp); re != nil {
			for _, field := range fields {
				parts[field] = append(parts[field], "(?:"+re.String()+")")
			}
		}
	}
	out := map[string]*regexp.Regexp{}
	for field, v := range parts {
		out[field], _ = regexp.Compile(strings.Join(v, "|"))
	}
	return out
}
