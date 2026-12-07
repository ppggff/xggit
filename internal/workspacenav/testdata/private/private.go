// Deliberately ill-typed: external packages cannot mutate raw tab storage.
package private

import "xggit/internal/workspacenav"

func overwrite(t *workspacenav.Tabs[string]) {
	t.active = 1
	t.items[0] = "replacement"
}
