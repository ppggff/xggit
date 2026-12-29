package blame

import (
	"strconv"
	"strings"
	"testing"

	"xggit/internal/gitread"
	"xggit/internal/historyread"
)

// Both versions start with a freshly read slice of blame rows. Git time
// is excluded so an extra full copy remains visible.
func BenchmarkFixedFileDocument(b *testing.B) {
	req := historyread.FixedFileRequest{Kind: "blame", Path: "notes.txt", Revision: strings.Repeat("a", 40)}
	repo := &gitread.Repo{Path: "repo"}
	for _, n := range []int{32, 5000} {
		b.Run(strconv.Itoa(n), func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				result := historyread.FixedFileResult{Repo: repo, Lines: make([]gitread.BlameLine, n)}
				for j := range result.Lines {
					result.Lines[j] = gitread.BlameLine{OID: req.Revision, Line: j + 1, Text: "sample text"}
				}
				target, body, ok := TakeFixed(req, &result)
				if !ok || target.Row != -1 || body.Len() != n {
					b.Fatal(target, body.Len())
				}
			}
		})
	}
}
