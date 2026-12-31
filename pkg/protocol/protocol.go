// Package protocol defines the messages exchanged between the agent and the hub.
// It has no dependencies outside the standard library so both sides can share it.
package protocol

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/Mohammed-Mojaly/mendwatch/pkg/rules"
)

// Version is the protocol version spoken by this build. The hub accepts
// agents that speak Version or Version-1.
const Version = 1

const (
	EnrollPath  = "/agent/v1/enroll"
	ConnectPath = "/agent/v1/connect"

	// MaxMessageBytes bounds every frame read by either side.
	MaxMessageBytes = 1 << 20
	MaxServices     = 1000
	MaxSamples      = 120
	MaxProbes       = 16
	MaxAckIDs       = 1000
	MaxCustomUnits  = 100
	MaxString       = 512
	MaxTopProcesses = 10
	MaxTargets      = 500
	MaxComponents   = 8000 // per target
)

// Message types.
const (
	TypeHello        = "hello"
	TypeMetrics      = "metrics"
	TypeServiceState = "service_state"
	TypeEvent        = "event"
	TypeInventory    = "inventory"
	TypePolicy       = "policy"
	TypeCommand      = "command"
	TypeAck          = "ack"
	TypeComponents   = "components"
)

// Accepts reports whether a peer speaking version v can be served.
func Accepts(v int) bool {
	return v == Version || (v == Version-1 && v >= 1)
}

// Envelope wraps every message on the wire.
type Envelope struct {
	V       int             `json:"v"`
	Type    string          `json:"type"`
	ID      string          `json:"id"`
	TS      time.Time       `json:"ts"`
	Payload json.RawMessage `json:"payload"`
}

// NewEnvelope marshals payload into an envelope of the given type.
func NewEnvelope(typ, id string, ts time.Time, payload any) (Envelope, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return Envelope{}, fmt.Errorf("marshal %s payload: %w", typ, err)
	}
	return Envelope{V: Version, Type: typ, ID: id, TS: ts.UTC(), Payload: raw}, nil
}

// Decode parses a frame into an envelope and checks the outer fields.
func Decode(frame []byte) (Envelope, error) {
	if len(frame) > MaxMessageBytes {
		return Envelope{}, errors.New("message too large")
	}
	var env Envelope
	if err := json.Unmarshal(frame, &env); err != nil {
		return Envelope{}, fmt.Errorf("decode envelope: %w", err)
	}
	if !Accepts(env.V) {
		return Envelope{}, fmt.Errorf("unsupported protocol version %d", env.V)
	}
	if env.Type == "" || len(env.Type) > 32 {
		return Envelope{}, errors.New("missing message type")
	}
	if env.ID == "" || len(env.ID) > 64 {
		return Envelope{}, errors.New("missing or oversized message id")
	}
	return env, nil
}

// Unpack decodes the payload into dst and validates it when dst implements Validator.
func Unpack(env Envelope, dst any) error {
	if err := json.Unmarshal(env.Payload, dst); err != nil {
		return fmt.Errorf("decode %s payload: %w", env.Type, err)
	}
	if v, ok := dst.(Validator); ok {
		if err := v.Validate(); err != nil {
			return fmt.Errorf("invalid %s payload: %w", env.Type, err)
		}
	}
	return nil
}

// Validator is implemented by payloads that can check their own bounds.
type Validator interface {
	Validate() error
}

// OSInfo describes the operating system of a server.
type OSInfo struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Version        string `json:"version"`
	PrettyName     string `json:"pretty_name"`
	Kernel         string `json:"kernel"`
	Arch           string `json:"arch"`
	SystemdVersion int    `json:"systemd_version"`
}

// EnrollRequest is posted by an agent to EnrollPath.
type EnrollRequest struct {
	Token        string `json:"token"`
	Hostname     string `json:"hostname"`
	MachineID    string `json:"machine_id"`
	OS           OSInfo `json:"os"`
	AgentVersion string `json:"agent_version"`
}

func (r *EnrollRequest) Validate() error {
	if r.Token == "" || len(r.Token) > 128 {
		return errors.New("token is required")
	}
	if r.Hostname == "" || len(r.Hostname) > 253 {
		return errors.New("hostname is required")
	}
	return boundedStrings(r.MachineID, r.AgentVersion, r.OS.ID, r.OS.Name, r.OS.Version, r.OS.PrettyName, r.OS.Kernel, r.OS.Arch)
}

// EnrollResponse returns the agent's credentials. The secret is shown once.
type EnrollResponse struct {
	AgentID  string `json:"agent_id"`
	Secret   string `json:"secret"`
	ServerID int64  `json:"server_id"`
}

// Probe is a liveness probe for a service.
type Probe struct {
	Type    string `json:"type"` // "tcp" or "unix"
	Address string `json:"address"`
}

