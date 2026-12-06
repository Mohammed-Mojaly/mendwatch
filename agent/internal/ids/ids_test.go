package ids

import "testing"

func TestNew(t *testing.T) {
	seen := map[string]bool{}
	for range 100 {
		id := New()
		if !Valid(id) || id[14] != '4' || seen[id] {
			t.Fatalf("bad or duplicate id %q", id)
		}
		seen[id] = true
	}
	if Valid("../../etc/passwd-aaaaaaaaaaaaaaaaaaaaa") {
		t.Fatal("path accepted")
	}
}
