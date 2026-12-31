/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package agentsessions

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/sandbox"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// A turn's disk outlives its sandbox (ADR047 D12, w22/m413 and w10/m491, the
// reference being Devin, whose session keeps its machine across sleeps and
// follow-ups). A turn a person stops keeps it always; a turn that failed,
// completed and idled out, or is followed by a message keeps it when its
// checkout holds work it did not deliver (uncommitted changes, commits not
// on the remote branch), at the moment its sandbox would otherwise be ended.
// The Completer, or the dispatch of the next message, reads the transcript,
// then pauses the sandbox, which commits its root filesystem, and copies the
// result to an image in the workspace's images repository: the retained
// image. The session's next turn boots a fresh sandbox from that image, with
// its own environment, secrets and egress, and the driver finds its checkout,
// commits and working-tree edits where the earlier turn left them. The driver
// still never commits or pushes (ADR090).
//
// The retained image's row (agent_session_retained_images) is its handle and
// the one place every decision is made, by compare-and-set on its state:
//
//   - the Completer saves it (saving → kept) and the next turn waits for that
//     save, up to its deadline, instead of racing it;
//   - a dispatch claims it (kept → in_use) in one statement that also checks
//     its time, so an expiry and a Steer never both win, and releases it once
//     its sandbox is up. It holds it for as long as it waits for a sandbox
//     machine. It takes it over from an earlier dispatch or editor's start that
//     is over and still holds it, whose own end then leaves it alone;
//   - expiry, Cancel, archive, Delete, a turn that started in another sandbox
//     and the workspace delete release it, and the purge deletes every
//     released image from the registry before its row goes, so none is left.
//
// The disk is the only copy of the work, so one database call that fails
// decides nothing about it: it is made again (insist), and when it still fails
// the start ends, to be tried again, and what is kept stays kept.

// DefaultRetentionTTL is how long a turn's kept disk is kept, whatever ended
// the turn (BEX_AGENT_INTERRUPT_RETENTION). MaxRetentionTTL bounds the setting
// below Devin's 14 days (docs.devin.ai release notes, 2026-10-09).
const (
	DefaultRetentionTTL = 24 * time.Hour
	MaxRetentionTTL     = 7 * 24 * time.Hour
)

// ClampRetentionTTL is the retention time the setting asks for, cut to
// MaxRetentionTTL, and whether it was cut: the one place the bound is
// applied, by the configuration (which warns) and by Retention.
func ClampRetentionTTL(ttl time.Duration) (time.Duration, bool) {
	if ttl > MaxRetentionTTL {
		return MaxRetentionTTL, true
	}
	return ttl, false
}

// Bounds of the retention flow. Vars so tests run quickly.
var (
	// retentionSaveTimeout bounds the save of one disk, its retries included,
	// and so how long the next message waits for it. It is longer than the
	// controller's bound on one save (--pause-commit-job-timeout, 20 minutes),
	// so the controller has settled the sandbox, saved or running again,
	// before this gives up on it.
	retentionSaveTimeout = 22 * time.Minute
	// retentionSaveLease is how long a save counts as running after its owner
	// last said so, every third of it: a save whose replica stopped holds the
	// next message up no longer than that.
	retentionSaveLease = 3 * time.Minute
	// retentionSaveRetry spaces the attempts of one save.
	retentionSaveRetry = 15 * time.Second
	// retentionIntentLease is how far ahead a dispatch that waits for a save
	// keeps its intent from dispatch recovery, renewed every third of it.
	retentionIntentLease = 15 * time.Minute
	// retentionClaimLease is how long a dispatch may hold a kept image while
	// it boots the sandbox from it: its own ceiling. A lapsed claim is let go
	// by the sweep, unless the session waits for a sandbox machine, which
	// restarts that ceiling.
	retentionClaimLease = dispatchTimeout
	// retentionWaitPoll is how often the next turn looks at a save it waits
	// for.
	retentionWaitPoll = time.Second
	// retentionStoreRetry spaces the attempts of one database call (insist).
	retentionStoreRetry = 2 * time.Second
)

// retentionPurgeTimeout bounds one purge, which runs on the Completer's one
// loop and inside Cancel and archive: a registry that hangs leaves the handle
// to the next sweep and stalls nothing else. A var so tests run quickly.
var retentionPurgeTimeout = 10 * time.Second

// retentionSettleTimeout bounds the records a save writes once it has ended,
// from then, however long the save itself took. A var so tests run quickly.
var retentionSettleTimeout = 30 * time.Second

