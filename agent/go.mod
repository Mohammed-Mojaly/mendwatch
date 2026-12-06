module github.com/mendwatch/mendwatch/agent

go 1.27

require (
	github.com/coder/websocket v1.8.15
	github.com/mendwatch/mendwatch/pkg v0.0.0
	gopkg.in/yaml.v3 v3.0.1
)

replace github.com/mendwatch/mendwatch/pkg => ../pkg
