// Package diffreading owns the semantic context and expansion state of a diff.
// It has no UI, editor, repository, filesystem or command-execution dependency.
package diffreading

import (
	"fmt"
	"slices"
	"sort"
	"strconv"
)

type State struct {
	Context  string
	Full     bool
	Revealed [][2]int
}

type Region struct {
	Start, HiddenStart, HiddenLines int
}

type Request struct {
	Context, Direction, Region, Edge string
}

const ExpansionLines = 20

func Contexts() []string { return []string{"0", "3", "5", "10", "20", "50", "100", "full"} }

func (s State) Clone() State { s.Revealed = slices.Clone(s.Revealed); return s }

func (s State) EffectiveContext(fallback string) string {
	if s.Full {
		return "full"
	}
	if s.Context != "" {
		return s.Context
	}
	return fallback
}

// Prepare returns detached business state. Region anchors are meaningful only
// within the caller's captured document and expansion revision.
func Prepare(before State, fallback string, regions []Region, req Request) (State, error) {
	after := before.Clone()
	if req.Context != "" {
		if !slices.Contains(Contexts(), req.Context) {
			return State{}, fmt.Errorf("无效的Diff上下文")
		}
		after.Context, after.Full, after.Revealed = req.Context, req.Context == "full", nil
		return after, nil
	}
	if req.Edge != "" && req.Edge != "above" && req.Edge != "below" {
		return State{}, fmt.Errorf("无效的展开定位边界")
	}
	if req.Region == "" {
		if req.Edge != "" {
			return State{}, fmt.Errorf("展开定位需要折叠段")
		}
		switch req.Direction {
		case "all":
			after.Full = true
		case "collapse":
			after.Full, after.Revealed = false, nil
			if after.EffectiveContext(fallback) == "full" {
				after.Context = "3"
			}
		default:
			return State{}, fmt.Errorf("请选择折叠段")
		}
		return after, nil
	}
	if req.Direction != "up" && req.Direction != "down" && req.Direction != "all" {
		return State{}, fmt.Errorf("无效的折叠段展开方式")
	}
	start, err := strconv.Atoi(req.Region)
	if err == nil {
		for _, region := range regions {
			if region.Start != start || region.HiddenLines <= 0 {
				continue
			}
			from, to := region.HiddenStart, region.HiddenStart+region.HiddenLines-1
			if req.Direction == "up" {
				from = max(from, to-ExpansionLines+1)
			} else if req.Direction == "down" {
				to = min(to, from+ExpansionLines-1)
			}
			after.Revealed = append(after.Revealed, [2]int{from, to})
			sort.Slice(after.Revealed, func(i, j int) bool { return after.Revealed[i][0] < after.Revealed[j][0] })
			merged := make([][2]int, 0, len(after.Revealed))
			for _, span := range after.Revealed {
				if len(merged) > 0 && span[0] <= merged[len(merged)-1][1]+1 {
					merged[len(merged)-1][1] = max(merged[len(merged)-1][1], span[1])
				} else {
					merged = append(merged, span)
				}
			}
			after.Revealed = merged
			return after, nil
		}
	}
	return State{}, fmt.Errorf("折叠段已改变，请重新查询UI状态")
}
