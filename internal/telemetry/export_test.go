package telemetry

import (
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"strings"
	"syscall"
	"testing"

	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

type syntheticRejection struct{}

func (syntheticRejection) Error() string     { return "PRIVATE collector rejection body" }
func (syntheticRejection) ErrorType() string { return "rejected" }

type syntheticUnknown struct{}

func (syntheticUnknown) Error() string     { return "PRIVATE SDK error" }
func (syntheticUnknown) ErrorType() string { return "PRIVATE label" }

func TestExportDiagnosticsRedactErrors(t *testing.T) {
	for _, tt := range []struct {
		name string
		err  error
		kind string
	}{
		{"cancel", context.Canceled, "cancelled"},
		{"deadline", context.DeadlineExceeded, "timeout"},
		{"dns", &net.DNSError{Name: "PRIVATE.hostname", Err: "PRIVATE"}, "dns"},
		{"refused", syscall.ECONNREFUSED, "connection_refused"},
		{"reset", syscall.ECONNRESET, "connection_reset"},
		{"eof", io.ErrUnexpectedEOF, "eof"},
		{"certificate", x509.UnknownAuthorityError{}, "tls"},
		{"rejected", syntheticRejection{}, "rejected"},
		{"unknown type", syntheticUnknown{}, "other"},
		{"unknown message", errors.New("PRIVATE URL headers response"), "other"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cause := &url.Error{Op: "Post", URL: "https://PRIVATE:PRIVATE@PRIVATE/", Err: tt.err}
			err := tagExportError("metrics", fmt.Errorf("PRIVATE outer: %w", cause))
			var out strings.Builder
			reportExportError(&out, errors.Join(errors.New("PRIVATE"), err))
			want := "telemetry: export failed signal=metrics error_type=" + tt.kind + "\n"
			if out.String() != want {
				t.Fatalf("unsafe or incorrect diagnostic: %q", out.String())
			}
			if !errors.Is(err, cause) {
				t.Fatal("export diagnostic hid the original error chain")
			}
			var tagged *exportError
			if !errors.As(err, &tagged) || tagged.ErrorType() != tt.kind || strings.Contains(err.Error(), "PRIVATE") {
				t.Fatal("export error is not safely classified")
			}
		})
	}
}

type failingMetricExporter struct{ sdkmetric.Exporter }

func (failingMetricExporter) Export(context.Context, *metricdata.ResourceMetrics) error {
	return context.DeadlineExceeded
}

type failingTraceExporter struct{ sdktrace.SpanExporter }

func (failingTraceExporter) ExportSpans(context.Context, []sdktrace.ReadOnlySpan) error {
	return context.DeadlineExceeded
}

func TestExportBoundariesPreserveFailureAndSignal(t *testing.T) {
	metricErr := (metricExporter{failingMetricExporter{}}).Export(context.Background(), nil)
	traceErr := (traceExporter{failingTraceExporter{}}).ExportSpans(context.Background(), nil)
	for signal, err := range map[string]error{"metrics": metricErr, "traces": traceErr} {
		var out strings.Builder
		reportExportError(&out, err)
		if !strings.Contains(out.String(), "signal="+signal+" error_type=timeout") || !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("export boundary lost its signal or error: %q", out.String())
		}
	}
	if tagExportError("metrics", nil) != nil {
		t.Fatal("successful export was changed")
	}
}
