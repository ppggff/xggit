package read

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"sync"
	"sync/atomic"
	"time"

	"xggit/internal/diagnostic"
	"xggit/internal/gitread"
	"xggit/internal/previewrender"
	"xggit/internal/previewresource"
)

// Scope is a file-reading lifetime, independent of a user execution. Its
// repository descriptor is detached, its binding immutable, and its client
// grants only bounded image/diagram requests against this fixed document.
type Scope struct {
	identity           string
	repo               *gitread.Repo
	binding            *gitread.Binding
	revision, document string
	renderer           *previewrender.Renderer
	ctx                context.Context
	cancel             context.CancelFunc
	finished           chan struct{}
	ready              chan struct{}
	client             previewresource.Client
	requests           <-chan previewresource.Request
	start              sync.Once
}

var identity atomic.Uint64

func New(repo *gitread.Repo, binding *gitread.Binding, revision, document string, renderer *previewrender.Renderer) (*Scope, error) {
	if repo == nil || binding == nil || repo.Path == "" || revision == "" || document == "" {
		return nil, fmt.Errorf("派生读取缺少文件、版本或执行绑定")
	}
	endpoint := binding.Executor().SSH
	if (repo.Endpoint.Host == "") != (endpoint.Host == "") || repo.Endpoint.Host != "" && repo.Endpoint.ID() != endpoint.ID() {
		return nil, fmt.Errorf("派生读取的执行绑定与原仓库不匹配")
	}
	// Copy target metadata without the owner's private history caches. Endpoint's
	// intentionally shared transport remains an execution service; the client
	// receives neither the descriptor nor that service.
	frozen := &gitread.Repo{Endpoint: repo.Endpoint, Path: repo.Path, Common: repo.Common, Head: repo.Head, Branch: repo.Branch, EmptyTree: repo.EmptyTree, Bare: repo.Bare, Shallow: repo.Shallow, Capabilities: repo.Capabilities}
	ctx, cancel := context.WithCancel(context.Background())
	ready := make(chan struct{})
	client, requests := previewresource.NewPipe(ready, ctx.Done())
	s := &Scope{identity: fmt.Sprintf("resource:%d", identity.Add(1)), repo: frozen, binding: binding, revision: revision, document: document, renderer: renderer, ctx: ctx, cancel: cancel, finished: make(chan struct{}), ready: ready, client: client, requests: requests}
	return s, nil
}

func (s *Scope) Client() previewresource.Client { return s.client }
func (s *Scope) ID() string                     { return s.identity }
func (s *Scope) Start()                         { s.start.Do(func() { close(s.ready); go s.run() }) }
func (s *Scope) Close()                         { s.cancel(); s.Start() }
func (s *Scope) Done() <-chan struct{}          { return s.finished }

func (s *Scope) run() {
	var workers sync.WaitGroup
	defer close(s.finished)
	defer workers.Wait()
	slots := make(chan struct{}, 4)
	for {
		if s.ctx.Err() != nil {
			return
		}
		select {
		case <-s.ctx.Done():
			return
		case request := <-s.requests:
			if request.Reply == nil || request.Canceled == nil || request.Deadline <= 0 {
				continue
			}
			select {
			case <-s.ctx.Done():
				return
			case <-request.Canceled:
				continue
			case <-request.Hidden:
				select {
				case request.Reply <- previewresource.Response{Code: "canceled"}:
				case <-request.Canceled:
				case <-s.ctx.Done():
					return
				}
				continue
			case slots <- struct{}{}:
			}
			workers.Add(1)
			go func(request previewresource.Request) {
				defer workers.Done()
				defer func() { <-slots }()
				s.serve(request)
			}(request)
		}
	}
}

func (s *Scope) serve(request previewresource.Request) {
	lifetime, cancel := context.WithDeadline(s.ctx, time.Unix(0, request.Deadline))
	watchDone := make(chan struct{})
	go func() {
		defer close(watchDone)
		select {
		case <-request.Canceled:
			cancel()
		case <-request.Hidden:
			cancel()
		case <-lifetime.Done():
		}
	}()
	defer func() { cancel(); <-watchDone }()
	ctx := gitread.WithBinding(lifetime, s.binding)
	kind := "preview-resource"
	if request.Kind == previewresource.Diagram {
		kind = "preview-mermaid"
	}
	ctx, finish := diagnostic.Default.Begin(ctx, s.repo.Location(), "app", kind)
	response, err := s.read(ctx, request)
	if canceled := ctx.Err(); canceled != nil {
		response, err = previewresource.Response{}, canceled
	}
	result, code := gitread.ClassifyDiagnosticError(err)
	finish(result, code)
	if err != nil {
		response.Bitmap, response.Error = nil, err.Error()
		switch {
		case errors.Is(err, context.Canceled):
			response.Code = "canceled"
		case errors.Is(err, context.DeadlineExceeded):
			response.Code = "timeout"
		case errors.Is(err, fs.ErrNotExist):
			response.Code = "missing"
		default:
			response.Code = "failed"
		}
	}
	select {
	case <-s.ctx.Done():
	case <-request.Canceled:
	case request.Reply <- response:
	}
}

func (s *Scope) read(ctx context.Context, request previewresource.Request) (previewresource.Response, error) {
	var out previewresource.Response
	if err := ctx.Err(); err != nil {
		return out, err
	}
	switch request.Kind {
	case previewresource.Image:
		if len(request.Destination) > 4096 {
			return out, fmt.Errorf("预览资源路径过长")
		}
		name, err := previewresource.ResolvePath(s.document, request.Destination)
		if err != nil {
			return out, err
		}
		data, err := s.repo.Blob(ctx, s.revision, name, gitread.MaxBlob)
		if err != nil {
			return out, err
		}
		out.Bitmap, err = RenderImage(ctx, s.renderer, name, data, 1)
		return out, err
	case previewresource.Diagram:
		if len(request.Source) > 64<<10 {
			return out, fmt.Errorf("图表源码过大")
		}
		bitmap, err := s.renderer.Render(ctx, previewrender.Request{Kind: "mermaid", Source: request.Source, Dark: request.Dark, PixelRatio: 2})
		out.Bitmap = bitmap
		return out, err
	default:
		return out, fmt.Errorf("未知派生读取类型")
	}
}
