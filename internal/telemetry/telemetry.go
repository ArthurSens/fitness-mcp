// Package telemetry provides optional, payload-free MCP observability.
package telemetry

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetrichttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

// Start enables OTLP/HTTP protobuf export only when FITNESS_OTEL_ENABLED=true.
// Exporters consume the standard OTEL_EXPORTER_OTLP_* environment variables.
// Returned cleanup must use a fresh context after the serving context is canceled.
func Start(ctx context.Context, version string) (func(context.Context) error, error) {
	noop := func(context.Context) error { return nil }
	enabled, err := strconv.ParseBool(env("FITNESS_OTEL_ENABLED", "false"))
	if err != nil {
		return noop, fmt.Errorf("FITNESS_OTEL_ENABLED must be a boolean")
	}
	disabled, _ := strconv.ParseBool(os.Getenv("OTEL_SDK_DISABLED"))
	if !enabled || disabled {
		return noop, nil
	}
	for _, signal := range []string{"", "TRACES_", "METRICS_"} {
		if p := os.Getenv("OTEL_EXPORTER_OTLP_" + signal + "PROTOCOL"); p != "" && p != "http/protobuf" {
			return noop, fmt.Errorf("telemetry supports only OTLP http/protobuf")
		}
	}
	// Never print exporter errors, which may contain endpoint credentials or bodies.
	otel.SetErrorHandler(otel.ErrorHandlerFunc(func(err error) { reportExportError(os.Stderr, err) }))
	res := resource.NewWithAttributes("", attribute.String("service.name", env("OTEL_SERVICE_NAME", "fitness-mcp")), attribute.String("service.version", version))
	te, err := otlptracehttp.New(ctx)
	if err != nil {
		return noop, fmt.Errorf("telemetry: cannot initialize trace exporter")
	}
	me, err := otlpmetrichttp.New(ctx)
	if err != nil {
		_ = te.Shutdown(ctx)
		return noop, fmt.Errorf("telemetry: cannot initialize metric exporter")
	}
	tp := sdktrace.NewTracerProvider(sdktrace.WithResource(res), sdktrace.WithBatcher(traceExporter{te}))
	mp := sdkmetric.NewMeterProvider(
		sdkmetric.WithResource(res),
		sdkmetric.WithReader(sdkmetric.NewPeriodicReader(metricExporter{me})),
		// SDK self-observability is opt-in via OTEL_GO_X_OBSERVABILITY.
		// Keep component, HTTP status and error categories; omit endpoint addresses.
		sdkmetric.WithView(sdkmetric.NewView(sdkmetric.Instrument{Name: "otel.sdk.*"}, sdkmetric.Stream{AttributeFilter: sdkDiagnosticAttribute})),
	)
	otel.SetTracerProvider(tp)
	otel.SetMeterProvider(mp)
	return func(ctx context.Context) error { return errors.Join(mp.Shutdown(ctx), tp.Shutdown(ctx)) }, nil
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// ShutdownTimeout bounds exit even when the collector is unreachable.
const ShutdownTimeout = 5 * time.Second
