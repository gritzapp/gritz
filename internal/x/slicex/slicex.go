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
