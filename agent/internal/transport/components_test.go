package transport

import (
	"encoding/json"
	"fmt"
	"slices"
	"testing"

	"github.com/Mohammed-Mojaly/mendwatch/pkg/protocol"
)

func appTarget(key string, n int, version string) protocol.ComponentTarget {
	t := protocol.ComponentTarget{Key: key, Kind: protocol.TargetApp, Name: key}
	for i := range n {
		t.Components = append(t.Components, protocol.Component{Ecosystem: "npm", Name: fmt.Sprintf("a-package-with-a-long-name-%06d", i), Version: version})
	}
	return t
}

func nextComponents(t *testing.T, hub *fakeHub) protocol.Components {
	t.Helper()
	var c protocol.Components
	env := hub.next(protocol.TypeComponents)
	if err := protocol.Unpack(env, &c); err != nil {
		t.Fatal(err)
	}
	if raw, _ := json.Marshal(env); len(raw) > protocol.MaxMessageBytes {
		t.Fatalf("message of %d bytes", len(raw))
	}
	return c
}

// A big report is split, only changes are sent afterwards, and a new
// connection gets everything again.
func TestComponents(t *testing.T) {
	hub := newFakeHub(t)
	big := []protocol.ComponentTarget{appTarget("a", 7000, "1.0.0"), appTarget("b", 7000, "1.0.0"), appTarget("c", 10, "1.0.0")}
	a := startAgent(t, hub, func(f *agentFixture) { f.client.PublishComponents(big) })
	keys := []string{"a", "b", "c"}
	collect := func() {
		t.Helper()
		var got []string
		for len(got) < 3 {
			m := nextComponents(t, hub)
			if !slices.Equal(m.Keys, keys) {
				t.Fatalf("keys %v", m.Keys)
			}
			for _, tg := range m.Targets {
				got = append(got, tg.Key)
			}
		}
		if !slices.Equal(got, keys) {
			t.Fatalf("targets %v", got)
		}
	}
	collect()

	a.client.PublishComponents([]protocol.ComponentTarget{big[0], appTarget("c", 10, "1.0.1")})
	m := nextComponents(t, hub)
	if !slices.Equal(m.Keys, []string{"a", "c"}) || len(m.Targets) != 1 || m.Targets[0].Components[0].Version != "1.0.1" {
		t.Fatalf("update: keys %v, %d targets", m.Keys, len(m.Targets))
	}

	a.client.PublishComponents([]protocol.ComponentTarget{big[0]})
	if m := nextComponents(t, hub); !slices.Equal(m.Keys, []string{"a"}) || len(m.Targets) != 0 {
		t.Fatalf("removal: keys %v, %d targets", m.Keys, len(m.Targets))
	}

	hub.conn().CloseNow()
	if m := nextComponents(t, hub); len(m.Targets) != 1 || m.Targets[0].Key != "a" {
		t.Fatalf("after reconnecting: %d targets", len(m.Targets))
	}
}
