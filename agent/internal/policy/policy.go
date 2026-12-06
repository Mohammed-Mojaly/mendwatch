// Package policy caches the last policy received from the hub on disk so
// the agent keeps healing across restarts and hub outages.
package policy

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/fsutil"
	"github.com/Mohammed-Mojaly/mendwatch/pkg/protocol"
	"github.com/Mohammed-Mojaly/mendwatch/pkg/rules"
)

// FileName is the cache file inside the state directory.
const FileName = "policy.json"

// Default is the policy used before the hub has sent one.
func Default() protocol.Policy {
	return protocol.Policy{Version: 0, Rules: rules.Defaults()}
}

// Store reads and writes the cached policy.
type Store struct{ Path string }

// NewStore returns the store for a state directory.
func NewStore(stateDir string) Store { return Store{Path: filepath.Join(stateDir, FileName)} }

// Load returns the cached policy, or the defaults when none is cached.
// A corrupt or invalid cache is reported and the defaults are returned.
func (s Store) Load() (protocol.Policy, error) {
	b, err := os.ReadFile(s.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return Default(), nil
	}
	if err != nil {
		return Default(), err
	}
	p, err := Parse(b)
	if err != nil {
		return Default(), fmt.Errorf("%s: %w", s.Path, err)
	}
	return p, nil
}

// Save validates p and writes it atomically with mode 0600.
func (s Store) Save(p protocol.Policy) error {
	if err := p.Validate(); err != nil {
		return err
	}
	b, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	return fsutil.WriteFileAtomic(s.Path, b, 0o600)
}

// Parse decodes and validates a policy. It accepts either a policy object
// or a bare array of rules (handy for `heal --policy`).
func Parse(b []byte) (protocol.Policy, error) {
	var p protocol.Policy
	if err := json.Unmarshal(b, &p); err != nil {
		var rs []rules.Rule
		if err2 := json.Unmarshal(b, &rs); err2 != nil {
			return protocol.Policy{}, fmt.Errorf("decode policy: %w", err)
		}
		p = protocol.Policy{Rules: rs}
	}
	if err := p.Validate(); err != nil {
		return protocol.Policy{}, err
	}
	return p, nil
}
