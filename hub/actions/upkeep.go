package actions

import (
	"context"
	"fmt"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"

	"github.com/Mohammed-Mojaly/mendwatch/pkg/protocol"

	"app/internal/alerting"
	"app/internal/metrics"
	"app/models"
	"app/services"
)

// DetectOffline marks servers offline after the threshold and opens offline incidents.
func DetectOffline(ctx context.Context) error {
	settings, err := LoadSettings(ctx)
	if err != nil {
		return err
	}
	rows, err := db.Select[alerting.Seen](ctx, `select id, status, last_seen_at, maintenance from servers where status = 'online'`)
	if err != nil {
		return err
	}
	now := date.Now(ctx)
	for _, id := range alerting.Offline(now, services.From(ctx).StartedAt, settings.OfflineThreshold(), rows) {
		res, err := db.Exec(ctx, `update servers set status = 'offline', status_changed_at = ?, updated_at = ? where id = ? and status = 'online'`,
			now, now, id)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			continue
		}
		maintenance, err := db.SelectOne[bool](ctx, `select maintenance from servers where id = ?`, id)
		if err != nil {
			return err
		}
		if maintenance {
			continue
		}
		if err := OpenOffline(ctx, id); err != nil {
			logErr(ctx, "open offline incident", err)
		}
	}
	return nil
}

// IngestMetrics stores a batch of samples and refreshes the server and service summaries.
func IngestMetrics(ctx context.Context, serverID int64, m protocol.Metrics) error {
	now := date.Now(ctx)
	keys, err := db.Select[struct {
		ID         int64
		ServiceKey string
	}](ctx, `select id, service_key from services where server_id = ?`, serverID)
	if err != nil {
		return err
	}
	serviceIDs := make(map[string]int64, len(keys))
	for _, k := range keys {
		serviceIDs[k.ServiceKey] = k.ID
	}

	var rows []metrics.Row
	var latest *protocol.ServerSample
	for i := range m.Samples {
		s := &m.Samples[i]
		if !metrics.Accepts(s.TS, now) {
			continue
		}
		if latest == nil || s.TS.After(latest.TS) {
			latest = s
		}
		mem := float64(s.MemUsedBytes)
		disk, read, write := diskSummary(s.Disks)
		rx, tx := netSummary(s.Net)
		rows = append(rows, metrics.Row{ServerID: serverID, TS: s.TS, CPUPercent: &s.CPUPercent, MemPercent: &s.MemPercent,
			MemBytes: &mem, SwapPercent: &s.SwapPercent, Load1: &s.Load1, DiskPercent: &disk, NetRxBps: &rx, NetTxBps: &tx,
			DiskReadBps: &read, DiskWriteBps: &write})
		for j := range s.Services {
			svc := &s.Services[j]
			id, ok := serviceIDs[svc.ID]
			if !ok {
				continue
			}
			bytes := float64(svc.MemoryBytes)
			rows = append(rows, metrics.Row{ServerID: serverID, ServiceID: id, TS: s.TS, CPUPercent: &svc.CPUPercent, MemBytes: &bytes})
		}
	}
	if err := metrics.Insert(ctx, db.From(ctx), rows); err != nil {
		return err
	}
	if latest == nil {
		return nil
	}

	disk, _, _ := diskSummary(latest.Disks)
	snap := models.Snapshot{At: latest.TS, CPUPercent: latest.CPUPercent, MemPercent: latest.MemPercent, SwapPercent: latest.SwapPercent,
		Load1: latest.Load1, DiskPercent: disk, Uptime: latest.UptimeSeconds, MemTotal: latest.MemTotalBytes, Top: latest.Top}
	for _, d := range latest.Disks {
		snap.Disks = append(snap.Disks, models.DiskInfo{Mount: d.Mount, Percent: d.Percent, Total: d.TotalBytes, Used: d.UsedBytes})
	}
	if _, err := db.Exec(ctx, `update servers set latest = ?, last_seen_at = ? where id = ?`, db.NewJSON(snap), now, serverID); err != nil {
		return err
	}
	for _, svc := range latest.Services {
		if _, ok := serviceIDs[svc.ID]; !ok {
			continue
		}
		// A sample taken before the last state change (sent by the agent as its
		// own message) is older news: keep its usage, not its state.
		_, err := db.Exec(ctx, `update services set cpu_percent = ?, memory_bytes = ?, last_sample_at = ?,
			state = case when state_changed_at is null or ? >= state_changed_at then ? else state end,
			state_changed_at = case when state <> ? and (state_changed_at is null or ? >= state_changed_at) then ? else state_changed_at end
			where server_id = ? and service_key = ?`,
			svc.CPUPercent, int64(svc.MemoryBytes), latest.TS, latest.TS, svc.State, svc.State, latest.TS, latest.TS, serverID, svc.ID)
		if err != nil {
			return err
		}
	}
	return nil
}

func diskSummary(disks []protocol.DiskSample) (maxPercent, read, write float64) {
	for _, d := range disks {
		maxPercent = max(maxPercent, d.Percent)
		read += d.ReadBps
		write += d.WriteBps
	}
	return maxPercent, read, write
}

func netSummary(nets []protocol.NetSample) (rx, tx float64) {
	for _, n := range nets {
		rx += n.RxBps
		tx += n.TxBps
	}
	return rx, tx
}

// MaintainMetrics creates upcoming partitions and builds rollups for recent complete minutes and hours.
func MaintainMetrics(ctx context.Context) error {
	conn := db.From(ctx)
	now := date.Now(ctx)
	if err := metrics.EnsurePartitions(ctx, conn, now); err != nil {
		return err
	}
	if err := metrics.RollupMinutes(ctx, conn, now.Add(-10*time.Minute), now); err != nil {
		return err
	}
	return metrics.RollupHours(ctx, conn, now.Add(-3*time.Hour), now)
}

// PruneData drops expired metrics, event receipts and old deliveries.
func PruneData(ctx context.Context) error {
	settings, err := LoadSettings(ctx)
	if err != nil {
		return err
	}
	now := date.Now(ctx)
	if err := metrics.Prune(ctx, db.From(ctx), now, settings.Retention()); err != nil {
		return err
	}
	if _, err := db.Exec(ctx, `delete from agent_event_receipts where received_at < ?`, now.Add(-14*24*time.Hour)); err != nil {
		return fmt.Errorf("prune receipts: %w", err)
	}
	if _, err := db.Exec(ctx, `delete from enrollment_tokens where used_at is null and expires_at < ?`, now.Add(-24*time.Hour)); err != nil {
		return fmt.Errorf("prune tokens: %w", err)
	}
	_, err = db.Exec(ctx, `delete from notification_deliveries where created_at < ?`, now.Add(-90*24*time.Hour))
	return err
}
