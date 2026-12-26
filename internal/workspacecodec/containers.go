// Package workspacecodec translates detached values to and from the fixed
// workspace schema. It never applies live defaults or starts a read.
package workspacecodec

func Pointer[A, B any](v *A, convert func(A) B) *B {
	if v == nil {
		return nil
	}
	out := convert(*v)
	return &out
}

func Slice[A, B any](v []A, convert func(A) B) []B {
	if v == nil {
		return nil
	}
	out := make([]B, len(v))
	for i := range v {
		out[i] = convert(v[i])
	}
	return out
}

// RenameKeys also converts the keys between a named and a plain string.
func RenameKeys[Q, K ~string, A, B any](v map[K]A, convert func(A) B) map[Q]B {
	if v == nil {
		return nil
	}
	out := make(map[Q]B, len(v))
	for key, value := range v {
		out[Q(key)] = convert(value)
	}
	return out
}

func Map[K comparable, A, B any](v map[K]A, convert func(A) B) map[K]B {
	if v == nil {
		return nil
	}
	out := make(map[K]B, len(v))
	for key, value := range v {
		out[key] = convert(value)
	}
	return out
}

// Copy preserves omission independently of a value's zero value.
func Copy[T any](in *T) *T {
	if in == nil {
		return nil
	}
	v := *in
	return &v
}

// Optional and Records populate the output in place. The caller's input is
// read only. A table need not allocate a second copy of each large page.
func Optional[A, B any](in *A, fill func(*A, *B)) *B {
	if in == nil {
		return nil
	}
	v := new(B)
	fill(in, v)
	return v
}
func Records[A, B any](in []A, fill func(*A, *B)) []B {
	if in == nil {
		return nil
	}
	v := make([]B, len(in))
	for i := range in {
		fill(&in[i], &v[i])
	}
	return v
}
