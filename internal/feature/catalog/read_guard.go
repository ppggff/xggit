package catalog

import (
	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
)

// A catalog write or rebind still in progress owns its own guard. After
// publication, the original validation remains mandatory before the normal
// page checks. Neither of the probes is retained.
func BeforeReading(published bool, writing func() cmdkernel.Guard, valid func() error) (guard cmdkernel.Guard, done, stale bool) {
	if !published {
		return writing(), true, false
	}
	return cmdkernel.Guard{}, false, valid() != nil
}

// Protect the actual catalog selection as well as the query. Reload and
// activation can both be present, and each retains its original lane names.
func ReadingGuard(g cmdkernel.Guard, reload bool, selected uint64, q gitread.Query) cmdkernel.Guard {
	prefix := "catalog-reading-"
	if reload {
		prefix = "catalog-reload-"
	}
	g.Requests = append(g.Requests, cmdkernel.RequestFence{Lane: prefix + "choice", Generation: selected}, cmdkernel.RequestFence{Lane: prefix + "query:" + cmdkernel.Key(q)})
	return g
}
