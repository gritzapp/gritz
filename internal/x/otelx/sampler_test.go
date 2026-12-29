package otelx

import (
	"testing"

	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"gotest.tools/v3/assert"
	"gotest.tools/v3/assert/cmp"
)

func TestDropRoots_ListedRoot(t *testing.T) {
	// Arrange
	recorder := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder), sdktrace.WithSampler(DropRoots("dropped")))

	// Act
	_, span := tp.Tracer("test").Start(t.Context(), "dropped")
	span.End()

	// Assert
	assert.Assert(t, cmp.Len(recorder.Ended(), 0))
}

func TestDropRoots_ListedChild(t *testing.T) {
	// Arrange
	recorder := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder), sdktrace.WithSampler(DropRoots("dropped")))
	ctx, parent := tp.Tracer("test").Start(t.Context(), "parent")

	// Act
	_, span := tp.Tracer("test").Start(ctx, "dropped")
	span.End()
	parent.End()

	// Assert
	spans := recorder.Ended()
	assert.Assert(t, cmp.Len(spans, 2))
	assert.Equal(t, spans[0].Name(), "dropped")
	assert.Equal(t, spans[0].Parent().SpanID(), parent.SpanContext().SpanID())
}

func TestDropRoots_OtherRoot(t *testing.T) {
	// Arrange
	recorder := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder), sdktrace.WithSampler(DropRoots("dropped")))

	// Act
	_, span := tp.Tracer("test").Start(t.Context(), "other")
	span.End()

	// Assert
	spans := recorder.Ended()
	assert.Assert(t, cmp.Len(spans, 1))
	assert.Equal(t, spans[0].Name(), "other")
}
