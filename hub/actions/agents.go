package actions

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"

	"github.com/Mohammed-Mojaly/mendwatch/pkg/protocol"

	"app/internal/alerting"
	"app/internal/gateway"
	"app/models"
	"app/services"
)

// AgentBackend persists what agents report. It implements gateway.Backend.
type AgentBackend struct{}

var _ gateway.Backend = AgentBackend{}

// EnrollmentTTL is how long an install command stays valid.
const EnrollmentTTL = time.Hour

// CreateEnrollmentToken returns a new one-time token; only its hash is stored.
func CreateEnrollmentToken(ctx context.Context, user *models.User, name string, groupID *int64) (string, models.EnrollmentToken, error) {
	token := "mwe_" + gateway.NewSecret()
	t := models.EnrollmentToken{
		TokenHash:     gateway.HashSecret(token),
		Name:          name,
		ServerGroupID: groupID,
		ExpiresAt:     date.Now(ctx).Add(EnrollmentTTL),
	}
	if user != nil {
		t.UserID = &user.ID
	}
	created, err := db.SelectOne[models.EnrollmentToken](ctx, `insert into enrollment_tokens (token_hash, name, server_group_id, user_id, expires_at, created_at, updated_at)
		values (?, ?, ?, ?, ?, ?, ?) returning *`, t.TokenHash, t.Name, t.ServerGroupID, t.UserID, t.ExpiresAt, date.Now(ctx), date.Now(ctx))
	if err != nil {
		return "", t, fmt.Errorf("create enrollment token: %w", err)
	}
	return token, created, nil
}

func (AgentBackend) Enroll(ctx context.Context, req protocol.EnrollRequest, ip string) (protocol.EnrollResponse, error) {
	var resp protocol.EnrollResponse
	err := db.Transaction(ctx, func(ctx context.Context) error {
		now := date.Now(ctx)
		token, err := db.SelectOne[models.EnrollmentToken](ctx, `select * from enrollment_tokens
			where token_hash = ? and used_at is null and expires_at > ? for update`, gateway.HashSecret(req.Token), now)
		if db.IsNotFound(err) {
			return gateway.ErrUnauthorized
		}
		if err != nil {
			return err
		}

		name := token.Name
		if name == "" {
			name = req.Hostname
		}
		serverID, err := db.SelectOne[int64](ctx, `insert into servers (name, hostname, machine_id, os_id, os_name, os_version, os_pretty,
			kernel, arch, systemd_version, agent_version, status, created_at, updated_at)
			values (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'pending', ?, ?) returning id`,
			name, req.Hostname, req.MachineID, req.OS.ID, req.OS.Name, req.OS.Version, req.OS.PrettyName,
			req.OS.Kernel, req.OS.Arch, req.OS.SystemdVersion, req.AgentVersion, now, now)
		if err != nil {
			return fmt.Errorf("create server: %w", err)
		}
		if token.ServerGroupID != nil {
			if _, err := db.Exec(ctx, `insert into server_group_members (server_id, server_group_id) values (?, ?) on conflict do nothing`,
				serverID, *token.ServerGroupID); err != nil {
				return err
			}
		}

		agentID := "agt_" + randomHex(12)
		secret := gateway.NewSecret()
		if _, err := db.Exec(ctx, `insert into agent_credentials (server_id, agent_id, secret_hash, created_at, updated_at) values (?, ?, ?, ?, ?)`,
			serverID, agentID, gateway.HashSecret(secret), now, now); err != nil {
			return err
		}
		if _, err := db.Exec(ctx, `update enrollment_tokens set used_at = ?, server_id = ?, updated_at = ? where id = ?`, now, serverID, now, token.ID); err != nil {
			return err
		}
		resp = protocol.EnrollResponse{AgentID: agentID, Secret: secret, ServerID: serverID}
		return Audit(ctx, nil, ip, "server.enrolled", "server", strconv.FormatInt(serverID, 10),
			map[string]any{"hostname": req.Hostname, "agent_version": req.AgentVersion})
	})
	return resp, err
}