const (
	retentionPurgeBackoff    = time.Minute
	retentionPurgeMaxBackoff = time.Hour
	retentionPurgeBatch      = 5
	// retentionTranscriptTries bounds how often a save reads the transcript
	// before it goes on without it.
	retentionTranscriptTries = 3
	// retentionStoreTries bounds how often insist makes one database call,
	// about a minute in all.
	retentionStoreTries = 30
	// maxRetentionSaves bounds the saves one replica runs at once.
	maxRetentionSaves = 4
	// retentionRetryGrace is how long an image stays kept, at least, after a
	// start that was to continue from it did not start, although its time ran
	// out meanwhile: the failure asks the person to send the message again.
	retentionRetryGrace = time.Hour
)

// insist makes call, one read or write of what a session keeps, until it is
// answered, at most retentionStoreTries times and until ctx ends. ErrNotFound
// is an answer. What it returns otherwise is the last failure, which says
// nothing about whether there is a disk.
func insist(ctx context.Context, what, sessionID string, call func() error) error {
	for try := 1; ; try++ {
		err := call()
		if err == nil || errors.Is(err, store.ErrNotFound) {
			return err
		}
		log.Printf("agent-session retention: %s failed, try %d of %d (session=%s): %v", what, try, retentionStoreTries, sessionID, err)
		if try == retentionStoreTries {
			return err
		}
		select {
		case <-ctx.Done():
			return err
		case <-time.After(retentionStoreRetry):
		}
	}
}

// RetainedImageStore is the handle table of retained images; *store.PGStore
// implements it.
type RetainedImageStore interface {
	FinalizeAgentSessionRetaining(ctx context.Context, id string, turn int, headSHA, deliveryNote string, in store.NewAgentRetainedImage) (store.AgentSession, store.TerminalTurnFact, *store.AgentRetainedImage, error)
	KeepAgentSessionRetainedImage(ctx context.Context, id, digest string, until time.Time) (bool, error)
	ExtendAgentSessionRetention(ctx context.Context, id string, until time.Time) (bool, error)
	AgentSessionRetainedImage(ctx context.Context, sessionID string) (store.AgentRetainedImage, error)
	AgentSessionRetainedImages(ctx context.Context, sessionID string) ([]store.AgentRetainedImage, error)
	ClaimAgentSessionRetainedImage(ctx context.Context, begun store.AgentSession, now time.Time, lease time.Duration) (store.AgentRetainedImage, error)
	UnclaimAgentSessionRetainedImage(ctx context.Context, begun store.AgentSession, id string, atLeast time.Time) error
	RefuseAgentSessionRetainedImage(ctx context.Context, begun store.AgentSession, id, reason string, now time.Time) error
	FinishAgentSessionRetainedImages(ctx context.Context, begun store.AgentSession, used *store.AgentRetainedImage, now time.Time) error
	ReleaseAgentSessionRetainedImage(ctx context.Context, id, reason string, now time.Time) (bool, error)
	ReleaseAgentSessionRetainedImages(ctx context.Context, sessionID, reason string, now time.Time) error
	ExpireAgentSessionRetainedImages(ctx context.Context, now time.Time) (int64, error)
	ClaimAgentSessionRetainedImagePurges(ctx context.Context, now time.Time, p store.RetainedImagePurge) ([]store.AgentRetainedImage, error)
	DeleteAgentSessionRetainedImage(ctx context.Context, id string) error
	AgentSessionsSavingRetainedImage(ctx context.Context, sessionIDs []string) (map[string]bool, error)
	SetAgentSessionTurnStartNote(ctx context.Context, sessionID string, turn int, note string) error
	FinalizeAgentSessionNotRetaining(ctx context.Context, id string, turn int, headSHA, deliveryNote, reason string) (store.AgentSession, store.TerminalTurnFact, error)
	RecordAgentSessionTurnCheckout(ctx context.Context, sessionID string, turn int, c store.TurnCheckout) error
	BeginAgentSessionRetention(ctx context.Context, sessionID string, turn int, sandboxID, cause string, c store.TurnCheckout, in store.NewAgentRetainedImage) (*store.AgentRetainedImage, error)
	LoseAgentSessionTurnRetention(ctx context.Context, sessionID string, turn int, cause, reason string, c *store.TurnCheckout) error
}

