package history

import (
	"reflect"
	"strings"
	"testing"
	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
)

func TestMetadataReadNeedsOneFixedRevisionAndTheSamePage(t *testing.T) {
	g := cmdkernel.Guard{PageIncarnation: 1}
	row := gitread.Commit{OID: strings.Repeat("a", 40), Parents: []string{"parent"}}
	if _, err := MetadataFor(g, gitread.Commit{OID: "HEAD"}); err == nil {
		t.Fatal("moving revision")
	}
	if _, err := MetadataFor(cmdkernel.Guard{}, row); err == nil {
		t.Fatal("closed")
	}
	read, err := MetadataFor(g, row)
	if err != nil {
		t.Fatal(err)
	}
	if !read.Matches(g, true, row.OID) || read.Matches(g, false, row.OID) || read.Matches(g, true, "other") || read.Matches(cmdkernel.Guard{PageIncarnation: 2}, true, row.OID) {
		t.Fatal("stale metadata")
	}
	out, err := read.Read(t.Context(), gitread.Placeholder("repo"))
	if err != nil || !reflect.DeepEqual(out, row) {
		t.Fatal(err, out)
	}
}

func TestMetadataReadDoesNotKeepTheLiveParentSlice(t *testing.T) {
	row := gitread.Commit{OID: strings.Repeat("f", 64), Parents: []string{"old"}}
	read, err := MetadataFor(cmdkernel.Guard{PageIncarnation: 1}, row)
	if err != nil {
		t.Fatal(err)
	}
	row.Parents[0] = "new"
	full, err := read.Read(t.Context(), gitread.Placeholder("repo"))
	if err != nil || full.Parents[0] != "old" {
		t.Fatal(err, full.Parents)
	}
}
