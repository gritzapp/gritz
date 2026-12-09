package pubsub

import "go.uber.org/fx"

// Module provides the local pubsub as the Publisher and the Subscriber.
var Module = fx.Module("pubsub",
	fx.Provide(fx.Annotate(NewLocalPubSub, fx.As(new(Publisher)), fx.As(new(Subscriber)))),
)
