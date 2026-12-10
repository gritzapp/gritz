package otelx

import (
	"fmt"
	"slices"

	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

// DropRoots returns a sampler that drops a span with no parent named one of
// names, and otherwise samples as ParentBased(AlwaysSample), the provider's
// default.
func DropRoots(names ...string) sdktrace.Sampler {
	return dropRoots{names: names, next: sdktrace.ParentBased(sdktrace.AlwaysSample())}
}

type dropRoots struct {
	names []string
	next  sdktrace.Sampler
}

func (s dropRoots) ShouldSample(p sdktrace.SamplingParameters) sdktrace.SamplingResult {
	if !trace.SpanContextFromContext(p.ParentContext).IsValid() && slices.Contains(s.names, p.Name) {
		return sdktrace.SamplingResult{Decision: sdktrace.Drop}
	}
	return s.next.ShouldSample(p)
}

func (s dropRoots) Description() string {
	return fmt.Sprintf("DropRoots{%v}+%s", s.names, s.next.Description())
}
