package policy

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Mohammed-Mojaly/mendwatch/pkg/protocol"
	"github.com/Mohammed-Mojaly/mendwatch/pkg/rules"
)

func TestStore(t *testing.T) {
	dir := t.TempDir()
	s := NewStore(filepath.Join(dir, "state"))

	p, err := s.Load()
	if err != nil || p.Version != 0 || len(p.Rules) != len(rules.Defaults()) {
		t.Fatalf("defaults: %v %v", p.Version, err)
	}

	want := protocol.Policy{Version: 7, Rules: rules.Defaults()[:2], Maintenance: true, CustomUnits: []string{"myapp"}}
	if err := s.Save(want); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(s.Path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v %v", info.Mode(), err)
	}
	got, err := s.Load()
	if err != nil || got.Version != 7 || len(got.Rules) != 2 || !got.Maintenance || got.CustomUnits[0] != "myapp" {
		t.Fatalf("got %+v %v", got, err)
	}

	bad := protocol.Policy{Version: 8, Rules: []rules.Rule{{Name: ""}}}
	if err := s.Save(bad); err == nil {
		t.Fatal("invalid policy saved")
	}
	if got, _ := s.Load(); got.Version != 7 {
		t.Fatal("invalid save clobbered the cache")
	}

	if err := os.WriteFile(s.Path, []byte("{nope"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Load(); err == nil || got.Version != 0 || len(got.Rules) == 0 {
		t.Fatalf("corrupt cache must fall back to defaults with an error: %+v %v", got.Version, err)
	}
	entries, _ := os.ReadDir(filepath.Dir(s.Path))
	if len(entries) != 1 {
		t.Fatalf("temporary files left behind: %v", entries)
	}
}

func TestParseRulesArray(t *testing.T) {
	p, err := Parse([]byte(`[{"id":"r1","name":"nginx down","enabled":true,"target":{"type":"kind","value":"nginx"},
		"when":{"metric":"service.status","op":"==","value":"down"},"for":"10s","then":"restart","max_attempts":2,"severity":"warning"}]`))
	if err != nil || len(p.Rules) != 1 || p.Rules[0].For.D().Seconds() != 10 {
		t.Fatalf("%+v %v", p, err)
	}
}
