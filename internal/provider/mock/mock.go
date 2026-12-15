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
	// ReasoningTokens is the reasoning share of OutputTokens, reported only
	// when set. Nil means the route reports no reasoning breakdown.
	ReasoningTokens *int64
	CostNano        int64
	UnknownUsage    bool
	HasUsage        bool
	Err             *provider.Error
	ErrUsage        *provider.Usage
	Delay           time.Duration
	BoundNano       int64
	Verified        bool
	Quota           provider.QuotaState
	QuotaErr        error

	// CreditBilled switches the scripted provider to the separate credit unit.
	CreditBilled     bool
	CreditBoundNano  int64
	CreditNano       int64
	HasCredits       bool
	CreditSource     string
	CreditRounds     int
	CreditIncomplete bool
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

// Capabilities declares the scripted contract: the mock always reports a
// confirmed stop, all other capabilities stay unknown.
func (p *Provider) Capabilities() provider.Capabilities {
	caps := provider.Capabilities{
		FinishReasons: map[string]provider.FinishSemantics{"stop": provider.FinishDistinct},
	}
	caps.Unknown = provider.UnknownList(caps)
	return caps
}

// Calls counts inference calls, which must stay zero when an order is rejected.
func (p *Provider) Calls() int64 { return p.calls.Load() }

// QuotaCalls counts key checks.
func (p *Provider) QuotaCalls() int64 { return p.quota.Load() }

func (p *Provider) Estimate(provider.Request) (provider.Estimate, error) {
	if p.behavior.CreditBilled {
		return provider.Estimate{
			Basis: "scripted credit reservation",
			Credits: &provider.CreditEstimate{
				Bound:    p.behavior.CreditBoundNano,
				Enforced: false,
				Basis:    "scripted credit bound",
			},
		}, nil
	}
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
		err := *p.behavior.Err
		if p.behavior.ErrUsage != nil {
			usage := *p.behavior.ErrUsage
			err.Usage = &usage
		}
		return provider.Result{}, &err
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
		res.Usage.ReasoningTokens = p.behavior.ReasoningTokens
	} else {
		res.Usage = provider.Usage{CostSource: "unknown"}
	}
	if p.behavior.CreditBilled {
		cu := &provider.CreditUsage{
			Source:     p.behavior.CreditSource,
			Rounds:     p.behavior.CreditRounds,
			Incomplete: p.behavior.CreditIncomplete,
		}
		if cu.Source == "" {
			cu.Source = "unknown"
		}
		if p.behavior.HasCredits {
			amount := p.behavior.CreditNano
			cu.Amount = &amount
		}
		res.Usage.Credits = cu
	}
	return res, nil
}
