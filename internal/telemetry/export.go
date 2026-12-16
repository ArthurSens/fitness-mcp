package telemetry

import (
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"syscall"

	"go.opentelemetry.io/otel/attribute"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

func sdkDiagnosticAttribute(kv attribute.KeyValue) bool {
	switch kv.Key {
	case "otel.component.name", "otel.component.type", "http.response.status_code", "error.type":
		return true
	default:
		return false
	}
}

// Tag failures at the exporter boundary without changing retry, timeout,
// aggregation, shutdown, or errors.Is/As behavior in the OTLP exporters.
type metricExporter struct{ sdkmetric.Exporter }

func (e metricExporter) Export(ctx context.Context, data *metricdata.ResourceMetrics) error {
	return tagExportError("metrics", e.Exporter.Export(ctx, data))
}

type traceExporter struct{ sdktrace.SpanExporter }

func (e traceExporter) ExportSpans(ctx context.Context, spans []sdktrace.ReadOnlySpan) error {
	return tagExportError("traces", e.SpanExporter.ExportSpans(ctx, spans))
}

type exportError struct {
	signal string
	cause  error
}

func (e *exportError) Error() string     { return "telemetry: " + e.signal + " export failed" }
func (e *exportError) Unwrap() error     { return e.cause }
func (e *exportError) ErrorType() string { return exportErrorKind(e.cause) }

func tagExportError(signal string, err error) error {
	if err == nil {
		return nil
	}
	return &exportError{signal: signal, cause: err}
}

func reportExportError(w io.Writer, err error) {
	signal := "sdk"
	var tagged *exportError
	if errors.As(err, &tagged) {
		signal = tagged.signal
	}
	// Only fixed identifiers are printed. Never format err, which can contain
	// URLs, credentials, response bodies, or collector rejection messages.
	_, _ = fmt.Fprintf(w, "telemetry: export failed signal=%s error_type=%s\n", signal, exportErrorKind(err))
}

func exportErrorKind(err error) string {
	var dns *net.DNSError
	var timeout net.Error
	var authority x509.UnknownAuthorityError
	var certificate x509.CertificateInvalidError
	var typed interface{ ErrorType() string }
	switch {
	case errors.Is(err, context.Canceled):
		return "cancelled"
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	case errors.As(err, &dns):
		return "dns"
	case errors.As(err, &timeout) && timeout.Timeout():
		return "timeout"
	case errors.Is(err, syscall.ECONNREFUSED):
		return "connection_refused"
	case errors.Is(err, syscall.ECONNRESET):
		return "connection_reset"
	case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
		return "eof"
	case errors.As(err, &authority), errors.As(err, &certificate):
		return "tls"
	case errors.As(err, &typed) && typed.ErrorType() == "rejected":
		return "rejected"
	default:
		return "other"
	}
}