// RetentionSandboxes is the sandbox side of retention
// (*sandbox.AgentSessionLifecycle): reading what a checkout left undelivered,
// saving a paused sandbox's disk, deleting a retained image, and the template
// image a disk ran on.
type RetentionSandboxes interface {
	ReadSessionCheckout(ctx context.Context, workspaceID, sessionID, sandboxID string) (store.TurnCheckout, error)
	RetainAgentSessionSandbox(ctx context.Context, workspaceID, sessionID, sandboxID, imageID string) (sandbox.RetainedCommit, error)
	DeleteAgentRetainedImage(ctx context.Context, workspaceID, imageID string) error
	DeleteAgentSessionEgress(ctx context.Context, workspaceID, sessionID string) error
	AgentTemplateImage(template string) string
}

// Retention keeps turns' disks. The same pointer serves the Service, which
// continues from them and releases them, and the Completer, which saves and
// expires them. nil, or without a store or sandboxes, retains nothing and
// every path behaves as it did before retention.
type Retention struct {
	Store     RetainedImageStore
	Sandboxes RetentionSandboxes
	// TTL is how long a kept image is kept; 0 stops new retentions while the
	// ones that exist still expire, continue and are deleted.
	TTL time.Duration

	slotsOnce sync.Once
	slots     chan struct{}
}

// active reports whether retained images can be handled at all.
func (r *Retention) active() bool { return r != nil && r.Store != nil && r.Sandboxes != nil }

// retains reports whether a turn's disk is kept now.
func (r *Retention) retains() bool { return r.active() && r.TTL > 0 }

// ttl is the retention time, never longer than MaxRetentionTTL.
func (r *Retention) ttl() time.Duration {
	ttl, _ := ClampRetentionTTL(r.TTL)
	return ttl
}

func (r *Retention) saveSlots() chan struct{} {
	r.slotsOnce.Do(func() { r.slots = make(chan struct{}, maxRetentionSaves) })
	return r.slots
}

