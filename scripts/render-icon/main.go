// Render the repository's code-native SVG using the same vector renderer as
// the app. This generates a build asset without a separate graphics runtime.
package main

import (
	"flag"
	"github.com/egoist/mygo/ui"
	"image/png"
	"os"
)

func main() {
	source := flag.String("source", "assets/icon-macos.svg", "SVG source")
	out := flag.String("out", "assets/icon-macos.png", "PNG output")
	flag.Parse()
	data, err := os.ReadFile(*source)
	must(err)
	vector, err := ui.ParseSVG(data)
	must(err)
	tt := ui.NewTester(func(c *ui.Context) { ui.Image(c, vector).Size(1024, 1024) }, 1024, 1024)
	f, err := os.Create(*out)
	must(err)
	err = png.Encode(f, tt.Image())
	closeErr := f.Close()
	must(err)
	must(closeErr)
}
func must(err error) {
	if err != nil {
		panic(err)
	}
}
