package cli

import (
	"fmt"
	"strings"
	"xggit/internal/address"
	"xggit/internal/automation"
	"xggit/internal/filebodyview"

	"github.com/egoist/mygo/ui/editor"
)

func (r Reading) Body(out Data, repo Repository, emptyTree string, t address.Address, region string, around int,
	mounted func() (filebodyview.Reading, bool), read func(string) ReadingAddress) error {
	var spans []Span
	if t.Start != 0 {
		spans = []Span{{Side: t.Get("side"), Start: t.Start, End: t.End}}
	} else {
		pose, ok := mounted()
		if !ok {
			return fmt.Errorf("no_selection")
		}
		for _, span := range r.Selections(pose) {
			if strings.Contains(region, "/old/") && span.Side != "old" || strings.Contains(region, "/new/") && span.Side != "new" {
				continue
			}
			spans = append(spans, span)
		}
	}
	if len(spans) == 0 {
		return fmt.Errorf("no_selection")
	}
	items := []Data{}
	for _, span := range spans {
		target := read(span.Side)
		side, kind := "source", "file"
		var coords []int
		switch target.Kind {
		case "diff":
			side = target.Side
			kind = "diff-" + side
		case "source":
			if span.Side != "" && span.Side != "source" {
				return fmt.Errorf("invalid_side")
			}
		default:
			return fmt.Errorf("unsupported_page")
		}
		snapshot, available := r.Snapshot(kind)
		if !available {
			return fmt.Errorf("content_unavailable")
		}
		if target.Kind == "diff" {
			coords = filebodyview.CommentLines(r.Model.Document(), side == "old")
		}
		text, context, err := rangeLines(snapshot, coords, span, around)
		if err != nil {
			return err
		}

		loc, fixed := target.FixedAddress(repo, emptyTree)
		if !fixed {
			// Working lines keep their source coordinates and symbolic version.
			loc = GitAddress(repo, "blob/"+target.Path)
			switch target.Version {
			case "WORKTREE", "INDEX":
				loc = loc.With("version", strings.ToLower(target.Version))
			default:
				loc = loc.With("rev", target.Version)
			}
		}
		loc.Start, loc.End = span.Start, span.End
		items = append(items, Data{"side": side, "path": target.Path, "version": target.Version, "start": span.Start, "end": span.End, "text": strings.Join(text, "\n"), "context": context, "address": loc.String()})
	}
	if t.Start == 0 {
		out["selection"] = items
	} else {
		out["lines"] = items
	}
	return nil
}

func rangeLines(snapshot editor.Snapshot, coords []int, span Span, around int) ([]string, []string, error) {
	first, last := 0, snapshot.LineCount()
	if coords == nil {
		first = max(0, span.Start-around-1)
		last = min(last, span.End+around)
	}
	budget := automation.CLISourceBytes
	var text, context []string
	for i := first; i < last; i++ {
		n := i + 1
		if coords != nil {
			if i >= len(coords) {
				break
			}
			n = coords[i]
		}
		if n < max(1, span.Start-around) || n > span.End+around {
			continue
		}
		begin, end := snapshot.LineStart(i), snapshot.LineEnd(i)
		budget -= end - begin + 1
		if budget < 0 {
			return nil, nil, fmt.Errorf("source_too_large")
		}
		line := snapshot.Slice(begin, end)
		context = append(context, line)
		if n >= span.Start && n <= span.End {
			text = append(text, line)
		}
	}
	if len(text) != span.End-span.Start+1 {
		return nil, nil, fmt.Errorf("lines_unavailable")
	}

	return text, context, nil
}
