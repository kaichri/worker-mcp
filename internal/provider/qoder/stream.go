package qoder

import (
	"bytes"
	"encoding/json"
	"math/big"
	"sort"
	"strconv"
	"strings"

	"worker-mcp/internal/money"
	"worker-mcp/internal/provider"
)

// message is the documented stream-json shape of the qualified runtime. Unknown
// keys are ignored; unknown message types are a violation.
type message struct {
	Type                     string                `json:"type"`
	Subtype                  string                `json:"subtype"`
	Model                    string                `json:"model"`
	PermissionMode           string                `json:"permissionMode"`
	Tools                    []json.RawMessage     `json:"tools"`
	Agents                   []json.RawMessage     `json:"agents"`
	Skills                   []json.RawMessage     `json:"skills"`
	SlashCommands            []json.RawMessage     `json:"slash_commands"`
	MCPServers               []json.RawMessage     `json:"mcp_servers"`
	Plugins                  []json.RawMessage     `json:"plugins"`
	Artifacts                []json.RawMessage     `json:"artifacts"`
	Message                  *assistantBody        `json:"message"`
	Result                   *string               `json:"result"`
	IsError                  *bool                 `json:"is_error"`
	NumTurns                 *int                  `json:"num_turns"`
	TotalCredits             json.RawMessage       `json:"total_credits"`
	CreditsHistoryIncomplete json.RawMessage       `json:"credits_history_incomplete"`
	ModelUsage               map[string]modelUsage `json:"modelUsage"`
	PermissionDenials        []json.RawMessage     `json:"permission_denials"`
	StopReason               string                `json:"stop_reason"`
	Usage                    *resultUsage          `json:"usage"`
	Response                 *controlResponse      `json:"response"`
}

// controlResponse is the answer of the runtime to the control request that
// opened the session.
type controlResponse struct {
	Subtype   string `json:"subtype"`
	RequestID string `json:"request_id"`
}

type assistantBody struct {
	Model   string         `json:"model"`
	Content []contentBlock `json:"content"`
	Usage   *requestUsage  `json:"usage"`
}

type contentBlock struct {
	Type string `json:"type"`
}

type requestUsage struct {
	Credits                  json.RawMessage `json:"credits"`
	InputTokens              *int64          `json:"input_tokens"`
	OutputTokens             *int64          `json:"output_tokens"`
	CacheReadInputTokens     *int64          `json:"cache_read_input_tokens"`
	CacheCreationInputTokens *int64          `json:"cache_creation_input_tokens"`
}

type modelUsage struct {
	InputTokens              *int64          `json:"inputTokens"`
	OutputTokens             *int64          `json:"outputTokens"`
	CacheReadInputTokens     *int64          `json:"cacheReadInputTokens"`
	CacheCreationInputTokens *int64          `json:"cacheCreationInputTokens"`
	Credits                  json.RawMessage `json:"credits"`
}

type resultUsage struct {
	InputTokens              *int64 `json:"input_tokens"`
	OutputTokens             *int64 `json:"output_tokens"`
	CacheReadInputTokens     *int64 `json:"cache_read_input_tokens"`
	CacheCreationInputTokens *int64 `json:"cache_creation_input_tokens"`
}

// stream accumulates the sanitized facts of one run.
type stream struct {
	messages          int
	initSeen          bool
	initModel         string
	controlID         string
	controlAck        bool
	keepAlives        int
	toolsProvided     int
	agentsProvided    int
	skillsProvided    int
	slashProvided     int
	mcpReported       int
	pluginsReported   int
	artifacts         int
	toolUse           int
	thinkingBlocks    int
	hookMessages      int
	systemMessages    int
	assistantCount    int
	assistantModels   []string
	requestCredits    []*big.Rat
	requestTokens     int64
	permissionDenials int

	resultSeen bool
	result     *message
	modelKeys  []string
}

func newStream(controlID string) *stream { return &stream{controlID: controlID} }

// consume parses complete lines. An empty line carries no message; every other
// line must be one valid JSON message.
func (s *stream) consume(lines [][]byte) *provider.Error {
	for _, line := range lines {
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		var m message
		if err := json.Unmarshal(line, &m); err != nil {
			return &provider.Error{Code: provider.CodeInvalidResponse, Scope: "stream",
				Sent: true, Detail: "invalid json message"}
		}
		if err := s.add(&m); err != nil {
			return err
		}
	}
	return nil
}

