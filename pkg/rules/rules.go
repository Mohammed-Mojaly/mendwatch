// Package rules defines the rule schema shared by the hub and the agent:
// validation, condition evaluation, scope inheritance and the default rule set.
package rules

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// SchemaVersion is bumped when the rule JSON changes shape.
const SchemaVersion = 1

// Target types.
const (
	TargetService   = "service"
	TargetKind      = "kind"
	TargetServer    = "server"
	TargetProtected = "protected" // every service the detector marked protected
	TargetAll       = "all"       // every service; such rules only notify
)

// Metrics.
const (
	MetricServiceStatus = "service.status"
	MetricServiceCPU    = "service.cpu_percent"
	MetricServiceMemory = "service.memory_bytes"
	// MetricServiceRestarts counts the restarts systemd made on its own
	// (Restart=) in the last hour: a service that keeps crashing and coming
	// back never looks down.
	MetricServiceRestarts = "service.restarts_1h"
	MetricServerCPU       = "server.cpu_percent"
	MetricServerMemory    = "server.memory_percent"
	MetricServerSwap      = "server.swap_percent"
	MetricServerLoad1     = "server.load1"
	MetricServerDisk      = "server.disk_percent"
	MetricServerOffline   = "server.offline"
)

// Status values for MetricServiceStatus.
const (
	StatusDown     = "down"
	StatusDegraded = "degraded"
)

// Actions.
const (
	ActionRestart = "restart"
	ActionReload  = "reload"
	ActionNotify  = "notify"
)

// When a rule sends notifications. The empty value means NotifyAlways.
const (
	NotifyAlways    = "always"
	NotifyOnFailure = "on_failure" // only when the repair fails, then when it resolves
	NotifyNever     = "never"
)

// Severities, in increasing order.
const (
	SeverityInfo     = "info"
	SeverityWarning  = "warning"
	SeverityCritical = "critical"
)

// SeverityRank orders severities; unknown values rank 0.
func SeverityRank(s string) int {
	switch s {
	case SeverityInfo:
		return 1
	case SeverityWarning:
		return 2
	case SeverityCritical:
		return 3
	}
	return 0
}

// ValidSeverity reports whether s is a known severity.
func ValidSeverity(s string) bool { return SeverityRank(s) > 0 }

// Rule is one condition with a duration and an action.
type Rule struct {
	Schema                int        `json:"schema,omitempty"`
	ID                    string     `json:"id"`
	Name                  string     `json:"name"`
	Enabled               bool       `json:"enabled"`
	Target                Target     `json:"target"`
	When                  Condition  `json:"when"`
	For                   Duration   `json:"for"`
	Then                  string     `json:"then"`
	Notify                string     `json:"notify,omitempty"`
	ActionKind            string     `json:"action_kind,omitempty"`
	MaxAttempts           int        `json:"max_attempts,omitempty"`
	Backoff               []Duration `json:"backoff,omitempty"`
	Cooldown              Duration   `json:"cooldown,omitempty"`
	Severity              string     `json:"severity"`
	OnFailSeverity        string     `json:"on_fail_severity,omitempty"`
	SkipDuringMaintenance bool       `json:"skip_during_maintenance"`
}

// Target selects what a rule watches.
type Target struct {
	Type  string `json:"type"`
	Value string `json:"value,omitempty"`
}

// Condition compares one metric with a value.
type Condition struct {
	Metric string `json:"metric"`
	Op     string `json:"op"`
	Value  Value  `json:"value"`
	Mount  string `json:"mount,omitempty"`
}

// Limits on rule fields.
const (
	MaxAttemptsLimit = 10
	MaxForDuration   = 24 * time.Hour
	MaxBackoff       = time.Hour
	MaxCooldown      = 7 * 24 * time.Hour
)

