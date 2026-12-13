package qoder

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"

	"worker-mcp/internal/provider"
)

// runOutcome is the sanitized outcome of one process run.
type runOutcome struct {
	st                   *stream
	obs                  Observation
	exitCode             int
	postResultTerminated bool
	cleanupFailed        bool
}

func (o *runOutcome) observation() Observation { return o.obs }

// usage reports the consumption that the runtime actually reported. It is nil
// when no result message was parsed.
func (o *runOutcome) usage() *provider.Usage {
	if o.st == nil || !o.st.resultSeen {
		return nil
	}
	u := provider.Usage{CostSource: "unknown"}
	u.InputTokens, u.OutputTokens = o.st.tokens()
	u.Credits = o.st.credits()
	return &u
}

func (o *runOutcome) result() provider.Result {
	res := provider.Result{
		Content:       o.st.resultText(),
		FinishReason:  o.st.finishReason(),
		Uncertainties: o.st.notes(o),
	}
	if u := o.usage(); u != nil {
		res.Usage = *u
	}
	if len(o.st.modelKeys) == 1 {
		res.ActualModel = o.st.modelKeys[0]
	}
	return res
}

// run starts the pinned runtime, hands the order over on its standard input,
// consumes its output until the process ends or an abort condition is met, and
// always waits for the regular process end.
func (a *Adapter) run(ctx context.Context, j *job, payload []byte, controlID string,
	maxOutputTokens int) (*runOutcome, *provider.Error) {
	out := &runOutcome{st: newStream(controlID), exitCode: -1}
	cmd := exec.Command(a.cfg.CLIPath, a.argv(j, maxOutputTokens)...)
	cmd.Dir = j.work
	cmd.Env = a.env(j)
	cmd.SysProcAttr = processAttr()
	cmd.WaitDelay = a.cfg.KillGrace
	sink := newLineSink(a.cfg.MaxStdoutBytes)
	errSink := newBoundedWriter(stderrKeepBytes)
	cmd.Stdout = sink
	cmd.Stderr = errSink
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return out, &provider.Error{Code: provider.CodeUnavailable, Scope: "process",
			Detail: "input channel not available"}
	}

	started := time.Now()
	if err := cmd.Start(); err != nil {
		return out, &provider.Error{Code: provider.CodeUnavailable, Scope: "process",
			Detail: "runtime not startable"}
	}

	waitCh := make(chan error, 1)
	go func() { waitCh <- cmd.Wait() }()

	// The process is registered only after it exists, so that a shutdown can
	// never observe a half started command and never miss a running process.
	if !a.register(cmd) {
		if _, ok := terminate(cmd, waitCh, a.cfg.KillGrace); !ok {
			out.obs.CleanupFailed = true
			return out, &provider.Error{Code: provider.CodeInternal, Scope: "process",
				Sent: true, Detail: "process not terminable"}
		}
		return out, &provider.Error{Code: provider.CodeUnavailable, Scope: "process",
			Sent: true, Detail: "adapter closed"}
	}
	defer a.unregister(cmd)

	// The input stays open until the result arrived, so that the runtime sees
	// the end of the single turn only after its answer.
	release := make(chan struct{})
	var releaseOnce sync.Once
	closeInput := func() { releaseOnce.Do(func() { close(release) }) }
	defer closeInput()
	delivery := newInputDelivery()
	go deliver(stdin, payload, release, delivery)

	resultTimer := time.NewTimer(a.cfg.ResultTimeout)
	defer resultTimer.Stop()
	var cleanupTimer *time.Timer
	var cleanupC <-chan time.Time
	defer func() {
		if cleanupTimer != nil {
			cleanupTimer.Stop()
		}
	}()

	var abort *provider.Error
	var waitErr error
	var resultMS int64
	waited := false
