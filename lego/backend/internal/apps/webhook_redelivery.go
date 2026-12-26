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
	"cmp"
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/github"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// webhook_redelivery.go asks GitHub to send again the App deliveries bex
// answered with a server error or not at all (w37/m1141, ADR026 §7c). The
// inbox (webhook_inbox.go) retries what bex stored; a delivery refused before
// it was stored, by a bex-api that was down, not ready or could not write,
// GitHub records as failed and never sends again by itself. Every five
// minutes each replica, one at a time under a lock, reads the App's delivery
// list back to where the last pass stopped, keeps the failed guids in
// git_webhook_redeliveries, and asks GitHub to redeliver each until bex
// answers it, three times at most and an interval apart.

const (
	redeliveryInterval = 5 * time.Minute
	// redeliveryOverlap re-reads the end of the last listing, so an attempt
	// GitHub records after its 10 s timeout is still seen.
	redeliveryOverlap = 5 * time.Minute
	// redeliveryPassTimeout bounds a pass. The first one, or the first after
	// an outage, reads up to three days of deliveries (about 150 pages in
	// production), and a listing cut short moves no cursor, so it may outlast
	// the interval: the next tick then waits for it.
	redeliveryPassTimeout = 10 * time.Minute
	// maxRedeliveriesPerPass bounds the redeliveries one pass asks for, newest
	// first, so the burst after an outage reaches bex over a few passes.
	maxRedeliveriesPerPass = 50
	// maxRedeliveryRequests is how often a delivery is redelivered before the
	// pass gives up on it and counts it exhausted.
	maxRedeliveryRequests = 3
	// maxPayloadFailures is how many passes fail to read a push's payload
	// before the pass gives up on it and counts it exhausted (w2/m1207).
	maxPayloadFailures = 3
	// redeliveryRequestGap spaces the redelivery requests: GitHub asks for a
	// second between writes, or answers with a secondary rate limit.
	redeliveryRequestGap = time.Second
	// redeliveryRetryGap is how long after a redelivery failed the next one is
	// asked for. The lock holds a pass, not a turn: each replica passes on its
	// own tick, in production seconds after another, so without the gap a
	// delivery's three redeliveries could all go within one interval. A minute
	// short of the interval leaves room for a pass's 50 requests a second apart
	// and GitHub's 10 s, so the same replica's next pass still finds it due.
	redeliveryRetryGap = redeliveryInterval - time.Minute
	// redeliveryRetention outlives GitHub's window, so an attempt re-read at
	// its edge still finds its row.
	redeliveryRetention = github.HookRedeliveryWindow + 24*time.Hour
	redeliveryLock      = "git-webhook:redelivery"
)

// HookDeliveryAPI is what the pass needs of GitHub. Implemented by
// *github.Client.
type HookDeliveryAPI interface {
	ListHookDeliveries(ctx context.Context, since time.Time) ([]github.HookDelivery, error)
	HookDeliveryPush(ctx context.Context, deliveryID int64) (github.HookPush, error)
	RedeliverHookDelivery(ctx context.Context, deliveryID int64) error
	MintInstallationToken(ctx context.Context, installationID int64) (github.InstallationToken, error)
	GetRepoCommitSHA(ctx context.Context, token, owner, repo, branch string) (string, error)
}

// RedeliveryStore holds the pass's state and its lock. Implemented by
// *store.PGStore.
type RedeliveryStore interface {
	RunExclusive(ctx context.Context, name string, fn func(context.Context) error) (bool, error)
	LoadGitWebhookRedeliveries(ctx context.Context) (time.Time, []store.GitWebhookRedelivery, error)
	SaveGitWebhookRedeliveries(ctx context.Context, rows []store.GitWebhookRedelivery, listedTo time.Time) error
	PruneGitWebhookRedeliveries(ctx context.Context, before time.Time) (int64, error)
}

