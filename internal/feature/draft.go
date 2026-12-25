package feature

import (
	"fmt"

	"xggit/internal/cmdkernel"
)

// DraftToken identifies what has been typed into one form of a panel. A command
// that changes the form can name it, so that it does not change a later one.
func DraftToken(run, panel, target string, draft any) string {
	return fmt.Sprintf("draft:%s:%s:%s:%s", run, panel, target, cmdkernel.Key(draft))
}
