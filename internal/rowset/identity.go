package rowset

// Identity is a comparable handle to the first row in an immutable result.
// Selection and viewport changes keep it. A replacement gets a new backing
// array. A handle keeps that address live without giving out a writable row.
type Identity[T any] struct{ first *T }

func IdentityOf[T any](rows []T) Identity[T] {
	if len(rows) == 0 {
		return Identity[T]{}
	}
	return Identity[T]{&rows[0]}
}
