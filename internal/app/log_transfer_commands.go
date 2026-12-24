package app

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"time"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/diagnostic"
)

func (a *App) validateDiagnosticTransfer(id string, args cmdexec.Args) error {
	if a.closing {
		return fmt.Errorf("应用正在关闭")
	}
	if id != "diagnostics.copy" && id != "diagnostics.export" {
		return fmt.Errorf("日志传输命令无效")
	}
	if reason := a.diagnosticCommandDisabled(id); reason != "" {
		return fmt.Errorf("%s", reason)
	}
	if args.ProjectionToken != "" && args.ProjectionToken != a.diagnosticConsoleToken() {
		return fmt.Errorf("日志控制台状态已变化，请重新查询")
	}
	if args.Scope != "record" && args.Scope != "section" && args.Scope != "filtered" && (id != "diagnostics.export" || args.Scope != "bundle") {
		return fmt.Errorf("日志内容范围无效")
	}
	if args.Scope == "record" || args.Scope == "section" {
		if !a.diagnostic.detailOpen || !a.diagnostic.detailLoaded {
			return fmt.Errorf("请先打开已加载的日志详情")
		}
		if args.Scope == "section" && a.diagnostic.detail.Detail == nil {
			return fmt.Errorf("此记录没有命令输出")
		}
	}
	return nil
}

func (a *App) resolveDiagnosticClipboard(args cmdexec.Args) (*clipboardIntent, error) {
	if err := a.validateDiagnosticTransfer("diagnostics.copy", args); err != nil {
		return nil, err
	}
	d := &a.diagnostic
	text, target := "", a.diagnosticConsoleToken()
	switch args.Scope {
	case "record":
		text, target = diagnostic.ExportText([]diagnostic.Entry{d.detail}, time.Now()), diagnosticKey(d.detail)
	case "section":
		text, target = diagnosticPayload(diagnosticSectionBytes(d.detail, d.detailSection)), diagnosticKey(d.detail)+"/"+diagnosticSectionID(d.detailSection)
	case "filtered":
		text = a.diagnosticReport()
	}
	v := &clipboardIntent{text: text}
	clipboardFact.Set(&v.target, &clipboardSummary{Kind: "log-" + args.Scope, Target: target, Bytes: len(text), Key: clipboardKey(text)})
	return v, nil
}

func (a *App) resolveDiagnosticExport(args cmdexec.Args) (*fileExportIntent, error) {
	if err := a.validateDiagnosticTransfer("diagnostics.export", args); err != nil {
		return nil, err
	}
	if a.win == nil && a.uiPost == nil {
		return nil, fmt.Errorf("此命令需要应用窗口")
	}
	if diagnostic.Default == nil {
		return nil, fmt.Errorf("日志存储不可用")
	}
	d := &a.diagnostic
	v := &fileExportIntent{generation: a.exportJob.Seq + 1, handoff: &exportHandoff{}}
	meta := &exportSummary{Kind: "diagnostics", Mode: args.Scope, Format: "txt", QueryKey: cmdkernel.Key(a.diagnosticConsoleState()), StoreRun: diagnostic.Default.Run(), Captured: d.captured.Format(time.RFC3339Nano)}
	exportFact.Set(&v.target, meta)
	switch args.Scope {
	case "record":
		e := diagnostic.CloneEntry(d.detail)
		meta.Format, meta.Count, meta.SelectionKey = "json", 1, diagnosticKey(e)
		v.name = "xggit-log.json"
		v.stream = func(ctx context.Context, out io.Writer) error {
			data, err := json.MarshalIndent(e, "", "  ")
			if err != nil {
				return err
			}
			_, err = (contextExportWriter{ctx, out}).Write(data)
			return err
		}
	case "section":
		section := diagnosticSectionID(d.detailSection)
		data := slices.Clone(diagnosticSectionBytes(d.detail, d.detailSection))
		meta.Format, meta.Count, meta.SelectionKey = "raw", 1, diagnosticKey(d.detail)+"/"+section
		v.name = "xggit-" + section + ".txt"
		v.stream = func(ctx context.Context, out io.Writer) error {
			_, err := (contextExportWriter{ctx, out}).Write(data)
			return err
		}
	case "filtered":
		header, captured := a.diagnosticReportHeader(), d.captured
		selected := a.filteredDiagnostics()
		entries := make([]diagnostic.Entry, len(selected))
		for i, e := range selected {
			entries[i] = diagnostic.CloneEntry(e)
		}
		meta.Count = len(entries)
		v.name = "xggit-diagnostics.txt"
		v.stream = func(ctx context.Context, out io.Writer) error {
			if _, err := (contextExportWriter{ctx, out}).Write([]byte(header)); err != nil {
				return err
			}
			return diagnostic.WriteExport(ctx, out, entries, captured)
		}
	case "bundle":
		cut := diagnostic.Default.CaptureExport(a.diagnosticCapabilities(), time.Now())
		metadata := cut.Metadata()
		meta.StoreRun, meta.CutID, meta.Captured = metadata.Run, metadata.Cut, metadata.Captured.Format(time.RFC3339Nano)
		// Count remains unknown until retained archive IO. Physical success is
		// recorded by file.exported bytes/hash, never an invented archive count.
		v.name, v.stream = "xggit-diagnostic-bundle.txt", cut.WriteBundle
	}
	return v, nil
}
