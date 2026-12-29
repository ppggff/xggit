package files

import (
	"xggit/internal/cmdkernel"
	"xggit/internal/filetreeview"
)

type rowsKey struct {
	instance             uint64
	generation, stats    uint64
	count                int
	palette              string
	decorated, showStats bool
}

type RowProjection struct {
	rowsKey
	widest [2]string
	model  filetreeview.Snapshot
}

type Display struct {
	Frame
	Instance          uint64
	Location, Palette string
	Look              Look
	Style             filetreeview.Style
	Icons             []filetreeview.Icon
}

func (r RowProjection) Identity() rowsKey { return r.rowsKey }

// Project reuses only immutable rows. Actions, layout, focus and current
// reading are taken from the new frame, including a pending comparison.
func (r *RowProjection) Project(p Page, d Display) (filetreeview.Snapshot, Actions) {
	s := p.State
	d.Values.TargetKey = cmdkernel.Key([]any{d.Values.Scene, d.Location, p.Comparison, p.Mode, p.Side, p.Scope, s.Options().Order()})
	d.Values.Reading.Rows = s.Rows(d.Instance)
	values, actions := View(p, d.Frame)
	k := rowsKey{
		instance: d.Instance, generation: s.Generation(), stats: s.Counts(), count: s.Tree().RootCount(),
		palette: d.Palette, decorated: p.HasChanges(), showStats: p.Numbered(),
	}
	if r.rowsKey != k {
		model, widest := Rows(p, d.Look)
		*r = RowProjection{rowsKey: k, widest: widest, model: model}
	}
	values.AddedWidest, values.DeletedWidest = r.widest[0], r.widest[1]
	text := d.Text
	labels := map[string]string{}
	for _, key := range []string{"调整列布局", "拖动调整列宽", "调整文件名列宽", "排列", "状态", "行数", "文件列表", "二进制", "二进制文件不统计文本行数", "未读取行数；选择文件后更新，无明确比较的文件不统计", "文件行数 · 按当前比较与忽略空白设置统计；与单栏/双栏和上下文展开无关", "新增 %d 行", "删除 %d 行"} {
		labels[key] = text(key)
	}

	return r.model.Reframe(values, d.Style, d.Icons, labels), actions
}
