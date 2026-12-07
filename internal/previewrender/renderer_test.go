package previewrender

import (
	"context"
	"errors"
	"testing"
)

func TestRenderRejectsInvalidAndCanceledRequestsBeforeEngine(t *testing.T) {
	r := New(nil)
	defer r.Close()
	for _, req := range []Request{{Kind: "html"}, {Kind: "mermaid", Source: string(make([]byte, 65537))}} {
		if _, err := r.Render(context.Background(), req); err == nil {
			t.Fatal("invalid request accepted")
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := r.Render(ctx, Request{Kind: "svg", Source: "<svg/>"}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	var absent *Renderer
	if _, err := absent.Render(context.Background(), Request{Kind: "svg"}); err == nil {
		t.Fatal("missing renderer accepted")
	}
}

func TestEncodedDiagramCacheBoundsAndOwnership(t *testing.T) {
	r := New(nil)
	defer r.Close()
	req := Request{Kind: "mermaid", Source: "a", PixelRatio: 2}
	png := []byte{1, 2, 3}
	r.rememberDiagram(req, png)
	png[0] = 9
	got := r.cachedDiagram(req)
	if len(got) != 3 || got[0] != 1 {
		t.Fatal("shared producer data")
	}
	got[0] = 8
	if r.cachedDiagram(req)[0] != 1 {
		t.Fatal("shared consumer data")
	}
	dark := req
	dark.Dark = true
	if r.cachedDiagram(dark) != nil {
		t.Fatal("theme collision")
	}
	for i := 0; i < 10; i++ {
		q := req
		q.Source += string(rune('A' + i))
		r.rememberDiagram(q, make([]byte, 500<<10))
	}
	n := 0
	for _, d := range r.diagrams {
		n += len(d.request.Source) + len(d.png)
	}
	if r.cachedDiagram(req) != nil || n > encodedDiagramBudget || len(r.diagrams) > 8 {
		t.Fatal("cache exceeded its budget")
	}
}