func (s *stream) add(m *message) *provider.Error {
	s.messages++
	switch m.Type {
	case "system":
		s.systemMessages++
		switch m.Subtype {
		case "init":
			if s.initSeen {
				return unexpected("init")
			}
			s.initSeen = true
			s.initModel = m.Model
			s.toolsProvided = len(m.Tools)
			s.agentsProvided = len(m.Agents)
			s.skillsProvided = len(m.Skills)
			s.slashProvided = len(m.SlashCommands)
			s.mcpReported = len(m.MCPServers)
			s.pluginsReported = len(m.Plugins)
			if s.mcpReported > 0 {
				return unexpected("mcp")
			}
			if s.pluginsReported > 0 {
				return unexpected("plugins")
			}
			if normalizeMode(m.PermissionMode) != "dontask" {
				return unexpected("permission_mode")
			}
		case "artifacts_update":
			s.artifacts += len(m.Artifacts)
			if len(m.Artifacts) > 0 {
				return unexpected("artifacts")
			}
		case "hook_diagnostics":
			s.hookMessages++
		default:
			if strings.Contains(strings.ToLower(m.Subtype), "hook") {
				return unexpected("hooks")
			}
			return unexpected("system")
		}
	case "assistant":
		s.assistantCount++
		if m.Message == nil {
			return unexpected("assistant")
		}
		if m.Message.Model != "" {
			s.assistantModels = append(s.assistantModels, m.Message.Model)
		}
		for _, block := range m.Message.Content {
			switch block.Type {
			case "text":
			case "thinking":
				s.thinkingBlocks++
			case "tool_use":
				s.toolUse++
				return unexpected("tools")
			default:
				return unexpected("content")
			}
		}
		if u := m.Message.Usage; u != nil {
			if raw, ok := decimalRaw(u.Credits); ok {
				if r, ok := new(big.Rat).SetString(raw); ok {
					s.requestCredits = append(s.requestCredits, r)
				}
			}
			s.requestTokens += tokenSum(u.InputTokens, u.OutputTokens,
				u.CacheReadInputTokens, u.CacheCreationInputTokens)
		}
	case "result":
		if s.resultSeen {
			return unexpected("result")
		}
		s.resultSeen = true
		s.result = m
		s.permissionDenials = len(m.PermissionDenials)
		for key := range m.ModelUsage {
			s.modelKeys = append(s.modelKeys, key)
		}
		sort.Strings(s.modelKeys)
	case "control_response":
		// Only the answer to our own session request is accepted, and only once.
		if m.Response == nil || s.controlAck || m.Response.RequestID != s.controlID {
			return unexpected("control_response")
		}
		s.controlAck = true
		if m.Response.Subtype != "success" {
			return &provider.Error{Code: provider.CodeUnexpectedAction, Scope: "control", Sent: true,
				Detail: "the runtime rejected the session control request"}
		}
	case "keep_alive":
		s.keepAlives++
	case "control_request", "control_cancel_request", "control_cancel", "transcript_mirror":
		// The runtime must not ask the adapter for anything and must not mirror
		// its transcript: both would leave the qualified path.
		return unexpected("control")
	default:
		return unexpected("message")
	}
	return nil
}

func unexpected(scope string) *provider.Error {
	return &provider.Error{
		Code:   provider.CodeUnexpectedAction,
		Scope:  scope,
		Sent:   true,
		Detail: "the runtime reported an action outside the qualified path",
	}
}

func normalizeMode(mode string) string {
	return strings.ToLower(strings.ReplaceAll(strings.TrimSpace(mode), "_", ""))
}

func (s *stream) rounds() int {
	if s.result != nil && s.result.NumTurns != nil {
		return *s.result.NumTurns
	}
	return s.assistantCount
}

// resultText returns the final answer text.
func (s *stream) resultText() string {
	if s.result == nil || s.result.Result == nil {
		return ""
	}
	return *s.result.Result
}

func (s *stream) finishReason() string {
	switch strings.ToLower(strings.TrimSpace(s.resultStopReason())) {
	case "max_tokens", "length":
		return "length"
	case "end_turn", "stop", "stop_sequence":
		return "stop"
	default:
		return strings.TrimSpace(s.resultStopReason())
	}
}

func (s *stream) resultStopReason() string {
	if s.result == nil {
		return ""
	}
	return s.result.StopReason
}

// tokens reports tokens only when the runtime reported a non-zero value. The
// qualified runtime reports zeros, which are not a statement about usage.
func (s *stream) tokens() (*int64, *int64) {
	if s.result == nil {
		return nil, nil
	}
	var in, out int64
	for _, usage := range s.result.ModelUsage {
		if usage.InputTokens != nil {
			in += *usage.InputTokens
		}
		if usage.OutputTokens != nil {
			out += *usage.OutputTokens
		}
	}
	if in+out > 0 {
		return &in, &out
	}
	if u := s.result.Usage; u != nil {
		var rin, rout int64
		if u.InputTokens != nil {
			rin = *u.InputTokens
		}
		if u.OutputTokens != nil {
			rout = *u.OutputTokens
		}
		if rin+rout > 0 {
			return &rin, &rout
		}
	}
	return nil, nil
}

