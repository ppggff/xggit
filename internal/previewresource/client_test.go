package previewresource

import (
	"context"
	"errors"
	"image"
	"io/fs"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestClientTransfersOnlyComponentResultsAndRejectsInvalidation(t *testing.T) {
	done := make(chan struct{})
	ready := make(chan struct{})
	close(ready)
	client, requests := NewPipe(ready, done)
	bitmap := ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 3, 2)))
	result := make(chan error, 1)
	go func() {
		source, err := client.LoadImage("/assets/image.png")
		if err == nil && source != bitmap {
			err = errors.New("wrong component image")
		}
		result <- err
	}()
	request := <-requests
	if request.Kind != Image || request.Destination != "/assets/image.png" || request.Source != "" || request.Canceled == nil || request.Deadline <= time.Now().UnixNano() {
		t.Fatal("lost finite request")
	}
	request.Reply <- Response{Bitmap: bitmap}
	if err := <-result; err != nil {
		t.Fatal(err)
	}
	go func() { _, err := client.RenderDiagram("graph TD; A-->B", true); result <- err }()
	request = <-requests
	if request.Kind != Diagram || !request.Dark || request.Source != "graph TD; A-->B" {
		t.Fatal("wrong diagram request")
	}
	close(done)
	request.Reply <- Response{Bitmap: bitmap}
	if err := <-result; !errors.Is(err, context.Canceled) {
		t.Fatal("late image crossed invalidated client", err)
	}
	if source, err := client.LoadImage("x"); source != nil || !errors.Is(err, context.Canceled) {
		t.Fatal("invalid client returned typed nil or accepted request", source, err)
	}
}

func TestClientPreservesFailureClassesWithoutSharingErrorObjects(t *testing.T) {
	for code, want := range map[string]error{"missing": fs.ErrNotExist, "timeout": context.DeadlineExceeded, "canceled": context.Canceled} {
		t.Run(code, func(t *testing.T) {
			done := make(chan struct{})
			defer close(done)
			ready := make(chan struct{})
			close(ready)
			client, requests := NewPipe(ready, done)
			go func() { request := <-requests; request.Reply <- Response{Code: code, Error: "actual resource failure"} }()
			source, err := client.LoadImage("x")
			if source != nil || !errors.Is(err, want) {
				t.Fatal(source, err)
			}
		})
	}
	var zero Client
	if _, err := zero.RenderDiagram("graph TD", false); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
