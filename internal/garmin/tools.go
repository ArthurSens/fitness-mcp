package garmin

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"strings"
)

//go:embed assets/tools.json
var toolsJSON []byte

func Register(server *mcp.Server, s *Service, observers ...func(*mcp.Tool)) error {
	var entries []struct {
		Name, Description, Scope string
		Schema                   json.RawMessage
	}
	if err := json.Unmarshal(toolsJSON, &entries); err != nil {
		return err
	}
	for _, entry := range entries {
		var schema jsonschema.Schema
		if err := json.Unmarshal(entry.Schema, &schema); err != nil {
			return err
		}
		resolved, err := schema.Resolve(nil)
		if err != nil {
			return fmt.Errorf("schema %s: %w", entry.Name, err)
		}
		if entry.Scope != "garmin:read" && entry.Scope != "garmin:write" {
			return fmt.Errorf("scope ausente ou inválido para %s", entry.Name)
		}
		write := entry.Scope == "garmin:write"
		destructive := strings.HasPrefix(entry.Name, "delete_")
		tool := &mcp.Tool{Name: "garmin_" + entry.Name, Meta: mcp.Meta{"fitness.required_scope": entry.Scope}, Description: entry.Description, InputSchema: entry.Schema, Annotations: &mcp.ToolAnnotations{ReadOnlyHint: !write, DestructiveHint: &destructive, IdempotentHint: true}}
		for _, observe := range observers {
			observe(tool)
		}
		server.AddTool(tool, func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			raw := req.Params.Arguments
			if len(raw) == 0 {
				raw = json.RawMessage(`{}`)
			}
			var args map[string]any
			if len(raw) > 512*1024 || json.Unmarshal(raw, &args) != nil {
				return toolResult(nil, invalid("argumentos")), nil
			}
			if err := resolved.Validate(args); err != nil {
				return toolResult(nil, invalid("argumentos")), nil
			}
			data, err := s.Execute(ctx, entry.Name, raw)
			return toolResult(data, err), nil
		})
	}
	return nil
}
func toolResult(value any, err error) *mcp.CallToolResult {
	if err != nil {
		value = map[string]any{"error": SafeError(err)}
	}
	raw, e := json.Marshal(value)
	if e != nil {
		raw = []byte(`{"error":{"code":"unexpected_response","message":"Resposta inválida."}}`)
		err = e
	}
	var structured map[string]any
	decoder := json.NewDecoder(strings.NewReader(string(raw)))
	decoder.UseNumber()
	_ = decoder.Decode(&structured)
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(raw)}}, StructuredContent: structured, IsError: err != nil}
}
