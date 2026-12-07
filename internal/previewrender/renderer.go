// Package previewrender uses MyGo's offscreen system web engine only for
// rendering diagrams/SVG to pixels. The application's visible UI stays native.
package previewrender

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

//go:embed assets/mermaid.min.js
var mermaid string

//go:embed render.js
var renderJS string

const document = `<!doctype html><html><head><meta charset="utf-8"><meta http-equiv="Content-Security-Policy" content="default-src 'none'; script-src 'none'; style-src 'unsafe-inline'; img-src data: blob:; font-src 'none'; connect-src 'none'; frame-src 'none'; object-src 'none'; base-uri 'none'; form-action 'none'"><style>html,body{margin:0;width:1600px;font-family:system-ui}#drawing{width:1600px}</style></head><body><div id="drawing"></div></body></html>`

type Request struct {
	Kind, Source string
	Dark         bool
	PixelRatio   int
}

type Renderer struct {
	win      *mygo.Window
	ctx      context.Context
	cancel   context.CancelFunc
	once     sync.Once
	ready    chan struct{}
	gate     chan struct{}
	view     *mygo.WebView // published by closing ready
	initErr  error
	mu       sync.Mutex
	failure  error
	diagrams []encodedDiagram // only accessed while holding gate
}

// A tab may return to the same diagram after its decoded bitmap was released.
// Keep only compact PNGs here; consumers always decode their own native image.
type encodedDiagram struct {
	request Request
	png     []byte
}

const encodedDiagramBudget = 2 << 20

func (r *Renderer) cachedDiagram(req Request) []byte {
	if req.Kind != "mermaid" {
		return nil
	}
	for i, d := range r.diagrams {
		if d.request == req {
			copy(r.diagrams[i:], r.diagrams[i+1:])
			r.diagrams[len(r.diagrams)-1] = d
			return bytes.Clone(d.png)
		}
	}
	return nil
}
func (r *Renderer) rememberDiagram(req Request, png []byte) {
	if req.Kind != "mermaid" || len(png)+len(req.Source) > encodedDiagramBudget {
		return
	}
	size := len(png) + len(req.Source)
	first := len(r.diagrams)
	for first > 0 && len(r.diagrams)-first < 7 {
		d := r.diagrams[first-1]
		size += len(d.png) + len(d.request.Source)
		if size > encodedDiagramBudget {
			break
		}
		first--
	}
	n := copy(r.diagrams, r.diagrams[first:])
	clear(r.diagrams[n:])
	r.diagrams = append(r.diagrams[:n], encodedDiagram{req, bytes.Clone(png)})
}

func New(win *mygo.Window) *Renderer {
	ctx, cancel := context.WithCancel(context.Background())
	return &Renderer{win: win, ctx: ctx, cancel: cancel, ready: make(chan struct{}), gate: make(chan struct{}, 1)}
}
func (r *Renderer) Close() {
	if r != nil {
		r.cancel()
	}
}
func (r *Renderer) initialize() {
	defer close(r.ready)
	ctx, cancel := context.WithTimeout(r.ctx, 20*time.Second)
	defer cancel()
	view, err := r.win.NewWebView(mygo.WebViewOptions{})
	if err != nil {
		r.initErr = err
		return
	}
	r.view = view
	ready := make(chan struct{})
	var once sync.Once
	off := view.Page().OnDOMReady(func() { once.Do(func() { close(ready) }) })
	defer off()
	view.Page().OnWillNavigate(func(e *mygo.NavigateEvent) { e.PreventDefault() })
	view.Page().SetWindowOpenHandler(func(mygo.WindowOpenRequest) *mygo.WindowOptions { return nil })
	view.Page().LoadHTML(document, "")
	select {
	case <-ready:
	case <-ctx.Done():
		r.initErr = ctx.Err()
		view.Destroy()
		return
	}
	// Eval runs trusted bundled code, never repository source. It is deliberately
	// outside HTML scripts, which CSP denies. Source enters only as JSON data.
	// The pinned browser bundle declares this namespace with top-level var.
	// Eval wraps statements in an async function, so publish that one namespace
	// explicitly; leave the vendored source and its checksum unchanged.
	library := strings.Replace(mermaid, "var __esbuild_esm_mermaid_nm;", "var __esbuild_esm_mermaid_nm = globalThis.__esbuild_esm_mermaid_nm = {};", 1)
	_, r.initErr = view.Page().EvalContext(ctx, library+"\nglobalThis.xggitMermaid=globalThis.mermaid;\n"+renderJS+"\nreturn true;")
	if r.initErr != nil {
		view.Destroy()
	}
}
func (r *Renderer) Render(ctx context.Context, req Request) (*ui.Bitmap, error) {
	data, err := r.RenderData(ctx, req)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return ui.DecodeBitmap(data)
}

// RenderData returns owned PNG bytes, so consumers can create private native
// images without sharing a mutable Bitmap with the execution layer.
func (r *Renderer) RenderData(ctx context.Context, req Request) ([]byte, error) {
	if r == nil {
		return nil, errors.New("preview renderer unavailable")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := r.ctx.Err(); err != nil {
		return nil, err
	}
	if req.Kind != "svg" && req.Kind != "mermaid" {
		return nil, errors.New("unknown preview kind")
	}
	if len(req.Source) > 12<<20 || req.Kind == "mermaid" && len(req.Source) > 64<<10 {
		return nil, errors.New("preview source too large")
	}
	r.once.Do(func() { go r.initialize() })
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-r.ctx.Done():
		return nil, r.ctx.Err()
	case <-r.ready:
	}
	if r.initErr != nil {
		return nil, r.initErr
	}
	select {
	case r.gate <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-r.ctx.Done():
		return nil, r.ctx.Err()
	}
	type result struct {
		data []byte
		err  error
	}
	done := make(chan result, 1)
	go func() {
		defer func() { <-r.gate }()
		r.mu.Lock()
		failure := r.failure
		r.mu.Unlock()
		if failure != nil {
			done <- result{err: failure}
			return
		}
		if png := r.cachedDiagram(req); png != nil {
			done <- result{data: png}
			return
		}
		internal, cancel := context.WithTimeout(r.ctx, 15*time.Second)
		defer cancel()
		arg, _ := json.Marshal(req)
		value, err := r.view.Page().EvalContext(internal, "return await globalThis.xggitRender("+string(arg)+");")
		// An evaluation timeout does not stop browser JS. Retire this engine rather
		// than allow a later request to race an unfinished Mermaid render.
		if internal.Err() != nil {
			r.mu.Lock()
			r.failure = internal.Err()
			r.mu.Unlock()
			r.view.Destroy()
		}
		if err != nil {
			done <- result{err: err}
			return
		}
		if err := ctx.Err(); err != nil {
			done <- result{err: err}
			return
		}
		data, ok := value.(string)
		if !ok || !strings.HasPrefix(data, "data:image/png;base64,") {
			done <- result{err: errors.New("invalid preview result")}
			return
		}
		b, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(data, "data:image/png;base64,"))
		if err != nil {
			done <- result{err: err}
			return
		}
		if len(b) > 24<<20 {
			done <- result{err: fmt.Errorf("preview output too large")}
			return
		}
		r.rememberDiagram(req, b)
		done <- result{data: b}
	}()
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-r.ctx.Done():
		return nil, r.ctx.Err()
	case result := <-done:
		return result.data, result.err
	}
}
