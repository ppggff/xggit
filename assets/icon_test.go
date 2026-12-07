package assets

import (
	"image/color"
	"image/png"
	"os"
	"testing"
)

func TestMacOSBundleIconHasOpaqueDarkCanvas(t *testing.T) {
	f, err := os.Open("icon-macos.png")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds().Dx() != 1024 || img.Bounds().Dy() != 1024 {
		t.Fatal(img.Bounds())
	}
	for y := 0; y < 1024; y++ {
		for x := 0; x < 1024; x++ {
			_, _, _, a := img.At(x, y).RGBA()
			if a != 65535 {
				t.Fatalf("transparent icon canvas at %d,%d", x, y)
			}
		}
	}
	for _, p := range [][2]int{{0, 0}, {1023, 0}, {0, 1023}, {1023, 1023}} {
		c := color.NRGBAModel.Convert(img.At(p[0], p[1])).(color.NRGBA)
		if c.R > 65 || c.G > 65 || c.B > 75 {
			t.Fatal("canvas gained a pale border", p, c)
		}
	}
}
