package redact

import (
	"strings"
	"testing"
)

func TestModes(t *testing.T) {
	if got := New("", nil).Apply("finance/a.pdf"); got != "finance/a.pdf" {
		t.Errorf("keep: %q", got)
	}
	if got := New(Remove, nil).Apply("finance/a.pdf"); got != Removed {
		t.Errorf("remove: %q", got)
	}
	if got := New(Remove, nil).Apply(""); got != "" {
		t.Errorf("empty values stay empty: %q", got)
	}
	plain := New(Hash, nil)
	a, b := plain.Apply("finance/a.pdf"), plain.Apply("finance/a.pdf")
	if a != b || !strings.HasPrefix(a, "h:") || len(a) != 18 || strings.Contains(a, "finance") || plain.Keyed() {
		t.Errorf("unkeyed hash: %q", a)
	}
	keyed := New(Hash, []byte("secret"))
	if !keyed.Keyed() || keyed.Apply("finance/a.pdf") == a {
		t.Errorf("a keyed hash must differ from the unkeyed one")
	}
	if New(Hash, []byte("other")).Apply("finance/a.pdf") == keyed.Apply("finance/a.pdf") {
		t.Errorf("different keys must give different hashes")
	}
}
