package commandaudit

import (
	"strings"
	"testing"
)

func TestPublishedFileObjectsCannotBeReplacedThroughAliases(t *testing.T) {
	packages := loadControllers(t, map[string]string{
		"internal/feature/files/published.go": `package files
 type Directory struct { entries map[string]int }
 type Tree struct { rows []int }
 func List() *Directory {return nil}
 func Rows() *Tree {return nil}
 func internal(d *Directory) { *d = Directory{} }
 `,
		"internal/app/borrowed.go": `package app
 import "xggit/internal/feature/files"
 type Folder=files.Directory
 func directory(){ d:=files.List(); *d=files.Directory{} }
 func cached(){var d *Folder=files.List(); other:=d; (*other)=*files.List()}
 func tree(){ t:=files.Rows(); *t=files.Tree{} }
 func swap(){ d,t:=files.List(),files.Rows(); _,*d,*t=0,files.Directory{},files.Tree{} }
 func repeated(){d:=files.List();for _,*d=range []files.Directory{}{}}
 func read(){old:=files.List(); other:=*old; _=other; old=files.List(); _=old}
 `,
	})
	var r Report
	checkFeatureControllers(&r, packages)
	got := strings.Join(r.Violations, "\n") + "\n"
	for _, name := range []string{"directory", "cached", "tree", "swap", "repeated"} {
		if !strings.Contains(got, ":"+name+"\n") {
			t.Error("allowed changing a published value", name)
		}
	}
	if strings.Contains(got, ":read\n") || strings.Contains(got, ":internal\n") {
		t.Error(got)
	}
}
