package diagnostic

import "context"

type actionKey struct{}

func WithAction(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, actionKey{}, id)
}
func Identity(ctx context.Context) (string, uint64) {
	if p, ok := ctx.Value(parentKey{}).(parent); ok {
		return p.run, p.id
	}
	return "", 0
}
