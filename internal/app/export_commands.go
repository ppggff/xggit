package app

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"time"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"

	"github.com/egoist/mygo"
)

type exportSummary struct {
	StoreRun     string          `json:"storeRun,omitempty"`
	CutID        uint64          `json:"cutId,omitempty"`
	Captured     string          `json:"captured,omitempty"`
	Kind         string          `json:"kind"`
	Mode         string          `json:"mode"`
	Format       string          `json:"format"`
	Source       cmdkernel.Owner `json:"source"`
	QueryKey     string          `json:"queryKey,omitempty"`
	SelectionKey string          `json:"selectionKey,omitempty"`
	Revision     string          `json:"revision,omitempty"`
	CountPending bool            `json:"countPending,omitempty"`
	Count        int             `json:"count"`
	Destination  string          `json:"destination,omitempty"`
	Bytes        int64           `json:"bytes"`
	Key          string          `json:"key,omitempty"`
}

var exportFact = cmdkernel.NewFact[exportSummary](220, "export")

type fileExportIntent struct {
	owner          *session
	generation     uint64
	name, location string
	destination    string
	resolvedCount  *atomic.Int64
	binding        *gitread.Binding
	produce        func(context.Context) ([]byte, error)
	stream         func(context.Context, io.Writer) error
	handoff        *exportHandoff
	target         cmdkernel.Target
}

func exportOf(e *cmdexec.Execution) *fileExportIntent { return cmdexec.ValueOf[fileExportIntent](e) }

