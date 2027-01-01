package logs

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"xggit/internal/feature"
)

// opened shows the error output of the record that has one.
func opened(t *testing.T) *fakeHost {
	t.Helper()
	h := fixture(t)
	h.run(t, "diagnostics.select", `{"target":"`+h.key("2")+`"}`)
	h.run(t, "diagnostics.section", `{"section":"stderr"}`)
	return h
}

func TestCopyIsFrozenWhenPrepared(t *testing.T) {
	h := opened(t)
	l := &h.engine
	v, err := prepareCopy(h, ContentRequest{Scope: "section", ProjectionToken: l.Token(h.Run())})
	if err != nil {
		t.Fatal(err)
	}
	l.record.entry.Detail.Stderr[0] = '!'
	h.run(t, "diagnostics.section", `{"section":"stdout"}`)
	if want := payload([]byte{'e', 0, 255}); v.Text != want || v.Summary != (feature.ClipboardSummary{Kind: "log-section", Target: h.key("2") + "/stderr"}) {
		t.Fatal("copied what is shown now", v)
	}
	if v, err := prepareCopy(h, ContentRequest{Scope: "record"}); err != nil || !strings.Contains(v.Text, "Git detail JSON") || v.Summary.Target != h.key("2") {
		t.Fatal(v, err)
	}
	h.run(t, "diagnostics.filter", `{"kind":"app"}`)
	if v, err := prepareCopy(h, ContentRequest{Scope: "filtered"}); err != nil || !strings.HasPrefix(v.Text, "xggit diagnostics / ") || !strings.Contains(v.Text, "no repository") || !strings.Contains(v.Text, "load-history") || strings.Contains(v.Text, "timeout") {
		t.Fatal(v, err)
	}
}

func TestContentNeedsWhatItNames(t *testing.T) {
	h := fixture(t)
	refused := func(scopes ...string) {
		t.Helper()
		for _, scope := range scopes {
			if _, err := prepareCopy(h, ContentRequest{Scope: scope}); err == nil {
				t.Fatal("copied", scope)
			}
			if scope == "bundle" {
				continue
			}
			if _, err := prepareExport(h, ContentRequest{Scope: scope}); err == nil {
				t.Fatal("exported", scope)
			}
		}
	}
	refused("record", "section", "bundle", "other")
	h.run(t, "diagnostics.select", `{"target":"`+h.key("3")+`"}`)
	refused("section")
	h.env.Clipboard, h.env.Saving = false, true
	refused("filtered", "record")
}

func TestExportWritesWhatWasPrepared(t *testing.T) {
	h := opened(t)
	l := &h.engine
	stderr := bytes.Clone(l.record.entry.Detail.Stderr)
	report, err := prepareCopy(h, ContentRequest{Scope: "filtered"})
	if err != nil {
		t.Fatal(err)
	}
	prepared := map[string]feature.Export{}
	for _, scope := range []string{"record", "section", "filtered", "bundle"} {
		if prepared[scope], err = prepareExport(h, ContentRequest{Scope: scope}); err != nil {
			t.Fatal(scope, err)
		}
	}
	l.record.entry.Detail.Stderr[0] = '!'
	l.content.entries[2].Detail.Stderr[0] = '!'
	h.run(t, "diagnostics.filter", `{"query":"nothing"}`)
	for scope, v := range prepared {
		var out bytes.Buffer
		if err := v.Write(context.Background(), &out); err != nil {
			t.Fatal(scope, err)
		}
		switch scope {
		case "record":
			if out.Bytes()[out.Len()-1] == '\n' || !strings.Contains(out.String(), `"Stderr": "ZQD/"`) || v.Name != "xggit-log.json" {
				t.Fatal("record JSON changed", out.String())
			}
		case "section":
			if !bytes.Equal(out.Bytes(), stderr) || v.Name != "xggit-stderr.txt" || v.Summary.SelectionKey != h.key("2")+"/stderr" {
				t.Fatal("raw bytes changed", out.Bytes(), v.Summary)
			}
		case "filtered":
			if out.String() != report.Text || v.Summary.Count != 4 {
				t.Fatal("filtered report changed", out.String())
			}
		case "bundle":
			if !strings.Contains(out.String(), h.store.Run()) || v.Summary.StoreRun != h.store.Run() {
				t.Fatal("bundle of another store")
			}
		}
		if err := v.Write(context.Background(), brokenWriter{}); err == nil {
			t.Fatal("ignored a write error:", scope)
		}
	}
	for _, scope := range []string{"filtered", "bundle"} {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if err := prepared[scope].Write(ctx, io.Discard); !errors.Is(err, context.Canceled) {
			t.Fatal("a canceled export went on:", scope, err)
		}
	}
	if err := h.store.CaptureExport("", time.Now()).WriteBundle(context.Background(), brokenWriter{}); err == nil {
		t.Fatal("ignored a write error")
	}
}

type brokenWriter struct{}

func (brokenWriter) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

func TestLogOperationsRejectLostServicesBeforeStarting(t *testing.T) {
	h := opened(t)
	store := h.store
	before := h.engine.Console()
	h.closing = true
	if _, err := prepareCancel(h, CancelRequest{Target: "read"}); err == nil || err.Error() != "应用正在关闭" {
		t.Fatal(err)
	}
	h.closing = false
	h.engine.task.Busy = true
	if _, err := prepareRefresh(h, Request{}); err == nil || !strings.Contains(err.Error(), "等待日志读取") {
		t.Fatal(err)
	}
	if _, err := prepareCancel(h, CancelRequest{Target: "missing"}); err == nil || !strings.Contains(err.Error(), "取消范围无效") || !h.engine.task.Busy {
		t.Fatal("invalid scope stopped a read", err)
	}
	h.engine.task.Busy = false
	q := ContentRequest{Scope: "record"}
	h.env.Window = false
	if _, err := prepareExport(h, q); err == nil || !strings.Contains(err.Error(), "需要应用窗口") {
		t.Fatal(err)
	}
	h.env.Window = true
	h.store = nil
	if _, err := prepareExport(h, q); err == nil || !strings.Contains(err.Error(), "存储不可用") {
		t.Fatal(err)
	}
	if _, err := prepareClean(h, CleanRequest{Mode: "expired"}); err == nil || !strings.Contains(err.Error(), "存储不可用") {
		t.Fatal(err)
	}
	h.store = store
	if _, err := prepareClean(h, CleanRequest{Mode: "missing"}); err == nil || !strings.Contains(err.Error(), "maintenance mode") {
		t.Fatal(err)
	}
	if len(h.work) != 0 || h.engine.Console() != before || h.exports.Busy {
		t.Fatal("rejected inspection altered console or work")
	}
}

func TestExportRefusesANonJSONTimestampBeforeWriting(t *testing.T) {
	h := opened(t)
	// A timestamp can be represented by time.Time outside the RFC 3339 range.
	h.engine.record.entry.Started = time.Date(10000, time.January, 1, 0, 0, 0, 0, time.UTC)
	v, err := prepareExport(h, ContentRequest{Scope: "record"})
	if err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	if err := v.Write(context.Background(), &output); err == nil || output.Len() != 0 {
		t.Fatal("partial record", err, output.Len())
	}
}