// claim readies the image that begun, a session as the begin of a turn or of an
// editor's start returned it, continues from: it waits for a save in progress,
// for as long as its owner extends it (at most retentionSaveTimeout and the
// save's cleanup), and then claims the image in one compare-and-set that also
// reads its time. It does not wait for an earlier start that is over and still
// holds the image: it takes the image over. It returns nil, so begun starts
// from a fresh sandbox, when there is nothing to continue from: no image, one
// that expired, one still being saved at its deadline, one saved on an older
// agent image than the template's now, or one that is for what began after
// begun. An error says that it could not find out: begun must not start, since
// a fresh sandbox would have the image, if there is one, deleted as stale.
func (r *Retention) claim(ctx context.Context, now func() time.Time, begun store.AgentSession, template string) (*store.AgentRetainedImage, error) {
	if !r.active() {
		return nil, nil
	}
	sessionID := begun.ID
	for {
		var img store.AgentRetainedImage
		err := insist(ctx, "read the retained image", sessionID, func() (err error) {
			img, err = r.Store.AgentSessionRetainedImage(ctx, sessionID)
			return err
		})
		if errors.Is(err, store.ErrNotFound) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		if img.State != store.RetainedImageSaving {
			break
		}
		if !now().Before(img.SaveDeadline) {
			return nil, nil
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(retentionWaitPoll):
		}
	}
	var claimed store.AgentRetainedImage
	err := insist(ctx, "claim the retained image", sessionID, func() (err error) {
		claimed, err = r.Store.ClaimAgentSessionRetainedImage(ctx, begun, now(), retentionClaimLease)
		return err
	})
	if errors.Is(err, store.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if base := r.Sandboxes.AgentTemplateImage(template); claimed.BaseImage != base {
		// The disk carries an older driver than the template boots now.
		log.Printf("agent-session retention: the retained image ran on agent image %q, the template is now %q; starting fresh (session=%s)", claimed.BaseImage, base, sessionID)
		r.refuse(ctx, now, begun, claimed.ID, store.RetainedReleaseNewAgent)
		return nil, nil
	}
	return &claimed, nil
}

// unclaim lets go of an image begun claimed and did not use, and leaves the
// person who is told to try again retentionRetryGrace to do it. Once another
// turn or start has begun the image is that one's, and this changes nothing.
func (r *Retention) unclaim(now func() time.Time, begun store.AgentSession, id string) {
	ctx, done := context.WithTimeout(context.Background(), retentionSettleTimeout)
	defer done()
	_ = insist(ctx, "let go of the retained image", begun.ID, func() error {
		return r.Store.UnclaimAgentSessionRetainedImage(ctx, begun, id, now().Add(retentionRetryGrace))
	})
}

// refuse marks an image begun claimed and cannot use for deletion, unless it is
// another's by now, as for unclaim.
func (r *Retention) refuse(ctx context.Context, now func() time.Time, begun store.AgentSession, id, reason string) {
	if err := r.Store.RefuseAgentSessionRetainedImage(ctx, begun, id, reason, now()); err != nil && !errors.Is(err, store.ErrNotFound) {
		log.Printf("agent-session retention: release the refused image failed (id=%s reason=%s): %v", id, reason, err)
	}
}

// release marks an image for deletion; the purge deletes it. false when that
// could not be recorded.
func (r *Retention) release(ctx context.Context, now func() time.Time, id, reason string) bool {
	if _, err := r.Store.ReleaseAgentSessionRetainedImage(ctx, id, reason, now()); err != nil {
		log.Printf("agent-session retention: release the retained image failed (id=%s reason=%s): %v", id, reason, err)
		return false
	}
	return true
}

// finish settles the session's retained images once begun has its sandbox: the
// one the sandbox booted from (used, nil for none) is spent, any other is
// stale. Both go to the purge, which deletes them at once. It leaves them to
// what began after begun. A spent image left standing would keep the disk of
// begun's own sandbox from being saved, and be booted again in its place, so
// this insists too, whatever is left of the dispatch's own time.
func (r *Retention) finish(ctx context.Context, now func() time.Time, begun store.AgentSession, used *store.AgentRetainedImage) {
	if !r.active() {
		return
	}
	ctx, done := context.WithTimeout(context.WithoutCancel(ctx), retentionSettleTimeout)
	defer done()
	if err := insist(ctx, "settle the retained images", begun.ID, func() error {
		return r.Store.FinishAgentSessionRetainedImages(ctx, begun, used, now())
	}); err != nil {
		return
	}
	r.purge(ctx, now(), begun.ID)
}

// purge deletes the released images that are due from the registry, then
// their handles; a delete that fails backs off and is tried again. With a
// session id it takes only that session's. It takes a handful at a time and
// never longer than retentionPurgeTimeout: what it leaves is the next sweep's.
func (r *Retention) purge(ctx context.Context, now time.Time, sessionID string) {
	if !r.active() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, retentionPurgeTimeout)
	defer cancel()
	rows, err := r.Store.ClaimAgentSessionRetainedImagePurges(ctx, now, store.RetainedImagePurge{
		Backoff: retentionPurgeBackoff, MaxBackoff: retentionPurgeMaxBackoff, Limit: retentionPurgeBatch, SessionID: sessionID})
	if err != nil {
		log.Printf("agent-session retention: claim retained images to delete failed: %v", err)
		return
	}
	for _, row := range rows {
		if err := r.Sandboxes.DeleteAgentRetainedImage(ctx, row.WorkspaceID, row.ID); err != nil {
			log.Printf("agent-session retention: delete retained image %s failed: %v", row.ID, err)
			continue
		}
		if err := r.Store.DeleteAgentSessionRetainedImage(ctx, row.ID); err != nil {
			log.Printf("agent-session retention: remove the handle of retained image %s failed: %v", row.ID, err)
		}
	}
}

// deleteSessionImages deletes every retained image of a session from the
// registry before the session row, which owns their handles, goes. A failure
// is returned so the Delete can be retried: an image the registry still holds
// must keep its handle.
func (r *Retention) deleteSessionImages(ctx context.Context, now func() time.Time, record store.AgentSession) error {
	if !r.active() {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, retentionPurgeTimeout)
	defer cancel()
	if err := r.Store.ReleaseAgentSessionRetainedImages(ctx, record.ID, store.RetainedReleaseDeleted, now()); err != nil {
		return fmt.Errorf("release the retained images: %w", err)
	}
	rows, err := r.Store.AgentSessionRetainedImages(ctx, record.ID)
	if err != nil {
		return fmt.Errorf("list the retained images: %w", err)
	}
	for _, row := range rows {
		if err := r.Sandboxes.DeleteAgentRetainedImage(ctx, row.WorkspaceID, row.ID); err != nil {
			return fmt.Errorf("delete retained image %s: %w", row.ID, err)
		}
	}
	return nil
}

