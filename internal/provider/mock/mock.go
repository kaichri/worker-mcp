// Package mock provides a deterministic provider for local qualification.
package mock

import (
	"context"
	"sync/atomic"
	"time"

	"worker-mcp/internal/provider"
)

// Behavior controls one fixed outcome per provider instance.
type Behavior struct {
	Content      string
	Model        string
	Subprovider  string
	InputTokens  int64
	OutputTokens int64
	CostNano     int64
	UnknownUsage bool
	HasUsage     bool
	Err          *provider.Error
	Delay        time.Duration
	BoundNano    int64
	Verified     bool
	Quota        provider.QuotaState
	QuotaErr     error
}

// Provider is a scripted adapter without any network access.
type Provider struct {
	name     string
	cloud    bool
	behavior Behavior
	calls    atomic.Int64
	quota    atomic.Int64
}

// New creates a scripted provider.
func New(name string, cloud bool, b Behavior) *Provider {
	return &Provider{name: name, cloud: cloud, behavior: b}
}

func (p *Provider) Name() string { return p.name }
func (p *Provider) Cloud() bool  { return p.cloud }

// Calls counts inference calls, which must stay zero when an order is rejected.
func (p *Provider) Calls() int64 { return p.calls.Load() }

// QuotaCalls counts key checks.
func (p *Provider) QuotaCalls() int64 { return p.quota.Load() }

func (p *Provider) Estimate(provider.Request) (provider.Estimate, error) {
	return provider.Estimate{
		ExpectedNanoUSD: p.behavior.BoundNano,
		BoundNanoUSD:    p.behavior.BoundNano,
		Verified:        p.behavior.Verified,
		Basis:           "scripted bound",
	}, nil
}

func (p *Provider) Quota(context.Context) (provider.QuotaState, error) {
	p.quota.Add(1)
	if p.behavior.QuotaErr != nil {
		return provider.QuotaState{}, p.behavior.QuotaErr
	}
	return p.behavior.Quota, nil
}

func (p *Provider) Infer(ctx context.Context, req provider.Request) (provider.Result, error) {
	p.calls.Add(1)
	if p.behavior.Delay > 0 {
		timer := time.NewTimer(p.behavior.Delay)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			code := provider.CodeCancelled
			if ctx.Err() == context.DeadlineExceeded {
				code = provider.CodeTimeout
			}
			return provider.Result{}, &provider.Error{Code: code, Scope: "request", Sent: true}
		case <-timer.C:
		}
	}
	if err := ctx.Err(); err != nil {
		code := provider.CodeCancelled
		if err == context.DeadlineExceeded {
			code = provider.CodeTimeout
		}
		return provider.Result{}, &provider.Error{Code: code, Scope: "request", Sent: true}
	}
	if p.behavior.Err != nil {
		return provider.Result{}, p.behavior.Err
	}
	res := provider.Result{
		Content:      p.behavior.Content,
		ActualModel:  p.behavior.Model,
		Subprovider:  p.behavior.Subprovider,
		FinishReason: "stop",
	}
	if p.behavior.Model == "" {
		res.ActualModel = req.ModelID
	}
	if p.behavior.HasUsage && !p.behavior.UnknownUsage {
		in, out, cost := p.behavior.InputTokens, p.behavior.OutputTokens, p.behavior.CostNano
		res.Usage = provider.Usage{InputTokens: &in, OutputTokens: &out, CostNanoUSD: &cost, CostSource: "reported"}
	} else {
		res.Usage = provider.Usage{CostSource: "unknown"}
	}
	return res, nil
}
