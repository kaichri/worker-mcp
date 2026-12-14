package provider

// FinishSemantics says how reliably a route reports one completion reason.
// "distinct" means the adapter can trust the reported reason on its own.
// "ambiguous" means the same reason can also occur in another situation, so a
// caller must not read it as proof of one outcome.
type FinishSemantics string

const (
	FinishDistinct  FinishSemantics = "distinct"
	FinishAmbiguous FinishSemantics = "ambiguous"
)

// Capability names for the Unknown list. They name the contract field whose
// value stayed unknown, never a provider sentence.
const (
	CapFinishReasons     = "finish_reasons"
	CapContextTokens     = "context_tokens"
	CapMaxOutputTokens   = "max_output_tokens"
	CapReasoningEfforts  = "reasoning_efforts"
	CapReportsInputTok   = "reports_input_tokens"
	CapReportsOutputTok  = "reports_output_tokens"
	CapReasoningTokens   = "reasoning_tokens"
	CapTransportAborts   = "transport_aborts"
	CapSubproviderOrigin = "subprovider_origin"
)

// Capabilities is the generic provider capability contract: what the adapter
// guarantees about completion reasons, limits, reasoning control and usage
// reporting. Every field is a claim of the adapter, not of the provider text.
// A zero value means "not claimed"; Unknown names the fields that stayed
// unclaimed so that an operator can see the gaps explicitly.
type Capabilities struct {
	// FinishReasons maps a finish reason the route reports to its semantics.
	// A reason that is absent is unknown, which selection treats as ambiguous.
	FinishReasons map[string]FinishSemantics
	// ContextTokens is the largest input the route accepts in tokens.
	// 0 means unknown.
	ContextTokens int
	// MaxOutputTokens is the largest output the route accepts in tokens.
	// 0 means unknown.
	MaxOutputTokens int
	// ReasoningEfforts lists the effort levels the route accepts per order.
	// An empty list means no per-order effort is claimed.
	ReasoningEfforts []string
	// ReportsInputTokens and ReportsOutputTokens claim that the route reports
	// the corresponding usage on every completed call.
	ReportsInputTokens  bool
	ReportsOutputTokens bool
	// Unknown lists capability names that this route does not claim. It makes
	// the gaps of the contract explicit instead of implying a default.
	Unknown []string
}

// UnknownList derives the explicit gap list of a contract. It names every
// capability the adapter does not claim, so that an operator can see the gaps
// without comparing the contract fields. The reporting of reasoning tokens,
// transport aborts and the subprovider origin stays unclaimable for the
// adapters, so these names are always listed.
func UnknownList(c Capabilities) []string {
	var out []string
	if c.FinishReasons == nil {
		out = append(out, CapFinishReasons)
	}
	if c.ContextTokens <= 0 {
		out = append(out, CapContextTokens)
	}
	if c.MaxOutputTokens <= 0 {
		out = append(out, CapMaxOutputTokens)
	}
	if len(c.ReasoningEfforts) == 0 {
		out = append(out, CapReasoningEfforts)
	}
	if !c.ReportsInputTokens {
		out = append(out, CapReportsInputTok)
	}
	if !c.ReportsOutputTokens {
		out = append(out, CapReportsOutputTok)
	}
	out = append(out, CapReasoningTokens, CapTransportAborts, CapSubproviderOrigin)
	return out
}

// Capabler is implemented by adapters that publish a capability contract.
type Capabler interface {
	Capabilities() Capabilities
}

// CapabilitiesOf resolves the contract of a provider. A provider without a
// contract claims nothing; its Unknown list names every capability, and the
// service falls back to the v0.0.5 behaviour.
func CapabilitiesOf(p Provider) Capabilities {
	if c, ok := p.(Capabler); ok {
		return c.Capabilities()
	}
	return Capabilities{Unknown: []string{
		CapFinishReasons, CapContextTokens, CapMaxOutputTokens, CapReasoningEfforts,
		CapReportsInputTok, CapReportsOutputTok, CapReasoningTokens, CapTransportAborts,
		CapSubproviderOrigin,
	}}
}

// ReasonSemantics returns the declared semantics of a finish reason. An
// undeclared reason is ambiguous: the route never proved that the reason is
// trustworthy on its own.
func (c Capabilities) ReasonSemantics(reason string) FinishSemantics {
	if c.FinishReasons == nil {
		return FinishAmbiguous
	}
	if s, ok := c.FinishReasons[reason]; ok {
		return s
	}
	return FinishAmbiguous
}

// SupportsEffort reports whether the route claims the effort level for
// per-order selection. An unclaimed level is never confirmed.
func (c Capabilities) SupportsEffort(effort string) bool {
	for _, level := range c.ReasoningEfforts {
		if level == effort {
			return true
		}
	}
	return false
}
