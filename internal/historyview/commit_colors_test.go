package historyview

import (
	"fmt"
	"hash/fnv"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"xggit/internal/gitread"
	"xggit/internal/graph"
	"xggit/internal/historyrow"
)

func TestPublishedGraphColorsFollowKeysAcrossThemesAndCopies(t *testing.T) {
	cs := make([]gitread.Commit, 160)
	for i := range cs {
		cs[i].OID = fmt.Sprintf("%040x", i)
	}
	for i := range cs {
		if i+9 < len(cs) {
			cs[i].Parents = []string{cs[i+9].OID}
		}
		if i%13 == 0 && i+16 < len(cs) {
			cs[i].Parents = append(cs[i].Parents, cs[i+16].OID)
		}
	}
	cs[6].Parents = append([]string{"unknown"}, cs[6].Parents...)
	layout := graph.BuildIndexed(cs, nil)
	changed := layout.CloneRows()
	for i := range changed.Rows {
		changed.Rows[i].SetColorKey(fmt.Sprintf("custom/图/%d", i))
	}
	for _, l := range []graph.Layout{layout, changed, graph.BuildPublished(cs, map[string]bool{cs[0].OID: true})} {
		doc := historyrow.FromPublished(l, l.RowIndex(), nil, nil, nil, nil)
		for theme := range 2 {
			style := CommitStyle{Short: 9, Now: time.Unix(123, 0)}
			for i := range style.Palette {
				style.Palette[i] = ui.Color{R: byte(i + 1), G: byte(theme + 1), A: 255}
			}
			color := func(key string) ui.Color {
				h := fnv.New32a()
				h.Write([]byte(key))
				return style.Palette[h.Sum32()%uint32(len(style.Palette))]
			}
			rows := NewCommitRows(doc, style, nil)
			for i := range l.Rows {
				row := rows.Row(i)
				key := l.Rows[i].ColorKey()
				if row.Color != color(key) || row.Color != style.Color(key) {
					t.Fatal("node", theme, i)
				}
				for j, edge := range row.Edges {
					if edge.Color != color(l.Edge(i, j).Key) {
						t.Fatal("edge", theme, i, j)
					}
				}
			}
		}
	}
}
