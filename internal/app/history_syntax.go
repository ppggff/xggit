package app

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"

	"xggit/internal/gitread"
)

// The catalog entry "组合" names a command sequence.
func searchKindLabel(kind string) string {
	if kind == gitread.ExpressionKind {
		return "组合条件"
	}
	return kind
}

// Only explicit expression syntax opts into tokenization. A normal message,
// regular expression or file path keeps its original spaces and punctuation.
func historyAlias(kind string) string {
	switch kind {
	case "提交":
		return "all"
	case "代码变更":
		return "change"
	case "分支或标签":
		return "ref"
	}
	return commandSearchKindID(kind)
}
func expressionField(alias string) string {
	switch alias {
	case "all":
		return "提交"
	case "ref":
		return "分支或标签"
	case "change":
		return "代码变更"
	case "message", "author", "committer", "hash", "path", "date":
		return commandSearchKind(alias)
	}
	return ""
}
func expressionWord(s string) string {
	if s == "" {
		return ""
	}
	switch s[0] {
	case '(', ')':
		return s[:1]
	case '/':
		if len(s) > 1 && (s[1] == '(' || s[1] == ')') {
			return s[:2]
		}
	}
	if i := strings.IndexFunc(s, func(r rune) bool { return unicode.IsSpace(r) || r == '(' || r == ')' || r == '"' }); i >= 0 {
		return s[:i]
	}
	return s
}
func expressionOp(word string) string {
	switch word {
	case "AND", "OR", "NOT", "(", ")":
		return word
	}
	if !strings.HasPrefix(word, "/") {
		return ""
	}
	switch name := strings.ToLower(word[1:]); name {
	case "and", "or", "not":
		return strings.ToUpper(name)
	case "(", ")":
		return name
	case "regex", "expr":
		return "/" + name
	default:
		if expressionField(name) != "" {
			return "/" + name
		}
	}
	return ""
}
func expressionDraft(kind, text string, re bool) bool {
	if re || kind != "" && kind != "commit" {
		return false
	}
	s := strings.TrimSpace(text)
	if strings.HasPrefix(s, "/") {
		return expressionOp(expressionWord(s)) != ""
	}
	return strings.HasPrefix(s, "NOT ") || strings.HasPrefix(s, "(") && strings.Contains(s, "/") || strings.Contains(s, " AND ") || strings.Contains(s, " OR ")
}
func formatExpression(ts []gitread.HistoryTerm) string {
	var b strings.Builder
	for i, t := range ts {
		if i > 0 {
			if t.Or {
				b.WriteString(" OR ")
			} else {
				b.WriteString(" AND ")
			}
		}
		for _, op := range t.Open {
			if op == '!' {
				b.WriteString("NOT ")
			}
			b.WriteString("(")
		}
		if t.Exclude {
			b.WriteString("NOT ")
		}
		if t.Regexp {
			b.WriteString("/regex ")
		}
		b.WriteString("/" + historyAlias(t.Kind) + " " + strconv.Quote(t.Text))
		b.WriteString(strings.Repeat(")", t.Close))
	}
	return b.String()
}
func expressionQuote(s string) (string, string, error) {
	for i := 1; i < len(s); i++ {
		if s[i] == '\\' {
			i++
			continue
		}
		if s[i] == '"' {
			value, err := strconv.Unquote(s[:i+1])
			return value, s[i+1:], err
		}
	}
	return "", "", fmt.Errorf("请补全引号")
}
func parseHistoryExpression(text string, base []gitread.HistoryTerm) ([]gitread.HistoryTerm, error) {
	if strings.EqualFold(expressionWord(strings.TrimSpace(text)), "/expr") {
		base = nil
	}
	ts := append([]gitread.HistoryTerm(nil), base...)
	var term gitread.HistoryTerm
	var words []string
	needValue := false
	pending := func() bool { return term.Kind != "" || term.Regexp || term.Exclude }
	flush := func() {
		if len(words) == 0 {
			return
		}
		if term.Kind == "" {
			term.Kind = "提交"
		}
		term.Text = strings.Join(words, " ")
		ts = append(ts, term)
		term = gitread.HistoryTerm{}
		words = nil
		needValue = false
	}
	for s := strings.TrimSpace(text); s != ""; s = strings.TrimSpace(s) {
		if s[0] == '"' {
			value, tail, err := expressionQuote(s)
			if err != nil {
				return nil, err
			}
			words = append(words, value)
			s = tail
			continue
		}
		word := expressionWord(s)
		if word == "" {
			return nil, fmt.Errorf("表达式包含无效字符")
		}
		s = s[len(word):]
		op := expressionOp(word)
		if op == "" {
			words = append(words, word)
			continue
		}
		flush()
		switch op {
		case "/expr":
			if len(ts) != len(base) || pending() || needValue {
				return nil, fmt.Errorf("表达式标记应位于开头")
			}
		case "AND", "OR":
			if needValue || pending() || len(ts) == 0 {
				return nil, fmt.Errorf("连接词前缺少条件")
			}
			term.Or = op == "OR"
			needValue = true
		case "NOT":
			if term.Kind != "" || term.Regexp {
				return nil, fmt.Errorf("搜索类型后缺少内容")
			}
			term.Exclude = !term.Exclude
			needValue = true
		case "(":
			if term.Kind != "" || term.Regexp {
				return nil, fmt.Errorf("搜索类型后缺少内容")
			}
			if term.Exclude {
				term.Open += "!"
				term.Exclude = false
			} else {
				term.Open += "("
			}
			needValue = true
		case ")":
			if needValue || pending() || len(ts) <= len(base) {
				return nil, fmt.Errorf("右括号前缺少条件")
			}
			ts[len(ts)-1].Close++
		case "/regex":
			term.Regexp = true
			needValue = true
		default:
			if term.Kind != "" {
				return nil, fmt.Errorf("搜索类型后缺少内容")
			}
			term.Kind = expressionField(op[1:])
			needValue = true
		}
	}
	flush()
	if needValue || pending() || len(ts) == len(base) {
		return nil, fmt.Errorf("请继续输入条件")
	}
	extra := ts[len(base):]
	return appendHistoryTerms(ts[:len(base)], extra, extra[0].Or)
}

// Slash choices edit only the draft. Execution and history stay with their
// normal commands, including when the user closes the last parenthesis.
func syntaxInsertion(vKind, text string, re bool, action string) string {
	if action == "expr" {
		return "/expr " + text
	}
	expr := expressionDraft(vKind, text, re)
	if !expr && strings.TrimSpace(text) != "" {
		kind := commandSearchKind(vKind)
		if kind == "" {
			kind = "提交"
		}
		text = formatExpression([]gitread.HistoryTerm{{Kind: kind, Text: text, Regexp: re}})
	}
	text = strings.TrimRightFunc(text, unicode.IsSpace)
	if text != "" {
		text += " "
	}
	switch action {
	case "(":
		return text + "/( "
	case ")":
		return text + "/) "
	default:
		return text + "/" + action + " "
	}
}
