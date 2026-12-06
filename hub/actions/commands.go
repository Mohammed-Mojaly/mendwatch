package actions

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"go.laravel.com/date"
	"go.laravel.com/db"

	"github.com/Mohammed-Mojaly/mendwatch/pkg/protocol"
	"github.com/Mohammed-Mojaly/mendwatch/pkg/rules"

	"app/internal/gateway"
	"app/models"
	"app/services"
)

// ErrAgentOffline means the command could not be delivered now.
var ErrAgentOffline = errors.New("the agent is not connected")

// ErrProtected means the service is protected and is never acted on.
var ErrProtected = errors.New("this service is protected and cannot be restarted from Mendwatch")

// SendServiceCommand sends a manual restart or reload for one service and records it.
func SendServiceCommand(ctx context.Context, user *models.User, ip string, svc *models.Service, action string) (models.AgentCommand, error) {
	if svc.Protected {
		return models.AgentCommand{}, ErrProtected
	}
	if action == protocol.CommandReload && !svc.CanReload {
		return models.AgentCommand{}, errors.New("this service does not support reload")
	}
	return sendCommand(ctx, user, ip, svc.ServerID, protocol.Command{Action: action, ServiceID: svc.ServiceKey})
}

// SendRescan asks the agent to rediscover services now.
func SendRescan(ctx context.Context, user *models.User, ip string, serverID int64) (models.AgentCommand, error) {
	return sendCommand(ctx, user, ip, serverID, protocol.Command{Action: protocol.CommandRescan})
}

func sendCommand(ctx context.Context, user *models.User, ip string, serverID int64, cmd protocol.Command) (models.AgentCommand, error) {
	gw := services.From(ctx).Gateway
	if gw == nil || !gw.IsConnected(serverID) {
		return models.AgentCommand{}, ErrAgentOffline
	}
	uid, err := gw.Send(serverID, protocol.TypeCommand, cmd)
	if errors.Is(err, gateway.ErrNotConnected) {
		return models.AgentCommand{}, ErrAgentOffline
	}
	if err != nil {
		return models.AgentCommand{}, err
	}
	now := date.Now(ctx)
	var userID *int64
	if user != nil {
		userID = &user.ID
	}
	rec, err := db.SelectOne[models.AgentCommand](ctx, `insert into agent_commands (uid, server_id, service_key, action, status, user_id, created_at, updated_at)
		values (?, ?, ?, ?, 'sent', ?, ?, ?) returning *`, uid, serverID, cmd.ServiceID, cmd.Action, userID, now, now)
	if err != nil {
		return rec, fmt.Errorf("record command: %w", err)
	}
	return rec, Audit(ctx, user, ip, "command."+cmd.Action, "server", strconv.FormatInt(serverID, 10), map[string]any{"service": cmd.ServiceID})
}

// SetServerMaintenance toggles maintenance for a server and tells its agent right away.
func SetServerMaintenance(ctx context.Context, user *models.User, ip string, srv *models.Server, on bool) error {
	if _, err := db.Exec(ctx, `update servers set maintenance = ?, updated_at = ? where id = ?`, on, date.Now(ctx), srv.ID); err != nil {
		return err
	}
	if gw := services.From(ctx).Gateway; gw != nil {
		_, _ = gw.Send(srv.ID, protocol.TypeCommand, protocol.Command{Action: protocol.CommandSetMaintenance, Maintenance: &on})
	}
	action := "server.maintenance_off"
	if on {
		action = "server.maintenance_on"
	}
	return Audit(ctx, user, ip, action, "server", strconv.FormatInt(srv.ID, 10), nil)
}

// SeedDefaultRules stores the default rule set at global scope if no rules exist yet.
func SeedDefaultRules(ctx context.Context) error {
	n, err := db.SelectOne[int64](ctx, `select count(*) from rules`)
	if err != nil || n > 0 {
		return err
	}
	now := date.Now(ctx)
	for _, r := range rules.Defaults() {
		_, err := db.Exec(ctx, `insert into rules (uid, scope_type, scope_id, name, enabled, definition, is_default, created_at, updated_at)
			values (?, 'global', '', ?, ?, ?, true, ?, ?)`, r.ID, r.Name, r.Enabled, db.NewJSON(r), now, now)
		if err != nil {
			return fmt.Errorf("seed rule %s: %w", r.ID, err)
		}
	}
	return nil
}
