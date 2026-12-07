package viewui

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// DrawSample describes native drawing only. It carries no business callbacks,
// resource handles or desired actions, and is never persisted.
type DrawSample struct {
	Count  int
	Last   time.Time
	MaxGap time.Duration
}

// DrawProbe reports the preceding native draw. The draw closure retains only
// component-local measurement state; the host receives a detached value.
func DrawProbe(c *ui.Context) DrawSample {
	state := ui.Local(c.Root(), "native-draw-probe", func() DrawSample { return DrawSample{} })
	ui.Box(c).Absolute().Left(0).Top(0).Size(1, 1).PassThrough().Draw(func(_ *ui.Painter, _ ui.Rect) {
		now := time.Now()
		if !state.Last.IsZero() {
			state.MaxGap = max(state.MaxGap, now.Sub(state.Last))
		}
		state.Last = now
		state.Count++
	})
	return DrawSample{Count: state.Count, Last: state.Last, MaxGap: state.MaxGap}
}
