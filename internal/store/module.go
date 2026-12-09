package store

import "go.uber.org/fx"

// Module opens and migrates the database of the supplied Config, provides the
// pool and the Store, and closes the pool on stop.
var Module = fx.Module("store", fx.Provide(OpenPool, New))
