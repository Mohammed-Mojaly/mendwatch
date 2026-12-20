package models

import (
	"time"

	"github.com/Mohammed-Mojaly/mendwatch/pkg/protocol"
	"go.laravel.com/db"
)

// Server is one monitored machine.
type Server struct {
	ID                int64              `json:"id"`
	Name              string             `json:"name"`
	Hostname          string             `json:"hostname" db:",default"`
	MachineID         string             `json:"-" db:",default"`
	OsID              string             `json:"os_id" db:",default"`
	OsName            string             `json:"os_name" db:",default"`
	OsVersion         string             `json:"os_version" db:",default"`
	OsPretty          string             `json:"os_pretty" db:",default"`
	Kernel            string             `json:"kernel" db:",default"`
	Arch              string             `json:"arch" db:",default"`
	SystemdVersion    int64              `json:"systemd_version" db:",default"`
	AgentVersion      string             `json:"agent_version" db:",default"`
	ProtocolVersion   int64              `json:"protocol_version" db:",default"`
	Detectors         db.JSON[[]string]  `json:"detectors" db:",default"`
	Status            string             `json:"status" db:",default"`
	LastSeenAt        *time.Time         `json:"last_seen_at"`
	ConnectedAt       *time.Time         `json:"connected_at"`
	StatusChangedAt   *time.Time         `json:"status_changed_at"`
	BootTime          *time.Time         `json:"boot_time"`
	Maintenance       bool               `json:"maintenance" db:",default"`
	ExclusiveChannels bool               `json:"exclusive_channels" db:",default"`
	CustomUnits       db.JSON[[]string]  `json:"custom_units" db:",default"`
	PolicyVersion     int64              `json:"policy_version" db:",default"`
	PolicyHash        string             `json:"-" db:",default"`
	Latest            *db.JSON[Snapshot] `json:"latest"`
	CreatedAt         time.Time          `json:"created_at"`
	UpdatedAt         time.Time          `json:"updated_at"`

	Groups []ServerGroup `json:"groups,omitzero" model:"belongs_to_many,table=server_group_members,parent_column=server_id,related_column=server_group_id"`
}

// Snapshot is the latest summary of a server, shown in lists without a metrics query.
type Snapshot struct {
	At          time.Time  `json:"at"`
	CPUPercent  float64    `json:"cpu_percent"`
	MemPercent  float64    `json:"mem_percent"`
	SwapPercent float64    `json:"swap_percent"`
	Load1       float64    `json:"load1"`
	DiskPercent float64    `json:"disk_percent"`
	Uptime      uint64     `json:"uptime_seconds"`
	MemTotal    uint64     `json:"mem_total_bytes"`
	Disks       []DiskInfo `json:"disks"`
	// Top is what the agent counted as the heaviest processes in this sample.
	Top []protocol.ProcessGroup `json:"top,omitempty"`
}

// DiskInfo is the latest usage of one mount.
type DiskInfo struct {
	Mount   string  `json:"mount"`
	Percent float64 `json:"percent"`
	Total   uint64  `json:"total_bytes"`
	Used    uint64  `json:"used_bytes"`
}

// ServerGroup groups servers for rules and notification bindings.
type ServerGroup struct {
	ID          int64     `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description" db:",default"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`

	Servers      []Server `json:"servers,omitzero" model:"belongs_to_many,table=server_group_members,parent_column=server_group_id,related_column=server_id"`
	ServersCount *int64   `json:"servers_count,omitempty" db:"-"`
}

// Service is a discovered service on a server.
type Service struct {
	ID             int64                     `json:"id"`
	ServerID       int64                     `json:"server_id"`
	ServiceKey     string                    `json:"service_key"`
	Name           string                    `json:"name"`
	Kind           string                    `json:"kind"`
	Version        string                    `json:"version" db:",default"`
	Detector       string                    `json:"detector"`
	Unit           string                    `json:"unit" db:",default"`
	Probes         db.JSON[[]map[string]any] `json:"probes" db:",default"`
	Protected      bool                      `json:"protected" db:",default"`
	CanReload      bool                      `json:"can_reload" db:",default"`
	HasTest        bool                      `json:"has_test" db:",default"`
	Present        bool                      `json:"present" db:",default"`
	State          string                    `json:"state" db:",default"`
	StateChangedAt *time.Time                `json:"state_changed_at"`
	AutoHeal       bool                      `json:"auto_heal" db:",default"`
	Maintenance    bool                      `json:"maintenance" db:",default"`
	CPUPercent     float64                   `json:"cpu_percent" db:",default"`
	MemoryBytes    int64                     `json:"memory_bytes" db:",default"`
	LastSampleAt   *time.Time                `json:"last_sample_at"`
	CreatedAt      time.Time                 `json:"created_at"`
	UpdatedAt      time.Time                 `json:"updated_at"`
}

// EnrollmentToken is a one-time token shown in the install command.
type EnrollmentToken struct {
	ID            int64      `json:"id"`
	TokenHash     string     `json:"-"`
	Name          string     `json:"name" db:",default"`
	ServerGroupID *int64     `json:"server_group_id"`
	UserID        *int64     `json:"user_id"`
	ExpiresAt     time.Time  `json:"expires_at"`
	UsedAt        *time.Time `json:"used_at"`
	ServerID      *int64     `json:"server_id"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

// AgentCredential is the hashed secret an agent authenticates with.
type AgentCredential struct {
	ID         int64      `json:"id"`
	ServerID   int64      `json:"server_id"`
	AgentID    string     `json:"agent_id"`
	SecretHash string     `json:"-"`
	LastUsedAt *time.Time `json:"last_used_at"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
}

// AgentCommand is a manual action sent to an agent.
type AgentCommand struct {
	ID         int64     `json:"id"`
	UID        string    `json:"uid" db:"uid"`
	ServerID   int64     `json:"server_id"`
	ServiceKey string    `json:"service_key" db:",default"`
	Action     string    `json:"action"`
	Status     string    `json:"status" db:",default"`
	Result     string    `json:"result" db:",default"`
	UserID     *int64    `json:"user_id"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}
