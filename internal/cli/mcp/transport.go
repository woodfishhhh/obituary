package mcp

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/woodfishhhh/obituary/internal/app"
	"github.com/woodfishhhh/obituary/internal/core/lifecycle"
)

func addMCPTool[I any](server *mcp.Server, svc *lifecycle.Service, name, description string, readOnly bool, run func(*lifecycle.Service, I) mcpReply) {
	// SDK v1.8.0 tool.go applySchema round-tripped object output through
	// any/float64; v1.9.0 preserves json.Number, and Out=any with no
	// OutputSchema still avoids unnecessary schema validation on raw replies.
	// Since SDK v1.9.0, toolForErr skips Out when res.IsError is true, so error
	// replies populate Content and StructuredContent explicitly to keep partial
	// receipts and structured guidance intact.
	mcp.AddTool(server, &mcp.Tool{
		Name: name, Description: description,
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: readOnly},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in I) (*mcp.CallToolResult, any, error) {
		svc, _, err := app.Configured(svc)
		if err != nil {
			out := boundMCPReply(mcpResult(nil, err))
			res, marshalErr := mcpErrorResult(out)
			return res, out, marshalErr
		}
		out := boundMCPReply(run(svc.WithContext(ctx), in))
		if out.Error == "" {
			app.ObserveUsage()
			return &mcp.CallToolResult{}, out, nil
		}
		res, marshalErr := mcpErrorResult(out)
		return res, out, marshalErr
	})
}

func mcpErrorResult(out mcpReply) (*mcp.CallToolResult, error) {
	encoded, err := json.Marshal(out)
	if err != nil {
		return nil, fmt.Errorf("marshaling output: %w", err)
	}
	raw := json.RawMessage(encoded)
	return &mcp.CallToolResult{
		IsError:           true,
		Content:           []mcp.Content{&mcp.TextContent{Text: string(raw)}},
		StructuredContent: raw,
	}, nil
}
