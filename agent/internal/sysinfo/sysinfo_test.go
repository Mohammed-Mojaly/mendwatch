package sysinfo

import (
	"context"
	"testing"

	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/procfs"
	"github.com/Mohammed-Mojaly/mendwatch/agent/internal/runner"
)

func TestOS(t *testing.T) {
	fx := procfs.Fixture{Root: t.TempDir()}
	for p, c := range map[string]string{
		"/etc/os-release":            "NAME=\"CentOS Linux\"\nVERSION_ID=\"7\"\nID=\"centos\"\nPRETTY_NAME=\"CentOS Linux 7 (Core)\"\n# comment\n",
		"/proc/sys/kernel/osrelease": "3.10.0-1160.el7.x86_64\n",
		"/etc/machine-id":            "abc123\n",
		"/proc/stat":                 "cpu 1 2 3\nbtime 1700000000\n",
	} {
		if err := fx.WriteFile(p, c); err != nil {
			t.Fatal(err)
		}
	}
	fs := procfs.FS{Root: fx.Root}
	r := runner.NewFake()
	r.SetOutput("systemd 219\n+PAM +AUDIT\n", "systemctl", "--version")
	info := OS(context.Background(), fs, r)
	if info.ID != "centos" || info.Version != "7" || info.PrettyName != "CentOS Linux 7 (Core)" || info.Kernel != "3.10.0-1160.el7.x86_64" || info.SystemdVersion != 219 || info.Arch == "" {
		t.Fatalf("%+v", info)
	}
	if MachineID(fs) != "abc123" {
		t.Fatal("machine id")
	}
	if BootTime(fs).Unix() != 1700000000 {
		t.Fatal("boot time")
	}
}
