// Package mcpx exposes the worker tool and the management tools over MCP
// streamable HTTP.
package mcpx

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"worker-mcp/internal/admin"
	"worker-mcp/internal/auth"
	"worker-mcp/internal/execute"
	"worker-mcp/internal/httpx"
	"worker-mcp/internal/policy"
)

// ToolName is the only public tool of v0.0.1.
const ToolName = "worker_execute"

// Config wires the MCP surface.
type Config struct {
	Service            *execute.Service
	Admin              *admin.Service
	Version            string
	Logger             *slog.Logger
	SessionTimeout     time.Duration
	MaxRequestBodyByte int64
	OrderLimiter       *httpx.Limiter
	Now                func() time.Time
}

// Handler builds the streamable HTTP handler for the MCP endpoint.
func Handler(cfg Config) http.Handler {
	server := mcp.NewServer(
		&mcp.Implementation{Name: "worker-mcp", Title: "Worker MCP", Version: cfg.Version},
		&mcp.ServerOptions{Logger: cfg.Logger},
	)
	server.AddTool(&mcp.Tool{
		Name:        ToolName,
		Description: policy.ToolDescription(),
		InputSchema: cfg.Service.InputSchema(),
	}, toolHandler(cfg))
	addAdminTools(server, cfg)
	if cfg.Admin != nil {
		// A committed limit change re-registers the order schema: the SDK
		// replaces the tool and notifies the connected sessions, so discovery
		// never negotiates a stale maximum.
		cfg.Admin.SetSchemaSync(func(bounds admin.OrderBounds) {
			server.AddTool(&mcp.Tool{
				Name:        ToolName,
				Description: policy.ToolDescription(),
				InputSchema: cfg.Service.InputSchema(),
			}, toolHandler(cfg))
			registerOrderToolsWith(server, cfg, bounds)
		})
	}
	return mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server }, &mcp.StreamableHTTPOptions{
		JSONResponse:                 true,
		DisableLocalhostProtection:   true,
		MaxRequestBodyBytes:          cfg.MaxRequestBodyByte,
		SessionTimeout:               cfg.SessionTimeout,
		PropagateRequestCancellation: true,
		Logger:                       cfg.Logger,
	})
}

func toolHandler(cfg Config) mcp.ToolHandler {
	return func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		identity := httpx.IdentityFromContext(ctx)
		if identity == nil || !identity.Has(auth.ScopeExecute) {
			return textResult(execute.Response{
				Status: "error", ProviderDispatch: "not_sent",
				Error: &execute.ErrorOut{Code: "UNAUTHORIZED", Detail: "no execute scope"},
			}), nil
		}
		if cfg.OrderLimiter != nil {
			now := time.Now
			if cfg.Now != nil {
				now = cfg.Now
			}
			if ok, retry := cfg.OrderLimiter.Allow(identity.Client, now()); !ok {
				return textResult(execute.Response{
					Status:           "error",
					ProviderDispatch: "not_sent",
					RetryAfterMS:     retry.Milliseconds(),
					Error: &execute.ErrorOut{Code: execute.CodeRateLimited, Scope: "client",
						Detail: "order rate limit reached"},
				}), nil
			}
		}
		resp := cfg.Service.Execute(ctx, identity.Client, req.Params.Arguments)
		return textResult(resp), nil
	}
}

func textResult(resp execute.Response) *mcp.CallToolResult {
	return &mcp.CallToolResult{
		Content: []mcp.Content{&mcp.TextContent{Text: resp.JSON()}},
		IsError: resp.IsError(),
	}
}
