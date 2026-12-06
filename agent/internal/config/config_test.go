package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Mohammed-Mojaly/mendwatch/pkg/brand"
)

func TestSaveLoad(t *testing.T) {
	p := filepath.Join(t.TempDir(), "etc", "agent.yaml")
	c := Config{HubURL: "https://hub.example.com", AgentID: "a1", Secret: "s3cret", CustomUnits: []string{"myapp"}}
	if err := c.Save(p); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(p)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v %v", info.Mode(), err)
	}
	got, err := Load(p)
	if err != nil || got.AgentID != "a1" || got.Secret != "s3cret" || got.CustomUnits[0] != "myapp" {
		t.Fatalf("%+v %v", got, err)
	}
	if got.State() != brand.StateDir || got.Validate() != nil {
		t.Fatal("state dir or validation")
	}
}

func TestCheckHubURL(t *testing.T) {
	for u, ok := range map[string]bool{"https://h": true, "http://h": false, "ftp://h": false, "h": false} {
		if err := CheckHubURL(u, false); (err == nil) != ok {
			t.Errorf("%s: %v", u, err)
		}
	}
	if CheckHubURL("http://localhost:8080", true) != nil {
		t.Error("insecure http refused")
	}
	if (Config{HubURL: "https://h"}).Validate() == nil {
		t.Error("unenrolled config accepted")
	}
}
