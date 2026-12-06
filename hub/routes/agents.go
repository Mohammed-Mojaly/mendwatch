package routes

import (
	"net/http"

	"go.laravel.com/config"
	"go.laravel.com/routing"

	"github.com/Mohammed-Mojaly/mendwatch/pkg/protocol"

	"app/handlers/agentdownloads"
	"app/services"
)

// Agents registers the agent endpoints: no session, no CSRF, and no timeout
// for the long-lived WebSocket. The installer and binaries are public, like a
// release page; enrolling still needs a one-time token.
func Agents(route *routing.Router, cfg *config.Config) {
	route.Handle("POST "+protocol.EnrollPath, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		services.From(r.Context()).Gateway.Enroll(w, r)
	}))
	route.Handle("GET "+protocol.ConnectPath, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		services.From(r.Context()).Gateway.Connect(w, r)
	})).Timeout(0)
	route.Get("/agent/{file}", agentdownloads.Show).Name("agent.download")
}
