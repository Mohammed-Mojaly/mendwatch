package rules

import "time"

// RepairableKinds are the service kinds restarted by the default "service down" rule.
var RepairableKinds = []string{"nginx", "apache", "openlitespeed", "mysql", "postgresql", "mongod", "redis", "memcached", "php-fpm"}

func dur(d time.Duration) Duration { return Duration(d) }

// Unresponsive returns the default rules that restart a service whose process
// runs but whose probes fail (a refused port, or no answer: frozen, or every
// worker stuck). systemd sees such a service as active, so nothing else
// restarts it. They wait longer and try less than the "down" rules, because
// a busy service can be slow to answer.
func Unresponsive() []Rule {
	var out []Rule
	for _, kind := range RepairableKinds {
		out = append(out, Rule{
			Schema:                SchemaVersion,
			ID:                    "default-unresponsive-" + kind,
			Name:                  "Restart " + kind + " when unresponsive",
			Enabled:               true,
			Target:                Target{Type: TargetKind, Value: kind},
			When:                  Condition{Metric: MetricServiceStatus, Op: "==", Value: Str(StatusDegraded)},
			For:                   dur(time.Minute),
			Then:                  ActionRestart,
			MaxAttempts:           2,
			Backoff:               []Duration{dur(time.Minute)},
			Cooldown:              dur(30 * time.Minute),
			Severity:              SeverityWarning,
			OnFailSeverity:        SeverityCritical,
			SkipDuringMaintenance: true,
		})
	}
	return out
}

// CrashLoop returns the default rule that tells about a service systemd keeps
// restarting: each crash is repaired within seconds, so no other rule sees it.
func CrashLoop() Rule {
	return Rule{
		Schema: SchemaVersion, ID: "default-service-restarting", Name: "Service keeps crashing",
		Enabled: true, Target: Target{Type: TargetAll},
		When:     Condition{Metric: MetricServiceRestarts, Op: ">=", Value: Num(3)},
		Then:     ActionNotify,
		Cooldown: dur(time.Hour),
		Severity: SeverityWarning, SkipDuringMaintenance: true,
	}
}

// ProtectedUnresponsive returns the default rule that tells about a protected
// service (sshd, the panel, Docker) that runs but no longer answers. The agent
// never restarts these, so nothing else would report a frozen one.
func ProtectedUnresponsive() Rule {
	return Rule{
		Schema: SchemaVersion, ID: "default-protected-unresponsive", Name: "Protected service unresponsive",
		Enabled: true, Target: Target{Type: TargetProtected},
		When: Condition{Metric: MetricServiceStatus, Op: "==", Value: Str(StatusDegraded)},
		For:  dur(2 * time.Minute), Then: ActionNotify, Cooldown: dur(30 * time.Minute),
		Severity: SeverityCritical, SkipDuringMaintenance: true,
	}
}

// Defaults returns the default rule set. The hub seeds it at install; the agent
// uses it until it receives a policy. IDs are stable so the two stay comparable.
func Defaults() []Rule {
	var out []Rule
	for _, kind := range RepairableKinds {
		out = append(out, Rule{
			Schema:                SchemaVersion,
			ID:                    "default-down-" + kind,
			Name:                  "Restart " + kind + " when down",
			Enabled:               true,
			Target:                Target{Type: TargetKind, Value: kind},
			When:                  Condition{Metric: MetricServiceStatus, Op: "==", Value: Str(StatusDown)},
			For:                   dur(30 * time.Second),
			Then:                  ActionRestart,
			MaxAttempts:           3,
			Backoff:               []Duration{dur(10 * time.Second), dur(30 * time.Second), dur(2 * time.Minute)},
			Cooldown:              dur(10 * time.Minute),
			Severity:              SeverityWarning,
			OnFailSeverity:        SeverityCritical,
			SkipDuringMaintenance: true,
		})
	}
	out = append(out, Unresponsive()...)
	out = append(out, CrashLoop())

	out = append(out,
		Rule{
			Schema: SchemaVersion, ID: "default-protected-down", Name: "Protected service down",
			Enabled: true, Target: Target{Type: TargetProtected},
			When: Condition{Metric: MetricServiceStatus, Op: "==", Value: Str(StatusDown)},
			For:  dur(30 * time.Second), Then: ActionNotify, Cooldown: dur(30 * time.Minute),
			Severity: SeverityCritical, SkipDuringMaintenance: true,
		},
		ProtectedUnresponsive(),
		Rule{
			Schema: SchemaVersion, ID: "default-server-offline", Name: "Server offline",
			Enabled: true, Target: Target{Type: TargetServer},
			When: Condition{Metric: MetricServerOffline, Op: "==", Value: Str("true")},
			Then: ActionNotify, Severity: SeverityCritical,
		},
		Rule{
			Schema: SchemaVersion, ID: "default-cpu-high", Name: "CPU above 90%",
			Enabled: true, Target: Target{Type: TargetServer},
			When: Condition{Metric: MetricServerCPU, Op: ">", Value: Num(90)},
			For:  dur(5 * time.Minute), Then: ActionNotify, Cooldown: dur(30 * time.Minute),
			Severity: SeverityWarning, SkipDuringMaintenance: true,
		},
		Rule{
			Schema: SchemaVersion, ID: "default-memory-high", Name: "Memory above 90%",
			Enabled: true, Target: Target{Type: TargetServer},
			When: Condition{Metric: MetricServerMemory, Op: ">", Value: Num(90)},
			For:  dur(5 * time.Minute), Then: ActionNotify, Cooldown: dur(30 * time.Minute),
			Severity: SeverityWarning, SkipDuringMaintenance: true,
		},
		Rule{
			Schema: SchemaVersion, ID: "default-disk-warning", Name: "Disk above 85%",
			Enabled: true, Target: Target{Type: TargetServer},
			When: Condition{Metric: MetricServerDisk, Op: ">", Value: Num(85)},
			For:  dur(1 * time.Minute), Then: ActionNotify, Cooldown: dur(6 * time.Hour),
			Severity: SeverityWarning, SkipDuringMaintenance: true,
		},
		Rule{
			Schema: SchemaVersion, ID: "default-disk-critical", Name: "Disk above 95%",
			Enabled: true, Target: Target{Type: TargetServer},
			When: Condition{Metric: MetricServerDisk, Op: ">", Value: Num(95)},
			For:  dur(1 * time.Minute), Then: ActionNotify, Cooldown: dur(1 * time.Hour),
			Severity: SeverityCritical, SkipDuringMaintenance: true,
		},
	)
	return out
}
