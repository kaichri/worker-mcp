package qoder

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"sync"
	"time"
)

const (
	// maxInputBytes bounds the encoded stdin frames of one order. The prompt
	// itself stays bounded by maxPromptBytes; the frames add the envelope.
	maxInputBytes = 512 << 10
	// inputConfirmGrace bounds how long a finished order waits for the report
	// of the stdin writer before the delivery of the prompt counts as
	// unconfirmed.
	inputConfirmGrace = 2 * time.Second
)

var (
	errInputTooLarge    = errors.New("qoder: input frames exceed the limit")
	errInputUnconfirmed = errors.New("qoder: prompt delivery unconfirmed")
)

type inputContent struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type inputMessage struct {
	Role    string         `json:"role"`
	Content []inputContent `json:"content"`
}

// inputUser is the user message of the documented stream-json input format.
type inputUser struct {
	Type            string       `json:"type"`
	UUID            string       `json:"uuid"`
	ParentToolUseID *string      `json:"parent_tool_use_id"`
	Message         inputMessage `json:"message"`
}

type inputControlBody struct {
	Type string `json:"type"`
}

// inputControl is the control request that opens the session of one order.
type inputControl struct {
	Type      string           `json:"type"`
	RequestID string           `json:"request_id"`
	Request   inputControlBody `json:"request"`
}

// buildInput returns the stdin payload of one order and the id of its control
// request. The payload is the documented stream-json input format of the pinned
// runtime: one control request that initializes the session and one user
// message that carries the prompt. No part of the order appears in the process
// argument list or in the child environment.
func buildInput(prompt string) ([]byte, string, error) {
	controlID, err := newInputID()
	if err != nil {
		return nil, "", err
	}
	messageID, err := newInputID()
	if err != nil {
		return nil, "", err
	}
	frames := []any{
		inputControl{Type: "control_request", RequestID: controlID,
			Request: inputControlBody{Type: "initialize"}},
		inputUser{Type: "user", UUID: messageID,
			Message: inputMessage{Role: "user",
				Content: []inputContent{{Type: "text", Text: prompt}}}},
	}
	var b strings.Builder
	for _, frame := range frames {
		raw, err := json.Marshal(frame)
		if err != nil {
			return nil, "", err
		}
		b.Write(raw)
		b.WriteByte('\n')
	}
	payload := []byte(b.String())
	if len(payload) > maxInputBytes {
		return nil, "", errInputTooLarge
	}
	return payload, controlID, nil
}

func newInputID() (string, error) {
	var buf [16]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf[:]), nil
}

// inputDelivery tracks whether the complete payload reached the process.
type inputDelivery struct {
	mu   sync.Mutex
	err  error
	done chan struct{}
}

func newInputDelivery() *inputDelivery { return &inputDelivery{done: make(chan struct{})} }

func (d *inputDelivery) finish(err error) {
	d.mu.Lock()
	d.err = err
	d.mu.Unlock()
	close(d.done)
}

// confirm reports the delivery error of the complete payload. A delivery that
// is still unfinished after the grace period counts as unconfirmed, so that an
// answer can never be accepted for an order that was not handed over.
func (d *inputDelivery) confirm(grace time.Duration) error {
	select {
	case <-d.done:
		d.mu.Lock()
		defer d.mu.Unlock()
		return d.err
	case <-time.After(grace):
		return errInputUnconfirmed
	}
}

// deliver writes the payload to the runtime and closes its standard input only
// after the caller released the single turn, so that the runtime sees the end
// of the input after its result, like the official client does.
func deliver(w io.WriteCloser, payload []byte, release <-chan struct{}, d *inputDelivery) {
	_, err := w.Write(payload)
	d.finish(err)
	<-release
	_ = w.Close()
}
