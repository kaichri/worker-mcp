package mock

import (
	"context"
	"testing"
	"time"

	"worker-mcp/internal/provider"
)

func TestProviderSatisfiesTheContract(t *testing.T) {
	var _ provider.Provider = New("mock", false, Behavior{})
}

func TestScriptedSuccess(t *testing.T) {
	p := New("mock", true, Behavior{
		Content: "text", Model: "m", Subprovider: "local",
		InputTokens: 10, OutputTokens: 5, CostNano: 700, HasUsage: true,
		BoundNano: 1000, Verified: true,
	})
	est, err := p.Estimate(provider.Request{})
	if err != nil || !est.Verified || est.BoundNanoUSD != 1000 {
		t.Fatalf("unexpected estimate: %+v, err %v", est, err)
	}
	res, err := p.Infer(context.Background(), provider.Request{ModelID: "fallback"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Content != "text" || res.ActualModel != "m" || res.Subprovider != "local" || res.FinishReason != "stop" {
		t.Errorf("unexpected result: %+v", res)
	}
	if res.Usage.InputTokens == nil || *res.Usage.InputTokens != 10 ||
		res.Usage.OutputTokens == nil || *res.Usage.OutputTokens != 5 ||
		res.Usage.CostNanoUSD == nil || *res.Usage.CostNanoUSD != 700 || res.Usage.CostSource != "reported" {
		t.Errorf("unexpected usage: %+v", res.Usage)
	}
	if p.Calls() != 1 {
		t.Errorf("calls = %d", p.Calls())
	}
}

func TestUnknownUsageStaysUnknown(t *testing.T) {
	p := New("mock", false, Behavior{Content: "x", HasUsage: true, UnknownUsage: true})
	res, err := p.Infer(context.Background(), provider.Request{ModelID: "m"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Usage.InputTokens != nil || res.Usage.OutputTokens != nil || res.Usage.CostNanoUSD != nil {
		t.Errorf("usage must stay unknown: %+v", res.Usage)
	}
	if res.Usage.CostSource != "unknown" || res.ActualModel != "m" {
		t.Errorf("unexpected result: %+v", res)
	}
}

func TestScriptedErrorAndQuota(t *testing.T) {
	quotaErr := &provider.Error{Code: provider.CodeAuthFailed, Scope: "key"}
	p := New("mock", false, Behavior{
		Err:      &provider.Error{Code: provider.CodeUnavailable, Sent: true},
		QuotaErr: quotaErr,
	})
	if _, err := p.Quota(context.Background()); err != quotaErr {
		t.Errorf("quota error = %v", err)
	}
	if p.QuotaCalls() != 1 {
		t.Errorf("quota calls = %d", p.QuotaCalls())
	}
	_, err := p.Infer(context.Background(), provider.Request{})
	perr, ok := err.(*provider.Error)
	if !ok || perr.Code != provider.CodeUnavailable || !perr.Sent {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestDelayHonoursDeadlineAndCancellation(t *testing.T) {
	p := New("mock", false, Behavior{Content: "x", Delay: 300 * time.Millisecond})
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	_, err := p.Infer(ctx, provider.Request{})
	perr, ok := err.(*provider.Error)
	if !ok || perr.Code != provider.CodeTimeout || !perr.Sent {
		t.Fatalf("unexpected error: %v", err)
	}

	cancelled, stop := context.WithCancel(context.Background())
	go func() {
		time.Sleep(20 * time.Millisecond)
		stop()
	}()
	_, err = p.Infer(cancelled, provider.Request{})
	perr, ok = err.(*provider.Error)
	if !ok || perr.Code != provider.CodeCancelled || !perr.Sent {
		t.Fatalf("unexpected error: %v", err)
	}
}