// Validate checks a rule for internal consistency.
func (r *Rule) Validate() error {
	if strings.TrimSpace(r.Name) == "" || len(r.Name) > 200 || len(r.ID) > 64 {
		return errors.New("name is required and must be short")
	}
	if err := r.Target.validate(); err != nil {
		return err
	}
	if err := r.When.validate(); err != nil {
		return err
	}
	if !metricFitsTarget(r.When.Metric, r.Target.Type) {
		return fmt.Errorf("metric %s does not apply to target %s", r.When.Metric, r.Target.Type)
	}
	if r.For.D() < 0 || r.For.D() > MaxForDuration {
		return errors.New("for must be between 0 and 24h")
	}
	if !ValidSeverity(r.Severity) {
		return errors.New("severity must be info, warning or critical")
	}
	if r.OnFailSeverity != "" && !ValidSeverity(r.OnFailSeverity) {
		return errors.New("on_fail_severity must be info, warning or critical")
	}
	switch r.Then {
	case ActionNotify:
	case ActionRestart, ActionReload:
		if r.When.Metric == MetricServerOffline {
			return errors.New("server.offline rules can only notify")
		}
		if r.Target.Type == TargetServer && !slices.Contains(RepairableKinds, r.ActionKind) {
			return fmt.Errorf("a server rule that repairs must name one of these service kinds in action_kind: %s",
				strings.Join(RepairableKinds, ", "))
		}
		if r.Target.Type == TargetProtected {
			return errors.New("protected services can only notify")
		}
		if r.Target.Type == TargetAll {
			return errors.New("rules for all services can only notify")
		}
		if r.MaxAttempts < 1 || r.MaxAttempts > MaxAttemptsLimit {
			return fmt.Errorf("max_attempts must be between 1 and %d", MaxAttemptsLimit)
		}
		for _, b := range r.Backoff {
			if b.D() < 0 || b.D() > MaxBackoff {
				return errors.New("backoff steps must be between 0 and 1h")
			}
		}
		if len(r.Backoff) > MaxAttemptsLimit {
			return errors.New("too many backoff steps")
		}
	default:
		return errors.New("then must be restart, reload or notify")
	}
	switch r.Notify {
	case "", NotifyAlways:
	case NotifyOnFailure, NotifyNever:
		if !r.Repairs() {
			return errors.New("a rule that does not repair must always notify")
		}
	default:
		return errors.New("notify must be always, on_failure or never")
	}
	if r.Cooldown.D() < 0 || r.Cooldown.D() > MaxCooldown {
		return errors.New("cooldown must be between 0 and 7 days")
	}
	return nil
}

// Repairs reports whether the rule's action changes a service.
func (r *Rule) Repairs() bool { return r.Then == ActionRestart || r.Then == ActionReload }

// BackoffAfter returns the wait before attempt n+1 (n counts from 1).
func (r *Rule) BackoffAfter(n int) time.Duration {
	if len(r.Backoff) == 0 {
		return 30 * time.Second
	}
	if n-1 < len(r.Backoff) {
		return r.Backoff[n-1].D()
	}
	return r.Backoff[len(r.Backoff)-1].D()
}

// FailSeverity is the severity used when repair fails.
func (r *Rule) FailSeverity() string {
	if r.OnFailSeverity != "" {
		return r.OnFailSeverity
	}
	return r.Severity
}

func (t Target) validate() error {
	switch t.Type {
	case TargetService, TargetKind:
		if t.Value == "" || len(t.Value) > 200 {
			return fmt.Errorf("target %s needs a value", t.Type)
		}
	case TargetServer, TargetProtected, TargetAll:
	default:
		return fmt.Errorf("unknown target type %q", t.Type)
	}
	return nil
}

var metricOps = map[string][]string{
	MetricServiceStatus:   {"==", "!="},
	MetricServiceCPU:      {">", ">=", "<", "<="},
	MetricServiceMemory:   {">", ">=", "<", "<="},
	MetricServiceRestarts: {">", ">=", "<", "<="},
	MetricServerCPU:       {">", ">=", "<", "<="},
	MetricServerMemory:    {">", ">=", "<", "<="},
	MetricServerSwap:      {">", ">=", "<", "<="},
	MetricServerLoad1:     {">", ">=", "<", "<="},
	MetricServerDisk:      {">", ">=", "<", "<="},
	MetricServerOffline:   {"=="},
}

// Metrics lists every metric a rule may use.
func Metrics() []string {
	return []string{MetricServiceStatus, MetricServiceCPU, MetricServiceMemory, MetricServiceRestarts, MetricServerCPU,
		MetricServerMemory, MetricServerSwap, MetricServerLoad1, MetricServerDisk, MetricServerOffline}
}