func (AgentBackend) Authenticate(ctx context.Context, agentID, secret string) (int64, error) {
	cred, err := db.SelectOne[models.AgentCredential](ctx, `select * from agent_credentials where agent_id = ?`, agentID)
	if db.IsNotFound(err) {
		return 0, gateway.ErrUnauthorized
	}
	if err != nil {
		return 0, err
	}
	if !gateway.SecretMatches(secret, cred.SecretHash) {
		return 0, gateway.ErrUnauthorized
	}
	_, _ = db.Exec(ctx, `update agent_credentials set last_used_at = ? where id = ?`, date.Now(ctx), cred.ID)
	return cred.ServerID, nil
}

func (AgentBackend) Connected(ctx context.Context, serverID int64, version int, h protocol.Hello) error {
	now := date.Now(ctx)
	var boot *time.Time
	if !h.BootTime.IsZero() {
		boot = &h.BootTime
	}
	prev, err := db.SelectOne[string](ctx, `select status from servers where id = ?`, serverID)
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, `update servers set hostname = ?, os_id = ?, os_name = ?, os_version = ?, os_pretty = ?, kernel = ?, arch = ?,
		systemd_version = ?, agent_version = ?, protocol_version = ?, detectors = ?, boot_time = ?, status = 'online',
		connected_at = ?, last_seen_at = ?, status_changed_at = case when status <> 'online' then ? else status_changed_at end, updated_at = ?
		where id = ?`,
		h.Hostname, h.OS.ID, h.OS.Name, h.OS.Version, h.OS.PrettyName, h.OS.Kernel, h.OS.Arch, h.OS.SystemdVersion,
		h.AgentVersion, version, db.NewJSON(nonNil(h.Detectors)), boot, now, now, now, now, serverID)
	if err != nil {
		return fmt.Errorf("record connection: %w", err)
	}
	if h.Services != nil {
		if err := SyncInventory(ctx, serverID, h.Services); err != nil {
			return err
		}
	}
	if prev == alerting.StatusOffline {
		return ResolveOffline(ctx, serverID)
	}
	return nil
}

func (AgentBackend) Disconnected(ctx context.Context, serverID int64) error {
	_, err := db.Exec(ctx, `update servers set connected_at = null where id = ?`, serverID)
	return err
}

func (AgentBackend) Seen(ctx context.Context, serverID int64) error {
	now := date.Now(ctx)
	prev, err := db.SelectOne[string](ctx, `update servers s set last_seen_at = ?,
		status = case when s.status = 'offline' then 'online' else s.status end,
		status_changed_at = case when s.status = 'offline' then ? else s.status_changed_at end
		from (select status from servers where id = ?) old where s.id = ? returning old.status`, now, now, serverID, serverID)
	if err != nil {
		return err
	}
	if prev == alerting.StatusOffline {
		return ResolveOffline(ctx, serverID)
	}
	return nil
}

func (AgentBackend) Metrics(ctx context.Context, serverID int64, m protocol.Metrics) error {
	return IngestMetrics(ctx, serverID, m)
}

func (AgentBackend) ServiceState(ctx context.Context, serverID int64, s protocol.ServiceState) error {
	at := s.At
	if at.IsZero() {
		at = date.Now(ctx)
	}
	_, err := db.Exec(ctx, `update services set state = ?, state_changed_at = ?, updated_at = ? where server_id = ? and service_key = ?`,
		s.To, at, date.Now(ctx), serverID, s.ServiceID)
	return err
}

func (AgentBackend) Event(ctx context.Context, serverID int64, eventID string, ev protocol.Event) error {
	res, err := db.Exec(ctx, `insert into agent_event_receipts (server_id, event_uid, received_at) values (?, ?, ?) on conflict do nothing`,
		serverID, eventID, date.Now(ctx))
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil
	}
	if ev.At.IsZero() {
		ev.At = date.Now(ctx)
	}
	if ev.Kind == protocol.EventCommandResult {
		status := "failed"
		if ev.OK {
			status = "succeeded"
		}
		_, err := db.Exec(ctx, `update agent_commands set status = ?, result = ?, updated_at = ? where uid = ? and server_id = ?`,
			status, firstNonEmpty(ev.Message, ev.Reason), date.Now(ctx), ev.CommandID, serverID)
		return err
	}
	return ApplyEvent(ctx, serverID, ev)
}

