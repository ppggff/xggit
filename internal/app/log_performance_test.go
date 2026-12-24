package app

import (
	"bytes"
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"xggit/internal/diagnostic"
	"xggit/internal/feature/logs"
)

// Measures warmed UI construction/layout, not native paint or input latency.
func BenchmarkDiagnosticDetailFrame(b *testing.B) {
	for _, size := range []int{64 << 10, 1 << 20} {
		for _, binary := range []bool{false, true} {
			b.Run(fmt.Sprintf("bytes=%d/binary=%t", size, binary), func(b *testing.B) {
				body := bytes.Repeat([]byte("0123456789abcdef output line\n"), size/27+1)[:size]
				if binary {
					body[0] = 255
				}
				a := &App{prefs: defaults()}
				showLogRecord(a, diagnostic.Entry{ID: 1, Run: "fixture", Result: "ok", Started: time.Now(), Detail: &diagnostic.Detail{Executable: "git", Stdout: body, OutputBytes: int64(size)}}, "stdout")
				tt := ui.NewTester(func(c *ui.Context) { a.logRecordView(c) }, 1100, 800)
				tt.Frame()
				b.ReportAllocs()
				b.ResetTimer()
				for b.Loop() {
					tt.Frame()
				}
			})
		}
	}
}

func BenchmarkDiagnosticListFrame(b *testing.B) {
	for _, n := range []int{2000, 10000} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			a := &App{prefs: defaults()}
			setLogs(a, func(v *logs.Saved) { v.Diagnostics, v.DiagnosticSource, v.Logs.Query = true, "全部运行", "repo-1" })
			showLogs(a, manyLogs(n)...)
			tt := ui.NewTester(func(c *ui.Context) { a.logsView(c) }, 1100, 800)
			tt.Frame()
			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				tt.Frame()
			}
		})
	}
}

func BenchmarkDiagnosticDetailOpen(b *testing.B) {
	for _, size := range []int{64 << 10, 1 << 20} {
		b.Run(fmt.Sprint(size), func(b *testing.B) {
			body := bytes.Repeat([]byte("0123456789abcdef output line\n"), size/27+1)[:size]
			e := diagnostic.Entry{ID: 1, Run: "fixture", Result: "ok", Detail: &diagnostic.Detail{Executable: "git", Stdout: body}}
			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				a := &App{prefs: defaults()}
				showLogRecord(a, e, "stdout")
				ui.NewTester(func(c *ui.Context) { a.logRecordView(c) }, 1100, 800)
			}
		})
	}
}
