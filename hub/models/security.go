package models

import (
	"time"

	"go.laravel.com/db"

	"github.com/Mohammed-Mojaly/mendwatch/pkg/protocol"
)

// SecurityTarget is one place software is installed in: a server's system
// packages, one program, or one project.
type SecurityTarget struct {
	ID         int64                         `json:"id"`
	ServerID   int64                         `json:"server_id"`
	Key        string                        `json:"key"`
	Kind       string                        `json:"kind"`
	Name       string                        `json:"name"`
	Path       string                        `json:"path"`
	Components db.JSON[[]protocol.Component] `json:"-"`
	CreatedAt  time.Time                     `json:"created_at"`
	UpdatedAt  time.Time                     `json:"updated_at"`
}

// SecurityFinding is one published problem of one installed package. Level is
// its alert severity; it is empty when the finding is only listed.
type SecurityFinding struct {
	ID            int64             `json:"id"`
	ServerID      int64             `json:"server_id"`
	TargetID      int64             `json:"target_id"`
	Ecosystem     string            `json:"ecosystem"`
	Package       string            `json:"package"`
	Version       string            `json:"version"`
	Advisory      string            `json:"advisory"`
	Aliases       db.JSON[[]string] `json:"aliases"`
	Kind          string            `json:"kind"`
	Severity      string            `json:"severity"`
	Level         string            `json:"level"`
	Exploited     bool              `json:"exploited"`
	FixedVersion  string            `json:"fixed_version"`
	Title         string            `json:"title"`
	URL           string            `json:"url" db:"url"`
	PublishedAt   *time.Time        `json:"published_at"`
	Ignored       bool              `json:"ignored"`
	NotifiedLevel string            `json:"-"`
	CreatedAt     time.Time         `json:"created_at"`
	UpdatedAt     time.Time         `json:"updated_at"`
}
