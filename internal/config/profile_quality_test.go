package config

import (
	"strings"
	"testing"
)

// TestRoutesModeRejectsExplicitProfileQuality keeps the global profile quality
// from being silently accepted in routes mode: there the dynamic profile
// quality is derived from the pool routes, so an explicit WORKER_PROFILE_QUALITY
// would be overwritten without effect. The single-provider mode keeps the field.
func TestRoutesModeRejectsExplicitProfileQuality(t *testing.T) {
	routes := func() map[string]string {
		e := localRouteEnv()
		e["WORKER_ROUTES"] = "basalt"
		e["WORKER_ROUTE_BASALT_BASE_URL"] = "http://127.0.0.1:8080/v1"
		e["WORKER_ROUTE_BASALT_MODEL"] = "basalt-1"
		e["WORKER_ROUTE_BASALT_CONTEXT_TOKENS"] = "262144"
		return e
	}
	for _, value := range []string{"low", "standard", "high"} {
		e := routes()
		e["WORKER_PROFILE_QUALITY"] = value
		_, err := Load(env(e))
		if err == nil {
			t.Fatalf("routes mode accepted WORKER_PROFILE_QUALITY=%q silently", value)
		}
		if !strings.Contains(err.Error(), "WORKER_PROFILE_QUALITY") ||
			!strings.Contains(err.Error(), "routes mode") {
			t.Fatalf("the refusal must name the field and the mode: %v", err)
		}
	}
	// An unset (or empty) value stays valid in routes mode.
	e := routes()
	e["WORKER_PROFILE_QUALITY"] = ""
	if _, err := Load(env(e)); err != nil {
		t.Fatalf("routes mode without a profile quality failed: %v", err)
	}
}
