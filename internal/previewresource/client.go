// Package previewresource is the component-facing message protocol for derived
// resources. A Client owns channels only; it cannot access a repository, a
// renderer, writable application state, or a user-command execution.
package previewresource

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"time"

	"github.com/egoist/mygo/ui"
)

type Kind uint8

const (
	Image Kind = iota + 1
	Diagram
)

// Only an image created for this request crosses back to the component. It is
// component state, never a bitmap shared with the application's file model.
type Response struct {
	Bitmap *ui.Bitmap
	Error  string
	Code   string
}

type Request struct {
	Kind        Kind
	Destination string
	Source      string
	Dark        bool
	Deadline    int64
	Canceled    <-chan struct{}
	Hidden      <-chan struct{}
	Reply       chan<- Response
}

type Client struct {
	requests chan<- Request
	ready    <-chan struct{}
	done     <-chan struct{}
}

// NewPipe grants a client to an already-owned reading lifecycle. The execution
// owner retains the receiving end; clients have no way to retrieve that end.
func NewPipe(ready, done <-chan struct{}) (Client, <-chan Request) {
	if ready == nil || done == nil {
		return Client{}, nil
	}
	requests := make(chan Request, 16)
	return Client{requests: requests, ready: ready, done: done}, requests
}

func (c Client) Active() bool {
	if c.requests == nil || c.ready == nil || c.done == nil {
		return false
	}
	select {
	case <-c.done:
		return false
	default:
	}
	select {
	case <-c.ready:
		return true
	default:
		return false
	}
}

// LoadImage is also the SDK's image-loader method value. The receiver contains
// no executor or business-state reference hidden inside that callback.
func (c Client) LoadImage(destination string) (ui.ImageSource, error) {
	bitmap, err := c.request(Request{Kind: Image, Destination: destination}, 20*time.Second)
	if err != nil {
		return nil, err // do not return a typed nil ImageSource
	}
	return bitmap, nil
}

func (c Client) RenderDiagram(source string, dark bool) (*ui.Bitmap, error) {
	return c.RenderVisibleDiagram(source, dark, nil)
}

// RenderVisibleDiagram retires work when its viewport disappears. The slot
// remains charged until the execution owner replies or the document closes.
func (c Client) RenderVisibleDiagram(source string, dark bool, hidden <-chan struct{}) (*ui.Bitmap, error) {
	return c.request(Request{Kind: Diagram, Source: source, Dark: dark, Hidden: hidden}, 35*time.Second)
}

func (c Client) request(request Request, timeout time.Duration) (*ui.Bitmap, error) {
	if !c.Active() {
		return nil, context.Canceled
	}
	if len(request.Destination) > 4096 || len(request.Source) > 64<<10 {
		return nil, errors.New("预览资源请求过大")
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	reply := make(chan Response, 1)
	deadline, _ := ctx.Deadline()
	request.Reply, request.Canceled, request.Deadline = reply, ctx.Done(), deadline.UnixNano()
	select {
	case <-c.done:
		return nil, context.Canceled
	case <-ctx.Done():
		return nil, ctx.Err()
	case c.requests <- request:
	}
	select {
	case <-c.done:
		return nil, context.Canceled
	case <-ctx.Done():
		return nil, ctx.Err()
	case response := <-reply:
		// A response and invalidation may become ready at the same time.
		if !c.Active() {
			return nil, context.Canceled
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if response.Code != "" {
			switch response.Code {
			case "canceled":
				return nil, context.Canceled
			case "timeout":
				return nil, context.DeadlineExceeded
			case "missing":
				return nil, fmt.Errorf("%s: %w", response.Error, fs.ErrNotExist)
			default:
				return nil, errors.New(response.Error)
			}
		}
		if response.Bitmap == nil {
			return nil, errors.New("预览资源结果缺少图片")
		}
		return response.Bitmap, nil
	}
}
