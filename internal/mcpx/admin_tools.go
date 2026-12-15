// The management tools of the MCP surface. They are registered only when the
// server runs with the management service. The read tools answer from stored
// state and never dispatch an order; the update tool applies one validated
// configuration patch and needs the manage scope.
package mcpx

import (
	"context"
	"encoding/json"
	"strconv"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"worker-mcp/internal/admin"
	"worker-mcp/internal/auth"
	"worker-mcp/internal/httpx"
)

// Admin tool names.
const (
	ToolStatus         = "worker_status"
	ToolProvidersList  = "worker_providers_list"
	ToolProviderUpdate = "worker_provider_update"
	ToolConfigGet      = "worker_config_get"
	ToolConfigUpdate   = "worker_config_update"
	ToolUsageGet       = "worker_usage_get"
	ToolHistory        = "worker_history"
	ToolPrecheck       = "worker_precheck"
)

func objectSchema(properties string) *json.RawMessage {
	raw := json.RawMessage(`{"type":"object","properties":{` + properties + `}}`)
	return &raw
}

// orderSchemaProperties builds the properties of the two order-evaluating
// tools. The size fields carry the enforced maximums of the effective
// configuration, so a caller can size an order without a rejected attempt.
// The status tool stays without the data class: it is an admin view, the
// precheck is the master-facing contract.
func orderSchemaProperties(bounds admin.OrderBounds, withDataClass bool) string {
	dataClass := ""
	if withDataClass {
		dataClass = `,"data_class":{"type":"string","enum":["synthetic","approved"]}`
	}
	return `"order":{"type":"object","description":"evaluate which route an order with these parameters would take",` +
		`"properties":{"profile":{"type":"string"},` +
		`"min_quality":{"type":"string","enum":["low","standard","high"]},` +
		`"reasoning_effort":{"type":"string","enum":["","minimal","low","medium","high"]},` +
		`"max_output_tokens":{"type":"integer","maximum":` + strconv.Itoa(bounds.MaxOutputTokens) + `},` +
		`"cloud_allowed":{"type":"boolean"}` + dataClass + `,` +
		`"task_length_bytes":{"type":"integer","maximum":` + strconv.Itoa(bounds.TaskBytes) + `},` +
		`"context_length_bytes":{"type":"integer","maximum":` + strconv.Itoa(bounds.ContextBytes) + `}}}`
}

// registerOrderTools registers the two tools that evaluate a hypothetical
// order: the master-facing precheck and the admin status, with the sizing
// bounds of the current configuration. A committed limit change re-registers
// them with the new bounds, exactly like the order tool.
func registerOrderTools(server *mcp.Server, cfg Config) {
	registerOrderToolsWith(server, cfg, cfg.Admin.OrderBounds())
}

func registerOrderToolsWith(server *mcp.Server, cfg Config, bounds admin.OrderBounds) {
	server.AddTool(&mcp.Tool{
		Name:        ToolPrecheck,
		Description: "Bounded worker availability precheck for normal master clients: route availability, sizing limits and capability contracts, plus optional route suitability for one hypothetical order without sending anything. Use at most once before a large task, not before every order. No quota amounts, month usage, configuration, history or internal details. Read-only. Scope: read.",
		InputSchema: objectSchema(orderSchemaProperties(bounds, true)),
	}, adminHandler(cfg, auth.ScopeRead, func(ctx context.Context, args json.RawMessage) (any, error) {
		var req admin.PrecheckRequest
		if len(args) > 0 && string(args) != "{}" {
			if err := json.Unmarshal(args, &req); err != nil {
				return nil, err
			}
		}
		return cfg.Admin.Precheck(ctx, req)
	}))

	server.AddTool(&mcp.Tool{
		Name:        ToolStatus,
		Description: "Worker management status (admin view): routes with availability, quota readings, limits and month usage. With order, evaluate which route a task would take and size timeout_ms and max_output_tokens to its capabilities, without sending anything. Read-only. Scope: admin read.",
		InputSchema: objectSchema(orderSchemaProperties(bounds, false)),
	}, adminHandler(cfg, auth.ScopeAdminRead, func(ctx context.Context, args json.RawMessage) (any, error) {
		var req admin.StatusRequest
		if len(args) > 0 {
			if err := json.Unmarshal(args, &req); err != nil {
				return nil, err
			}
		}
		return cfg.Admin.Status(ctx, req)
	}))
}

