package cli

import (
	"slices"
	"strconv"
	"xggit/internal/automation"
	"xggit/internal/collaboration"
)

func MarkItemCount(groups []MarkGroup) int {
	count := 0
	for _, group := range groups {
		count += len(group.Items)
	}
	return count
}

type MarkGroup struct {
	Number          uint64              `json:"number"`
	Revision        uint64              `json:"revision"`
	Actor           collaboration.Actor `json:"author"`
	Repository      string              `json:"repository"`
	Page            string              `json:"page"`
	Items           []MarkItem          `json:"items"`
	Scene, Document string              `json:"-"`
	Pose            int                 `json:"-"`
	GrantRevision   uint64              `json:"-"`
}

type MarkItem struct {
	Number     uint64     `json:"number"`
	Target     ViewTarget `json:"target"`
	Label      string     `json:"label,omitempty"`
	Visibility string     `json:"visibility"`
}

func SameActor(a, b collaboration.Actor) bool { return a.ID == b.ID && a.ClientID == b.ClientID }

func sortedMarks(groups map[uint64]MarkGroup) []MarkGroup {
	out := make([]MarkGroup, 0, len(groups))
	for _, group := range groups {
		out = append(out, group)
	}
	slices.SortFunc(out, func(a, b MarkGroup) int {
		if a.Number < b.Number {
			return -1
		}
		if a.Number > b.Number {
			return 1
		}
		return 0
	})
	return out
}

type ViewTarget struct {
	Kind    string `json:"kind"`
	Ref     string `json:"ref,omitempty"`
	Path    string `json:"path,omitempty"`
	Commit  string `json:"commit,omitempty"`
	Version string `json:"version,omitempty"`
	Old     string `json:"old,omitempty"`
	New     string `json:"new,omitempty"`
	Side    string `json:"side,omitempty"`
	Scope   string `json:"scope,omitempty"`
	Start   int    `json:"start,omitempty"`
	End     int    `json:"end,omitempty"`
}

func MarkNumber(value string) uint64 {
	n, _ := strconv.ParseUint(value, 10, 64)
	return n
}

// BuildGroup validates every reference and reused number before the only
// reservation. Several newly numbered items may have zero on input.
func BuildGroup(next, existing MarkGroup, exists, local bool, items []automation.UIMarkItem,
	active func() []MarkGroup, resolve func(string) (ViewTarget, bool), reserve func(int) ([]uint64, error)) (MarkGroup, string) {
	next = next.detached()
	for _, group := range active() {
		if !local && SameActor(group.Actor, next.Actor) && group.Number != next.Number {
			return MarkGroup{}, "group_exists"
		}
	}
	reserveCount := 0
	if !exists {
		if len(active()) >= 32 {
			return MarkGroup{}, "mark_limit_reached"
		}
		reserveCount++
	}

	seen := map[uint64]bool{}
	for _, item := range items {
		target, found := resolve(item.At)
		if !found {
			return MarkGroup{}, "target_changed"
		}
		number := item.Number
		if number == 0 {
			reserveCount++
		} else if n := slices.IndexFunc(existing.Items, func(v MarkItem) bool { return v.Number == number && v.Target == target }); n < 0 || seen[number] {
			return MarkGroup{}, "target_changed"
		}
		seen[number] = true
		next.Items = append(next.Items, MarkItem{Number: number, Target: target, Label: item.Label})
	}
	if reserveCount != 0 {
		numbers, err := reserve(reserveCount)
		if err != nil {
			return MarkGroup{}, "number_unavailable"
		}
		if next.Number == 0 {
			next.Number, numbers = numbers[0], numbers[1:]
		}
		for i := range next.Items {
			if next.Items[i].Number == 0 {
				next.Items[i].Number, numbers = numbers[0], numbers[1:]
			}
		}
	}

	return next, ""
}
