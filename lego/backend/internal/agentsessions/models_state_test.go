package agentsessions

import (
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/store"
)

func TestStateAndSteerableCoverEveryPhase(t *testing.T) {
	cases := []struct {
		phase    string
		state    string
		steer    bool
		archived bool
	}{
		{PhaseCreating, StateWorking, false, false},
		{PhaseRunning, StateWorking, false, false},
		{PhaseResuming, StateWorking, false, false},
		{PhaseRedispatching, StateWorking, false, false},
		{PhaseCanceling, StateWorking, false, false},
		{PhaseCompleted, StateSucceeded, true, false},
		{PhaseCompleted, StateSucceeded, false, true}, // archived: viewable, not steerable
		{PhaseFailed, StateFailed, true, false},
		{PhaseCanceled, StateCanceled, false, false},
		{"unheard-of", StateWorking, false, false}, // unknown reads as unfinished
	}
	for _, c := range cases {
		if got := stateOf(c.phase); got != c.state {
			t.Errorf("stateOf(%q) = %q, want %q", c.phase, got, c.state)
		}
		record := store.AgentSession{Phase: c.phase}
		if c.archived {
			record.ArchivedAt = &time.Time{}
		}
		if got := steerable(record); got != c.steer {
			t.Errorf("steerable(%q, archived=%t) = %t, want %t", c.phase, c.archived, got, c.steer)
		}
		// A review takes messages as any session; a review of a fork's pull
		// request never does.
		record.ReviewPR = 8
		if got := steerable(record); got != c.steer {
			t.Errorf("steerable(%q, archived=%t) of a review = %t, want %t", c.phase, c.archived, got, c.steer)
		}
		record.ReviewForkSHA = "0123456789abcdef0123456789abcdef01234567"
		if steerable(record) {
			t.Errorf("a review of a fork is steerable in phase %q", c.phase)
		}
	}
}
