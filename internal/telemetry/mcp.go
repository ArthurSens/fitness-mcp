package telemetry

import (
	"context"
	"errors"
	"reflect"
	"strconv"
	"time"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

// ConventionRevision pins the development MCP semantic conventions used here.
// https://github.com/open-telemetry/semantic-conventions-genai/blob/203e363943bd35b0f1d32cc9ba8bc17bb64b181d/docs/gen-ai/mcp.md
const ConventionRevision = "203e363943bd35b0f1d32cc9ba8bc17bb64b181d"

// Middleware records only bounded protocol metadata, never arguments, results,
// resource URIs, baggage, exception messages, or arbitrary request metadata.
func Middleware(tp trace.TracerProvider, mp metric.MeterProvider) mcp.Middleware {
	tracer := tp.Tracer("github.com/ArthurSens/fitness-mcp/internal/telemetry")
	duration, err := mp.Meter("github.com/ArthurSens/fitness-mcp/internal/telemetry").Float64Histogram("mcp.server.operation.duration", metric.WithUnit("s"), metric.WithDescription("Duration of MCP server operations"), metric.WithExplicitBucketBoundaries(.005, .01, .025, .05, .075, .1, .25, .5, .75, 1, 2.5, 5, 7.5, 10))
	if err != nil {
		panic(err)
	} // Static instrument definition is a programming invariant.
	return func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
			started := time.Now()
			// Only the methods supported by this server are named; arbitrary method
			// strings must not become span names or metric labels.
			name := method
			switch method {
			case "initialize", "notifications/initialized", "notifications/cancelled", "notifications/progress", "ping", "tools/list", "tools/call", "resources/list", "resources/templates/list", "resources/read", "prompts/list", "prompts/get", "completion/complete", "logging/setLevel":
			default:
				name = "_OTHER"
			}
			carrier := propagation.MapCarrier{}
			// The SDK can expose typed nil parameters for parameterless calls
			// such as ping. Calling the promoted GetMeta method would panic.
			params := req.GetParams()
			if params != nil && (reflect.ValueOf(params).Kind() != reflect.Pointer || !reflect.ValueOf(params).IsNil()) {
				meta := params.GetMeta()
				for _, key := range []string{"traceparent", "tracestate"} {
					if value, ok := meta[key].(string); ok {
						carrier[key] = value
					}
				}
			}
			ambient := trace.SpanContextFromContext(ctx)
			parent := propagation.TraceContext{}.Extract(context.Background(), carrier)
			opts := []trace.SpanStartOption{trace.WithSpanKind(trace.SpanKindServer)}
			if ambient.IsValid() {
				opts = append(opts, trace.WithLinks(trace.Link{SpanContext: ambient}))
			}
			ctx = trace.ContextWithRemoteSpanContext(ctx, trace.SpanContextFromContext(parent))
			ctx, span := tracer.Start(ctx, name, opts...)
			defer span.End()
			attrs := []attribute.KeyValue{attribute.String("mcp.method.name", name), attribute.String("network.transport", "pipe")}
			if method == "tools/call" {
				attrs = append(attrs, attribute.String("gen_ai.operation.name", "execute_tool"))
			}
			result, callErr := next(ctx, method, req)
			// A tool result with no protocol error means SDK tool lookup succeeded.
			// Unknown tool names are therefore never exported.
			if r, ok := result.(*mcp.CallToolResult); ok && r != nil && callErr == nil {
				if p, ok := req.GetParams().(*mcp.CallToolParamsRaw); ok && p != nil {
					attrs = append(attrs, attribute.String("gen_ai.tool.name", p.Name))
					span.SetName(name + " " + p.Name)
				}
				if r.IsError {
					attrs = append(attrs, attribute.String("error.type", "_OTHER"))
					span.SetStatus(codes.Error, "tool execution failed")
				}
			}
			if callErr != nil {
				kind := "_OTHER"
				var rpcErr *jsonrpc.Error
				switch {
				case errors.As(callErr, &rpcErr):
					kind = strconv.FormatInt(rpcErr.Code, 10)
					attrs = append(attrs, attribute.String("rpc.status_code", kind))
				case errors.Is(callErr, context.Canceled):
					kind = "cancelled"
				case errors.Is(callErr, context.DeadlineExceeded):
					kind = "timeout"
				}
				attrs = append(attrs, attribute.String("error.type", kind))
				span.SetStatus(codes.Error, "MCP operation failed")
			}
			span.SetAttributes(attrs...)
			duration.Record(ctx, time.Since(started).Seconds(), metric.WithAttributes(attrs...))
			return result, callErr
		}
	}
}
