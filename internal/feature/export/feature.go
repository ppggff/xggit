package export

import (
	"context"
	"fmt"
	"io"
	"slices"

	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/gitread"
)

// Feature is everything exports add to the application.
func Feature() feature.Feature[Host] {
	text := func(name, title string) feature.Parameter {
		return feature.Parameter{Name: name, Title: title, Type: "string"}
	}
	choice := func(name, title string, values ...string) feature.Parameter {
		return feature.Parameter{Name: name, Title: title, Type: "string", Required: true, Enum: values}
	}
	return feature.Feature[Host]{
		Name: "export",
		Commands: []feature.Command[Host]{
			feature.NewExport(feature.Definition{
				ID: "results.export", Outcomes: feature.ExportFile(), Title: "保存历史或搜索结果", Action: "export", Parameters: []feature.Parameter{
					choice("mode", "导出范围", "all", "selected"), choice("format", "导出格式", "csv", "json"),
					text("repository", "仓库身份"), text("page", "页面 ID"), text("projectionToken", "结果版本"), text("selectionToken", "选集版本"),
				},
				Needs: feature.NeedsPage, Admission: feature.AdmitResolved, Availability: feature.AvailableBase, State: feature.StateExternalOutput, Result: feature.ResultExternal, Async: true,
			}, results),
			feature.NewExport(feature.Definition{
				ID: "artifact.export", Outcomes: feature.ExportFile(), Title: "保存 Diff 或 Patch", Action: "export", Parameters: []feature.Parameter{
					text("repository", "仓库身份"), text("page", "页面 ID"), text("revision", "预期内容摘要"),
				},
				Needs: feature.NeedsPage, Admission: feature.AdmitResolved, Availability: feature.AvailableBase, State: feature.StateExternalOutput, Result: feature.ResultExternal, Async: true,
			}, document),
		},
	}
}

// ready is the page that a command exports.
func ready(h Host) (Source, error) {
	s := h.Source()
	switch {
	case h.Exports().slot.Busy || h.Choosing():
		return s, fmt.Errorf("请等待当前保存任务结束或先取消")
	case !s.Window:
		return s, fmt.Errorf("此命令需要应用窗口")
	case s.Restoring:
		return s, fmt.Errorf("请等待页面恢复完成")
	}
	return s, nil
}

// newExport takes the content from make, in the background.
func newExport(h Host, s Source, name string, binding *gitread.Binding, summary feature.ExportSummary, content func(context.Context) ([]byte, error)) (feature.Export, error) {
	if binding == nil {
		var err error
		if binding, err = h.Bind(s.Location); err != nil {
			return feature.Export{}, err
		}
	}
	summary.Source = s.Owner
	return feature.Export{Name: name, Summary: summary, Binding: binding, Location: s.Location, Write: func(ctx context.Context, w io.Writer) error {
		data, err := content(ctx)
		if err != nil {
			return err
		}
		_, err = w.Write(data)
		return err
	}}, nil
}

type documentRequest struct {
	Repository string `json:"repository"`
	Page       string `json:"page"`
	Revision   string `json:"revision"`
}

func document(h Host, args documentRequest) (feature.Export, error) {
	s, err := ready(h)
	if err != nil {
		return feature.Export{}, err
	}
	d := s.Document
	if d == nil {
		return feature.Export{}, fmt.Errorf("Diff/Patch 尚未读取")
	}
	if args.Revision != "" && args.Revision != cmdkernel.Key(string(d.Text)) {
		return feature.Export{}, fmt.Errorf("产物内容已变化，请重新查询")
	}
	summary := feature.ExportSummary{Kind: "artifact", Mode: "all", Format: d.Kind, Revision: d.Revision}
	return newExport(h, s, d.Name, nil, summary, func(context.Context) ([]byte, error) { return d.Text, nil })
}

type resultsRequest struct {
	Mode       string `json:"mode"`
	Format     string `json:"format"`
	Repository string `json:"repository"`
	Page       string `json:"page"`
	Projection string `json:"projectionToken"`
	Selection  string `json:"selectionToken"`
}

func (r resultsRequest) selected() bool { return r.Mode == "selected" }

// outdated reports that the page has other results, or another selection, than
// the caller has seen.
func (r resultsRequest) outdated(results, selection string) bool {
	return r.Projection != "" && r.Projection != results || r.Selection != "" && r.Selection != selection
}

