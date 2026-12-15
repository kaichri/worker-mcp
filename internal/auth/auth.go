// Package auth implements short-lived static bearer tokens per client.
package auth

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
)

const (
	ScopeExecute = "worker:execute"
	ScopeRead    = "worker:read"
	// ScopeAdminRead authorizes the read-only management tools: status,
	// provider list, config read, usage and history.
	ScopeAdminRead = "worker:admin:read"
	// ScopeAdminWrite authorizes the management tools that change the runtime
	// configuration. It never implies ScopeAdminRead; a write-only token is
	// deliberately blind.
	ScopeAdminWrite = "worker:admin:write"
)

var (
	ErrUnauthorized = errors.New("unauthorized")
	ErrForbidden    = errors.New("forbidden")
)

// Entry is one provisioned token, stored only as a hash.
type Entry struct {
	Client    string
	Hash      string
	Scopes    []string
	ExpiresAt time.Time
}

// Identity is the authenticated caller.
type Identity struct {
	Client string
	Scopes map[string]bool
}

// Has reports whether the identity carries a scope.
func (i *Identity) Has(scope string) bool {
	return i != nil && i.Scopes[scope]
}

// Store holds the provisioned tokens.
type Store struct {
	entries []Entry
}

// NewStore validates entries and builds the store.
func NewStore(entries []Entry) (*Store, error) {
	if len(entries) == 0 {
		return nil, errors.New("auth: no tokens configured")
	}
	seen := make(map[string]bool, len(entries))
	for _, e := range entries {
		if strings.TrimSpace(e.Client) == "" {
			return nil, errors.New("auth: token without client")
		}
		if len(e.Hash) != 64 {
			return nil, fmt.Errorf("auth: client %s has an invalid hash", e.Client)
		}
		if _, err := hex.DecodeString(e.Hash); err != nil {
			return nil, fmt.Errorf("auth: client %s has an invalid hash", e.Client)
		}
		if len(e.Scopes) == 0 {
			return nil, fmt.Errorf("auth: client %s has no scope", e.Client)
		}
		if e.ExpiresAt.IsZero() {
			return nil, fmt.Errorf("auth: client %s has no expiry", e.Client)
		}
		key := strings.ToLower(e.Hash)
		if seen[key] {
			return nil, errors.New("auth: duplicate token hash")
		}
		seen[key] = true
	}
	return &Store{entries: entries}, nil
}

// HashToken returns the lowercase sha256 hex digest of a bearer token.
func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// ParseEntry reads one line of the token file:
// client|sha256hex|scope1,scope2|RFC3339 expiry. The expiry is mandatory.
func ParseEntry(line string) (Entry, error) {
	var e Entry
	parts := strings.Split(strings.TrimSpace(line), "|")
	if len(parts) != 4 {
		return e, errors.New("auth: token line needs four fields")
	}
	e.Client = strings.TrimSpace(parts[0])
	e.Hash = strings.ToLower(strings.TrimSpace(parts[1]))
	if len(e.Hash) != 64 {
		return e, fmt.Errorf("auth: client %s has an invalid hash", e.Client)
	}
	if _, err := hex.DecodeString(e.Hash); err != nil {
		return e, fmt.Errorf("auth: client %s has an invalid hash", e.Client)
	}
	for _, s := range strings.Split(parts[2], ",") {
		if s = strings.TrimSpace(s); s != "" {
			e.Scopes = append(e.Scopes, s)
		}
	}
	expiry := strings.TrimSpace(parts[3])
	if expiry == "" {
		return e, fmt.Errorf("auth: client %s needs an expiry", e.Client)
	}
	t, err := time.Parse(time.RFC3339, expiry)
	if err != nil {
		return e, fmt.Errorf("auth: invalid expiry for client %s", e.Client)
	}
	e.ExpiresAt = t.UTC()
	return e, nil
}

// LoadFile reads all token entries from a file.
func LoadFile(path string) ([]Entry, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var entries []Entry
	for i, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		e, err := ParseEntry(line)
		if err != nil {
			return nil, fmt.Errorf("auth: line %d: %w", i+1, err)
		}
		entries = append(entries, e)
	}
	return entries, nil
}

// Authenticate validates the Authorization header and returns the identity.
func (s *Store) Authenticate(header string, now time.Time) (*Identity, error) {
	const prefix = "bearer "
	value := strings.TrimSpace(header)
	if len(value) <= len(prefix) || !strings.EqualFold(value[:len(prefix)], prefix) {
		return nil, ErrUnauthorized
	}
	token := strings.TrimSpace(value[len(prefix):])
	if token == "" || len(token) > 512 || strings.ContainsAny(token, " \t\r\n") {
		return nil, ErrUnauthorized
	}
	hash := HashToken(token)
	var match *Entry
	for i := range s.entries {
		if subtle.ConstantTimeCompare([]byte(hash), []byte(s.entries[i].Hash)) == 1 {
			match = &s.entries[i]
		}
	}
	if match == nil {
		return nil, ErrUnauthorized
	}
	if !now.Before(match.ExpiresAt) {
		return nil, ErrUnauthorized
	}
	scopes := make(map[string]bool, len(match.Scopes))
	for _, sc := range match.Scopes {
		scopes[sc] = true
	}
	return &Identity{Client: match.Client, Scopes: scopes}, nil
}
