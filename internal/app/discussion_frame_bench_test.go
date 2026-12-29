package app

import (
	"fmt"
	"testing"

	"xggit/internal/collaboration"
	"xggit/internal/feature/discussion"
	"xggit/internal/pagekind"
)

// Measure both the frequently rendered empty panel and a warm large list.
// Catalog/store setup and the first publication stay outside the frame loop.
func BenchmarkDiscussionFrame(b *testing.B) {
	for _, count := range []int{0, 1000} {
		b.Run(fmt.Sprint(count), func(b *testing.B) {
			a, s := frameCatalogFixture(b, 5)
			p := s.current()
			p.installPageState(p.WithKind(pagekind.Todo))
			p.installDiscussionState(discussion.Todo())
			store, err := collaboration.Open(b.TempDir())
			if err != nil {
				b.Fatal(err)
			}
			b.Cleanup(func() { store.Close() })
			a.collaboration.store = store
			space := a.collaborationSpace(s)
			state := store.Snapshot()
			for i := range count {
				id := fmt.Sprint(i + 1)
				state.Todos[id] = collaboration.Todo{ID: id, Space: space, Title: "Task " + id, Body: "first line\nsecond line", Status: "open", Updated: int64(i), Revision: 1}
			}
			if err := store.Commit(state.Revision, state); err != nil {
				b.Fatal(err)
			}
			m := a.collaborationModel(s, p, false, nil)
			if len(m.Entries) != count || m.Error != "" {
				b.Fatal(len(m.Entries), m.Error)
			}
			a.collaborationInputMount = a.bindCollaborationMount(s, p, &m, false)
			scene := m.Scene
			b.ReportAllocs()
			for b.Loop() {
				m := a.collaborationModel(s, p, false, nil)
				mount := a.bindCollaborationMount(s, p, &m, false)
				if m.Scene != scene || len(m.Entries) != count {
					b.Fatal("changed projection")
				}
				a.consumeCollaborationActions(mount, nil)
			}
		})
	}
}
