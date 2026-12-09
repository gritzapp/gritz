package otelx

import "go.uber.org/fx"

// Module sets up OpenTelemetry, configured with OTEL_EXPORTER_OTLP_ENDPOINT
// (a no-op without it), and flushes it on stop.
var Module = fx.Module("otelx", fx.Provide(Setup))