func results(h Host, args resultsRequest) (feature.Export, error) {
	s, err := ready(h)
	if err != nil {
		return feature.Export{}, err
	}
	if !slices.Contains([]string{"all", "selected"}, args.Mode) || !slices.Contains([]string{"csv", "json"}, args.Format) {
		return feature.Export{}, fmt.Errorf("导出范围或格式无效")
	}
	if s.Reading {
		return feature.Export{}, fmt.Errorf("请等待当前结果读取完成")
	}
	switch {
	case s.Matches != nil:
		return matches(h, s, args)
	case s.History != nil:
		return listed(h, s, args)
	}
	return feature.Export{}, fmt.Errorf("当前页面没有可导出的结果")
}

func matches(h Host, s Source, args resultsRequest) (feature.Export, error) {
	m := s.Matches
	if args.outdated(m.Token, m.SelectionToken) {
		return feature.Export{}, fmt.Errorf("结果或选集已变化，请重新查询")
	}
	rows := m.Rows(args.selected())
	if len(rows) == 0 {
		return feature.Export{}, fmt.Errorf("没有可导出的结果")
	}
	summary := feature.ExportSummary{Kind: s.Kind, Mode: args.Mode, Format: args.Format, Count: len(rows), Revision: m.Revision, SelectionKey: cmdkernel.Key(rows), QueryKey: cmdkernel.Key(struct {
		Revision, Text string
		Regexp         bool
	}{m.Revision, m.Text, m.Regexp})}
	return newExport(h, s, fileName("code-search", args.Format), nil, summary, func(context.Context) ([]byte, error) {
		return SearchFile(s.Repository, m.Revision, m.Text, m.Regexp, rows, args.Format)
	})
}

func listed(h Host, s Source, args resultsRequest) (feature.Export, error) {
	list := s.History
	if args.outdated(list.Token, list.SelectionToken) {
		return feature.Export{}, fmt.Errorf("历史或选集已变化，请重新查询")
	}
	rows := list.Rows(args.selected())
	if len(rows) == 0 {
		return feature.Export{}, fmt.Errorf("没有可导出的提交")
	}
	summary := feature.ExportSummary{Kind: s.Kind, Mode: args.Mode, Format: args.Format, Count: len(rows), QueryKey: cmdkernel.Key(list.Query)}
	if args.selected() {
		summary.SelectionKey = cmdkernel.Key(ids(rows))
	}
	all := listing{History: *list, rows: rows}
	var binding *gitread.Binding
	if args.selected() {
		all.Index = nil
	} else if all.Index != nil {
		summary.Count, summary.CountPending = all.Index.Len(), !all.Index.TotalKnown()
		if summary.CountPending {
			summary.Count = 0
		}
		binding = all.Index.Binding()
	}
	x, err := newExport(h, s, fileName("commits", args.Format), binding, summary, func(ctx context.Context) ([]byte, error) {
		commits, err := all.read(ctx)
		if err != nil {
			return nil, err
		}
		return HistoryFile(s.Repository, list.Query, commits, args.Format)
	})
	if err == nil && summary.CountPending {
		x.Count = func() int { return all.count }
	}
	return x, err
}

// listing reads what the page has not read of a list of commits.
type listing struct {
	History
	rows  []gitread.Commit
	count int // of the whole list, once it has been read
}

func (v *listing) read(ctx context.Context) ([]gitread.Commit, error) {
	commits := v.rows
	if v.Index != nil {
		whole := v.Index
		if !whole.TotalKnown() {
			var err error
			if whole, err = whole.Resolve(ctx, v.Repo, v.Query); err != nil {
				return nil, err
			}
			v.count = whole.Len()
		}
		var err error
		if commits, _, err = whole.Read(ctx, 0, 0); err != nil {
			return nil, err
		}
	}
	if slices.ContainsFunc(commits, func(c gitread.Commit) bool { return c.SummaryOnly }) {
		return v.Repo.CommitObjects(ctx, ids(commits))
	}
	return commits, nil
}

func ids(commits []gitread.Commit) []string {
	out := make([]string, len(commits))
	for i, c := range commits {
		out[i] = c.OID
	}
	return out
}
