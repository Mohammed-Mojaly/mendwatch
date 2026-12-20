package actions

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Mohammed-Mojaly/mendwatch/pkg/protocol"
	"github.com/Mohammed-Mojaly/mendwatch/pkg/rules"
	"go.laravel.com/db"
)

// TopProcess is a process group ready to show: a service under its display
// name, or other processes under their command name.
type TopProcess struct {
	Name        string  `json:"name"`
	ServiceID   *int64  `json:"service_id"`
	Processes   int     `json:"processes"`
	CPUPercent  float64 `json:"cpu_percent"`
	MemoryBytes uint64  `json:"memory_bytes"`
}

// IncidentProcesses is what was running when an incident's rule fired.
type IncidentProcesses struct {
	At     time.Time    `json:"at"`
	Metric string       `json:"metric"`
	Items  []TopProcess `json:"items"`
}

// TopProcesses names the groups an agent reported after the services they belong to.
func TopProcesses(ctx context.Context, serverID int64, groups []protocol.ProcessGroup) ([]TopProcess, error) {
	if len(groups) == 0 {
		return []TopProcess{}, nil
	}
	var keys []string
	for _, g := range groups {
		if g.ServiceID != "" {
			keys = append(keys, g.ServiceID)
		}
	}
	type svc struct {
		ID         int64
		ServiceKey string
		Name       string
	}
	known := map[string]svc{}
	if len(keys) > 0 {
		rows, err := db.Select[svc](ctx, `select id, service_key, name from services where server_id = ? and service_key = any(?)`, serverID, keys)
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			known[r.ServiceKey] = r
		}
	}
	out := make([]TopProcess, 0, len(groups))
	for _, g := range groups {
		p := TopProcess{Name: g.Name, Processes: g.Processes, CPUPercent: g.CPUPercent, MemoryBytes: g.MemoryBytes}
		if s, ok := known[g.ServiceID]; ok {
			p.Name, p.ServiceID = s.Name, &s.ID
		}
		out = append(out, p)
	}
	return out, nil
}

// IncidentTop returns the processes recorded with an incident, or nil when
// its agent recorded none (older agents, or a rule they do not explain).
func IncidentTop(ctx context.Context, incidentID, serverID int64) (*IncidentProcesses, error) {
	row, err := db.SelectOne[struct {
		At     time.Time
		Metric string
		Top    db.JSON[[]protocol.ProcessGroup]
	}](ctx, `select at, coalesce(data->>'metric', '') as metric, data->'context'->'top' as top from incident_events
		where incident_id = ? and jsonb_typeof(data->'context'->'top') = 'array' order by at desc, id desc limit 1`, incidentID)
	if db.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	items, err := TopProcesses(ctx, serverID, row.Top.V)
	if err != nil {
		return nil, err
	}
	sortTop(items, row.Metric)
	return &IncidentProcesses{At: row.At, Metric: row.Metric, Items: items}, nil
}

// sortTop puts the groups that explain the metric first: CPU for CPU and
// load, memory otherwise.
func sortTop(items []TopProcess, metric string) {
	byCPU := metric == rules.MetricServerCPU || metric == rules.MetricServerLoad1
	slices.SortStableFunc(items, func(a, b TopProcess) int {
		if byCPU && a.CPUPercent != b.CPUPercent {
			if a.CPUPercent > b.CPUPercent {
				return -1
			}
			return 1
		}
		if a.MemoryBytes != b.MemoryBytes {
			if a.MemoryBytes > b.MemoryBytes {
				return -1
			}
			return 1
		}
		return strings.Compare(a.Name, b.Name)
	})
}

// topLines writes the first few groups as one line each for an alert.
func topLines(p *IncidentProcesses) string {
	if p == nil {
		return ""
	}
	var lines []string
	for _, it := range p.Items[:min(3, len(p.Items))] {
		line := fmt.Sprintf("%s: %s, %s%% CPU", it.Name, humanBytes(it.MemoryBytes), trimFloat(it.CPUPercent))
		if it.Processes > 1 {
			line += fmt.Sprintf(" (%d processes)", it.Processes)
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

func humanBytes(b uint64) string {
	const unit = 1024
	if b < unit {
		return fmt.Sprintf("%d B", b)
	}
	div, exp := uint64(unit), 0
	for n := b / unit; n >= unit && exp < 4; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(b)/float64(div), "KMGTP"[exp])
}

func trimFloat(v float64) string {
	s := fmt.Sprintf("%.1f", v)
	return strings.TrimSuffix(s, ".0")
}
