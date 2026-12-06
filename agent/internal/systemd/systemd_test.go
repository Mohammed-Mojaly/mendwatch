package systemd

import "testing"

func TestParseShow(t *testing.T) {
	blocks := ParseShow("Id=a.service\nMainPID=1\n\nId=b.service\nMainPID=2\nExecStart=x\nExecStart=y\n")
	if len(blocks) != 2 || blocks[1]["MainPID"] != "2" || blocks[1]["ExecStart"] != "x" {
		t.Fatalf("got %v", blocks)
	}
}

func TestParseVersion(t *testing.T) {
	if v := ParseVersion("systemd 249 (249.11-0ubuntu3.23)\n+PAM +AUDIT"); v != 249 {
		t.Fatalf("got %d", v)
	}
	if v := ParseVersion("systemd 219\n+PAM"); v != 219 {
		t.Fatalf("got %d", v)
	}
	if v := ParseVersion("garbage"); v != 0 {
		t.Fatalf("got %d", v)
	}
}
