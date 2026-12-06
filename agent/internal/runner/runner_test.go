package runner

import (
	"context"
	"testing"
	"time"
)

func TestExec(t *testing.T) {
	ctx := context.Background()
	r := Exec{}.Run(ctx, time.Second, "sh", "-c", "echo out; echo err >&2; exit 3")
	if r.Err != nil || r.ExitCode != 3 || r.Output != "out\nerr\n" {
		t.Fatalf("got %+v", r)
	}
	if r := (Exec{}).Run(ctx, time.Second, "true"); !r.OK() {
		t.Fatalf("true failed: %+v", r)
	}
	if r := (Exec{}).Run(ctx, 50*time.Millisecond, "sleep", "5"); r.Err == nil || r.ExitCode != -1 {
		t.Fatalf("expected timeout, got %+v", r)
	}
	if r := (Exec{}).Run(ctx, time.Second, "/nonexistent/binary"); r.Err == nil {
		t.Fatalf("expected error, got %+v", r)
	}
}

func TestReadOnly(t *testing.T) {
	cases := map[string]struct {
		argv []string
		ok   bool
	}{
		"show":        {[]string{"systemctl", "show", "-p", "MainPID", "nginx.service"}, true},
		"list":        {[]string{"systemctl", "list-units", "--type=service"}, true},
		"is-active":   {[]string{"/usr/bin/systemctl", "is-active", "nginx.service"}, true},
		"version":     {[]string{"systemctl", "--version"}, true},
		"restart":     {[]string{"systemctl", "restart", "nginx.service"}, false},
		"init status": {[]string{"/etc/init.d/nginx", "status"}, true},
		"init start":  {[]string{"/etc/init.d/nginx", "restart"}, false},
		"configtest":  {[]string{"/etc/init.d/nginx", "configtest"}, false},
		"empty":       {nil, false},
	}
	for name, c := range cases {
		if got := IsReadOnly(c.argv); got != c.ok {
			t.Errorf("%s: IsReadOnly = %v, want %v", name, got, c.ok)
		}
	}
	f := NewFake()
	f.SetOutput("x", "systemctl", "restart", "nginx")
	if r := (ReadOnly{Inner: f}).Run(context.Background(), 0, "systemctl", "restart", "nginx"); r.Err == nil {
		t.Fatal("restart must be refused")
	}
	if len(f.Calls()) != 0 {
		t.Fatal("refused command reached the inner runner")
	}
}

func TestFake(t *testing.T) {
	f := NewFake()
	f.SetOutput("active\n", "systemctl", "is-active", "nginx")
	if r := f.Run(context.Background(), 0, "systemctl", "is-active", "nginx"); r.Output != "active\n" || !r.OK() {
		t.Fatalf("got %+v", r)
	}
	if r := f.Run(context.Background(), 0, "nope"); r.ExitCode != 127 {
		t.Fatalf("got %+v", r)
	}
	if f.Count("systemctl", "is-active", "nginx") != 1 || len(f.Calls()) != 2 {
		t.Fatalf("calls %v", f.Calls())
	}
}
