// Package protoconv converts models to and from their API proto messages.
//
// Each type has a pair of plain functions, XToProto and XFromProto, in a file
// named after the type. The package imports only domain and the generated
// proto package, so the server, the runner and the driver can all use it.
package protoconv
