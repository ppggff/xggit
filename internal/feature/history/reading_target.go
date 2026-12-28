package history

import (
	"xggit/internal/cmdkernel"
)

// SetReadingTarget projects the original graph and loaded window. These
// are detached receipt values. They never identify a new live read.
func SetReadingTarget(target *cmdkernel.Target, graph *GraphSummary, revision string, load *Load, scope *ScopeChange) {
	if graph != nil {
		GraphFact.Set(target, graph)
		target.Revision = revision
	}
	if load != nil {
		w := load.Window()
		HistoryWindowFact.Set(target, &w)
	}
	if scope != nil {
		target.Reference = scope.Target()
	}
}
