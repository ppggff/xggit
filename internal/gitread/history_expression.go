package gitread

import (
	"context"
	"encoding/json"
	"fmt"
	"math/bits"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"time"
)

const ExpressionKind = "组合"

// Or is the join before this operand. Each byte of Open starts a group
// from outside in: '(' is a group and '!' is a negated group. Close counts
// the groups ending immediately after this term. Exclude negates only the leaf.
// The scalar encoding keeps saved queries, cache keys and undo snapshots immutable.
type HistoryTerm struct {
	Open    string `json:"open,omitempty"`
	Close   int    `json:"close,omitempty"`
	Kind    string `json:"kind"`
	Text    string `json:"text"`
	Regexp  bool   `json:"regexp,omitempty"`
	Or      bool   `json:"or,omitempty"`
	Exclude bool   `json:"exclude,omitempty"`
}

type expressionWire struct {
	Version int           `json:"version"`
	Terms   []HistoryTerm `json:"terms"`
}

func EncodeTerms(terms []HistoryTerm) string {
	if len(terms) == 0 {
		return ""
	}
	b, _ := json.Marshal(expressionWire{Version: 2, Terms: terms})
	return string(b)
}
func DecodeTerms(text string) ([]HistoryTerm, error) {
	if text == "" {
		return nil, nil
	}
	var wire expressionWire
	if strings.HasPrefix(strings.TrimSpace(text), "[") {
		// Version 1 evaluated contiguous OR runs before AND. Insert their
		// boundaries on read, preserving original record IDs and saved bytes.
		if json.Unmarshal([]byte(text), &wire.Terms) != nil {
			return nil, fmt.Errorf("搜索条件格式不正确")
		}
		for i, t := range wire.Terms {
			if t.Open != "" || t.Close != 0 {
				return nil, fmt.Errorf("旧搜索条件包含无效分组")
			}
			if !t.Or && i+1 < len(wire.Terms) && wire.Terms[i+1].Or {
				wire.Terms[i].Open = "("
			}
			if t.Or && (i+1 == len(wire.Terms) || !wire.Terms[i+1].Or) {
				wire.Terms[i].Close = 1
			}
		}
	} else if json.Unmarshal([]byte(text), &wire) != nil || wire.Version != 2 {
		return nil, fmt.Errorf("搜索条件格式不正确")
	}
	if len(wire.Terms) == 0 {
		return nil, fmt.Errorf("搜索条件为空")
	}
	if err := ValidateTerms(wire.Terms); err != nil {
		return nil, err
	}
	return wire.Terms, nil
}
func ValidateTerms(terms []HistoryTerm) error {
	depth := 0
	for i, t := range terms {
		if strings.TrimSpace(t.Text) == "" || strings.ContainsRune(t.Text, 0) || i == 0 && t.Or {
			return fmt.Errorf("搜索条件无效")
		}
		if strings.Trim(t.Open, "(!") != "" || t.Close < 0 {
			return fmt.Errorf("无效分组")
		}
		depth += len(t.Open)
		if depth > 64 {
			return fmt.Errorf("分组嵌套过深")
		}
		depth -= t.Close
		if depth < 0 {
			return fmt.Errorf("多余的右括号")
		}
		switch t.Kind {
		case "提交", "提交信息", "作者", "提交者", "代码变更", "提交 ID", "分支或标签":
		case "文件路径", "日期范围":
			if t.Regexp {
				return fmt.Errorf("路径及日期不支持正则")
			}
		default:
			return fmt.Errorf("未知的搜索条件")
		}
	}
	if depth != 0 {
		return fmt.Errorf("还需 %d 个右括号", depth)
	}
	return nil
}

// ValidSearch checks the kind, conditions and paths of a stored search.
// Regular expressions and dates are checked when the query runs.
func (q Query) ValidSearch() bool {
	switch q.Kind {
	case ExpressionKind:
		terms, err := DecodeTerms(q.Text)
		return err == nil && !slices.ContainsFunc(terms, func(t HistoryTerm) bool {
			return t.Kind == "文件路径" && validPath(t.Text) != nil
		})
	case "提交", "提交信息", "作者", "提交者", "代码变更":
		return !strings.ContainsRune(q.Text, 0)
	}
	return false
}
func (q Query) Terms() []HistoryTerm {
	if q.Text == "" {
		return nil
	}
	if q.Kind == ExpressionKind {
		v, _ := DecodeTerms(q.Text)
		return v
	}
	return []HistoryTerm{{Kind: q.Kind, Text: q.Text, Regexp: q.Regexp}}
}

// SearchKindLabel is the message key that names a kind of search. The catalog
// entry "组合" names a command sequence.
func SearchKindLabel(kind string) string {
	if kind == ExpressionKind {
		return "组合条件"
	}
	return kind
}

