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

package apps

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// webhook_inbox.go acknowledges a git delivery before doing its work (w3/m248).
// GitHub gives a delivery 10 s and never redelivers a failed one by itself, yet
// processing reads kube-apiserver (a cluster-wide App list) and GitHub, which a
// brownout holds for a minute: production's slow deliveries, and the pushes it
// lost, were exactly that. So the handler stores the verified delivery and
// answers 202, and RunInbox processes it with the same code the request used
// to run, keeping the per-workspace replay claims, and retries a 5xx outcome.

// GitWebhookInbox is the durable queue between the 202 and the processing.
// Implemented by *store.PGStore.
type GitWebhookInbox interface {
	EnqueueGitWebhookDelivery(ctx context.Context, d store.GitWebhookDelivery) error
	ClaimGitWebhookDeliveries(ctx context.Context, limit int, lease time.Duration, maxInlineBody int64) ([]store.GitWebhookDelivery, error)
	GitWebhookDeliveryBody(ctx context.Context, id string, generation int64) ([]byte, error)
	CompleteGitWebhookDelivery(ctx context.Context, id string, generation int64) error
	RetryGitWebhookDelivery(ctx context.Context, id string, generation int64, at time.Time, reason string) error
	FailGitWebhookDelivery(ctx context.Context, id string, generation int64, reason string) error
	PruneGitWebhookDeliveries(ctx context.Context, before time.Time) (int64, error)
}

const (
	// inboxBatch is how many deliveries, each of a different repository, one
	// replica processes at once.
	inboxBatch = 4
	// inboxDeadline bounds one processing attempt, so a hung dependency fails
	// the attempt (a retry) instead of holding the delivery.
	inboxDeadline = 2 * time.Minute
	// inboxLease is how long a claim stays exclusive. It outlasts the deadline,
	// so only a crashed worker's delivery is claimed again.
	inboxLease = 5 * time.Minute
	// inboxPoll is how often a replica looks for deliveries another replica
	// stored; its own are processed as soon as they are stored.
	inboxPoll = 5 * time.Second
	// inboxMaxAttempts with inboxRetryDelay retries a failing delivery for
	// about two hours, longer than the kube-apiserver brownouts seen.
	inboxMaxAttempts     = 10
	inboxFailedRetention = 7 * 24 * time.Hour
	inboxPruneEvery      = time.Hour
	// inboxSettleTimeout bounds recording an attempt's outcome.
	inboxSettleTimeout = 10 * time.Second
)

// UseInbox wires the queue. Call it before serving.
func (h *GitWebhook) UseInbox(inbox GitWebhookInbox) {
	h.inbox = inbox
	h.wake = make(chan struct{}, 1)
}

// queueable reports whether processing the delivery may need a lookup, so it
// goes to the inbox. It mirrors serveDelivery's early answers: a malformed push is
// still refused 400 in the request, and a delivery no sink acts on is still
// answered there. When in doubt it queues; both paths run the same code.
func (h *GitWebhook) queueable(event string, key verifiedKey, body []byte) bool {
	switch event {
	case "", "push":
		var ev pushEvent
		return json.Unmarshal(body, &ev) == nil && isPushShapedBody(&ev) && validGitObjectID(ev.After)
	case "delete":
		var ev deleteEvent
		return json.Unmarshal(body, &ev) == nil && ev.RefType == "branch" && ev.Ref != "" && !strings.HasPrefix(ev.Ref, "refs/")
	case "check_suite":
		var ev struct {
			Action string `json:"action"`
		}
		return key == keyGitHubApp && json.Unmarshal(body, &ev) == nil && ev.Action == "completed"
	case "pull_request":
		_, ok := prFeedbackInstallation(event, body, key)
		return ok && h.PRStates != nil
	case "issue_comment", "pull_request_review", "pull_request_review_comment":
		_, ok := prFeedbackInstallation(event, body, key)
		return ok && h.PRFeedback != nil
	}
	return false
}

// enqueue stores a verified delivery and answers 202. A delivery that cannot
// be stored is 503, so the sender sees a failure it can redeliver.
func (h *GitWebhook) enqueue(ctx context.Context, w http.ResponseWriter, event string, key verifiedKey, delivery string, body []byte) {
	err := h.inbox.EnqueueGitWebhookDelivery(ctx, store.GitWebhookDelivery{
		KeyClass:    storeKeyClass(key),
		Event:       event,
		DeliveryKey: delivery,
		OrderingKey: repositoryOrderingKey(body),
		Body:        body,
	})
	if err != nil {
		log.Printf("webhook: store %s delivery %s: %v", eventName(event), delivery, err)
		core.WriteErrStatus(w, http.StatusServiceUnavailable, "delivery could not be stored; redeliver this webhook")
		return
	}
	select {
	case h.wake <- struct{}{}:
	default:
	}
	core.WriteJSON(w, http.StatusAccepted, map[string]bool{"accepted": true})
}

func storeKeyClass(key verifiedKey) string {
	if key == keyGitHubApp {
		return store.GitWebhookReplayKeyGitHub
	}
	return store.GitWebhookReplayKeyManual
}

