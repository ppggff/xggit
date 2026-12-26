// Cross-feature coordination. Consult the declaration with the actual target selectors.
package app

import (
	"xggit/internal/cmdexec"
)

// An explicit owner is captured at admission, before choosing any tab.
func commandNeedsPage(d commandDefinition, args cmdexec.Args) bool {
	if d.form.page != nil {
		return d.form.page(args.Panel, args.Scope, args.Kind)
	}
	return d.page
}
