package commands

import (
	"context"
	"flag"

	"go.laravel.com/console"

	"app/actions"
)

// CreateEnrollment prints a one-time enrollment token and the agent install command.
type CreateEnrollment struct {
	name    string
	groupID int64
	quiet   bool
}

func (*CreateEnrollment) Name() string { return "enrollment:create" }
func (*CreateEnrollment) Description() string {
	return "Create a one-time agent enrollment token (valid for one hour)"
}

func (e *CreateEnrollment) Flags(flags *flag.FlagSet) {
	flags.StringVar(&e.name, "name", "", "server name shown in the dashboard (defaults to the hostname)")
	flags.Int64Var(&e.groupID, "group", 0, "ID of a group to add the server to")
	flags.BoolVar(&e.quiet, "token-only", false, "print only the token")
}

func (e *CreateEnrollment) Run(ctx context.Context, c *console.Console) error {
	var group *int64
	if e.groupID > 0 {
		group = &e.groupID
	}
	token, rec, err := actions.CreateEnrollmentToken(ctx, nil, e.name, group)
	if err != nil {
		return err
	}
	_ = actions.Audit(ctx, nil, "", "enrollment.created", "enrollment_token", "", map[string]any{"name": e.name, "via": "console"})
	if e.quiet {
		c.Line(token)
		return nil
	}
	settings, err := actions.LoadSettings(ctx)
	if err != nil {
		return err
	}
	c.Line("Token (expires " + rec.ExpiresAt.Format("2006-01-02 15:04 MST") + "):")
	c.Line(token)
	c.Line("")
	c.Line("Install command:")
	c.Line(actions.InstallCommand(ctx, settings, token))
	return nil
}