// Redeliverer is the redelivery pass.
type Redeliverer struct {
	GitHub  HookDeliveryAPI
	Store   RedeliveryStore
	Metrics *RedeliveryMetrics
	// Now is the pass's clock; nil is time.Now.
	Now func() time.Time
	// wait is the pause between two requests; nil waits on the clock.
	wait func(ctx context.Context, d time.Duration) error
}

// Run passes until ctx is done.
func (r *Redeliverer) Run(ctx context.Context) {
	core.Poll(ctx, "git webhook redelivery", redeliveryInterval, r.exclusivePass)
}

// exclusivePass is one pass on whichever replica holds the lock; the others
// skip their tick.
func (r *Redeliverer) exclusivePass(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, redeliveryPassTimeout)
	defer cancel()
	_, err := r.Store.RunExclusive(ctx, redeliveryLock, r.pass)
	return err
}

func (r *Redeliverer) now() time.Time {
	if r.Now != nil {
		return r.Now()
	}
	return time.Now()
}

func (r *Redeliverer) pause(ctx context.Context) error {
	if r.wait != nil {
		return r.wait(ctx, redeliveryRequestGap)
	}
	t := time.NewTimer(redeliveryRequestGap)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// pass reads the deliveries made since the last pass, records the failed ones
// and redelivers what is due. The rows and the cursor are written together, so
// the cursor never passes a failure that was not stored.
func (r *Redeliverer) pass(ctx context.Context) error {
	now := r.now()
	listedTo, rows, err := r.Store.LoadGitWebhookRedeliveries(ctx)
	if err != nil {
		return fmt.Errorf("load: %w", err)
	}
	since := latest(listedTo.Add(-redeliveryOverlap), now.Add(-github.HookRedeliveryWindow))
	attempts, err := r.GitHub.ListHookDeliveries(ctx, since)
	if err != nil {
		return fmt.Errorf("list deliveries since %s: %w", since.UTC().Format(time.RFC3339), err)
	}
	r.Metrics.listed(now)
	tracked := make(map[string]*store.GitWebhookRedelivery, len(rows))
	for i := range rows {
		tracked[rows[i].GUID] = &rows[i]
	}
	changed := map[string]bool{}
	rejected := recordAttempts(tracked, attempts, changed)
	for _, a := range attempts {
		listedTo = latest(listedTo, a.DeliveredAt)
	}
	reqErr := r.redeliverDue(ctx, tracked, changed, now)
	// A pass cut off at its deadline still keeps the requests it made.
	saveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	if err := r.Store.SaveGitWebhookRedeliveries(saveCtx, rowsOf(tracked, changed), listedTo); err != nil {
		return errors.Join(reqErr, fmt.Errorf("save: %w", err))
	}
	for _, row := range rejected {
		r.Metrics.reject(row.StatusCode)
		log.Printf("git webhook redelivery: bex answered %s delivery %s with %d at %s; GitHub will not send it again",
			row.Event, row.GUID, row.StatusCode, row.AttemptAt.UTC().Format(time.RFC3339))
	}
	if _, err := r.Store.PruneGitWebhookRedeliveries(saveCtx, now.Add(-redeliveryRetention)); err != nil {
		log.Printf("git webhook redelivery: prune: %v", err)
	}
	r.Metrics.observe(tracked, now)
	return reqErr
}

func latest(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}

// recordAttempts folds GitHub's attempts into the tracked failures, oldest
// first, marking the rows it changes. A server error or no answer starts
// tracking a guid, or names its newest failed attempt; an answer after the
// failure (a 2xx, or a 4xx bex chose) settles it, also one the pass had given
// up on and someone redelivered from GitHub. A guid a 2xx already answered in
// the same listing is not tracked. A 4xx, bex refusing the delivery itself, is
// kept as rejected and never redelivered, until a later attempt fails on the
// server, which bex has then still not processed (w2/m1207). It returns each
// rejection as it was made, once however many listings carry the attempt.
func recordAttempts(tracked map[string]*store.GitWebhookRedelivery, attempts []github.HookDelivery, changed map[string]bool) (rejected []store.GitWebhookRedelivery) {
	slices.SortFunc(attempts, func(a, b github.HookDelivery) int {
		return cmp.Or(a.DeliveredAt.Compare(b.DeliveredAt), cmp.Compare(a.ID, b.ID))
	})
	answered := map[string]bool{}
	for _, a := range attempts {
		row := tracked[a.GUID]
		settles := row != nil && unrecovered(row.State) && a.DeliveredAt.After(row.FailedAt)
		switch {
		case bexRefused(a) && (row == nil || settles):
			answered[a.GUID] = true
			if row == nil {
				row = &store.GitWebhookRedelivery{GUID: a.GUID, Event: a.Event, FailedAt: a.DeliveredAt}
				tracked[a.GUID] = row
			}
			row.AttemptID, row.AttemptAt, row.StatusCode = a.ID, a.DeliveredAt, a.StatusCode
			row.State = store.GitWebhookRedeliveryRejected
			changed[a.GUID] = true
			rejected = append(rejected, *row)
		case !a.ServerFailed():
			answered[a.GUID] = true
			if settles {
				row.State = store.GitWebhookRedeliveryAnswered
				changed[a.GUID] = true
			}
		case row == nil && !answered[a.GUID],
			row != nil && row.State == store.GitWebhookRedeliveryRejected && a.DeliveredAt.After(row.AttemptAt):
			tracked[a.GUID] = &store.GitWebhookRedelivery{GUID: a.GUID, Event: a.Event, AttemptID: a.ID, AttemptAt: a.DeliveredAt,
				StatusCode: a.StatusCode, FailedAt: a.DeliveredAt, State: store.GitWebhookRedeliveryFailed}
			changed[a.GUID] = true
		case row != nil && row.State == store.GitWebhookRedeliveryFailed && a.DeliveredAt.After(row.AttemptAt):
			row.AttemptID, row.AttemptAt, row.StatusCode = a.ID, a.DeliveredAt, a.StatusCode
			changed[a.GUID] = true
		}
	}
	return rejected
}

// bexRefused reports whether bex answered the attempt with a 4xx.
func bexRefused(a github.HookDelivery) bool {
	return a.StatusCode >= http.StatusBadRequest && a.StatusCode < http.StatusInternalServerError
}

// unrecovered reports whether a state is a delivery bex has not answered.
func unrecovered(state string) bool {
	_, ok := failedStates[state]
	return ok
}

func rowsOf(tracked map[string]*store.GitWebhookRedelivery, guids map[string]bool) []store.GitWebhookRedelivery {
	out := make([]store.GitWebhookRedelivery, 0, len(guids))
	for guid := range guids {
		out = append(out, *tracked[guid])
	}
	return out
}

// due reports whether a failed delivery waits for a redelivery at now: none was
// asked for yet, or GitHub lists a failed attempt newer than the last one asked
// for, which is that request's outcome, made redeliveryRetryGap or more ago.
func due(row *store.GitWebhookRedelivery, now time.Time) bool {
	if row.State != store.GitWebhookRedeliveryFailed {
		return false
	}
	if row.RequestedAttemptAt.IsZero() {
		return true
	}
	return row.AttemptAt.After(row.RequestedAttemptAt) && !now.Before(row.AttemptAt.Add(redeliveryRetryGap))
}

// redeliverDue asks GitHub to redeliver the deliveries due at now, newest
// first, at most maxRedeliveriesPerPass, marking the rows it changes. A refusal
// of the App itself, a rate limit or an outage ends the requests for this pass.
func (r *Redeliverer) redeliverDue(ctx context.Context, tracked map[string]*store.GitWebhookRedelivery, changed map[string]bool, now time.Time) error {
	var queue []*store.GitWebhookRedelivery
	for _, row := range tracked {
		if due(row, now) {
			queue = append(queue, row)
		}
	}
	slices.SortFunc(queue, func(a, b *store.GitWebhookRedelivery) int {
		return cmp.Or(b.AttemptAt.Compare(a.AttemptAt), strings.Compare(a.GUID, b.GUID))
	})
	heads := &branchHeads{api: r.GitHub, tokens: map[int64]string{}, heads: map[string]string{}}
	requested, asked := 0, 0
	for _, row := range queue {
		if row.Requests >= maxRedeliveryRequests {
			r.settle(row, store.GitWebhookRedeliveryExhausted, changed)
			log.Printf("git webhook redelivery: gave up on %s delivery %s, failing since %s, after %d redeliveries (last answer %s)",
				row.Event, row.GUID, row.FailedAt.UTC().Format(time.RFC3339), row.Requests, answerOf(row.StatusCode))
			continue
		}
		if requested == maxRedeliveriesPerPass {
			continue
		}
		if row.Event == "push" {
			stale, err := r.superseded(ctx, row, heads)
			changed[row.GUID] = true // the push read from its payload is kept
			switch {
			case refusedByGitHub(err):
				r.refuse(row, changed, err)
				continue
			case rateLimited(err):
				return fmt.Errorf("push delivery %s: %w", row.GUID, err)
			case errors.Is(err, errUnreadablePayload) && row.PayloadFailures+1 >= maxPayloadFailures:
				row.PayloadFailures++
				r.settle(row, store.GitWebhookRedeliveryExhausted, changed)
				log.Printf("git webhook redelivery: gave up on push delivery %s, failing since %s: %v, %d times",
					row.GUID, row.FailedAt.UTC().Format(time.RFC3339), err, row.PayloadFailures)
				continue
			case err != nil:
				if errors.Is(err, errUnreadablePayload) {
					row.PayloadFailures++
				}
				log.Printf("git webhook redelivery: push delivery %s: %v; trying again next pass", row.GUID, err)
				continue
			case stale:
				r.settle(row, store.GitWebhookRedeliverySuperseded, changed)
				log.Printf("git webhook redelivery: push delivery %s of %s is superseded: its branch has moved on", row.GUID, row.Ref)
				continue
			}
		}
		if asked > 0 {
			if err := r.pause(ctx); err != nil {
				return err
			}
		}
		asked++
		err := r.GitHub.RedeliverHookDelivery(ctx, row.AttemptID)
		switch {
		case refusedByGitHub(err):
			r.refuse(row, changed, err)
		case err != nil:
			return fmt.Errorf("redeliver %s: %w", row.GUID, err)
		default:
			row.Requests++
			row.RequestedAttemptAt = row.AttemptAt
			changed[row.GUID] = true
			requested++
			r.Metrics.count(redeliveryRequested)
			log.Printf("git webhook redelivery: asked GitHub to redeliver %s delivery %s (redelivery %d, last answer %s)",
				row.Event, row.GUID, row.Requests, answerOf(row.StatusCode))
		}
	}
	return nil
}

// settle ends a delivery's redeliveries in state, which is also its outcome.
func (r *Redeliverer) settle(row *store.GitWebhookRedelivery, state string, changed map[string]bool) {
	row.State = state
	changed[row.GUID] = true
	r.Metrics.count(state)
}

func (r *Redeliverer) refuse(row *store.GitWebhookRedelivery, changed map[string]bool, err error) {
	r.settle(row, store.GitWebhookRedeliveryRefused, changed)
	log.Printf("git webhook redelivery: GitHub refused to redeliver %s delivery %s, failing since %s: %v",
		row.Event, row.GUID, row.FailedAt.UTC().Format(time.RFC3339), err)
}

// refusedByGitHub is GitHub no longer holding a delivery, or refusing to
// redeliver it.
func refusedByGitHub(err error) bool {
	return errors.Is(err, github.ErrHookDeliveryGone) || errors.Is(err, github.ErrHookDeliveryTooOld)
}

func rateLimited(err error) bool {
	var apiErr *github.APIError
	return errors.As(err, &apiErr) && apiErr.RateLimited
}

func answerOf(code int) string {
	if code == 0 {
		return "none"
	}
	return fmt.Sprint(code)
}

// errUnreadablePayload is a push whose payload the pass could not read.
var errUnreadablePayload = errors.New("cannot read its payload")

// superseded reports whether a failed push is no longer its branch's state on
// GitHub: the branch has moved to another commit, or is gone when the push did
// not delete it. Redelivering such a push would deploy an older commit over
// the one a later push already did. It reads the push from the delivery's
// payload once, into the row.
func (r *Redeliverer) superseded(ctx context.Context, row *store.GitWebhookRedelivery, heads *branchHeads) (bool, error) {
	if row.Ref == "" {
		push, err := r.GitHub.HookDeliveryPush(ctx, row.AttemptID)
		if err != nil {
			return false, fmt.Errorf("%w: %w", errUnreadablePayload, err)
		}
		if push.Ref == "" {
			return false, nil // nothing to compare: redeliver it as GitHub sent it
		}
		row.Ref, row.After, row.InstallationID = push.Ref, push.After, push.InstallationID
		row.Owner, row.Repo = push.Owner, push.Repo
	}
	branch, isBranch := strings.CutPrefix(row.Ref, "refs/heads/")
	if !isBranch || row.InstallationID == 0 || row.Owner == "" || row.Repo == "" {
		return false, nil
	}
	head, err := heads.head(ctx, row.InstallationID, row.Owner, row.Repo, branch)
	if err != nil {
		return false, err
	}
	if isZeroSHA(row.After) {
		return head != "", nil
	}
	return !strings.EqualFold(head, row.After), nil
}

// branchHeads reads each branch's head once a pass, with one installation
// token per installation: after an outage most failed pushes are to a few
// branches.
type branchHeads struct {
	api    HookDeliveryAPI
	tokens map[int64]string
	heads  map[string]string
}

// head is the branch's commit, or "" when GitHub has no such branch, repository
// or installation.
func (b *branchHeads) head(ctx context.Context, installationID int64, owner, repo, branch string) (string, error) {
	key := fmt.Sprintf("%d/%s/%s@%s", installationID, owner, repo, branch)
	if sha, ok := b.heads[key]; ok {
		return sha, nil
	}
	sha, err := b.read(ctx, installationID, owner, repo, branch)
	if err == nil {
		b.heads[key] = sha
	}
	return sha, err
}

func (b *branchHeads) read(ctx context.Context, installationID int64, owner, repo, branch string) (string, error) {
	token, ok := b.tokens[installationID]
	if !ok {
		tok, err := b.api.MintInstallationToken(ctx, installationID)
		if notFound(err) {
			return "", nil
		}
		if err != nil {
			return "", fmt.Errorf("mint a token for installation %d: %w", installationID, err)
		}
		token = tok.Token
		b.tokens[installationID] = token
	}
	sha, err := b.api.GetRepoCommitSHA(ctx, token, owner, repo, branch)
	if notFound(err) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("read the branch head: %w", err)
	}
	return sha, nil
}