loop:
	for {
		select {
		case <-ctx.Done():
			abort = contextError(ctx.Err())
			break loop
		case <-resultTimer.C:
			abort = &provider.Error{Code: provider.CodeTimeout, Scope: "result",
				Detail: "no result message within the result limit"}
			break loop
		case <-cleanupC:
			abort = &provider.Error{Code: provider.CodeTimeout, Scope: "cleanup",
				Detail: "process did not end after the result"}
			break loop
		case <-sink.notify:
			lines, overflow := sink.take()
			if err := out.st.consume(lines); err != nil {
				abort = err
				break loop
			}
			if overflow {
				abort = &provider.Error{Code: provider.CodeInvalidResponse, Scope: "stream",
					Detail: "output limit exceeded"}
				break loop
			}
			if out.st.resultSeen && cleanupTimer == nil {
				resultMS = time.Since(started).Milliseconds()
				resultTimer.Stop()
				cleanupTimer = time.NewTimer(a.cfg.CleanupTimeout)
				cleanupC = cleanupTimer.C
				closeInput()
			}
		case err := <-waitCh:
			waitErr = err
			waited = true
			break loop
		}
	}

	if !waited {
		// A complete result does not stop the process: the post-result phase
		// stays controlled and the process is terminated only when the cleanup
		// limit is exceeded.
		if out.st.resultSeen {
			out.postResultTerminated = true
		}
		err, ok := terminate(cmd, waitCh, a.cfg.KillGrace)
		if !ok {
			out.obs.CleanupFailed = true
			return out, &provider.Error{Code: provider.CodeInternal, Scope: "process",
				Sent: true, Detail: "process not terminable"}
		}
		waitErr = err
	}
	out.exitCode = exitCode(cmd, waitErr)
	killGroup(cmd)

	if abort == nil {
		if lines, overflow := sink.take(); len(lines) > 0 || overflow {
			if err := out.st.consume(lines); err != nil {
				abort = err
			} else if overflow {
				abort = &provider.Error{Code: provider.CodeInvalidResponse, Scope: "stream",
					Detail: "output limit exceeded"}
			}
		}
		if abort == nil && len(sink.partial()) > 0 {
			abort = &provider.Error{Code: provider.CodeInvalidResponse, Scope: "stream",
				Detail: "incomplete stream"}
		}
	}
	if resultMS == 0 && out.st.resultSeen {
		resultMS = time.Since(started).Milliseconds()
	}
	out.obs = out.buildObservation(sink, errSink, resultMS, time.Since(started).Milliseconds())

	rawText := string(sink.raw()) + "\n" + errSink.String()
	if abort != nil {
		abort.Sent = true
		abort.Usage = out.usage()
		return out, abort
	}
	if out.st.resultSeen && out.exitCode != 0 {
		return out, &provider.Error{Code: provider.CodeInvalidResponse, Scope: "exit",
			Sent: true, Detail: "process ended with a failure status", Usage: out.usage()}
	}
	if !out.st.resultSeen {
		code, scope := classifyFailure(rawText)
		sent := !(code == provider.CodeAuthFailed && !out.st.initSeen && out.exitCode != 0)
		if code == "" {
			code, scope = provider.CodeInvalidResponse, "stream"
		}
		return out, &provider.Error{Code: code, Scope: scope, Sent: sent,
			Detail: "no usable result message"}
	}
	// An answer is only accepted for an order that was completely handed over.
	if err := delivery.confirm(inputConfirmGrace); err != nil {
		return out, &provider.Error{Code: provider.CodeInternal, Scope: "input", Sent: true,
			Detail: "prompt delivery not confirmed", Usage: out.usage()}
	}
	if err := a.validate(out, rawText); err != nil {
		err.Usage = out.usage()
		return out, err
	}
	return out, nil
}