// credits evaluates the separate credit unit. Session and request level fields
// are never added; a contradiction leaves the amount unknown.
func (s *stream) credits() *provider.CreditUsage {
	cu := &provider.CreditUsage{Source: "unknown", Rounds: s.rounds()}
	if s.result == nil {
		return cu
	}
	if incompleteFlag(s.result.CreditsHistoryIncomplete) {
		cu.Source = "incomplete"
		cu.Incomplete = true
		return cu
	}
	totalRaw, totalOK := decimalRaw(s.result.TotalCredits)
	perModel, perModelOK := s.modelCredits()
	var session *big.Rat
	switch {
	case totalOK && perModelOK:
		total, ok := new(big.Rat).SetString(totalRaw)
		if !ok || total.Cmp(perModel) != 0 {
			cu.Source = "contradictory"
			return cu
		}
		amount, raw := creditAmount(totalRaw)
		cu.Amount, cu.Reported, cu.Source = amount, raw, "reported"
		session = total
	case totalOK:
		total, ok := new(big.Rat).SetString(totalRaw)
		if !ok {
			return cu
		}
		amount, raw := creditAmount(totalRaw)
		cu.Amount, cu.Reported, cu.Source = amount, raw, "reported"
		session = total
	case perModelOK:
		nano := new(big.Rat).Mul(perModel, big.NewRat(money.NanoPerCredit, 1))
		value := ceilRat(nano)
		if !value.IsInt64() {
			return cu
		}
		amount := value.Int64()
		cu.Amount, cu.Source = &amount, "reported_model_usage"
		session = perModel
	}
	if cu.Amount != nil && s.requestCreditsDiffer(session) {
		cu.Source += ",request_level_differs"
	}
	return cu
}

func (s *stream) modelCredits() (*big.Rat, bool) {
	if s.result == nil {
		return nil, false
	}
	sum := new(big.Rat)
	found := false
	for _, usage := range s.result.ModelUsage {
		raw, ok := decimalRaw(usage.Credits)
		if !ok {
			continue
		}
		r, ok := new(big.Rat).SetString(raw)
		if !ok {
			continue
		}
		sum.Add(sum, r)
		found = true
	}
	return sum, found
}

// requestCreditsDiffer reports whether the request level cross-check disagrees
// with the session amount. It never changes the booked amount.
func (s *stream) requestCreditsDiffer(session *big.Rat) bool {
	if len(s.requestCredits) == 0 || session == nil {
		return false
	}
	sum := new(big.Rat)
	for _, r := range s.requestCredits {
		sum.Add(sum, r)
	}
	return sum.Cmp(session) != 0
}

func tokenSum(values ...*int64) int64 {
	var total int64
	for _, v := range values {
		if v != nil {
			total += *v
		}
	}
	return total
}

// decimalRaw returns a validated plain decimal from a raw JSON value.
func decimalRaw(raw json.RawMessage) (string, bool) {
	if len(raw) == 0 {
		return "", false
	}
	s := strings.TrimSpace(string(raw))
	if s == "null" {
		return "", false
	}
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		var unquoted string
		if err := json.Unmarshal(raw, &unquoted); err != nil {
			return "", false
		}
		s = strings.TrimSpace(unquoted)
	}
	if _, err := money.ParseCredits(s); err != nil {
		return "", false
	}
	return s, true
}

// incompleteFlag treats an unreadable value as incomplete.
func incompleteFlag(raw json.RawMessage) bool {
	if len(raw) == 0 {
		return false
	}
	var flag bool
	if err := json.Unmarshal(raw, &flag); err != nil {
		return true
	}
	return flag
}

func ceilRat(r *big.Rat) *big.Int {
	q, m := new(big.Int).QuoRem(r.Num(), r.Denom(), new(big.Int))
	if m.Sign() > 0 {
		q.Add(q, big.NewInt(1))
	}
	return q
}

func (s *stream) notes(out *runOutcome) []string {
	notes := []string{
		"credit bound: local reservation, not enforced by the provider",
		"quota: not retrievable",
	}
	if cu := s.credits(); cu.Amount == nil {
		notes = append(notes, "credits: "+cu.Source)
	}
	if s.toolsProvided+s.agentsProvided+s.skillsProvided+s.slashProvided > 0 {
		notes = append(notes, "runtime surface: tools, agents, skills and slash commands are provided; suppression is not proven")
	}
	if s.hookMessages > 0 {
		notes = append(notes, "hook diagnostics message observed")
	}
	if s.thinkingBlocks > 0 {
		notes = append(notes, "thinking blocks observed")
	}
	if in, _ := s.tokens(); in == nil && s.requestTokens > 0 {
		notes = append(notes, "request level tokens reported without a session total")
	}
	if out.postResultTerminated {
		notes = append(notes, "process terminated after the result")
	}
	notes = append(notes, "post-result process phase: "+
		strconv.FormatInt(out.obs.ProcessMS-out.obs.ResultMS, 10)+" ms")
	return notes
}
