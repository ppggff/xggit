package operations

import (
	"encoding/json"
	"fmt"
	"iter"
	"sort"
	"xggit/internal/bookmark"
	"xggit/internal/cmdexec"
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/operation"
	"xggit/internal/searchread"
)

// Record projection bounds stay independent of the workspace and Git read limits.
// No helper mutates a shared slice, map or Git query.
const (
	recordFilters = 128
	recordItems   = 256
	recordText    = 4096
)

func (s *Snapshot[P]) SetFavorites(stars []bookmark.Bookmark) {
	if len(stars) > 128 {
		s.Complete = false
		return
	}
	for _, star := range stars {
		s.Stars = append(s.Stars, Favorite(star))
	}
}

func (s *Snapshot[P]) References(n int, values func() map[string]bool) []string {
	if n > recordItems {
		s.Complete = false
		return nil
	}
	var result []string
	for key, on := range values() {
		if on {
			result = append(result, key)
		}
	}
	sort.Strings(result)
	return result
}

// BoundedQuery accepts either a detached saved query or an owner that
// applies the limits before copying live data.
func (s *Snapshot[P]) BoundedQuery(read func(int, int) (gitread.Query, bool)) gitread.Query {
	q, ok := read(recordFilters, recordItems)
	if !ok {
		s.Complete = false
	}
	return q
}

func (s *Snapshot[P]) LimitText(fields ...*string) {
	for _, field := range fields {
		if len(*field) > recordText {
			*field = (*field)[:recordText]
			s.Complete = false
		}
	}
}

// An oversized selection is dropped as a unit, while a folder list keeps its prefix.
func (s *Snapshot[P]) Selection(n int, ids iter.Seq[string]) []string {
	if n > recordItems {
		s.Complete = false
		return nil
	}
	var result []string
	for id := range ids {
		result = append(result, id)
	}
	return result
}

func (s *Snapshot[P]) Folders(dirs iter.Seq[string]) []string {
	var result []string
	for dir := range dirs {
		if len(result) >= recordItems {
			s.Complete = false
			break
		}
		result = append(result, dir)
	}
	return result
}

// LimitPage also applies to not-yet-mounted pages, which may carry older saved inputs.
func (s *Snapshot[P]) LimitPage(subset *[]searchread.Target, selected, dirs *[]string, folds *map[string]bool) {
	if len(*subset) > recordItems {
		*subset = nil
		s.Complete = false
	}
	if len(*selected) > recordItems {
		*selected = nil
		s.Complete = false
	}
	if len(*dirs) > recordItems {
		*dirs = nil
		s.Complete = false
	}
	if len(*folds) > recordItems {
		*folds = nil
		s.Complete = false
	}
}

func (s *Snapshot[P]) Encode() []byte {
	data, _ := json.Marshal(s)
	if len(data) > operation.MaxStateBytes {
		return []byte(`{"Version":1,"Complete":false}`)
	}
	return data
}

// Form reads the retained arguments in declaration order. It never executes the command.
func Form(d feature.CommandSpec, raw json.RawMessage) (string, []cmdexec.FormField, error) {
	var values map[string]json.RawMessage
	if err := json.Unmarshal(raw, &values); err != nil {
		return "", nil, fmt.Errorf("原命令参数不可读：%w", err)
	}
	fields := []cmdexec.FormField{}
	for _, parameter := range d.Parameters {
		if raw, ok := values[parameter.Name]; ok {
			value := string(raw)
			if parameter.Type == "string" {
				if err := json.Unmarshal(raw, &value); err != nil {
					return "", nil, fmt.Errorf("原命令字段 %s 不是字符串", parameter.Name)
				}
			}
			fields = append(fields, cmdexec.FormField{Name: parameter.Name, Value: value})
		}
	}
	return d.ID, fields, nil
}
