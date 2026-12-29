package otelx

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetrichttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/instrumentation"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/fx"
)

// Provider manages the OpenTelemetry trace and metric providers.
type Provider struct {
	tp *sdktrace.TracerProvider
	mp *sdkmetric.MeterProvider
}

// Shutdown gracefully shuts down the trace and metric providers.
func (p *Provider) Shutdown(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var errs []error
	if p.tp != nil {
		if err := p.tp.Shutdown(ctx); err != nil {
			errs = append(errs, err)
		}
	}
	if p.mp != nil {
		if err := p.mp.Shutdown(ctx); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// Params are Setup's dependencies.
type Params struct {
	fx.In

	// Context bounds the exporters' setup.
	Context context.Context
	// Lifecycle shuts the providers down on stop.
	Lifecycle fx.Lifecycle
}

// Setup initializes OpenTelemetry tracing and metrics, and appends their
// Shutdown to the Lifecycle.
// The OTLP exporters are configured via standard OTel environment variables
// (OTEL_EXPORTER_OTLP_ENDPOINT, OTEL_EXPORTER_OTLP_INSECURE, etc.).
// If OTEL_EXPORTER_OTLP_ENDPOINT is not set, Setup is a no-op.
func Setup(params Params) (*Provider, error) {
	if os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT") == "" {
		return &Provider{}, nil
	}
	ctx := params.Context
	traceExporter, err := otlptracehttp.New(ctx)
	if err != nil {
		return nil, err
	}
	tp := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(traceExporter),
		// River's periodic enqueuer inserts with no span, so its insert span
		// would be a childless root per tick.
		sdktrace.WithSampler(DropRoots("river.insert_many")),
	)
	otel.SetTracerProvider(tp)
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{},
		propagation.Baggage{},
	))

	metricExporter, err := otlpmetrichttp.New(ctx)
	if err != nil {
		return nil, err
	}
	mp := sdkmetric.NewMeterProvider(
		sdkmetric.WithReader(sdkmetric.NewPeriodicReader(metricExporter)),
		// Drop the peer attributes from otelconnect's RPC metrics. On the server,
		// net.peer.port is the client's ephemeral port, so leaving it in mints a new
		// metric stream per connection, and cumulative temporality re-exports every
		// stream forever. Views only apply to metrics, so spans keep the attributes.
		sdkmetric.WithView(sdkmetric.NewView(
			sdkmetric.Instrument{Scope: instrumentation.Scope{Name: "connectrpc.com/otelconnect"}},
			sdkmetric.Stream{
				AttributeFilter: attribute.NewDenyKeysFilter("net.peer.name", "net.peer.port"),
			},
		)),
	)
	otel.SetMeterProvider(mp)

	p := &Provider{tp: tp, mp: mp}
	params.Lifecycle.Append(fx.StopHook(p.Shutdown))
	return p, nil
}

// TraceResponseHeader is middleware that writes the OTel trace ID to a Traceresponse header.
// It must be wrapped by otelhttp.NewHandler so the span context is available.
func TraceResponseHeader(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sc := trace.SpanFromContext(r.Context()).SpanContext()
		if sc.HasTraceID() {
			w.Header().Set("Traceresponse", fmt.Sprintf("00-%s-%s-%s", sc.TraceID(), sc.SpanID(), sc.TraceFlags()))
		}
		next.ServeHTTP(w, r)
	})
}