// OpsFor lists the comparison operators valid for a metric.
func OpsFor(metric string) []string { return metricOps[metric] }

// IsServiceMetric reports whether the metric is measured per service.
func IsServiceMetric(metric string) bool { return strings.HasPrefix(metric, "service.") }

func metricFitsTarget(metric, target string) bool {
	if IsServiceMetric(metric) {
		return target != TargetServer
	}
	return target == TargetServer
}

func (c Condition) validate() error {
	ops, ok := metricOps[c.Metric]
	if !ok {
		return fmt.Errorf("unknown metric %q", c.Metric)
	}
	valid := false
	for _, op := range ops {
		if op == c.Op {
			valid = true
		}
	}
	if !valid {
		return fmt.Errorf("operator %q is not valid for %s", c.Op, c.Metric)
	}
	switch c.Metric {
	case MetricServiceStatus:
		if c.Value.IsNum || (c.Value.Str != StatusDown && c.Value.Str != StatusDegraded) {
			return errors.New("service.status compares with \"down\" or \"degraded\"")
		}
	case MetricServerOffline:
		if c.Value.IsNum || c.Value.Str != "true" {
			return errors.New("server.offline compares with true")
		}
	default:
		if !c.Value.IsNum || c.Value.Num < 0 {
			return fmt.Errorf("%s needs a non-negative number", c.Metric)
		}
	}
	if c.Metric != MetricServerDisk && c.Mount != "" {
		return errors.New("mount applies to server.disk_percent only")
	}
	if len(c.Mount) > 255 {
		return errors.New("mount too long")
	}
	return nil
}

// HoldsNum evaluates a numeric condition.
func (c Condition) HoldsNum(v float64) bool {
	if !c.Value.IsNum {
		return false
	}
	switch c.Op {
	case ">":
		return v > c.Value.Num
	case ">=":
		return v >= c.Value.Num
	case "<":
		return v < c.Value.Num
	case "<=":
		return v <= c.Value.Num
	case "==":
		return v == c.Value.Num
	case "!=":
		return v != c.Value.Num
	}
	return false
}

// HoldsStr evaluates a string condition.
func (c Condition) HoldsStr(v string) bool {
	if c.Value.IsNum {
		return false
	}
	switch c.Op {
	case "==":
		return v == c.Value.Str
	case "!=":
		return v != c.Value.Str
	}
	return false
}

// Duration is a time.Duration written as a string such as "30s" or "2m".
type Duration time.Duration

// D returns the standard library value.
func (d Duration) D() time.Duration { return time.Duration(d) }

func (d Duration) MarshalJSON() ([]byte, error) {
	return json.Marshal(time.Duration(d).String())
}

func (d *Duration) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		var n float64
		if err2 := json.Unmarshal(b, &n); err2 != nil {
			return errors.New("duration must be a string like \"30s\"")
		}
		*d = Duration(time.Duration(n) * time.Second)
		return nil
	}
	if s == "" {
		*d = 0
		return nil
	}
	v, err := time.ParseDuration(s)
	if err != nil {
		return fmt.Errorf("invalid duration %q", s)
	}
	*d = Duration(v)
	return nil
}

// Value is a condition operand: a number or a string.
type Value struct {
	Str   string
	Num   float64
	IsNum bool
}

// Num returns a numeric value.
func Num(n float64) Value { return Value{Num: n, IsNum: true} }

// Str returns a string value.
func Str(s string) Value { return Value{Str: s} }

func (v Value) MarshalJSON() ([]byte, error) {
	if v.IsNum {
		return json.Marshal(v.Num)
	}
	return json.Marshal(v.Str)
}

func (v *Value) UnmarshalJSON(b []byte) error {
	var n float64
	if err := json.Unmarshal(b, &n); err == nil {
		*v = Num(n)
		return nil
	}
	var bl bool
	if err := json.Unmarshal(b, &bl); err == nil {
		*v = Str(strconv.FormatBool(bl))
		return nil
	}
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return errors.New("value must be a number or a string")
	}
	*v = Str(s)
	return nil
}

func (v Value) String() string {
	if v.IsNum {
		return strconv.FormatFloat(v.Num, 'f', -1, 64)
	}
	return v.Str
}
