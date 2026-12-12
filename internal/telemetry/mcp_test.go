package telemetry

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
)

func TestMiddlewareOutcomesAndPrivacy(t *testing.T) {
	for _, tc := range []struct {
		name   string
		result mcp.Result
		err    error
		kind   string
	}{
		{name: "success", result: &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "private-result"}}}},
		{name: "tool failure", result: &mcp.CallToolResult{IsError: true}, kind: "_OTHER"},
		{name: "protocol failure", err: &jsonrpc.Error{Code: -32602, Message: "private-error"}, kind: "-32602"},
		{name: "timeout", err: context.DeadlineExceeded, kind: "timeout"},
		{name: "cancel", err: context.Canceled, kind: "cancelled"},
		{name: "internal", err: errors.New("private-error"), kind: "_OTHER"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			exp := tracetest.NewInMemoryExporter()
			tp := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exp))
			defer func() { _ = tp.Shutdown(context.Background()) }()
			reader := sdkmetric.NewManualReader()
			mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
			defer func() { _ = mp.Shutdown(context.Background()) }()
			const parentID = "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"
			req := &mcp.CallToolRequest{Params: &mcp.CallToolParamsRaw{Name: "diet_test", Arguments: json.RawMessage(`{"query":"private-argument"}`), Meta: mcp.Meta{"traceparent": parentID, "baggage": "private-baggage", "private-meta": "private-value"}}}
			handler := Middleware(tp, mp)(func(ctx context.Context, _ string, got mcp.Request) (mcp.Result, error) {
				if got != req || !trace.SpanContextFromContext(ctx).IsValid() {
					t.Fatal("request or context lost")
				}
				return tc.result, tc.err
			})
			res, err := handler(context.Background(), "tools/call", req)
			if res != tc.result || err != tc.err {
				t.Fatal("changed handler outcome")
			}
			spans := exp.GetSpans()
			if len(spans) != 1 {
				t.Fatalf("spans %d", len(spans))
			}
			span := spans[0]
			if span.SpanKind != trace.SpanKindServer || span.Parent.SpanID().String() != "00f067aa0ba902b7" || !span.Parent.IsRemote() {
				t.Fatalf("wrong parent/kind: %+v", span)
			}
			attrs := attribute.NewSet(span.Attributes...)
			if got, _ := attrs.Value("error.type"); got.AsString() != tc.kind {
				t.Fatalf("error type: %v", got)
			}
			if (span.Status.Code == codes.Error) != (tc.kind != "") {
				t.Fatal("wrong span status")
			}
			if tc.err == nil && span.Name != "tools/call diet_test" {
				t.Fatal(span.Name)
			}
			if len(span.Events) != 0 {
				t.Fatal("unexpected events")
			}
			var data metricdata.ResourceMetrics
			if err := reader.Collect(context.Background(), &data); err != nil {
				t.Fatal(err)
			}
			metric := data.ScopeMetrics[0].Metrics[0]
			hist := metric.Data.(metricdata.Histogram[float64])
			if metric.Name != "mcp.server.operation.duration" || metric.Unit != "s" || len(hist.DataPoints) != 1 || hist.DataPoints[0].Count != 1 {
				t.Fatalf("bad duration: %+v", metric)
			}
			for _, value := range []any{spans, data} {
				raw, err := json.Marshal(value)
				if err != nil {
					t.Fatal(err)
				}
				if strings.Contains(string(raw), "private-") {
					t.Fatalf("private data leaked: %s", raw)
				}
			}
		})
	}
}

func TestUnknownToolAndMethodAreNotLabels(t *testing.T) {
	exp := tracetest.NewInMemoryExporter()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exp))
	defer func() { _ = tp.Shutdown(context.Background()) }()
	mp := sdkmetric.NewMeterProvider()
	defer func() { _ = mp.Shutdown(context.Background()) }()
	s := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	s.AddReceivingMiddleware(Middleware(tp, mp))
	mcp.AddTool(s, &mcp.Tool{Name: "diet_test", Description: "Synthetic test"}, func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
		if !trace.SpanContextFromContext(ctx).IsValid() {
			t.Error("handler did not inherit the server span")
		}
		return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: "private-result"}}}, nil, nil
	})
	ctx := context.Background()
	st, ct := mcp.NewInMemoryTransports()
	ss, err := s.Connect(ctx, st, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ss.Close() }()
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cs.Close() }()
	if err := cs.Ping(ctx, nil); err != nil {
		t.Fatal(err)
	}
	res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "diet_test"})
	if err != nil || !res.IsError {
		t.Fatal("changed tool failure", err)
	}
	_, err = cs.CallTool(ctx, &mcp.CallToolParams{Name: "private-unknown-tool", Arguments: map[string]any{"secret": "private-argument"}})
	if err == nil {
		t.Fatal("unknown tool succeeded")
	}
	handler := Middleware(tp, mp)(func(context.Context, string, mcp.Request) (mcp.Result, error) {
		return nil, errors.New("private-error")
	})
	_, _ = handler(ctx, "private-method", &mcp.CallToolRequest{Params: &mcp.CallToolParamsRaw{}})
	spans := exp.GetSpans()
	found := false
	for _, span := range spans {
		if span.Name == "tools/call diet_test" {
			found = span.Status.Code == codes.Error
		}
	}
	if !found {
		t.Fatal("missing tool execution failure span")
	}
	raw, _ := json.Marshal(spans)
	if strings.Contains(string(raw), "private-") {
		t.Fatalf("leaked unknown name: %s", raw)
	}
	if spans[len(spans)-1].Name != "_OTHER" {
		t.Fatal("unbounded method")
	}
}
