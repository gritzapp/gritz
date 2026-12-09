package archiver

import "go.uber.org/fx"

// Module runs the auto-archive loop between start and stop, with the supplied
// Config. Include it only when the archiver is enabled.
var Module = fx.Module("archiver",
	fx.Provide(New),
	// Nothing else takes the Archiver: build it, so that its loop runs.
	fx.Invoke(func(*Archiver) {}),
)