func notFound(err error) bool {
	var apiErr *github.APIError
	return errors.As(err, &apiErr) && apiErr.Status == http.StatusNotFound
}

// RedeliveryMetrics are the pass's series. Only the replica holding the lock
// passes, so the counters are summed over replicas and the gauges read with max.
type RedeliveryMetrics struct {
	redeliveries *prometheus.CounterVec
	rejected     *prometheus.CounterVec
	failed       *prometheus.GaugeVec
	lastListed   prometheus.Gauge
}

// redeliveryRequested is the outcome of a request GitHub accepted; the
// others are the states a delivery ends in.
const redeliveryRequested = "requested"

var (
	redeliveryOutcomes = []string{redeliveryRequested, store.GitWebhookRedeliveryRefused,
		store.GitWebhookRedeliveryExhausted, store.GitWebhookRedeliverySuperseded}
	// failedStates are the states of a delivery bex has not answered, by the
	// failed gauge's state label.
	failedStates = map[string]string{
		store.GitWebhookRedeliveryFailed:    "retrying",
		store.GitWebhookRedeliveryExhausted: store.GitWebhookRedeliveryExhausted,
		store.GitWebhookRedeliveryRefused:   store.GitWebhookRedeliveryRefused,
	}
	// rejectedStatuses are the 4xx answers the rejected counter starts at
	// zero, so an increase() sees their first count: those bex's webhook and
	// its route answer.
	rejectedStatuses = []int{http.StatusBadRequest, http.StatusUnauthorized, http.StatusForbidden,
		http.StatusRequestEntityTooLarge, http.StatusTooManyRequests}
)

