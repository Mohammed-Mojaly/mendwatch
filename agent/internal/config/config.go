// Package config reads and writes the agent configuration file.
package config

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/fsutil"
	"github.com/Mohammed-Mojaly/mendwatch/pkg/brand"
)

// Config is the content of agent.yaml.
type Config struct {
	HubURL      string   `yaml:"hub_url"`
	AgentID     string   `yaml:"agent_id"`
	Secret      string   `yaml:"secret"`
	Insecure    bool     `yaml:"insecure,omitempty"`
	StateDir    string   `yaml:"state_dir,omitempty"`
	CustomUnits []string `yaml:"custom_units,omitempty"`
	// ObserveOnly makes the agent watch and report but never restart, reload or
	// run a command from the hub. Set on the server itself, so the hub cannot lift it.
	ObserveOnly bool   `yaml:"observe_only,omitempty"`
	LogLevel    string `yaml:"log_level,omitempty"`
}

// Load reads a config file.
func Load(path string) (Config, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return Config{}, err
	}
	var c Config
	if err := yaml.Unmarshal(b, &c); err != nil {
		return Config{}, fmt.Errorf("%s: %w", path, err)
	}
	return c, nil
}

// Save writes the config atomically with mode 0600: it holds the agent secret.
func (c Config) Save(path string) error {
	b, err := yaml.Marshal(c)
	if err != nil {
		return err
	}
	return fsutil.WriteFileAtomic(path, b, 0o600)
}

// State returns the state directory.
func (c Config) State() string {
	if c.StateDir != "" {
		return c.StateDir
	}
	return brand.StateDir
}

// Validate checks that the agent is enrolled and the hub URL is acceptable.
func (c Config) Validate() error {
	if c.AgentID == "" || c.Secret == "" {
		return errors.New("agent is not enrolled: agent_id and secret are missing")
	}
	return CheckHubURL(c.HubURL, c.Insecure)
}

// CheckHubURL refuses plain HTTP unless insecure mode was asked for explicitly.
func CheckHubURL(u string, insecure bool) error {
	switch {
	case strings.HasPrefix(u, "https://"):
		return nil
	case strings.HasPrefix(u, "http://"):
		if insecure {
			return nil
		}
		return errors.New("refusing plain http:// hub URL without --insecure")
	}
	return fmt.Errorf("hub URL must start with https:// (got %q)", u)
}
