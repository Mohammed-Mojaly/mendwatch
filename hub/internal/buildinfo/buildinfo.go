// Package buildinfo names the running hub build.
package buildinfo

// Version is set at build time with -ldflags "-X app/internal/buildinfo.Version=v1.2.3".
var Version = "dev"

// Repository is where the project lives.
const Repository = "https://github.com/Mohammed-Mojaly/mendwatch"
