package auth

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestHashTokenIsStable(t *testing.T) {
	first := HashToken("secret-token")
	if first != HashToken("secret-token") {
		t.Error("hash is not deterministic")
	}
	if first == HashToken("secret-token-2") {
		t.Error("different tokens share a hash")
	}
	if len(first) != 64 {
		t.Errorf("hash length = %d", len(first))
	}
}

func TestParseEntry(t *testing.T) {
	expiry := time.Now().UTC().Add(time.Hour).Format(time.RFC3339)
	e, err := ParseEntry("codex|" + HashToken("t") + "|worker:execute,worker:read|" + expiry)
	if err != nil {
		t.Fatal(err)
	}
	if e.Client != "codex" || len(e.Scopes) != 2 || e.ExpiresAt.IsZero() {
		t.Errorf("unexpected entry: %+v", e)
	}
	if _, err := ParseEntry("codex|abc|worker:execute|"); err == nil {
		t.Error("short hash accepted")
	}
	if _, err := ParseEntry("codex|hash|scope"); err == nil {
		t.Error("entry with three fields accepted")
	}
	if _, err := ParseEntry("codex|" + HashToken("t") + "|worker:execute|not-a-time"); err == nil {
		t.Error("invalid expiry accepted")
	}
	if _, err := ParseEntry("codex|" + HashToken("t") + "|worker:execute|"); err == nil {
		t.Error("entry without an expiry accepted")
	}
}

func TestStoreRejectsIncompleteEntries(t *testing.T) {
	hash := HashToken("t")
	valid := time.Now().UTC().Add(time.Hour)
	cases := [][]Entry{
		{},
		{{Client: "", Hash: hash, Scopes: []string{ScopeExecute}, ExpiresAt: valid}},
		{{Client: "c", Hash: "short", Scopes: []string{ScopeExecute}, ExpiresAt: valid}},
		{{Client: "c", Hash: strings.Repeat("z", 64), Scopes: []string{ScopeExecute}, ExpiresAt: valid}},
		{{Client: "c", Hash: hash, Scopes: nil, ExpiresAt: valid}},
		{{Client: "c", Hash: hash, Scopes: []string{ScopeExecute}}},
		{{Client: "a", Hash: hash, Scopes: []string{ScopeExecute}, ExpiresAt: valid},
			{Client: "b", Hash: hash, Scopes: []string{ScopeExecute}, ExpiresAt: valid}},
	}
	for i, entries := range cases {
		if _, err := NewStore(entries); err == nil {
			t.Errorf("case %d was accepted", i)
		}
	}
}

func TestAuthenticate(t *testing.T) {
	hash := HashToken("good-token")
	expiry := time.Now().UTC().Add(time.Hour)
	store, err := NewStore([]Entry{
		{Client: "codex", Hash: hash, Scopes: []string{ScopeExecute}, ExpiresAt: expiry},
		{Client: "expired", Hash: HashToken("old-token"), Scopes: []string{ScopeExecute},
			ExpiresAt: time.Now().UTC().Add(-time.Minute)},
	})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()

	id, err := store.Authenticate("Bearer good-token", now)
	if err != nil {
		t.Fatalf("valid token rejected: %v", err)
	}
	if id.Client != "codex" || !id.Has(ScopeExecute) || id.Has(ScopeRead) {
		t.Errorf("unexpected identity: %+v", id)
	}
	if _, err := store.Authenticate("bearer good-token", now); err != nil {
		t.Error("scheme comparison must be case insensitive")
	}
	for _, header := range []string{"", "good-token", "Bearer ", "Bearer wrong", "Basic good-token",
		"Bearer good-token extra"} {
		if _, err := store.Authenticate(header, now); err == nil {
			t.Errorf("header %q was accepted", header)
		}
	}
	if _, err := store.Authenticate("Bearer old-token", now); err == nil {
		t.Error("expired token was accepted")
	}
	if _, err := store.Authenticate("Bearer good-token", expiry); err == nil {
		t.Error("token was accepted at its expiry instant")
	}
	if _, err := store.Authenticate("Bearer good-token", expiry.Add(-time.Second)); err != nil {
		t.Errorf("token was rejected before its expiry: %v", err)
	}
}

func TestLoadFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "tokens")
	content := "# comment\n\ncodex|" + HashToken("a") + "|worker:execute|2030-01-01T00:00:00Z\r\nlocal|" +
		HashToken("b") + "|worker:read|2030-01-01T00:00:00Z\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	entries, err := LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 || entries[0].Client != "codex" || entries[1].Client != "local" {
		t.Fatalf("unexpected entries: %+v", entries)
	}
	if _, err := LoadFile(filepath.Join(dir, "missing")); err == nil {
		t.Error("missing file was accepted")
	}

	withoutExpiry := filepath.Join(dir, "no-expiry")
	if err := os.WriteFile(withoutExpiry, []byte("codex|"+HashToken("a")+"|worker:execute|\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadFile(withoutExpiry); err == nil {
		t.Error("token file without an expiry was accepted")
	}
}
