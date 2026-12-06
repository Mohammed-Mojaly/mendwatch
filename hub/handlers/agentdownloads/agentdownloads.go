package agentdownloads

import (
	"path/filepath"
	"slices"

	"go.laravel.com/web"

	"app/services"
)

// Files the hub hands out to servers being installed. Builds put them in the
// agent directory (MENDWATCH_AGENT_DIST); see scripts/build-agent.sh.
var Files = []string{"install.sh", "SHA256SUMS", "mendwatch-agent-linux-amd64", "mendwatch-agent-linux-arm64"}

// Show serves the installer and the agent binaries, so servers install from
// the hub itself and the source repository can stay private.
func Show(r *web.Request) *web.Response {
	name := r.PathValue("file")
	if !slices.Contains(Files, name) {
		return web.Abort(404)
	}
	res := web.Download(filepath.Join(services.From(r).AgentDist, name), name)
	if name == "install.sh" || name == "SHA256SUMS" {
		res = web.File(filepath.Join(services.From(r).AgentDist, name))
		res.Header.Set("Content-Type", "text/plain; charset=utf-8")
	}
	res.Header.Set("Cache-Control", "no-cache")
	return res
}
