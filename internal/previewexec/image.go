package previewexec

import (
	"context"

	"github.com/egoist/mygo/ui"
	"xggit/internal/previewexec/internal/read"
	"xggit/internal/previewrender"
)

func ImageExtension(name string) bool { return read.ImageExtension(name) }

func DecodeImage(data []byte) (*ui.Bitmap, error) { return read.DecodeImage(data) }

func RenderImage(ctx context.Context, renderer *previewrender.Renderer, name string, data []byte, density int) (*ui.Bitmap, error) {
	return read.RenderImage(ctx, renderer, name, data, density)
}

// RenderImageData returns immutable encoded pixels after the same decode limits.
// SVG is rasterized only by the execution layer; UI never receives a renderer.
func RenderImageData(ctx context.Context, renderer *previewrender.Renderer, name string, data []byte, density int) (string, error) {
	return read.RenderImageData(ctx, renderer, name, data, density)
}
