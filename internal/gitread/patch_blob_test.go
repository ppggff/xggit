package gitread

import (
	"crypto/sha1"
	"crypto/sha256"
	"fmt"
	"testing"
)

func TestVerifiedPatchBlobUsesExactSelectedGitBytes(t *testing.T) {
	const patch = "diff --git a/f b/f\n--- a/f\n+++ b/f\n@@ -1,3 +1,3 @@\n first\r\n-old\n+new\n \n"
	for _, old := range []bool{false, true} {
		want := "first\r\nnew\n\n"
		if old {
			want = "first\r\nold\n\n"
		}
		object := []byte(fmt.Sprintf("blob %d\x00%s", len(want), want))
		for _, id := range []string{fmt.Sprintf("%x", sha1.Sum(object)), fmt.Sprintf("%x", sha256.Sum256(object))} {
			got, ok := VerifiedPatchBlob([]byte(patch), old, int64(len(want)), id)
			if !ok || string(got) != want {
				t.Fatal(old, id, ok, string(got))
			}
			if _, ok := VerifiedPatchBlob([]byte(patch), !old, int64(len(want)), id); ok {
				t.Fatal("wrong side accepted")
			}
			for _, invalid := range []string{"Binary files differ\n", patch + "\\ No newline at end of file\n", patch + " more\n"} {
				if _, ok := VerifiedPatchBlob([]byte(invalid), old, int64(len(want)), id); ok {
					t.Fatal("invalid patch used as a blob")
				}
			}
		}
	}
}
