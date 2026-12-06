// Package brand holds the product name in one place so a rename touches one file.
package brand

const (
	Name        = "mendwatch"
	DisplayName = "Mendwatch"
	AgentBinary = Name + "-agent"
	ConfigDir   = "/etc/" + Name
	ConfigFile  = ConfigDir + "/agent.yaml"
	StateDir    = "/var/lib/" + Name
	UnitName    = AgentBinary + ".service"
)