// RecordedLabel marks a combined condition that was cut short when it was
// recorded.
func (q Query) RecordedLabel() string {
	if label := q.SearchLabel(); label != "" || q.Text == "" {
		return label
	}
	return "…"
}

func (q Query) SearchLabel() string {
	if q.Kind != ExpressionKind {
		return q.Text
	}
	var b strings.Builder
	terms := q.Terms()
	for i, t := range terms {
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
			b.WriteByte('(')
		}
		if t.Exclude {
			b.WriteString("NOT ")
		}
		if t.Regexp {
			b.WriteString("正则 ")
		}
		b.WriteString(t.Kind + "：" + t.Text)
		b.WriteString(strings.Repeat(")", t.Close))
	}
	return b.String()
}
func (h *HistoryIndex) IDs() []string { return h.idRange(0, h.Len())[:h.Len():h.Len()] }

// Limit each local log --stdin to about 1 MiB even for 64-digit IDs.
// A larger filtered set uses more batches, never a wider traversal.
const historyLocateBatchSize = 16 << 10

func (r *Repo) canMatchListedHistory(ctx context.Context, scope Query, ids []string) bool {
	if r.Endpoint.Host != "" || scope.BranchTraversal() || len(scope.Tips) == 0 {
		return false
	}
	// Only canonical object names may enter a Git revision stream.
	for _, names := range [][]string{scope.Tips, ids} {
		for i, id := range names {
			if (i%4096 == 0 && ctx.Err() != nil) || !validOID(id) {
				return false
			}
		}
	}
	return true
}

func (r *Repo) historyTermMembership(ctx context.Context, q Query, ids []string, listed bool) (map[string]bool, error) {
	var found []string
	list := historyIDList{ids: ids, batchSize: historyLocateBatchSize}
	if listed {
		// One budget for the whole predicate, including later batches.
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(r.Context(ctx), 45*time.Second)
		defer cancel()
		kind := q.Kind
		if kind == "提交" {
			kind = "提交信息"
		}
		var err error
		found, err = r.listedHistoryIDs(ctx, q, kind, list)
		if err != nil {
			return nil, err
		}
		if len(ids) == 0 {
			return nil, ctx.Err()
		}
	} else {
		h, err := r.HistoryIndex(ctx, q)
		if err != nil {
			return nil, err
		}
		found = h.IDs()
	}
	wanted := make(map[string]bool, len(found))
	for i, id := range found {
		if i%4096 == 0 && ctx.Err() != nil {
			return nil, ctx.Err()
		}
		wanted[id] = true
	}
	if listed && q.Kind == "提交" {
		if err := r.addListedMetadata(ctx, q, list, wanted); err != nil {
			return nil, err
		}
	}
	return wanted, ctx.Err()
}

