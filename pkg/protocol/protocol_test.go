package protocol

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestEnvelopeRoundTrip(t *testing.T) {
	env, err := NewEnvelope(TypeCommand, "abc", time.Now(), Command{Action: CommandRestart, ServiceID: "aapanel:nginx"})
	if err != nil {
		t.Fatal(err)
	}
	frame, _ := json.Marshal(env)
	got, err := Decode(frame)
	if err != nil {
		t.Fatal(err)
	}
	var cmd Command
	if err := Unpack(got, &cmd); err != nil || cmd.ServiceID != "aapanel:nginx" {
		t.Fatalf("unpack: %v %+v", err, cmd)
	}
}

func TestDecodeRejects(t *testing.T) {
	bad := []string{
		`{"v":99,"type":"hello","id":"1","payload":{}}`,
		`{"v":1,"type":"","id":"1","payload":{}}`,
		`{"v":1,"type":"hello","id":"","payload":{}}`,
		`not json`,
		`{"v":1,"type":"hello","id":"` + strings.Repeat("x", 100) + `","payload":{}}`,
	}
	for _, b := range bad {
		if _, err := Decode([]byte(b)); err == nil {
			t.Errorf("expected error for %s", b)
		}
	}
	if _, err := Decode(make([]byte, MaxMessageBytes+1)); err == nil {
		t.Error("oversized frame accepted")
	}
}

func TestPayloadValidation(t *testing.T) {
	if err := (&Command{Action: "exec", ServiceID: "x"}).Validate(); err == nil {
		t.Error("unknown command accepted")
	}
	if err := (&Command{Action: CommandRestart}).Validate(); err == nil {
		t.Error("restart without service accepted")
	}
	dup := Inventory{Services: []Service{{ID: "a", Kind: "k", Detector: "d"}, {ID: "a", Kind: "k", Detector: "d"}}}
	if err := dup.Validate(); err == nil {
		t.Error("duplicate service ids accepted")
	}
	if err := (&Metrics{}).Validate(); err == nil {
		t.Error("empty metrics accepted")
	}
	m := Metrics{Samples: []ServerSample{{TS: time.Now(), Services: []ServiceSample{{ID: "a", State: "exploded"}}}}}
	if err := m.Validate(); err == nil {
		t.Error("unknown state accepted")
	}
	if err := (&Event{Kind: "nope"}).Validate(); err == nil {
		t.Error("unknown event accepted")
	}
}

func TestAcceptsOneVersionBehind(t *testing.T) {
	if !Accepts(Version) || Accepts(Version+1) || Accepts(0) {
		t.Fatal("version acceptance wrong")
	}
}

func TestPolicyCustomUnits(t *testing.T) {
	p := Policy{CustomUnits: []string{"myapp"}}
	if err := p.Validate(); err != nil {
		t.Fatal(err)
	}
	p.CustomUnits = make([]string, MaxCustomUnits+1)
	if err := p.Validate(); err == nil {
		t.Fatal("too many custom units accepted")
	}
}
