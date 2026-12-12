package telemetry

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/metric"
	metricspb "go.opentelemetry.io/proto/otlp/collector/metrics/v1"
	tracepb "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	"google.golang.org/protobuf/proto"
)

func isolateEnv(t *testing.T) {
	t.Helper()
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		if strings.HasPrefix(key, "OTEL_") || key == "FITNESS_OTEL_ENABLED" {
			t.Setenv(key, "")
		}
	}
	tp, mp, eh := otel.GetTracerProvider(), otel.GetMeterProvider(), otel.GetErrorHandler()
	t.Cleanup(func() { otel.SetTracerProvider(tp); otel.SetMeterProvider(mp); otel.SetErrorHandler(eh) })
}

func TestDisabledAndInvalidConfiguration(t *testing.T) {
	isolateEnv(t)
	original := otel.GetTracerProvider()
	shutdown, err := Start(context.Background(), "test")
	if err != nil || shutdown(context.Background()) != nil || otel.GetTracerProvider() != original {
		t.Fatal("default must be disabled")
	}
	t.Setenv("FITNESS_OTEL_ENABLED", "true")
	t.Setenv("OTEL_SDK_DISABLED", "true")
	_, err = Start(context.Background(), "test")
	if err != nil || otel.GetTracerProvider() != original {
		t.Fatal("SDK disable ignored")
	}
	t.Setenv("OTEL_SDK_DISABLED", "")
	t.Setenv("OTEL_EXPORTER_OTLP_PROTOCOL", "grpc")
	_, err = Start(context.Background(), "test")
	if err == nil || otel.GetTracerProvider() != original {
		t.Fatal("unsupported protocol accepted")
	}
	t.Setenv("FITNESS_OTEL_ENABLED", "invalid")
	_, err = Start(context.Background(), "test")
	if err == nil {
		t.Fatal("invalid boolean accepted")
	}
}

func TestOTLPHTTPExportAndShutdown(t *testing.T) {
	isolateEnv(t)
	var mu sync.Mutex
	received := map[string]bool{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
			return
		}
		if r.Header.Get("X-Test") != "synthetic" {
			t.Error("configured headers not sent")
		}
		if r.Header.Get("Content-Type") != "application/x-protobuf" {
			t.Error("wrong encoding")
		}
		switch r.URL.Path {
		case "/v1/traces":
			var req tracepb.ExportTraceServiceRequest
			if err := proto.Unmarshal(body, &req); err != nil || len(req.ResourceSpans) != 1 {
				t.Error("invalid trace payload")
			}
		case "/v1/metrics":
			var req metricspb.ExportMetricsServiceRequest
			if err := proto.Unmarshal(body, &req); err != nil || len(req.ResourceMetrics) != 1 {
				t.Error("invalid metric payload")
			}
		default:
			t.Error("unexpected endpoint")
		}
		mu.Lock()
		received[r.URL.Path] = true
		mu.Unlock()
		w.Header().Set("Content-Type", "application/x-protobuf")
	}))
	defer server.Close()
	t.Setenv("FITNESS_OTEL_ENABLED", "true")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", server.URL)
	t.Setenv("OTEL_EXPORTER_OTLP_HEADERS", "X-Test=synthetic")
	t.Setenv("OTEL_METRIC_EXPORT_INTERVAL", "3600000")
	shutdown, err := Start(context.Background(), "test")
	if err != nil {
		t.Fatal(err)
	}
	ctx, span := otel.Tracer("test").Start(context.Background(), "synthetic")
	span.End()
	h, err := otel.Meter("test").Float64Histogram("test.duration")
	if err != nil {
		t.Fatal(err)
	}
	h.Record(ctx, 1, metric.WithAttributes())
	flush, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := shutdown(flush); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	if !received["/v1/traces"] || !received["/v1/metrics"] {
		t.Fatalf("missing exports: %v", received)
	}
}

func TestCollectorFailureDoesNotChangeOperation(t *testing.T) {
	isolateEnv(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "synthetic collector failure", http.StatusBadRequest)
	}))
	defer server.Close()
	t.Setenv("FITNESS_OTEL_ENABLED", "true")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", server.URL)
	shutdown, err := Start(context.Background(), "test")
	if err != nil {
		t.Fatal(err)
	}
	want := &mcp.CallToolResult{}
	handler := Middleware(otel.GetTracerProvider(), otel.GetMeterProvider())(func(context.Context, string, mcp.Request) (mcp.Result, error) { return want, nil })
	got, err := handler(context.Background(), "tools/call", &mcp.CallToolRequest{Params: &mcp.CallToolParamsRaw{Name: "diet_test"}})
	if got != want || err != nil {
		t.Fatal("collector failure changed operation", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := shutdown(ctx); err == nil {
		t.Fatal("expected failed export on shutdown")
	}
}
