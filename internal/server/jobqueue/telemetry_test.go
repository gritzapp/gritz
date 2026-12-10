package jobqueue

import (
	"context"
	"testing"

	"github.com/riverqueue/river/rivertype"
	"github.com/riverqueue/rivercontrib/otelriver"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"gotest.tools/v3/assert"
	"gotest.tools/v3/assert/cmp"
)

func newTestTelemetry() (*telemetry, *tracetest.SpanRecorder, *sdktrace.TracerProvider) {
	recorder := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
	return &telemetry{otelriver.NewMiddleware(&otelriver.MiddlewareConfig{TracerProvider: tp})}, recorder, tp
}

func insertInner(context.Context) ([]*rivertype.JobInsertResult, error) { return nil, nil }

func TestTelemetryInsertMany(t *testing.T) {
	// Arrange
	tel, recorder, tp := newTestTelemetry()
	ctx, parent := tp.Tracer("test").Start(t.Context(), "request")

	// Act
	_, err := tel.InsertMany(ctx, []*rivertype.JobInsertParams{{Kind: "route_events"}}, insertInner)
	parent.End()

	// Assert
	assert.NilError(t, err)
	spans := recorder.Ended()
	assert.Assert(t, cmp.Len(spans, 2))
	assert.Equal(t, spans[0].Name(), "river.insert_many")
	assert.Equal(t, spans[0].Parent().SpanID(), parent.SpanContext().SpanID())
}

func TestTelemetryInsertMany_NoSpan(t *testing.T) {
	// Arrange
	tel, recorder, _ := newTestTelemetry()
	params := []*rivertype.JobInsertParams{{Kind: "fire_schedules"}}

	// Act
	_, err := tel.InsertMany(t.Context(), params, insertInner)

	// Assert
	assert.NilError(t, err)
	assert.Assert(t, cmp.Len(recorder.Ended(), 0))
}
