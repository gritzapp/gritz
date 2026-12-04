// Package protoconv converts models to and from their API proto messages.
//
// Each type has a pair of plain functions, XToProto and XFromProto, in a file
// named after the type. The package imports only model and the generated
// proto package, so the server, the runner and the driver can all use it.
package protoconv

// Map converts a slice of models with f, for list responses.
func Map[M, P any](models []M, f func(M) P) []P {
	pb := make([]P, len(models))
	for i, m := range models {
		pb[i] = f(m)
	}
	return pb
}
