package pagerdutyserver

import "go.uber.org/fx"

// Module provides the PagerDuty webhook server, from the supplied Config.
var Module = fx.Module("pagerdutyserver", fx.Provide(New))