func fileExportCommand(id string) bool {
	return id == "results.export" || id == "artifact.export" || id == "theme.export" || id == "diagnostics.export"
}
func (a *App) resolveFileExport(id string, args cmdexec.Args) (*fileExportIntent, error) {
	if id == "diagnostics.export" {
		return a.resolveDiagnosticExport(args)
	}
	if id == "theme.export" {
		return a.resolveThemeExport(args)
	}
	if a.closing || a.exportJob.Busy || a.chooseJob.Busy {
		return nil, fmt.Errorf("请等待当前保存任务结束或先取消")
	}
	if a.win == nil && a.uiPost == nil {
		return nil, fmt.Errorf("此命令需要应用窗口")
	}
	s, p, err := a.commandOwnerPage(args, func(p *page) bool { return p != nil })
	if err != nil {
		return nil, err
	}
	if p.restoreUnfinished() {
		return nil, fmt.Errorf("请等待页面恢复完成")
	}
	v := &fileExportIntent{owner: s, generation: a.exportJob.Seq + 1, location: p.repo.Location(), handoff: &exportHandoff{}}
	meta := &exportSummary{Kind: string(p.kind), Mode: args.Mode, Format: args.Format, Source: a.historyOwner(s, p)}
	exportFact.Set(&v.target, meta) // The export is application-owned; its frozen source may close.
	if id == "artifact.export" {
		if p.kind != pagekind.Artifact || p.fileJob.Busy || !p.hasSource() {
			return nil, fmt.Errorf("Diff/Patch 尚未读取")
		}
		data := slices.Clone(p.raw)
		if args.Revision != "" && args.Revision != clipboardKey(string(data)) {
			return nil, fmt.Errorf("产物内容已变化，请重新查询")
		}
		meta.Kind, meta.Mode, meta.Format = "artifact", "all", p.artifactKind
		meta.Revision = p.Comparison.New
		v.name = p.artifactName
		v.produce = func(context.Context) ([]byte, error) { return data, nil }
	} else {
		if args.Mode != "all" && args.Mode != "selected" || args.Format != "csv" && args.Format != "json" {
			return nil, fmt.Errorf("导出范围或格式无效")
		}
		if p.primaryJob.Busy {
			return nil, fmt.Errorf("请等待当前结果读取完成")
		}
		if p.kind == pagekind.Search {
			if args.ProjectionToken != "" && args.ProjectionToken != resultProjectionToken(p) || args.SelectionToken != "" && args.SelectionToken != resultSelectionToken(p) {
				return nil, fmt.Errorf("结果或选集已变化，请重新查询")
			}
			hits := slices.Clone(p.matches)
			if args.Mode == "selected" {
				hits = selectedMatches(p)
			}
			if len(hits) == 0 {
				return nil, fmt.Errorf("没有可导出的结果")
			}
			repo, rev, text, re := p.repo.Path, p.sourceRev, p.searchReading.text, p.searchReading.regexp
			meta.Count, meta.Revision = len(hits), rev
			meta.QueryKey = cmdkernel.Key(struct {
				Revision, Text string
				Regexp         bool
			}{rev, text, re})
			meta.SelectionKey = cmdkernel.Key(hits)
			v.name = exportName("code-search", args.Format)
			v.produce = func(context.Context) ([]byte, error) { return searchExport(repo, rev, text, re, hits, args.Format) }
		} else if hasHistory(p) {
			if args.ProjectionToken != "" && args.ProjectionToken != historyProjectionToken(p) || args.SelectionToken != "" && args.SelectionToken != historySelectionToken(p) {
				return nil, fmt.Errorf("历史或选集已变化，请重新查询")
			}
			q, repo, index := cloneUIQuery(p.query), p.repo.Path, p.historyIndex
			commits := slices.Clone(p.commits)
			if args.Mode == "selected" {
				commits = selectedHistory(p)
				index = nil
			}
			if len(commits) == 0 {
				return nil, fmt.Errorf("没有可导出的提交")
			}
			meta.Count = len(commits)
			if index != nil {
				meta.Count = index.Len()
				if !index.TotalKnown() {
					meta.Count = 0
					meta.CountPending = true
					v.resolvedCount = new(atomic.Int64)
				}
				v.binding = index.Binding()
			}
			meta.QueryKey = cmdkernel.Key(q)
			if args.Mode == "selected" {
				meta.SelectionKey = cmdkernel.Key(commitIDs(commits))
			}
			v.name = exportName("commits", args.Format)
			originalRepo, count := p.repo, v.resolvedCount
			v.produce = func(ctx context.Context) ([]byte, error) {
				cs := commits
				if index != nil {
					var err error
					complete := index
					if count != nil {
						complete, err = index.Resolve(ctx, originalRepo, q)
						if err != nil {
							return nil, err
						}
						count.Store(int64(complete.Len()))
					}
					cs, _, err = complete.Read(ctx, 0, 0)
					if err != nil {
						return nil, err
					}
				}
				if slices.ContainsFunc(cs, func(c gitread.Commit) bool { return c.SummaryOnly }) {
					var err error
					cs, err = originalRepo.CommitObjects(ctx, commitIDs(cs))
					if err != nil {
						return nil, err
					}
				}
				return historyExport(repo, q, cs, args.Format)
			}
		} else {
			return nil, fmt.Errorf("当前页面没有可导出的结果")
		}
	}
	if v.binding == nil {
		v.binding, err = a.bindingForTask(a.executionForLocation(v.location))
		if err != nil {
			return nil, err
		}
	}
	return v, nil
}
func commitIDs(cs []gitread.Commit) []string {
	ids := make([]string, len(cs))
	for i, c := range cs {
		ids[i] = c.OID
	}
	return ids
}
func (a *App) fileExportGuard(v *fileExportIntent) cmdkernel.Guard {
	if v == nil || a.closing || a.exportJob.Seq != v.generation {
		return cmdkernel.Guard{}
	}
	return cmdkernel.Guard{Requests: []cmdkernel.RequestFence{{Lane: "export", Generation: v.generation}}}
}
func (a *App) newFileExportExecution(result cmdexec.Result, v *fileExportIntent) (*cmdexec.Execution, error) {
	g := cmdkernel.Guard{Requests: []cmdkernel.RequestFence{{Lane: "export", Generation: v.generation}}}
	k, err := cmdkernel.New(context.Background(), cmdkernel.Start{ExecutionID: result.RequestID, CommandID: result.CommandID, Target: v.target, Guard: g, Binding: v.binding})
	if err != nil {
		return nil, err
	}
	e := cmdexec.New(result, k, v)
	k.OnTerminal = func() { v.handoff.discard(); v.produce = nil; v.stream = nil; v.owner = nil; v.binding = nil }
	return e, nil
}
func (a *App) applyFileExport(e *cmdexec.Execution) error {
	v := exportOf(e)
	if v == nil || v.handoff == nil || (v.produce == nil) == (v.stream == nil) {
		return fmt.Errorf("缺少正式导出内容合同")
	}
	if a.exportJob.Busy || a.exportJob.Seq+1 != v.generation {
		return fmt.Errorf("保存任务已变化，请重试")
	}
	a.exportNotice, a.error = "", ""
	home, _ := os.UserHomeDir()
	opts := mygo.SaveDialogOptions{Parent: a.win, Title: a.tr("导出"), DefaultPath: filepath.Join(home, "Downloads", v.name), CreateDirectories: true}
	save := mygo.Dialog.Save
	if a.exportSave != nil {
		save = a.exportSave
	}
	produce, stream, slot := v.produce, v.stream, v.handoff
	destination := v.destination
	work := func(ctx context.Context) (func(), error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if destination == "" {
			var err error
			destination, err = save(opts)
			if err != nil {
				return nil, err
			}
		}
		if destination == "" {
			return nil, context.Canceled
		}
		prepared, err := prepareExport(ctx, destination, func(ctx context.Context, w io.Writer) error {
			if stream != nil {
				return stream(ctx, w)
			}
			data, err := produce(ctx)
			if err != nil {
				return err
			}
			_, err = w.Write(data)
			return err
		})
		if err != nil {
			return nil, err
		}
		if err = slot.put(prepared); err != nil {
			return nil, err
		}
		return func() { a.commitFileExport(e) }, nil
	}
	if v.binding == nil {
		a.fileTask(&a.exportJob, "export-file", work)
	} else {
		a.taskNamed(&a.exportJob, v.location, "export-file", work)
	}
	if e.Result.CommandID == "diagnostics.export" {
		a.diagnostic.exportGeneration = a.exportJob.Seq
	}
	return nil
}
func (a *App) commitFileExport(e *cmdexec.Execution) {
	v := exportOf(e)
	p := v.handoff.take()
	if p == nil {
		return
	}
	defer p.discard()
	live := a.fileExportGuard(v)
	if !e.Kernel.Guard.Matches(live) || !e.Kernel.CheckContext() || a.commands.activeTask == nil || a.commands.activeTask.Execution != e {
		return
	}
	// One small final metadata operation is serialized on the UI owner. No UI
	// cancellation can interleave between this rename and its actual receipt.
	if err := p.install(v.destination != ""); err != nil {
		a.exportJob.Err = err.Error()
		a.exportJob.Result = "failed"
		a.commandContentFailure(err)
		return
	}
	before := v.target.Clone()
	after := before.Clone()
	exportFact.In(after).Destination = p.destination
	exportFact.In(after).Bytes = p.bytes
	if v.resolvedCount != nil {
		exportFact.In(after).Count = int(v.resolvedCount.Load())
		exportFact.In(after).CountPending = false
	}
	exportFact.In(after).Key = p.key
	err := a.commands.activeTask.Kernel.Commit(live, []cmdkernel.Effect{{Kind: "file.exported", Before: before, After: after}}, func() cmdkernel.StateToken {
		a.exportNotice = p.destination
		a.notices.observeExport(p.destination, time.Now())
		return a.uiStateToken()
	})
	if err != nil {
		a.commandContentFailure(err)
	}
}
