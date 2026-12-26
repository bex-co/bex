package v1alpha1

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// The bounded texts land on Postgres text rows (a health-check result is a
// service_event_facts.message, copied from the kubelet event's last line or
// from status.healthCheckFailure), which refuse NUL and invalid UTF-8
// (SQLSTATE 22021) — failing the fact batch on every pass, as an unstorable
// deploy failure_reason kept its row open. The bounds must drop the
// unstorable bytes at any length, then cut on a character boundary.
func TestBoundStatusTextsAreStorable(t *testing.T) {
	bounds := map[string]func(string) string{
		"health check failure": BoundHealthCheckFailure,
		"eviction message":     BoundEvictionMessage,
	}
	for name, bound := range bounds {
		// Under the cap: a short message quoting a peer error kept both
		// the NUL and the invalid byte.
		if got := bound("dial tcp: bad\x00host \xffrefused"); got != "dial tcp: badhost refused" {
			t.Errorf("%s under cap = %q, want NUL and invalid byte dropped", name, got)
		}
		// Over the cap: the cut repaired invalid UTF-8 but kept the NUL,
		// and the dropped bytes must not fail the boundary cut.
		long := strings.Repeat("a", 250) + "\x00\xff" + strings.Repeat("é", 10)
		got := bound(long)
		if strings.ContainsRune(got, 0) || !utf8.ValidString(got) {
			t.Errorf("%s over cap = %q, want valid UTF-8 with no NUL", name, got)
		}
		if len(got) > 256 {
			t.Errorf("%s over cap = %d bytes, want at most 256", name, len(got))
		}
		// A valid message is unchanged, caps included.
		if got := bound("HTTP health check failed with status code 503"); got != "HTTP health check failed with status code 503" {
			t.Errorf("%s valid = %q, want unchanged", name, got)
		}
		if got := bound(strings.Repeat("a", 300)); got != strings.Repeat("a", 256) {
			t.Errorf("%s long valid = %q, want 256 bytes", name, got)
		}
	}
}