func verifiedKeyOf(class string) (verifiedKey, bool) {
	switch class {
	case store.GitWebhookReplayKeyGitHub:
		return keyGitHubApp, true
	case store.GitWebhookReplayKeyManual:
		return keyManual, true
	}
	return keyNone, false
}

func eventName(event string) string {
	if event == "" {
		return "push"
	}
	return event
}

// repositoryOrderingKey names the repository a delivery is about, so the
// inbox runs one repository's deliveries in the order they arrived: two pushes
// to a branch deploy their commits in push order, even when the first one is
// retried. GitHub's repository id survives a rename; a host without one is
// keyed by its URL.
func repositoryOrderingKey(body []byte) string {
	var ev struct {
		Repository gitRepository `json:"repository"`
	}
	if json.Unmarshal(body, &ev) != nil {
		return ""
	}
	if ev.Repository.ID != 0 {
		return "repo:" + strconv.FormatInt(ev.Repository.ID, 10)
	}
	for _, u := range ev.Repository.urls() {
		if canonical := core.CanonicalRepo(u); canonical != "" {
			return canonical
		}
	}
	return ""
}

// RunInbox processes queued deliveries until ctx is done. A no-op without an
// inbox.
func (h *GitWebhook) RunInbox(ctx context.Context) {
	if h == nil || h.inbox == nil {
		return
	}
	var lastPrune time.Time
	core.PollWake(ctx, "git webhook inbox", inboxPoll, h.wake, func(ctx context.Context) error {
		if time.Since(lastPrune) >= inboxPruneEvery {
			lastPrune = time.Now()
			h.pruneInbox(ctx)
		}
		return h.drainInbox(ctx)
	})
}

// drainInbox claims and processes deliveries until none is due. It stops
// claiming once ctx is done; the deliveries in hand still finish.
func (h *GitWebhook) drainInbox(ctx context.Context) error {
	for ctx.Err() == nil {
		claimCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
		batch, err := h.inbox.ClaimGitWebhookDeliveries(claimCtx, inboxBatch, inboxLease, smallWebhookBody)
		cancel()
		if err != nil {
			return fmt.Errorf("claim: %w", err)
		}
		var wg sync.WaitGroup
		for _, d := range batch {
			wg.Go(func() { h.processQueued(ctx, d) })
		}
		wg.Wait()
		if len(batch) < inboxBatch {
			return nil
		}
	}
	return nil
}

// processQueued runs one claimed delivery and records its outcome. The run is
// detached from ctx: a rollout cancels ctx, and bex-api keeps serving for about
// 25 s after SIGTERM, so the delivery in hand finishes instead of stopping
// halfway. inboxDeadline still bounds it.
func (h *GitWebhook) processQueued(ctx context.Context, d store.GitWebhookDelivery) {
	started := time.Now()
	runCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), inboxDeadline)
	rec := &deliveryRecorder{}
	panicked := false
	if release, ok := h.loadQueuedBody(runCtx, rec, &d); ok {
		panicked = h.runQueued(runCtx, rec, d)
		release()
	}
	cancel()
	if took, waited := time.Since(started), started.Sub(d.CreatedAt); took >= slowDeliveryLog || (d.Attempts == 1 && waited >= time.Minute) {
		log.Printf("webhook: queued %s delivery %s took %s after waiting %s (attempt %d): %s",
			eventName(d.Event), d.DeliveryKey, took.Round(time.Millisecond), waited.Round(time.Millisecond), d.Attempts, rec.outcome())
	}
	settleCtx, cancelSettle := context.WithTimeout(context.WithoutCancel(ctx), inboxSettleTimeout)
	defer cancelSettle()
	if err := h.settleQueued(settleCtx, d, rec, panicked); err != nil {
		if errors.Is(err, store.ErrGitWebhookDeliveryLost) {
			log.Printf("webhook: delivery %s was claimed again before attempt %d settled; its replay claims kept the work single", d.DeliveryKey, d.Attempts)
			return
		}
		log.Printf("webhook: settle delivery %s: %v", d.DeliveryKey, err)
	}
}

// loadQueuedBody reads the body a claim left in the store once the budget of
// large bodies has room for it, waiting at most for ctx (w2/m1207). release
// gives the room back. A body it cannot read is a 503, so a retry. The wait
// is first in line: while it waits, the handler refuses large bodies 503
// (TryAcquire fails under a waiter), so a flood of unsigned bodies cannot
// starve a delivery bex already accepted.
func (h *GitWebhook) loadQueuedBody(ctx context.Context, rec *deliveryRecorder, d *store.GitWebhookDelivery) (release func(), ok bool) {
	if d.Body != nil || d.BodyBytes == 0 {
		return func() {}, true
	}
	budget := h.largeBodyBudget()
	if err := budget.Acquire(ctx, d.BodyBytes); err != nil {
		core.WriteErrStatus(rec, http.StatusServiceUnavailable, "no room for its body of "+strconv.FormatInt(d.BodyBytes, 10)+" bytes")
		return nil, false
	}
	body, err := h.inbox.GitWebhookDeliveryBody(ctx, d.ID, d.ClaimGeneration)
	if err != nil {
		budget.Release(d.BodyBytes)
		core.WriteErrStatus(rec, http.StatusServiceUnavailable, "read its body: "+err.Error())
		return nil, false
	}
	d.Body = body
	return func() {
		d.Body = nil
		budget.Release(d.BodyBytes)
	}, true
}