// Service is the wire form of a discovered service. It never carries commands.
type Service struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	Kind      string  `json:"kind"`
	Version   string  `json:"version,omitempty"`
	Detector  string  `json:"detector"`
	Unit      string  `json:"unit,omitempty"`
	Probes    []Probe `json:"probes,omitempty"`
	CanReload bool    `json:"can_reload"`
	HasTest   bool    `json:"has_test"`
	Protected bool    `json:"protected"`
}

func (s Service) validate() error {
	if s.ID == "" || s.Kind == "" || s.Detector == "" {
		return errors.New("service id, kind and detector are required")
	}
	if len(s.Probes) > MaxProbes {
		return errors.New("too many probes")
	}
	return boundedStrings(s.ID, s.Name, s.Kind, s.Version, s.Detector, s.Unit)
}

// Hello is the first message of every connection.
type Hello struct {
	AgentVersion  string    `json:"agent_version"`
	Hostname      string    `json:"hostname"`
	OS            OSInfo    `json:"os"`
	Detectors     []string  `json:"detectors"`
	Services      []Service `json:"services"` // null before the agent's first scan: keep the known inventory
	PolicyVersion int64     `json:"policy_version"`
	BootTime      time.Time `json:"boot_time"`
}

func (h *Hello) Validate() error {
	if len(h.Detectors) > 32 {
		return errors.New("too many detectors")
	}
	return validateServices(h.Services)
}

// Inventory replaces the server's service list.
type Inventory struct {
	Services []Service `json:"services"`
}

func (i *Inventory) Validate() error { return validateServices(i.Services) }

func validateServices(services []Service) error {
	if len(services) > MaxServices {
		return errors.New("too many services")
	}
	seen := make(map[string]bool, len(services))
	for _, s := range services {
		if err := s.validate(); err != nil {
			return err
		}
		if seen[s.ID] {
			return fmt.Errorf("duplicate service id %q", s.ID)
		}
		seen[s.ID] = true
	}
	return nil
}

// Component target kinds.
const (
	TargetSystem   = "system"   // the distribution and its packages
	TargetSoftware = "software" // one program installed outside the distribution
	TargetApp      = "app"      // a project's libraries
)

// Component ecosystems that are not a public package registry of their own.
const (
	EcosystemOS       = "os"       // the distribution release itself, e.g. ubuntu 24.04
	EcosystemSoftware = "software" // an upstream program, e.g. php 8.3.30
)

// Component is one installed piece of software with its version. Only public
// names are reported: private packages stay on the server.
type Component struct {
	Ecosystem string `json:"e"`
	Name      string `json:"n"`
	Version   string `json:"v"`
}

// ComponentTarget is one place software is installed in.
type ComponentTarget struct {
	Key        string      `json:"key"`
	Kind       string      `json:"kind"`
	Name       string      `json:"name"`
	Path       string      `json:"path,omitempty"`
	Components []Component `json:"components"`
}

// Components reports installed software. A large report is split over several
// messages: each carries some targets in full, and Keys always names every
// target of the server so the hub can drop the ones that are gone.
type Components struct {
	Keys    []string          `json:"keys"`
	Targets []ComponentTarget `json:"targets"`
}

func (c *Components) Validate() error {
	if len(c.Keys) > MaxTargets || len(c.Targets) > MaxTargets {
		return errors.New("too many component targets")
	}
	known := make(map[string]bool, len(c.Keys))
	for _, k := range c.Keys {
		if k == "" || len(k) > MaxString {
			return errors.New("invalid component target key")
		}
		known[k] = true
	}
	for _, t := range c.Targets {
		if !known[t.Key] {
			return errors.New("component target missing from keys")
		}
		switch t.Kind {
		case TargetSystem, TargetSoftware, TargetApp:
		default:
			return fmt.Errorf("unknown component target kind %q", t.Kind)
		}
		if t.Name == "" || len(t.Components) > MaxComponents {
			return errors.New("invalid component target")
		}
		if err := boundedStrings(t.Name, t.Path); err != nil {
			return err
		}
		for _, p := range t.Components {
			if p.Ecosystem == "" || p.Name == "" || p.Version == "" {
				return errors.New("component without ecosystem, name or version")
			}
			if err := boundedStrings(p.Ecosystem, p.Name, p.Version); err != nil {
				return err
			}
		}
	}
	return nil
}

// Service states.
const (
	StateRunning  = "running"
	StateDegraded = "degraded"
	StateStopped  = "stopped"
	StateUnknown  = "unknown"
)

// ValidState reports whether s is a known service state.
func ValidState(s string) bool {
	switch s {
	case StateRunning, StateDegraded, StateStopped, StateUnknown:
		return true
	}
	return false
}