// addAdminTools registers the management tools on the server.
func addAdminTools(server *mcp.Server, cfg Config) {
	if cfg.Admin == nil {
		return
	}
	a := cfg.Admin
	registerOrderTools(server, cfg)

	server.AddTool(&mcp.Tool{
		Name:        ToolProvidersList,
		Description: "Worker provider inventory: every route with its capability contract, unknown capabilities and loaded model. Use it before sizing an order against a route's context and output limits. Read-only. Scope: admin read.",
		InputSchema: objectSchema(""),
	}, adminHandler(cfg, auth.ScopeAdminRead, func(ctx context.Context, _ json.RawMessage) (any, error) {
		return map[string]any{"status": "ok", "providers": a.Providers()}, nil
	}))

	server.AddTool(&mcp.Tool{
		Name:        ToolConfigGet,
		Description: "Worker effective configuration with the stored overrides. Contains no secrets. Read-only. Scope: admin read.",
		InputSchema: objectSchema(""),
	}, adminHandler(cfg, auth.ScopeAdminRead, func(ctx context.Context, _ json.RawMessage) (any, error) {
		return a.ConfigGet(), nil
	}))

	server.AddTool(&mcp.Tool{
		Name:        ToolUsageGet,
		Description: "Worker usage aggregate for a time window: orders, completion states, reported cost sums. Source for the delegation savings measurement. Read-only. Scope: admin read.",
		InputSchema: objectSchema(`"from":{"type":"string","description":"RFC3339 lower bound"},"to":{"type":"string","description":"RFC3339 upper bound"}`),
	}, adminHandler(cfg, auth.ScopeAdminRead, func(ctx context.Context, args json.RawMessage) (any, error) {
		var req admin.UsageRequest
		if len(args) > 0 && string(args) != "{}" {
			if err := json.Unmarshal(args, &req); err != nil {
				return nil, err
			}
		}
		return a.Usage(ctx, req)
	}))

	server.AddTool(&mcp.Tool{
		Name:        ToolHistory,
		Description: "Worker order history from the ledger. Diagnose failed, timed out or unresolved orders here. A list query never carries result text; a single request_id lookup carries it only with include_result. Read-only. Scope: admin read.",
		InputSchema: objectSchema(`"limit":{"type":"integer","minimum":1,"maximum":100},"request_id":{"type":"string"},"client":{"type":"string"},"status":{"type":"string","enum":["in_progress","completed","failed","unresolved"],"description":"filter by order status; in_progress selects open bookings"},"include_result":{"type":"boolean"}`),
	}, adminHandler(cfg, auth.ScopeAdminRead, func(ctx context.Context, args json.RawMessage) (any, error) {
		var req admin.HistoryRequest
		if len(args) > 0 && string(args) != "{}" {
			if err := json.Unmarshal(args, &req); err != nil {
				return nil, err
			}
		}
		out, err := a.History(ctx, req)
		if err != nil {
			return nil, err
		}
		return map[string]any{"status": "ok", "orders": out}, nil
	}))

	server.AddTool(&mcp.Tool{
		Name:        ToolProviderUpdate,
		Description: "Apply one route patch at runtime: enable/disable, pool, priority, cost rank, quality, model allowlist, reasoning, bounds and timeouts of configured routes. Keys are environment route keys; an empty value removes an override. Restart-required and unknown keys are refused as a whole. Cloud enablement needs operator_release. Scope: admin write.",
		InputSchema: objectSchema(`"patch":{"type":"object","additionalProperties":{"type":"string"}},"operator_release":{"type":"string"}`),
	}, updateHandler(a, "provider_update"))

	server.AddTool(&mcp.Tool{
		Name:        ToolConfigUpdate,
		Description: "Apply one global configuration patch at runtime: token budgets, timeouts, profile quality in single-provider mode (route quality is a route field), cost limits in USD and credits. Keys are environment keys; an empty value removes an override. Restart-required and unknown keys are refused as a whole. Cost-limit raises need operator_release. Scope: admin write.",
		InputSchema: objectSchema(`"patch":{"type":"object","additionalProperties":{"type":"string"}},"operator_release":{"type":"string"}`),
	}, updateHandler(a, "config_update"))
}