// envCheckoutNote tells the agent of a turn that follows one with
// undelivered work where its checkout comes from: restored from that turn's
// kept disk, or a fresh clone that lost the work (w10/m491). The driver puts
// it before the prompt; the same sentence, for a loss, begins the turn's
// delivery note (its start note).
const envCheckoutNote = "BEX_AGENT_CHECKOUT_NOTE"

// notRestoredNote is the sentence a turn adds to its delivery note, and tells
// its agent, when its sandbox had to start from a fresh checkout although the
// disk of turn kept was kept.
func notRestoredNote(kept int) string {
	return fmt.Sprintf("The changes kept from turn %d could not be restored%s", kept, startedFresh)
}

// startedFresh ends a note that says the turn's checkout is a fresh clone.
const startedFresh = ", so this turn started from a fresh checkout of the branch."

// restoredNote tells the agent of a turn booted from turn prev's kept disk
// that its checkout is the one prev left, with what was at stake.
func restoredNote(prev store.AgentSessionTurn) string {
	stake, plural := stakeOf(prev, "its uncommitted changes and unpushed commits")
	return fmt.Sprintf("This turn's checkout is the one turn %d left, restored from its sandbox's disk: %s %s still there, as that turn left %s.",
		prev.Turn, stake, pick(plural, "are", "is"), pick(plural, "them", "it"))
}

// lostNote is the sentence a turn adds to its delivery note, and tells its
// agent, when it started from a fresh checkout because the work turn prev
// left undelivered was lost; "" when prev lost nothing.
func lostNote(prev store.AgentSessionTurn, now time.Time) string {
	view := turnRetention(prev, now)
	if view.State != RetentionLost {
		return ""
	}
	why := ""
	if phrase := lostReasonPhrases[view.LostReason]; phrase != "" {
		why = " (" + phrase + ")"
	}
	stake, plural := stakeOf(prev, "any uncommitted changes and unpushed commits")
	return fmt.Sprintf("%s from turn %d %s lost%s%s",
		strings.ToUpper(stake[:1])+stake[1:], prev.Turn, pick(plural, "were", "was"), why, startedFresh)
}

// lostReasonPhrases say why a turn's undelivered work was lost, in the start
// note of the turn after it.
var lostReasonPhrases = map[string]string{
	RetentionLostReasonExpired:     "the time it was kept for ran out",
	RetentionLostReasonStorageFull: "the workspace's sandbox storage was full",
	RetentionLostReasonSaveFailed:  "the sandbox's disk could not be saved",
	RetentionLostReasonEditorOpen:  "an editor was open on the sandbox",
	RetentionLostReasonNotRestored: "the kept disk could not be restored",
	RetentionLostReasonSandboxLost: "the sandbox ended before its disk could be kept",
}

// stakeOf names what turn left undelivered ("the 2 unpushed commits and the
// uncommitted changes"), or unknown when its checkout was never read, and
// whether the phrase is plural.
func stakeOf(turn store.AgentSessionTurn, unknown string) (string, bool) {
	c, known := turn.Checkout()
	if !known || !c.Undelivered() {
		return unknown, true
	}
	commits := fmt.Sprintf("the %d unpushed commit%s", c.UnpushedCommits, pick(c.UnpushedCommits != 1, "s", ""))
	switch {
	case c.Dirty && c.UnpushedCommits > 0:
		return commits + " and the uncommitted changes", true
	case c.Dirty:
		return "the uncommitted changes", true
	}
	return commits, c.UnpushedCommits != 1
}

// pick picks the plural or the singular form (the CLI's twin has the same
// name).
func pick(plural bool, many, one string) string {
	if plural {
		return many
	}
	return one
}

// checkoutNote reads the turn this dispatch follows and says where its
// checkout comes from: restored from that turn's kept disk, or, for a fresh
// start that lost that turn's work, the loss. "" when there is nothing to say.
func (s *Service) checkoutNote(ctx context.Context, sessionID string, spec dispatchSpec) string {
	want := spec.turn - 1
	if spec.retained != nil {
		want = spec.retained.Turn
	}
	if want < 1 {
		return ""
	}
	turn, err := s.turnLoader(ctx, sessionID, want)()
	if err != nil || turn.Turn == 0 {
		if err != nil {
			log.Printf("agent-session dispatch: read the turn for the checkout note failed (session=%s): %v", sessionID, err)
		}
		return ""
	}
	if spec.retained != nil {
		return restoredNote(turn)
	}
	return lostNote(turn, s.Now())
}