// DiskSample is the usage of one mounted filesystem.
type DiskSample struct {
	Mount      string  `json:"mount"`
	Device     string  `json:"device,omitempty"`
	TotalBytes uint64  `json:"total_bytes"`
	UsedBytes  uint64  `json:"used_bytes"`
	Percent    float64 `json:"percent"`
	ReadBps    float64 `json:"read_bps"`
	WriteBps   float64 `json:"write_bps"`
	InodesPct  float64 `json:"inodes_percent"`
}

// NetSample is the throughput of one interface.
type NetSample struct {
	Iface string  `json:"iface"`
	RxBps float64 `json:"rx_bps"`
	TxBps float64 `json:"tx_bps"`
}

// ServiceSample is one measurement of a service. Extra carries additional
// named metrics so deeper checks can be added without a protocol change.
type ServiceSample struct {
	ID          string             `json:"id"`
	State       string             `json:"state"`
	CPUPercent  float64            `json:"cpu_percent"`
	MemoryBytes uint64             `json:"memory_bytes"`
	Extra       map[string]float64 `json:"extra,omitempty"`
}

// ServerSample is one measurement of the whole server.
type ServerSample struct {
	TS            time.Time       `json:"ts"`
	CPUPercent    float64         `json:"cpu_percent"`
	Load1         float64         `json:"load1"`
	Load5         float64         `json:"load5"`
	Load15        float64         `json:"load15"`
	MemTotalBytes uint64          `json:"mem_total_bytes"`
	MemUsedBytes  uint64          `json:"mem_used_bytes"`
	MemPercent    float64         `json:"mem_percent"`
	SwapTotal     uint64          `json:"swap_total_bytes"`
	SwapUsed      uint64          `json:"swap_used_bytes"`
	SwapPercent   float64         `json:"swap_percent"`
	UptimeSeconds uint64          `json:"uptime_seconds"`
	Disks         []DiskSample    `json:"disks,omitempty"`
	Net           []NetSample     `json:"net,omitempty"`
	Services      []ServiceSample `json:"services,omitempty"`
	// Top holds the processes using the most memory and CPU, grouped by
	// service or by command name, so a high reading can be explained.
	Top []ProcessGroup `json:"top,omitempty"`
}

// ProcessGroup is a set of processes counted together: a detected service's
// process tree, or every other process with the same command name.
type ProcessGroup struct {
	Name        string  `json:"name"`
	ServiceID   string  `json:"service_id,omitempty"`
	Processes   int     `json:"processes"`
	CPUPercent  float64 `json:"cpu_percent"`
	MemoryBytes uint64  `json:"memory_bytes"`
}

// Metrics is a batch of samples.
type Metrics struct {
	Samples []ServerSample `json:"samples"`
}

func (m *Metrics) Validate() error {
	if len(m.Samples) == 0 || len(m.Samples) > MaxSamples {
		return errors.New("metrics batch must hold 1 to MaxSamples samples")
	}
	for _, s := range m.Samples {
		if s.TS.IsZero() {
			return errors.New("sample without timestamp")
		}
		if len(s.Disks) > 64 || len(s.Net) > 64 || len(s.Services) > MaxServices || len(s.Top) > MaxTopProcesses {
			return errors.New("sample too large")
		}
		for _, g := range s.Top {
			if g.Name == "" || len(g.Name) > MaxString || len(g.ServiceID) > MaxString {
				return errors.New("invalid process group")
			}
		}
		for _, svc := range s.Services {
			if svc.ID == "" || len(svc.ID) > MaxString || !ValidState(svc.State) || len(svc.Extra) > 32 {
				return errors.New("invalid service sample")
			}
		}
	}
	return nil
}

// ServiceState reports a state change.
type ServiceState struct {
	ServiceID string    `json:"service_id"`
	From      string    `json:"from"`
	To        string    `json:"to"`
	Reason    string    `json:"reason,omitempty"`
	At        time.Time `json:"at"`
}

func (s *ServiceState) Validate() error {
	if s.ServiceID == "" || !ValidState(s.To) || (s.From != "" && !ValidState(s.From)) {
		return errors.New("invalid service state change")
	}
	return boundedStrings(s.ServiceID, s.Reason)
}

// Event kinds.
const (
	EventRuleFired     = "rule_fired"
	EventRuleRecovered = "rule_recovered"
	EventHealAttempt   = "heal_attempt"
	EventHealSucceeded = "heal_succeeded"
	EventHealFailed    = "heal_failed"
	EventCheckError    = "check_error"
	EventCommandResult = "command_result"
)

