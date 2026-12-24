package logs

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"runtime"
	"slices"
	"time"

	"xggit/internal/cmdkernel"
	"xggit/internal/diagnostic"
	"xggit/internal/feature"
)

// ContentRequest is the arguments of diagnostics.copy and diagnostics.export.
type ContentRequest struct {
	Scope           string `json:"scope"`
	ProjectionToken string `json:"projectionToken,omitempty"`
}

func (l *Engine) admitContent(h Host, command string, args ContentRequest) error {
	if h.Closing() {
		return fmt.Errorf("应用正在关闭")
	}
	if err := admit(h, command, args.ProjectionToken); err != nil {
		return err
	}
	switch args.Scope {
	case "filtered":
		return nil
	case "bundle":
		if command == exportCommand {
			return nil
		}
	case "record", "section":
		if !l.State.DetailOpen() || !l.record.loaded {
			return fmt.Errorf("请先打开已加载的日志详情")
		}
		if args.Scope == "section" && l.record.entry.Detail == nil {
			return fmt.Errorf("此记录没有命令输出")
		}
		return nil
	}
	return fmt.Errorf("日志内容范围无效")
}

func prepareCopy(h Host, args ContentRequest) (feature.Copy, error) {
	l := h.Logs()
	if err := l.admitContent(h, copyCommand, args); err != nil {
		return feature.Copy{}, err
	}
	v := feature.Copy{Summary: feature.ClipboardSummary{Kind: "log-" + args.Scope, Target: Key(l.record.entry)}}
	switch args.Scope {
	case "record":
		v.Text = diagnostic.ExportText([]diagnostic.Entry{l.record.entry}, time.Now())
	case "section":
		v.Text = payload(sectionBytes(l.record.entry, l.State.section()))
		v.Summary.Target += "/" + l.State.section()
	default:
		v.Text = l.reportHeader(h) + diagnostic.ExportText(l.shown(), l.content.captured)
		v.Summary.Target = l.Token(h.Run())
	}
	return v, nil
}

func prepareExport(h Host, args ContentRequest) (feature.Export, error) {
	l, store := h.Logs(), h.Store()
	if err := l.admitContent(h, exportCommand, args); err != nil {
		return feature.Export{}, err
	}
	if !h.Environment().Window {
		return feature.Export{}, fmt.Errorf("此命令需要应用窗口")
	}
	if store == nil {
		return feature.Export{}, fmt.Errorf("日志存储不可用")
	}
	v := feature.Export{Summary: feature.ExportSummary{Kind: "diagnostics", Mode: args.Scope, Format: "txt", QueryKey: cmdkernel.Key(l.Console()), StoreRun: store.Run(), Captured: l.content.captured.Format(time.RFC3339Nano)}}
	switch args.Scope {
	case "record":
		e := diagnostic.CloneEntry(l.record.entry)
		v.Name = "xggit-log.json"
		v.Summary.Format, v.Summary.Count, v.Summary.SelectionKey = "json", 1, Key(e)
		v.Write = func(_ context.Context, out io.Writer) error {
			data, err := json.MarshalIndent(e, "", "  ")
			if err != nil {
				return err
			}
			_, err = out.Write(data)
			return err
		}
	case "section":
		section := l.State.section()
		data := slices.Clone(sectionBytes(l.record.entry, section))
		v.Name = "xggit-" + section + ".txt"
		v.Summary.Format, v.Summary.Count, v.Summary.SelectionKey = "raw", 1, Key(l.record.entry)+"/"+section
		v.Write = func(_ context.Context, out io.Writer) error {
			_, err := out.Write(data)
			return err
		}
	case "filtered":
		header, captured := l.reportHeader(h), l.content.captured
		entries := slices.Clone(l.shown())
		for i, e := range entries {
			entries[i] = diagnostic.CloneEntry(e)
		}
		v.Name, v.Summary.Count = "xggit-diagnostics.txt", len(entries)
		v.Write = func(ctx context.Context, out io.Writer) error {
			if _, err := io.WriteString(out, header); err != nil {
				return err
			}
			return diagnostic.WriteExport(ctx, out, entries, captured)
		}
	case "bundle":
		// How many records it holds is known only while it is written.
		cut := store.CaptureExport(h.Environment().Repository(), time.Now())
		m := cut.Metadata()
		v.Summary.StoreRun, v.Summary.CutID, v.Summary.Captured = m.Run, m.Cut, m.Captured.Format(time.RFC3339Nano)
		v.Name, v.Write = "xggit-diagnostic-bundle.txt", cut.WriteBundle
	}
	return v, nil
}

func (l *Engine) reportHeader(h Host) string {
	store := h.Store()
	return fmt.Sprintf("xggit diagnostics / %s %s / %s\nCurrent session: %s\nCurrent repository: %s\nPolicy: %+v; latest %d spans in console. Best effort; detailed records may contain Git arguments and content. Exit 1 may mean no match. Older unfinished spans are interrupted, not proof of a crash.\nStorage: %+v\n\n", runtime.GOOS, runtime.GOARCH, l.content.captured.Format(time.RFC3339), store.Run(), h.Environment().Repository(), store.Config(), diagnostic.ArchiveCapacity, store.Status())
}
