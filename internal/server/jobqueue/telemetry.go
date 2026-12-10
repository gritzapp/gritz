package jobqueue

import (
	"context"

	"github.com/riverqueue/river/rivertype"
	"github.com/riverqueue/rivercontrib/otelriver"
	"go.opentelemetry.io/otel/trace"
)

// telemetry is River's OpenTelemetry plugin: a river.insert_many span around
// each insert, a river.work/<kind> span around each attempt, which the
// worker's store queries nest under, and River's job and fetch metrics. It
// installs no pgx tracer, so River's own pool stays untraced. Each job carries
// its inserter's trace context, and its work span links to the insert span.
type telemetry struct {
	*otelriver.Middleware
}

// newTelemetry returns the plugin on the global OpenTelemetry providers.
func newTelemetry() *telemetry {
	return &telemetry{otelriver.NewMiddleware(&otelriver.MiddlewareConfig{
		DurationUnit:                "ms",
		EnableTracePropagation:      true,
		EnableWorkSpanJobKindSuffix: true,
	})}
}

// InsertMany spans only inserts made under a span. The one inserter without
// one is River's periodic enqueuer, on River's untraced pool: its span would
// be a childless root per tick.
func (t *telemetry) InsertMany(
	ctx context.Context,
	params []*rivertype.JobInsertParams,
	doInner func(context.Context) ([]*rivertype.JobInsertResult, error),
) ([]*rivertype.JobInsertResult, error) {
	if !trace.SpanContextFromContext(ctx).IsValid() {
		return doInner(ctx)
	}
	return t.Middleware.InsertMany(ctx, params, doInner)
}