// ValidEventKind reports whether k is a known event kind.
func ValidEventKind(k string) bool {
	switch k {
	case EventRuleFired, EventRuleRecovered, EventHealAttempt, EventHealSucceeded, EventHealFailed, EventCheckError, EventCommandResult:
		return true
	}
	return false
}

// Event is something the agent did or saw. Events are buffered on disk and
// acknowledged by the hub; the envelope ID is the deduplication key.
type Event struct {
	Kind      string         `json:"kind"`
	RuleID    string         `json:"rule_id,omitempty"`
	RuleName  string         `json:"rule_name,omitempty"`
	ServiceID string         `json:"service_id,omitempty"`
	Metric    string         `json:"metric,omitempty"`
	Observed  string         `json:"observed,omitempty"`
	Attempt   int            `json:"attempt,omitempty"`
	Action    string         `json:"action,omitempty"`
	Severity  string         `json:"severity,omitempty"`
	Reason    string         `json:"reason,omitempty"`
	Message   string         `json:"message,omitempty"`
	CommandID string         `json:"command_id,omitempty"`
	OK        bool           `json:"ok,omitempty"`
	At        time.Time      `json:"at"`
	Context   map[string]any `json:"context,omitempty"`
}

func (e *Event) Validate() error {
	if !ValidEventKind(e.Kind) {
		return fmt.Errorf("unknown event kind %q", e.Kind)
	}
	if e.Severity != "" && !rules.ValidSeverity(e.Severity) {
		return errors.New("invalid severity")
	}
	if len(e.Message) > 4096 || len(e.Context) > 32 {
		return errors.New("event too large")
	}
	return boundedStrings(e.RuleID, e.RuleName, e.ServiceID, e.Metric, e.Observed, e.Action, e.Reason, e.CommandID)
}

// Policy is the flattened rule set for one agent plus its maintenance state.
type Policy struct {
	Version             int64        `json:"version"`
	Rules               []rules.Rule `json:"rules"`
	Maintenance         bool         `json:"maintenance"`
	MaintenanceServices []string     `json:"maintenance_services,omitempty"`
	AutoHealDisabled    []string     `json:"auto_heal_disabled,omitempty"`
	// CustomUnits are extra systemd units (by name) the user asked the agent to watch.
	CustomUnits []string `json:"custom_units,omitempty"`
}

// DropInvalidRules removes the rules that do not validate and names them. The
// hub validates every rule it stores, so such a rule comes from a newer hub
// (a metric or target this agent does not know): the agent keeps the rest of
// the policy instead of ignoring all of it.
func (p *Policy) DropInvalidRules() []string {
	var dropped []string
	kept := p.Rules[:0]
	for _, r := range p.Rules {
		if err := r.Validate(); err != nil {
			dropped = append(dropped, fmt.Sprintf("%s: %v", r.Name, err))
			continue
		}
		kept = append(kept, r)
	}
	p.Rules = kept
	return dropped
}

func (p *Policy) Validate() error {
	if len(p.Rules) > 1000 || len(p.MaintenanceServices) > MaxServices || len(p.AutoHealDisabled) > MaxServices || len(p.CustomUnits) > MaxCustomUnits {
		return errors.New("policy too large")
	}
	if err := boundedStrings(p.CustomUnits...); err != nil {
		return err
	}
	for i := range p.Rules {
		if err := p.Rules[i].Validate(); err != nil {
			return fmt.Errorf("rule %q: %w", p.Rules[i].Name, err)
		}
	}
	return nil
}

// Command actions.
const (
	CommandRestart        = "restart"
	CommandReload         = "reload"
	CommandRescan         = "rescan"
	CommandSetMaintenance = "set_maintenance"
)

// Command asks the agent to act. It names services by ID only; the agent
// runs the detector's own command for that service.
type Command struct {
	Action      string `json:"action"`
	ServiceID   string `json:"service_id,omitempty"`
	Maintenance *bool  `json:"maintenance,omitempty"`
}

func (c *Command) Validate() error {
	switch c.Action {
	case CommandRestart, CommandReload:
		if c.ServiceID == "" {
			return errors.New("service_id is required")
		}
	case CommandRescan:
	case CommandSetMaintenance:
		if c.Maintenance == nil {
			return errors.New("maintenance flag is required")
		}
	default:
		return fmt.Errorf("unknown command %q", c.Action)
	}
	return boundedStrings(c.ServiceID)
}

// Ack confirms receipt of buffered events so the agent can drop them.
type Ack struct {
	IDs []string `json:"ids"`
}

func (a *Ack) Validate() error {
	if len(a.IDs) > MaxAckIDs {
		return errors.New("too many ids")
	}
	return nil
}

func boundedStrings(values ...string) error {
	for _, v := range values {
		if len(v) > MaxString {
			return errors.New("field too long")
		}
	}
	return nil
}