func (AgentBackend) Inventory(ctx context.Context, serverID int64, inv protocol.Inventory) error {
	return SyncInventory(ctx, serverID, inv.Services)
}

func (AgentBackend) Policy(ctx context.Context, serverID int64) (protocol.Policy, error) {
	return EffectivePolicy(ctx, serverID)
}

// SyncInventory upserts the reported services and marks the others as gone.
func SyncInventory(ctx context.Context, serverID int64, list []protocol.Service) error {
	now := date.Now(ctx)
	keys := make([]string, 0, len(list))
	for _, s := range list {
		keys = append(keys, s.ID)
		probes := make([]map[string]any, 0, len(s.Probes))
		for _, p := range s.Probes {
			probes = append(probes, map[string]any{"type": p.Type, "address": p.Address})
		}
		_, err := db.Exec(ctx, `insert into services (server_id, service_key, name, kind, version, detector, unit, probes, protected,
			can_reload, has_test, present, created_at, updated_at)
			values (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, true, ?, ?)
			on conflict (server_id, service_key) do update set name = excluded.name, kind = excluded.kind, version = excluded.version,
			detector = excluded.detector, unit = excluded.unit, probes = excluded.probes, protected = excluded.protected,
			can_reload = excluded.can_reload, has_test = excluded.has_test, present = true, updated_at = excluded.updated_at`,
			serverID, s.ID, s.Name, s.Kind, s.Version, s.Detector, s.Unit, db.NewJSON(probes), s.Protected, s.CanReload, s.HasTest, now, now)
		if err != nil {
			return fmt.Errorf("upsert service %s: %w", s.ID, err)
		}
	}
	_, err := db.Exec(ctx, `update services set present = false, state = 'unknown', updated_at = ?
		where server_id = ? and present and not (service_key = any(?))`, now, serverID, keys)
	if err != nil {
		return fmt.Errorf("mark removed services: %w", err)
	}
	return resolveGone(ctx, serverID, keys)
}

// resolveGone closes the open incidents of services the agent no longer
// reports (an uninstalled panel, say): nothing would ever resolve them.
func resolveGone(ctx context.Context, serverID int64, keys []string) error {
	now := date.Now(ctx)
	ids, err := db.Select[int64](ctx, `update incidents set status = 'resolved', resolved_at = ?, last_event_at = ?, updated_at = ?
		where server_id = ? and status = 'open' and service_key <> '' and not (service_key = any(?)) returning id`,
		now, now, now, serverID, keys)
	if err != nil {
		return fmt.Errorf("resolve incidents of removed services: %w", err)
	}
	for _, id := range ids {
		eventID, err := addTimeline(ctx, id, alerting.TimelineResolved, "the service is no longer on the server", map[string]any{}, now)
		if err != nil {
			return err
		}
		if err := QueueNotifications(ctx, id, eventID, alerting.NotifyResolved); err != nil {
			return err
		}
	}
	return nil
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

func logErr(ctx context.Context, msg string, err error) {
	if err != nil && !errors.Is(err, context.Canceled) {
		slog.ErrorContext(ctx, msg, "err", err)
	}
}

// AgentDownloadURL is where servers fetch the installer and agent binaries:
// the hub itself unless MENDWATCH_AGENT_RELEASE_URL points elsewhere.
func AgentDownloadURL(ctx context.Context, settings Settings) string {
	if release := strings.TrimRight(services.From(ctx).AgentReleaseURL, "/"); release != "" {
		return release
	}
	return settings.HubURL + "/agent"
}

// InstallCommand is the one-line agent install command for an enrollment token.
func InstallCommand(ctx context.Context, settings Settings, token string) string {
	base := AgentDownloadURL(ctx, settings)
	flags := ""
	if strings.HasPrefix(settings.HubURL, "http://") {
		flags = " --insecure"
	}
	return fmt.Sprintf("curl -fsSL %s/install.sh | sudo sh -s -- --hub %s --token %s --download %s%s",
		base, settings.HubURL, token, base, flags)
}