// updateHandler builds the handler of one update tool. The tool fixes the
// kind: worker_provider_update accepts only route keys, worker_config_update
// only global keys.
func updateHandler(a *admin.Service, kind string) mcp.ToolHandler {
	return func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		identity := identityFrom(ctx)
		if identity == nil {
			return adminError("UNAUTHORIZED", "no authenticated identity", nil, nil)
		}
		if !identity.Has(auth.ScopeAdminWrite) {
			return adminError("FORBIDDEN", "the token lacks the "+auth.ScopeAdminWrite+" scope", nil, nil)
		}
		args := json.RawMessage{}
		if req.Params.Arguments != nil {
			args = req.Params.Arguments
		}
		var parsed struct {
			Patch   map[string]string `json:"patch"`
			Release string            `json:"operator_release"`
		}
		if err := json.Unmarshal(args, &parsed); err != nil {
			return adminError("INVALID_ARGUMENTS", "arguments are not one patch object", nil, nil)
		}
		out, err := a.Apply(ctx, identity.Client, admin.UpdateRequest{
			Kind: kind, Patch: parsed.Patch, Release: parsed.Release,
		})
		if err != nil {
			var uerr *admin.UpdateError
			if asUpdateError(err, &uerr) {
				raw, _ := json.Marshal(uerr)
				return &mcp.CallToolResult{
					Content: []mcp.Content{&mcp.TextContent{Text: string(raw)}}, IsError: true,
				}, nil
			}
			raw, _ := json.Marshal(map[string]string{"error": err.Error()})
			return &mcp.CallToolResult{
				Content: []mcp.Content{&mcp.TextContent{Text: string(raw)}}, IsError: true,
			}, nil
		}
		raw, merr := json.Marshal(out)
		if merr != nil {
			raw, _ = json.Marshal(map[string]string{"error": "response not serializable"})
			return &mcp.CallToolResult{
				Content: []mcp.Content{&mcp.TextContent{Text: string(raw)}}, IsError: true,
			}, nil
		}
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(raw)}}}, nil
	}
}

// adminHandler wraps one admin call with the scope check and the JSON
// envelope. A structured admin error becomes a tool error result with the
// same shape, so a client can parse the code.
func adminHandler(cfg Config, scope string, call func(ctx context.Context, args json.RawMessage) (any, error)) mcp.ToolHandler {
	return func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		identity := identityFrom(ctx)
		if identity == nil {
			return adminError("UNAUTHORIZED", "no authenticated identity", nil, nil)
		}
		if !identity.Has(scope) {
			return adminError("FORBIDDEN", "the token lacks the "+scope+" scope", nil, nil)
		}
		args := json.RawMessage{}
		if req.Params.Arguments != nil {
			args = req.Params.Arguments
		}
		out, err := call(ctx, args)
		if err != nil {
			var uerr *admin.UpdateError
			if asUpdateError(err, &uerr) {
				raw, _ := json.Marshal(uerr)
				return &mcp.CallToolResult{
					Content: []mcp.Content{&mcp.TextContent{Text: string(raw)}},
					IsError: true,
				}, nil
			}
			raw, _ := json.Marshal(map[string]string{"error": err.Error()})
			return &mcp.CallToolResult{
				Content: []mcp.Content{&mcp.TextContent{Text: string(raw)}},
				IsError: true,
			}, nil
		}
		raw, err := json.Marshal(out)
		if err != nil {
			raw, _ = json.Marshal(map[string]string{"error": "response not serializable"})
			return &mcp.CallToolResult{
				Content: []mcp.Content{&mcp.TextContent{Text: string(raw)}}, IsError: true,
			}, nil
		}
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(raw)}}}, nil
	}
}

func asUpdateError(err error, target **admin.UpdateError) bool {
	uerr, ok := err.(*admin.UpdateError)
	if ok {
		*target = uerr
	}
	return ok
}

func adminError(code, detail string, fields, gated []string) (*mcp.CallToolResult, error) {
	raw, _ := json.Marshal(admin.UpdateError{Code: code, Detail: detail, Fields: fields, Gated: gated})
	return &mcp.CallToolResult{
		Content: []mcp.Content{&mcp.TextContent{Text: string(raw)}},
		IsError: true,
	}, nil
}

// identityFrom reads the authenticated identity of the request context.
func identityFrom(ctx context.Context) *auth.Identity { return httpx.IdentityFromContext(ctx) }