// MatchTerms evaluates against a fixed universe. Negation and OR never widen
// the original file/ref scope. Always emit IDs in traversal order.
func (r *Repo) MatchTerms(ctx context.Context, scope Query, ids []string, terms []HistoryTerm) ([]string, error) {
	if err := ValidateTerms(terms); err != nil {
		return nil, err
	}
	if len(terms) == 0 {
		return ids, nil
	}
	// One bit per scoped ID. Reduce AND eagerly within a clause and OR
	// when the clause ends. A parenthesis saves only its unfinished level.
	stack := []logicLevel{{}}
	words := (len(ids) + 63) / 64
	var checked, canList bool
	for i, t := range terms {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		q := Query{Tips: scope.Tips, Order: scope.Order, Kind: t.Kind, Text: t.Text, Regexp: t.Regexp}
		var matches func(string) bool
		switch t.Kind {
		case "提交 ID", "分支或标签":
			pattern := t.Text
			if !t.Regexp {
				pattern = regexp.QuoteMeta(pattern)
			}
			re, err := regexp.Compile("(?i)" + pattern)
			if err != nil {
				return nil, err
			}
			matches = re.MatchString
			if t.Kind == "提交 ID" && !t.Regexp {
				// Git indexes contain canonical lowercase hex. Keep the
				// general fold rules for other callers' noncanonical IDs.
				needle := strings.ToLower(t.Text)
				matches = func(id string) bool {
					if !validOID(id) {
						return re.MatchString(id)
					}
					return strings.Contains(id, needle)
				}
			}
			if t.Kind == "分支或标签" {
				refs, err := r.Refs(ctx)
				if err != nil {
					return nil, err
				}
				found := map[string]bool{}
				if re.MatchString("HEAD") {
					found[r.Head] = true
				}
				for _, ref := range refs {
					if re.MatchString(ref.Name) || re.MatchString(strings.TrimPrefix(strings.TrimPrefix(strings.TrimPrefix(ref.Name, "refs/heads/"), "refs/tags/"), "refs/remotes/")) {
						found[ref.OID] = true
					}
				}
				matches = func(id string) bool { return found[id] }
			}
		default:
			listed := false
			switch t.Kind {
			case "提交", "提交信息", "作者", "提交者":
				// Only these predicates depend on a commit alone. Validate
				// the input once, and never for pure ID/ref expressions.
				if !checked {
					canList, checked = r.canMatchListedHistory(ctx, scope, ids), true
					if err := ctx.Err(); err != nil {
						return nil, err
					}
				}
				listed = canList
			case "文件路径":
				q.Text = ""
				q.Path = t.Text
			case "日期范围":
				q.Text = ""
				lo, hi, both := strings.Cut(t.Text, "..")
				q.Since = strings.TrimSpace(lo)
				q.Until = strings.TrimSpace(hi)
				if !both {
					q.Until = q.Since
				}
				if _, err := time.Parse("2006-01-02", q.Since); err == nil {
					q.Since += " 00:00:00"
				}
				if _, err := time.Parse("2006-01-02", q.Until); err == nil {
					q.Until += " 23:59:59"
				}
				if q.Since == "" && q.Until == "" {
					return nil, fmt.Errorf("请输入日期或起止范围")
				}
			case "代码变更":
				q.Path = scope.Path
				q.Follow = scope.Follow
			}
			found, err := r.historyTermMembership(ctx, q, ids, listed)
			if err != nil {
				return nil, err
			}
			matches = func(id string) bool { return found[id] }
		}
		join := t.Or
		for _, op := range t.Open {
			stack = append(stack, logicLevel{join: join, negate: op == '!'})
			join = false
		}
		bits := make([]uint64, words)
		for j, id := range ids {
			if j%4096 == 0 && ctx.Err() != nil {
				return nil, ctx.Err()
			}
			if matches(id) != t.Exclude {
				bits[j/64] |= 1 << uint(j%64)
			}
		}
		stack[len(stack)-1].add(bits, join)
		for range t.Close {
			last := len(stack) - 1
			inner := &stack[last]
			stack[last-1].add(inner.finish(), inner.join)
			stack = stack[:last]
		}
		if progress, _ := ctx.Value(historyProgressKey{}).(*HistoryProgress); progress != nil && progress.total == len(terms) {
			progress.done.Store(int64(i + 1))
		}
	}
	selected := stack[0].finish()
	// A negated group may set padding bits beyond the last scoped ID.
	if tail := len(ids) % 64; tail != 0 {
		selected[len(selected)-1] &= (1 << tail) - 1
	}
	count := 0
	for _, word := range selected {
		count += bits.OnesCount64(word)
	}
	if count == 0 {
		return nil, ctx.Err()
	}
	out := make([]string, 0, count)
	for i, id := range ids {
		if selected[i/64]&(1<<uint(i%64)) != 0 {
			out = append(out, id)
		}
	}
	return out, ctx.Err()
}
func (r *Repo) expressionIndex(ctx context.Context, q Query, h *HistoryIndex) (*HistoryIndex, error) {
	terms, err := DecodeTerms(q.Text)
	if err != nil {
		return nil, err
	}
	q.Kind, q.Text, q.Regexp = "", "", false
	base, err := r.HistoryIndex(ctx, q)
	if err != nil {
		return nil, err
	}
	h.ids, err = r.MatchTerms(ctx, q, base.IDs(), terms)
	return h, err
}

// HistoryProgress counts completed predicates, never estimates commit coverage.
type HistoryProgress struct {
	done  atomic.Int64
	total int
}
type historyProgressKey struct{}

func NewHistoryProgress(total int) *HistoryProgress {
	if total < 2 {
		return nil
	}
	return &HistoryProgress{total: total}
}
func (v *HistoryProgress) WithContext(ctx context.Context) context.Context {
	if v == nil {
		return ctx
	}
	return context.WithValue(ctx, historyProgressKey{}, v)
}
func (v *HistoryProgress) Counts() (int, int) {
	if v == nil {
		return 0, 0
	}
	return int(v.done.Load()), v.total
}

type logicLevel struct {
	join, negate  bool
	union, clause []uint64
}

func (l *logicLevel) add(bits []uint64, or bool) {
	if or {
		l.flush()
	}
	if l.clause == nil {
		l.clause = bits
		return
	}
	for i := range bits {
		l.clause[i] &= bits[i]
	}
}
func (l *logicLevel) flush() {
	if l.union == nil {
		l.union = l.clause
	} else {
		for i, n := range l.clause {
			l.union[i] |= n
		}
	}
	l.clause = nil
}
func (l *logicLevel) finish() []uint64 {
	l.flush()
	if l.negate {
		for i := range l.union {
			l.union[i] = ^l.union[i]
		}
	}
	return l.union
}