// NewRedeliveryMetrics registers the pass's series on reg, every one at zero
// and the last listing at the process's start, so a replica that takes the
// lock over starts its counters at zero (an increase() sees its first count)
// and one that never lists reads as stale 30 minutes after it started.
func NewRedeliveryMetrics(reg prometheus.Registerer) *RedeliveryMetrics {
	m := &RedeliveryMetrics{
		redeliveries: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "bex", Subsystem: "api", Name: "git_webhook_redeliveries_total",
			Help: "What the redelivery pass did with a GitHub App delivery bex answered with a server error or not at all: requested (asked GitHub to redeliver it), refused (GitHub would not), exhausted (gave up after three redeliveries) or superseded (a push its branch has moved past). Its bex-api log line names the delivery.",
		}, []string{"outcome"}),
		rejected: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "bex", Subsystem: "api", Name: "git_webhook_rejected_deliveries_total",
			Help: "GitHub App deliveries bex answered with a 4xx, by status, counted once per delivery by the redelivery pass: GitHub sends none of them again. 401 is a wrong webhook secret or a cut body, 413 a body over 25 MiB. Its bex-api log line names the delivery.",
		}, []string{"status"}),
		failed: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Namespace: "bex", Subsystem: "api", Name: "git_webhook_failed_deliveries",
			Help: "GitHub App deliveries made in the last three days whose newest attempt bex answered with a server error or not at all, as of the last pass: retrying (the pass still redelivers them), exhausted or refused.",
		}, []string{"state"}),
		lastListed: prometheus.NewGauge(prometheus.GaugeOpts{
			Namespace: "bex", Subsystem: "api", Name: "git_webhook_redelivery_last_listed_timestamp_seconds",
			Help: "Unix time the redelivery pass last read the GitHub App's delivery list, or the process started before its first listing.",
		}),
	}
	reg.MustRegister(m.redeliveries, m.rejected, m.failed, m.lastListed)
	for _, outcome := range redeliveryOutcomes {
		m.redeliveries.WithLabelValues(outcome)
	}
	for _, status := range rejectedStatuses {
		m.rejected.WithLabelValues(strconv.Itoa(status))
	}
	for _, state := range failedStates {
		m.failed.WithLabelValues(state)
	}
	m.lastListed.SetToCurrentTime()
	return m
}

func (m *RedeliveryMetrics) count(outcome string) {
	if m != nil {
		m.redeliveries.WithLabelValues(outcome).Inc()
	}
}

func (m *RedeliveryMetrics) reject(status int) {
	if m != nil {
		m.rejected.WithLabelValues(strconv.Itoa(status)).Inc()
	}
}

func (m *RedeliveryMetrics) listed(at time.Time) {
	if m != nil {
		m.lastListed.Set(float64(at.Unix()))
	}
}

// observe sets the failed gauge from the deliveries tracked inside GitHub's
// window.
func (m *RedeliveryMetrics) observe(tracked map[string]*store.GitWebhookRedelivery, now time.Time) {
	if m == nil {
		return
	}
	counts := map[string]int{}
	for _, row := range tracked {
		if state, ok := failedStates[row.State]; ok && row.FailedAt.After(now.Add(-github.HookRedeliveryWindow)) {
			counts[state]++
		}
	}
	for _, state := range failedStates {
		m.failed.WithLabelValues(state).Set(float64(counts[state]))
	}
}
