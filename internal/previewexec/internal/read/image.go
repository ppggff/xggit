package read

import (
	"bytes"
	"context"
	"errors"
	"image"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"
	"xggit/internal/previewrender"
)

func ImageExtension(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".svg", ".png", ".jpg", ".jpeg", ".gif", ".webp", ".bmp", ".tif", ".tiff":
		return true
	}
	return false
}

func validateImageSize(data []byte) error {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return err
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > 24_000_000 {
		return errors.New("图片超过 2400 万像素，已跳过预览")
	}
	return nil
}
func DecodeImage(data []byte) (*ui.Bitmap, error) {
	if err := validateImageSize(data); err != nil { return nil, err }
	return ui.DecodeBitmap(data)
}

func RenderImage(ctx context.Context, renderer *previewrender.Renderer, name string, data []byte, density int) (*ui.Bitmap, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if strings.EqualFold(filepath.Ext(name), ".svg") {
		return renderer.Render(ctx, previewrender.Request{Kind: "svg", Source: string(data), PixelRatio: density})
	}
	bitmap, err := DecodeImage(data)
	if canceled := ctx.Err(); canceled != nil {
		return nil, canceled
	}
	return bitmap, err
}

func RenderImageData(ctx context.Context,renderer *previewrender.Renderer,name string,data []byte,density int)(string,error){
 if err:=ctx.Err();err!=nil{return "",err}
 if strings.EqualFold(filepath.Ext(name),".svg"){
  pixels,err:=renderer.RenderData(ctx,previewrender.Request{Kind:"svg",Source:string(data),PixelRatio:density})
  if err!=nil{return "",err}
  data=pixels
 }
 if err:=validateImageSize(data);err!=nil{return "",err}
 // Validate the complete encoded body without constructing a native Bitmap.
 if _,_,err:=image.Decode(bytes.NewReader(data));err!=nil{return "",err}
 if err:=ctx.Err();err!=nil{return "",err}
 return string(data),nil
}
