// Package search is a page of search results, what it saves and restores, and
// the record of earlier searches.
package search

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
)

// Record is a search that can be run again. The settings file stores it.
type Record struct {
	ID, Worktree, Revision, Mode, Scope string
	FileHistory                         bool
	Query                               gitread.Query
	Starred                             bool
	Used                                int64
}

// Code says that the record searched the text of one version, not the history.
func (r Record) Code() bool { return r.Mode == ModeCode }

// The modes of a record.
const (
	ModeHistory = "history"
	ModeCode    = "code"
)

// kept is how many records without a star a repository keeps.
const kept = 30

// Identified gives the record the ID of what it searches for. The star, the
// time and the text about its scope do not count.
func (r Record) Identified() Record {
	r.Query = r.Query.Whole()
	v := r
	v.ID, v.Starred, v.Used, v.Scope = "", false, 0, ""
	data, _ := json.Marshal(v)
	sum := sha256.Sum256(data)
	r.ID = hex.EncodeToString(sum[:12])
	return r
}

// Remember puts a search in front of the others. One that is there already
// keeps its star.
func Remember(list []Record, r Record, now time.Time) []Record {
	r = r.Identified()
	r.Used = now.Unix()
	if i := index(list, r.ID); i >= 0 {
		r.Starred = list[i].Starred
	}
	out, recent := []Record{}, 0
	for _, item := range append([]Record{r}, list...) {
		if len(out) > 0 && item.ID == r.ID {
			continue
		}
		if !item.Starred {
			if recent++; recent > kept {
				continue
			}
		}
		out = append(out, item)
	}
	return out
}

func index(list []Record, id string) int {
	return slices.IndexFunc(list, func(r Record) bool { return r.ID == id })
}

// Where says what the record searched, in the language of text.
func (r Record) Where(text func(string) string) string {
	scope := r.Scope
	if len(r.Query.Exact) > 0 {
		scope = fmt.Sprintf(text("%d 条提交选集"), len(r.Query.Exact))
	}
	if r.Query.Path != "" {
		scope += " · " + r.Query.Path
	}
	if r.Query.Since != "" || r.Query.Until != "" {
		scope += " · " + r.Query.Since + "…" + r.Query.Until
	}
	if len(r.Query.Filters) > 0 {
		scope += fmt.Sprintf(text(" · %d 个路径/时间条件"), len(r.Query.Filters))
	}
	return scope
}

// Worth reports whether a search is remembered at all.
func (r Record) Worth() bool { return strings.TrimSpace(r.Query.Text) != "" }

// Summary is one record among those of a repository, in receipts.
type Summary struct {
	ID      string `json:"id,omitempty"`
	Present bool   `json:"present"`
	Starred bool   `json:"starred"`
	Count   int    `json:"count"`
	Key     string `json:"key"`
}

var RecordFact = cmdkernel.NewFact[Summary](250, "searchRecord")

func Describe(list []Record, id string) *Summary {
	v := &Summary{ID: id, Count: len(list), Key: cmdkernel.Key(list)}
	if i := index(list, id); i >= 0 {
		v.Present, v.Starred = true, list[i].Starred
	}
	return v
}

// RememberAt replaces one repository list without modifying the shared
// settings value or dropping independent changes to other repositories.
func RememberAt(lists map[string][]Record, key string, record Record, now time.Time) map[string][]Record {
	next := maps.Clone(lists)
	if next == nil {
		next = map[string][]Record{}
	}
	next[key] = Remember(lists[key], record, now)
	return next
}

func ReplayRecord(records []Record, id string) (*Record, error) {
	i := index(records, id)
	if i < 0 {
		return nil, fmt.Errorf("页面目标已变化，请重新选择")
	}
	v := records[i]
	v.Query = v.Query.Whole()
	return &v, nil
}
