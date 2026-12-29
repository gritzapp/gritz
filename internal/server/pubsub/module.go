package pubsub

import "go.uber.org/fx"

// Module provides the Postgres pubsub, on the store's pool, as the Publisher
// and the Subscriber. It takes the pool, so its listener starts after the pool
// is open and stops, ending every subscription, before the pool closes.
var Module = fx.Module("pubsub",
	fx.Provide(fx.Annotate(NewPostgresPubSub, fx.As(new(Publisher)), fx.As(new(Subscriber)))),
)

// LocalModule provides the local pubsub as the Publisher and the Subscriber,
// delivering notifications in process only. The e2e harness uses it in place
// of Module.
var LocalModule = fx.Module("pubsub",
	fx.Provide(fx.Annotate(NewLocalPubSub, fx.As(new(Publisher)), fx.As(new(Subscriber)))),
)