// validate applies the deny-by-default rules to a parsed result.
func (a *Adapter) validate(out *runOutcome, rawText string) *provider.Error {
	st := out.st
	if containsSecret(rawText, a.cfg.Token) {
		return &provider.Error{Code: provider.CodeUnexpectedAction, Scope: "secret", Sent: true,
			Detail: "the access token appeared in the runtime output"}
	}
	if st.result.IsError != nil && *st.result.IsError {
		code, scope := classifyFailure(rawText)
		if code == "" {
			code, scope = provider.CodeInvalidResponse, "result"
		}
		return &provider.Error{Code: code, Scope: scope, Sent: true, Detail: "runtime reported an error result"}
	}
	if st.result.Subtype != "" && st.result.Subtype != "success" {
		return &provider.Error{Code: provider.CodeInvalidResponse, Scope: "result",
			Sent: true, Detail: "unexpected result subtype"}
	}
	if st.permissionDenials > 0 {
		return unexpected("permissions")
	}
	if st.rounds() > 1 {
		return unexpected("rounds")
	}
	if err := a.checkIdentity(st); err != nil {
		return err
	}
	if strings.TrimSpace(st.resultText()) == "" {
		return &provider.Error{Code: provider.CodeInvalidResponse, Scope: "result",
			Sent: true, Detail: "empty result"}
	}
	if len(st.resultText()) > a.cfg.MaxResultBytes {
		return &provider.Error{Code: provider.CodeInvalidResponse, Scope: "result",
			Sent: true, Detail: "result exceeds the output limit"}
	}
	return nil
}

// checkIdentity separates the requested name, the reported init model and the
// billed model key. Anything unknown or contradictory is a hard error.
func (a *Adapter) checkIdentity(st *stream) *provider.Error {
	accepted := map[string]bool{a.cfg.Model: true}
	if a.cfg.ModelID != "" {
		accepted[a.cfg.ModelID] = true
	}
	if st.initModel == "" {
		return &provider.Error{Code: provider.CodeInvalidResponse, Scope: "model",
			Sent: true, Detail: "runtime reported no model identity"}
	}
	if !accepted[st.initModel] {
		return mismatch("model")
	}
	if len(st.modelKeys) != 1 || !accepted[st.modelKeys[0]] {
		return mismatch("model_usage")
	}
	for _, model := range st.assistantModels {
		if !accepted[model] {
			return mismatch("assistant_model")
		}
	}
	return nil
}

func mismatch(scope string) *provider.Error {
	return &provider.Error{Code: provider.CodeModelMismatch, Scope: scope, Sent: true,
		Detail: "the runtime used another model than the configured one"}
}

func contextError(err error) *provider.Error {
	code := provider.CodeCancelled
	if errors.Is(err, context.DeadlineExceeded) {
		code = provider.CodeTimeout
	}
	return &provider.Error{Code: code, Scope: "request", Detail: "order ended before the result"}
}

// classifyFailure maps fixed phrases of the runtime output to an error class.
// The phrases are hints only: they never turn a failure into a success and an
// unrecognized failure stays an invalid response.
func classifyFailure(text string) (string, string) {
	lower := strings.ToLower(text)
	switch {
	case containsAny(lower, "not logged in", "please run /login", "unauthorized",
		"invalid access token", "authentication failed"):
		return provider.CodeAuthFailed, "auth"
	case containsAny(lower, "rate limit", "too many requests", "http 429"):
		return provider.CodeRateLimited, "provider"
	case containsAny(lower, "insufficient credits", "credits exhausted", "out of credits",
		"quota exceeded"):
		return provider.CodeBudgetBlocked, "credits"
	default:
		return "", ""
	}
}

func containsAny(text string, phrases ...string) bool {
	for _, phrase := range phrases {
		if strings.Contains(text, phrase) {
			return true
		}
	}
	return false
}

func containsSecret(text, token string) bool {
	if token == "" {
		return false
	}
	return strings.Contains(text, token)
}

func exitCode(cmd *exec.Cmd, waitErr error) int {
	if cmd.ProcessState != nil {
		return cmd.ProcessState.ExitCode()
	}
	if waitErr == nil {
		return 0
	}
	return -1
}

// terminate sends a stop signal to the whole process tree, waits for the grace
// period and escalates to a hard kill.
func terminate(cmd *exec.Cmd, waitCh <-chan error, grace time.Duration) (error, bool) {
	_ = signalTree(cmd, syscall.SIGTERM)
	select {
	case err := <-waitCh:
		return err, true
	case <-time.After(grace):
	}
	_ = signalTree(cmd, syscall.SIGKILL)
	select {
	case err := <-waitCh:
		return err, true
	case <-time.After(grace):
		return nil, false
	}
}

// register adds a started process to the live set and reports whether the
// adapter is still open. A process of a closed adapter is terminated by the
// caller, so that it cannot outlive the server.
func (a *Adapter) register(cmd *exec.Cmd) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closed {
		return false
	}
	a.live[cmd] = struct{}{}
	return true
}