// runQueued is serveDelivery for a stored delivery. A panic is a failed attempt, not
// a crashed bex-api: net/http recovers the request path, nothing recovers this.
func (h *GitWebhook) runQueued(ctx context.Context, rec *deliveryRecorder, d store.GitWebhookDelivery) (panicked bool) {
	defer func() {
		if p := recover(); p != nil {
			log.Printf("webhook: queued delivery %s panicked: %v\n%s", d.DeliveryKey, p, debug.Stack())
			panicked = true
		}
	}()
	key, ok := verifiedKeyOf(d.KeyClass)
	if !ok {
		core.WriteErrStatus(rec, http.StatusInternalServerError, "unknown key class "+d.KeyClass)
		return false
	}
	h.serveDelivery(ctx, rec, d.Event, key, d.Body, d.DeliveryKey)
	return false
}

// settleQueued removes a processed delivery, or schedules its retry. A 5xx is
// what the request path answered when the sender should redeliver (its replay
// claims already released), so it is retried; anything else is final. A panic
// is final too: the same bytes would panic again.
func (h *GitWebhook) settleQueued(ctx context.Context, d store.GitWebhookDelivery, rec *deliveryRecorder, panicked bool) error {
	switch {
	case panicked:
		log.Printf("webhook: gave up on %s delivery %s: processing panicked", eventName(d.Event), d.DeliveryKey)
		return h.inbox.FailGitWebhookDelivery(ctx, d.ID, d.ClaimGeneration, "processing panicked")
	case rec.status() < http.StatusInternalServerError:
		if rec.status() >= http.StatusBadRequest {
			log.Printf("webhook: %s delivery %s refused: %s", eventName(d.Event), d.DeliveryKey, rec.outcome())
		}
		return h.inbox.CompleteGitWebhookDelivery(ctx, d.ID, d.ClaimGeneration)
	case d.Attempts >= inboxMaxAttempts:
		log.Printf("webhook: gave up on %s delivery %s after %d attempts: %s", eventName(d.Event), d.DeliveryKey, d.Attempts, rec.outcome())
		return h.inbox.FailGitWebhookDelivery(ctx, d.ID, d.ClaimGeneration, rec.outcome())
	default:
		at := time.Now().Add(inboxRetryDelay(d.Attempts))
		log.Printf("webhook: %s delivery %s attempt %d failed (%s); retrying at %s",
			eventName(d.Event), d.DeliveryKey, d.Attempts, rec.outcome(), at.UTC().Format(time.RFC3339))
		return h.inbox.RetryGitWebhookDelivery(ctx, d.ID, d.ClaimGeneration, at, rec.outcome())
	}
}

// inboxRetryDelay is the wait after a delivery's attempts-th failed attempt:
// 30 s, doubling, at most 30 minutes.
func inboxRetryDelay(attempts int) time.Duration {
	const base, ceiling = 30 * time.Second, 30 * time.Minute
	if attempts < 1 {
		attempts = 1
	}
	if attempts > 7 {
		return ceiling
	}
	return min(base<<(attempts-1), ceiling)
}

func (h *GitWebhook) pruneInbox(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	n, err := h.inbox.PruneGitWebhookDeliveries(ctx, time.Now().Add(-inboxFailedRetention))
	if err != nil {
		log.Printf("webhook: prune failed deliveries: %v", err)
	} else if n > 0 {
		log.Printf("webhook: pruned %d failed deliveries older than %s", n, inboxFailedRetention)
	}
}

// deliveryRecorder is the ResponseWriter a queued delivery is processed into:
// the status and the start of the body are its outcome.
type deliveryRecorder struct {
	header http.Header
	code   int
	body   []byte
}

const recordedOutcomeBytes = 300

func (r *deliveryRecorder) Header() http.Header {
	if r.header == nil {
		r.header = http.Header{}
	}
	return r.header
}

func (r *deliveryRecorder) WriteHeader(code int) {
	if r.code == 0 {
		r.code = code
	}
}

func (r *deliveryRecorder) Write(p []byte) (int, error) {
	r.WriteHeader(http.StatusOK)
	if room := recordedOutcomeBytes - len(r.body); room > 0 {
		r.body = append(r.body, p[:min(room, len(p))]...)
	}
	return len(p), nil
}

func (r *deliveryRecorder) status() int {
	if r.code == 0 {
		return http.StatusOK
	}
	return r.code
}

func (r *deliveryRecorder) outcome() string {
	return strings.TrimSpace(strconv.Itoa(r.status()) + " " + string(r.body))
}
