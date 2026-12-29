// Package slicex holds slice helpers missing from the standard library.
package slicex

// Map returns a new slice holding f applied to each element of s.
func Map[T, U any](s []T, f func(T) U) []U {
	out := make([]U, len(s))
	for i, v := range s {
		out[i] = f(v)
	}
	return out
}

// At returns the element of s at index i. A negative i counts back from the
// end, so -1 is the last element. It panics when i is out of range.
func At[T any](s []T, i int) T {
	if i < 0 {
		i += len(s)
	}
	return s[i]
}