func (a *Adapter) unregister(cmd *exec.Cmd) {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.live, cmd)
}

func (o *runOutcome) buildObservation(sink *lineSink, errSink *boundedWriter, resultMS, processMS int64) Observation {
	st := o.st
	return Observation{
		Messages:              st.messages,
		InitSeen:              st.initSeen,
		ReportedModel:         st.initModel,
		ModelUsageKeys:        len(st.modelKeys),
		Rounds:                st.rounds(),
		ToolsProvided:         st.toolsProvided,
		AgentsProvided:        st.agentsProvided,
		SkillsProvided:        st.skillsProvided,
		SlashCommandsProvided: st.slashProvided,
		MCPServersReported:    st.mcpReported,
		PluginsReported:       st.pluginsReported,
		ArtifactsReported:     st.artifacts,
		ToolUseBlocks:         st.toolUse,
		PermissionDenials:     st.permissionDenials,
		HookMessages:          st.hookMessages,
		SystemMessages:        st.systemMessages,
		ThinkingBlocks:        st.thinkingBlocks,
		ControlAcknowledged:   st.controlAck,
		KeepAliveMessages:     st.keepAlives,
		ResultMS:              resultMS,
		ProcessMS:             processMS,
		PostResultTerminated:  o.postResultTerminated,
		CleanupFailed:         o.cleanupFailed,
		ExitCode:              o.exitCode,
		StdoutBytes:           sink.total(),
		StderrBytes:           errSink.total(),
	}
}

// lineSink splits the runtime output into lines and keeps a bounded copy for
// the secret check. Writes never block, so a full backlog cannot stop the
// process from being terminated.
type lineSink struct {
	mu       sync.Mutex
	rawBuf   []byte
	pending  [][]byte
	tail     []byte
	bytes    int64
	max      int64
	maxLine  int
	overflow bool
	notify   chan struct{}
}

func newLineSink(max int64) *lineSink {
	return &lineSink{max: max, maxLine: 1 << 20, notify: make(chan struct{}, 1)}
}

func (s *lineSink) Write(p []byte) (int, error) {
	s.mu.Lock()
	s.bytes += int64(len(p))
	if int64(len(s.rawBuf))+int64(len(p)) > s.max {
		s.overflow = true
		s.mu.Unlock()
		s.signal()
		return len(p), nil
	}
	s.rawBuf = append(s.rawBuf, p...)
	s.tail = append(s.tail, p...)
	for {
		idx := bytes.IndexByte(s.tail, '\n')
		if idx < 0 {
			break
		}
		line := make([]byte, idx)
		copy(line, s.tail[:idx])
		s.pending = append(s.pending, line)
		s.tail = s.tail[idx+1:]
	}
	if len(s.tail) > s.maxLine {
		s.overflow = true
		s.tail = nil
	}
	s.mu.Unlock()
	s.signal()
	return len(p), nil
}

func (s *lineSink) signal() {
	select {
	case s.notify <- struct{}{}:
	default:
	}
}

// take returns the complete lines that were not consumed yet and reports
// whether the output limit was exceeded.
func (s *lineSink) take() ([][]byte, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	lines := s.pending
	s.pending = nil
	return lines, s.overflow
}

// partial returns an unterminated last line, which marks an incomplete stream.
func (s *lineSink) partial() []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.tail
}

func (s *lineSink) raw() []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.rawBuf
}

func (s *lineSink) total() int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.bytes
}

// boundedWriter keeps a bounded copy of the diagnostics stream.
type boundedWriter struct {
	mu    sync.Mutex
	buf   []byte
	max   int
	bytes int64
}

func newBoundedWriter(max int) *boundedWriter { return &boundedWriter{max: max} }

func (w *boundedWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.bytes += int64(len(p))
	if room := w.max - len(w.buf); room > 0 {
		if room > len(p) {
			room = len(p)
		}
		w.buf = append(w.buf, p[:room]...)
	}
	return len(p), nil
}

func (w *boundedWriter) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return string(w.buf)
}

func (w *boundedWriter) total() int64 {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.bytes
}
