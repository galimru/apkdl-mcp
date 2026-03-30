package tools

import (
	"context"
	"fmt"

	"github.com/galimru/apkdl-mcp/client"
	"github.com/galimru/apkdl-mcp/internal/proto"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// RegisterAppTools registers search_apps and get_app_info with the MCP server.
func RegisterAppTools(s *server.MCPServer, c client.APIClient) {
	s.AddTool(
		mcp.NewTool("search_apps",
			mcp.WithDescription("Search Google Play for Android apps. Returns package names, titles, and developers."),
			mcp.WithString("query",
				mcp.Required(),
				mcp.Description("Search query, e.g. \"whatsapp\" or \"photo editor\""),
			),
			mcp.WithNumber("limit",
				mcp.Description("Maximum number of results to return (default: 10)"),
			),
		),
		func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			return searchApps(ctx, c, req)
		},
	)

	s.AddTool(
		mcp.NewTool("get_app_info",
			mcp.WithDescription("Get metadata for a specific Android app: title, developer, version, rating, and Play Store URL."),
			mcp.WithString("package",
				mcp.Required(),
				mcp.Description("Android package name, e.g. \"com.whatsapp\""),
			),
		),
		func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			return getAppInfo(ctx, c, req)
		},
	)
}

func searchApps(ctx context.Context, c client.APIClient, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	query, err := req.RequireString("query")
	if err != nil {
		return nil, err
	}

	limit := 10
	if v := req.GetFloat("limit", 0); v > 0 {
		limit = int(v)
	}

	raw, err := c.Search(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("search %q: %w", query, err)
	}

	results := proto.ParseSearch(raw, limit)
	if len(results) == 0 {
		return mcp.NewToolResultText("No results found."), nil
	}
	return structJSON(results)
}

func getAppInfo(ctx context.Context, c client.APIClient, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	pkg, err := req.RequireString("package")
	if err != nil {
		return nil, err
	}

	raw, err := c.Details(ctx, pkg)
	if err != nil {
		if client.IsNotFound(err) {
			return mcp.NewToolResultText(fmt.Sprintf("App %q not found.", pkg)), nil
		}
		return nil, fmt.Errorf("get details for %s: %w", pkg, err)
	}

	details := proto.ParseDetails(raw)
	if details == nil {
		return mcp.NewToolResultText(fmt.Sprintf("App %q not found or unavailable for this device.", pkg)), nil
	}
	return structJSON(details)
}
