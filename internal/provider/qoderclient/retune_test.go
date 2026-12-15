package qoderclient

import (
	"context"
	"testing"
	"time"
)

// TestRetuneRefusesIdentityChange verifies the dynamic-field swap of a
// connected client against the real adapter: dynamic fields move without a
// reconnect and stay effective, any identity change is refused so that a
// verified adapter session cannot be silently redirected.
func TestRetuneRefusesIdentityChange(t *testing.T) {
	rt := &stubRuntime{}
	socket, secretFile := startRealAdapter(t, rt)
	cfg := Config{
		SocketPath: socket, SecretFile: secretFile,
		DialTimeout: time.Second, RequestTimeout: 5 * time.Second,
		Expect: testExpect(),
	}
	client, err := New(cfg)
	if err != nil {
		t.Fatalf("connect failed: %v", err)
	}
	defer client.Close()

	// A dynamic change is accepted and effective. The request timeout stays
	// within the adapter's own bound of this fixture (5 s).
	retuned := cfg
	retuned.DialTimeout = 3 * time.Second
	retuned.RequestTimeout = 4 * time.Second
	if err := client.Retune(retuned); err != nil {
		t.Fatalf("dynamic retune refused: %v", err)
	}
	if got := client.Snapshot().DialTimeout; got != 3*time.Second {
		t.Fatalf("dial timeout %v, want 3s", got)
	}

	// Any identity change is refused and leaves the old identity in force.
	for name, change := range map[string]func(*Config){
		"model":        func(c *Config) { c.Expect.Model = "other" },
		"socket":       func(c *Config) { c.SocketPath = "/tmp/other.sock" },
		"secret":       func(c *Config) { c.SecretFile = "/tmp/other.secret" },
		"cli_sha":      func(c *Config) { c.Expect.CLISHA256 = "x" },
		"settings":     func(c *Config) { c.Expect.SettingsSHA256 = "y" },
		"model_id":     func(c *Config) { c.Expect.ModelID = "z" },
		"credit_bound": func(c *Config) { c.Expect.CreditBoundNano = 1 },
	} {
		attempt := cfg
		change(&attempt)
		if err := client.Retune(attempt); err == nil {
			t.Fatalf("identity change %s accepted", name)
		}
	}
	if got := client.Snapshot().Expect.Model; got != cfg.Expect.Model {
		t.Fatalf("model identity moved to %q", got)
	}

	// The client still serves orders against the same verified adapter after
	// the refused attempts and the accepted retune.
	if _, err := client.Infer(context.Background(), testRequest()); err != nil {
		t.Fatalf("infer after retune failed: %v", err)
	}
}
