package services

import (
	"context"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"

	"app/internal/gateway"
	"app/internal/notify/telegram"
	"app/internal/vulns"
)

// Services holds Mendwatch's shared, process-wide dependencies.
type Services struct {
	// Gateway is set in bootstrap, which wires it to the actions backend.
	Gateway  *gateway.Gateway
	Telegram *telegram.Client
	// Advisories are the public vulnerability sources.
	Advisories vulns.Endpoints

	StartedAt        time.Time
	HubURL           string
	OfflineThreshold time.Duration
	AllowInsecure    bool
	AgentReleaseURL  string
	AgentDist        string
}

func New(env *config.Env, app *laravel.App) Services {
	tg := telegram.NewClient()
	if api := env.String("TELEGRAM_API_URL", ""); api != "" {
		tg.API = api
	}
	return Services{
		Telegram:         tg,
		Advisories:       vulns.DefaultEndpoints(),
		StartedAt:        time.Now(),
		HubURL:           env.String("MENDWATCH_HUB_URL", env.String("APP_URL", "")),
		OfflineThreshold: time.Duration(env.Int("MENDWATCH_OFFLINE_THRESHOLD", 60)) * time.Second,
		AllowInsecure:    env.Bool("MENDWATCH_ALLOW_INSECURE_AGENTS", false),
		// Empty: servers download the agent from the hub (/agent/...).
		AgentReleaseURL: env.String("MENDWATCH_AGENT_RELEASE_URL", ""),
		AgentDist:       env.String("MENDWATCH_AGENT_DIST", "storage/agent"),
	}
}

func From(ctx context.Context) *Services {
	return laravel.ServicesOf[*Services](ctx)
}
