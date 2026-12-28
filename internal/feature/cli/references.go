package cli

import (
	"xggit/internal/collaboration"
	"xggit/internal/sourceread"
)

const referenceLimit = 1024

// The ordered window of immutable records uses two stacks. Reverse the
// incoming stack once per window. Earlier windows still see their own records.
type referenceWindow struct {
	first, incoming *referenceLink
	count           int
}
type referenceLink struct {
	entry *registeredSource
	next  *referenceLink
}
type registeredSource struct {
	key   string
	value SourceReference
}

func (w referenceWindow) adding(entry *registeredSource) (referenceWindow, string) {
	expired := ""
	if w.count == referenceLimit {
		if w.first == nil {
			for row := w.incoming; row != nil; row = row.next {
				w.first = &referenceLink{row.entry, w.first}
			}
			w.incoming = nil
		}
		expired = w.first.entry.key
		w.first = w.first.next
		w.count--
	}
	w.incoming = &referenceLink{entry, w.incoming}
	w.count++
	return w, expired
}

// Use coordinates directly. A private span encoded in a generic JSON
// projection loses its fields and makes every range in a document collide.
type selectionKey struct {
	repository, document, side string
	pose, start, end           int
}

// ReferenceBook holds the current run's lookup indexes. Only the owner
// thread publishes records here. Background readers receive detached values,
// never the book or either map. The zero value is ready for a new run.
type ReferenceBook struct {
	window    referenceWindow
	byKey     map[string]*registeredSource
	selection map[selectionKey]string
}

// WorktreeHead is the only indirect field of the reference. Detach it
// on both sides of the registry, including pointers to empty strings.
func detachHead(v *sourceread.Reference) {
	if head := v.Target.WorktreeHead; head != nil {
		copy := *head
		v.Target.WorktreeHead = &copy
	}
}

func (b *ReferenceBook) Reference(key string) (SourceReference, error) {
	if r := b.byKey[key]; r != nil {
		v := r.value
		detachHead(&v.Reference)
		return v, nil
	}
	return SourceReference{}, TodoError("source_ref_expired", "source_ref_expired")
}

func (b *ReferenceBook) register(r *registeredSource) {
	detachHead(&r.value.Reference)
	next, expired := b.window.adding(r)
	if b.byKey == nil {
		b.byKey = make(map[string]*registeredSource)
	}
	if expired != "" {
		delete(b.byKey, expired)
	}
	b.byKey[r.key] = r
	b.window = next
}

func sourceKey(instance, repo string) string {
	return "xggit:" + instance + ":" + repo + ":git:" + collaboration.ID()
}

func (b *ReferenceBook) Remember(instance, repo string, binding SourceBinding, source *sourceread.Reference) string {
	if source == nil {
		return ""
	}
	key := sourceKey(instance, repo)
	b.register(&registeredSource{key, SourceReference{Repository: repo, Binding: binding, Reference: *source}})
	return key
}

func (b *ReferenceBook) Selection(instance, repo string, binding SourceBinding, source sourceread.Reference, document string, pose int, target ViewTarget) ViewTarget {
	key := selectionKey{repo, document, target.Side, pose, target.Start, target.End}
	old := b.selection[key]
	if cached := b.byKey[old]; cached != nil && cached.value.Binding == binding {
		target.Ref = old
		return target
	}
	target.Ref = sourceKey(instance, repo)
	b.register(&registeredSource{target.Ref, SourceReference{Repository: repo, Binding: binding, Reference: source, SelectionDocument: document, SelectionPose: pose, SelectionTarget: target}})
	if len(b.selection) >= referenceLimit || b.selection == nil {
		b.selection = map[selectionKey]string{}
	}
	b.selection[key] = target.Ref
	return target
}
