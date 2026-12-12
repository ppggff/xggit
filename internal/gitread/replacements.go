package gitread

import (
	"context"
	"strings"
)

// HasReplacements checks the default replace namespace used by our sanitized
// Git environment. A fixed object ID alone does not promise stable reads when
// refs/replace redirects its object; consumers must not cache such content.
func (r *Repo) HasReplacements(ctx context.Context) (bool, error) {
	return hasReplacements(r.Context(ctx), r.Path)
}

func hasReplacements(ctx context.Context, path string) (bool, error) {
	data, err := run(ctx, path, 4096, "for-each-ref", "--count=1", "--format=%(objectname)", "refs/replace/")
	return strings.TrimSpace(string(data)) != "", err
}

// A failed optional probe must only disable reuse. Git still supplies the
// authoritative records through the normal log command.
func originalHistoryObjects(ctx context.Context, path string) bool {
	replaced, err := hasReplacements(ctx, path)
	return err == nil && !replaced
}

type originalObjectsKey struct{}

// WithOriginalObjects pins a speculative local read to its original objects.
// Its caller must check live replace refs before using the result.
func (r *Repo) WithOriginalObjects(ctx context.Context) context.Context {
	return context.WithValue(ctx, originalObjectsKey{}, r.Path)
}
