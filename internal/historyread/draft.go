package historyread

import (
	"strconv"
	"xggit/internal/gitread"
)

// Draft is what a page's search field and path and date fields hold before
// they are submitted. It never describes a running or applied query. Editing
// returns a new value, so a prepared change cannot alter the live one.
type Draft struct {
	text, kind string
	regexp     bool
	term       string
	filter     gitread.HistoryFilter
}

func NewDraft() Draft { return Draft{kind: "提交"} }

// RestoreDraft rebuilds a saved draft without submitting it.
func RestoreDraft(text, kind string, regexp bool, term string, filter gitread.HistoryFilter) Draft {
	return Draft{text: text, kind: kind, regexp: regexp, term: term, filter: filter}
}

func (d Draft) Text() string { return d.text }
func (d Draft) Kind() string { return d.kind }
func (d Draft) Regexp() bool { return d.regexp }

// Term is the index of the applied condition being edited, or empty.
func (d Draft) Term() string                  { return d.term }
func (d Draft) Filter() gitread.HistoryFilter { return d.filter }

func (d Draft) WithText(text string) Draft {
	d.text = text
	return d
}
func (d Draft) WithKind(kind string) Draft {
	d.kind = kind
	return d
}
func (d Draft) WithRegexp(on bool) Draft {
	d.regexp = on
	return d
}
func (d Draft) WithFilter(filter gitread.HistoryFilter) Draft {
	d.filter = filter
	return d
}

// EditTerm loads one applied condition for replacement.
func (d Draft) EditTerm(index string, term gitread.HistoryTerm) Draft {
	d.text, d.kind, d.regexp, d.term = term.Text, term.Kind, term.Regexp, index
	return d
}

// StopTermEdit keeps the text, which then no longer replaces a condition.
func (d Draft) StopTermEdit() Draft {
	d.term = ""
	return d
}

// Show puts a submitted search in the field. A condition index belongs to the
// query it was chosen from, so it ends here.
func (d Draft) Show(q gitread.Query) Draft {
	d.text, d.kind, d.regexp, d.term = q.Text, q.Kind, q.Regexp, ""
	return d
}

// Restore shows the search an undo brings back. Text typed but not submitted
// stays, and no longer replaces a condition of the query it leaves. The field
// is left alone when the undo does not change the search.
func (d Draft) Restore(before, after gitread.Query) Draft {
	if sameSearch(before, after) {
		return d
	}
	if d.text == "" || d.shows(before) {
		return d.Show(after)
	}
	return d.StopTermEdit()
}

// Follow adjusts the field when a read replaces the applied query. A condition
// index belongs to the query it was chosen from, so it ends when the search
// changes. A removed search is cleared if the field still shows it. Anything
// edited since the read started stays.
func (d Draft) Follow(started Draft, before, after gitread.Query) Draft {
	if sameSearch(before, after) {
		return d
	}
	if after.Text == "" && d == started && d.shows(before) {
		d.text = ""
	}
	return d.StopTermEdit()
}

func sameSearch(a, b gitread.Query) bool {
	return a.Text == b.Text && (a.Text == "" || a.Kind == b.Kind && a.Regexp == b.Regexp)
}

// shows reports whether the field holds the query's search, or the unchanged
// condition of it being edited.
func (d Draft) shows(q gitread.Query) bool {
	if d.term == "" {
		return d.text == q.Text && d.kind == q.Kind && d.regexp == q.Regexp
	}
	terms := q.Terms()
	i, err := strconv.Atoi(d.term)
	return err == nil && i >= 0 && i < len(terms) && d.text == terms[i].Text && d.kind == terms[i].Kind && d.regexp == terms[i].Regexp
}
