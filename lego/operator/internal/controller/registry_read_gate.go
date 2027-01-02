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

package controller

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"net/http"
	"slices"
	"sync"
	"time"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/operator/internal/registry"
	"github.com/bex-co/bex/lego/types/netutil"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

const (
	// maxRegistryReadsPerHost and maxRegistryReadsPerWorkspace bound the reads
	// that run together of a host that answers: one workspace never takes all of
	// a host's.
	maxRegistryReadsPerHost      = 8
	maxRegistryReadsPerWorkspace = 5
	// maxRegistryReadsOffWorker bounds the reads that run off the workers, over
	// all hosts: each may hold a few MiB of a registry's answers. With none left,
	// a read still starts where it may hold a worker.
	maxRegistryReadsOffWorker = 8
	// registryBusyRetry is when a read that waits for a place asks again by
	// itself. It stands in for a lost wake (registryReadGate.waiting).
	registryBusyRetry = 5 * time.Second
	// registryHostMemory is how long the gate remembers a host: that it answers,
	// and, past the time a failure closed it for, that it failed, so that one
	// that fails again soon backs off further.
	registryHostMemory = 5 * time.Minute
	// registryQuickRetries is how many 429s in a row are asked again within
	// seconds (throttleDelay), and registryPromptAnswer how soon such a 429 comes.
	// A later one may have held a worker for most of the read budget, so it
	// counts as no answer.
	registryQuickRetries = 4
	registryPromptAnswer = 2 * time.Second
	// registryThrottledSpacing is the pause between two reads of a rate limit
	// that the gate remembers a 429 of. ECR Public allows one image pull a second.
	registryThrottledSpacing = time.Second
)

// registryReadGate bounds the tenant-controlled registry reads an App reconcile
// makes (w21/m394 t014, R25-04): a registry that accepts a connection and never
// answers would otherwise hold the worker for the whole read budget on every
// attempt.
//
//   - At most one read of a host, and one by a workspace, holds a worker. The
//     others run off it (readExternalImageConfig), so a host that answers and
//     then stops holds no more workers than one that never did.
//   - A host bex has not read, or whose last read got no answer, is read once at
//     a time, and so is a workspace's every such host.
//   - A breaker closes a host that gave no answer, for 30 s doubling to 5
//     minutes. A 429 closes only the rate limit it came from, for as long as
//     Retry-After says or for seconds at first (throttleDelay), and while the
//     gate remembers it that limit's reads run one at a time, a second apart.
//   - A read turned away frees its worker at once and stands in a line, whose
//     Apps are woken as their turns come, so that a long line costs no more
//     passes than it has reads. Workspaces take turns in it.
//
// There is deliberately no global slot: it would move the starvation onto other
// tenants' image deploys. Reads of the platform's own registry are not
// tenant-controlled and do not pass through. The read of an image's user, which
// may stream whole layers, never holds a worker, from either registry
// (imageUserRead, disk_ownership.go).
type registryReadGate struct {
	mu         sync.Mutex
	now        func() time.Time
	after      func(time.Duration, func())
	wake       func(app client.ObjectKey)
	hosts      map[string]*registryHost
	quotas     map[registryQuotaKey]*registryQuota
	workspaces map[string]*workspaceReads
	offWorker  int            // reads running off the workers, without the image-user ones
	waiting    []registryRead // the line, in the order of its turns
	// appFailures counts each App's failed reads in a row.
	appFailures map[string]appReadFailures
}

// registryRead is one read as the gate sees it.
type registryRead struct {
	host, workspace string
	credentialed    bool
	// background marks a read that runs off the workers in lines of its own (an
	// image's user).
	background bool
	// app is woken when the turn of a read that was turned away comes; zero for a
	// read that no App waits for.
	app client.ObjectKey
}

// registryQuotaKey names a rate limit. A registry counts anonymous reads by
// address, which all workspaces share, and a credential's by its account, whose
// refusals are no other workspace's wait.
type registryQuotaKey struct{ host, account string }

func (read registryRead) quota() registryQuotaKey {
	key := registryQuotaKey{host: read.host}
	if read.credentialed {
		key.account = read.workspace
	}
	return key
}

type registryHost struct {
	running  int
	onWorker bool // one of them holds a worker
	answered bool // the last read that ended got an answer
	closed   breaker
	lastRead time.Time
	// atProxy says the last failed read never got past bex's egress proxy. No
	// App's read does then, so it holds for an App whose own reads were all
	// turned away.
	atProxy bool
}

type registryQuota struct {
	running int
	// streaming is how many of them read an image's user. That may take 90 s, and
	// holds up no other read of a limit that is read one at a time.
	streaming int
	closed    breaker
	next      time.Time // registryThrottledSpacing past the last answer
}

type workspaceReads struct {
	running  int
	onWorker bool
}

// breaker closes for longer with each failure in a row.
type breaker struct {
	failures int
	until    time.Time // zero before the first failure
}

// outrun reports a read that started before the last failure closed b: it ran
// beside the one that failed, so its end is no news.
func (b *breaker) outrun(started time.Time) bool { return started.Before(b.until) }

// fail closes b for delay's answer to its failures in a row. Reads that ran
// together and failed together are one failure, and the longest wait holds.
func (b *breaker) fail(started, now time.Time, delay func(failures int) time.Duration) {
	if !b.outrun(started) {
		b.failures++
	}
	if until := now.Add(delay(b.failures)); until.After(b.until) {
		b.until = until
	}
}

func (b *breaker) answer(started time.Time) {
	if !b.outrun(started) {
		b.failures = 0
	}
}

// throttleDelay is the least wait after the nth 429 in a row: 1 s doubling to
// 8 s, then registry.RetryDelay's 30 s to 5 minutes. A limit counted by the
// second (ECR Public's) is over by the first ask, and one that lasts hours
// (Docker Hub's) is asked four times more than RetryDelay alone would.
func throttleDelay(refusals int) time.Duration {
	if refusals <= registryQuickRetries {
		return time.Second << max(refusals-1, 0)
	}
	return registry.RetryDelay(refusals - registryQuickRetries)
}

// spread is wait and up to as much again, five seconds at most, so that the Apps
// that wait together do not all come back at once.
func spread(wait time.Duration) time.Duration {
	return wait + rand.N(min(wait, registryBusyRetry)+1)
}

func newRegistryReadGate() *registryReadGate {
	return &registryReadGate{
		now:         time.Now,
		after:       func(wait time.Duration, f func()) { time.AfterFunc(wait, f) },
		wake:        func(client.ObjectKey) {},
		hosts:       map[string]*registryHost{},
		quotas:      map[registryQuotaKey]*registryQuota{},
		workspaces:  map[string]*workspaceReads{},
		appFailures: map[string]appReadFailures{},
	}
}

// registryPass is a read the gate admitted. Its caller runs the read through
// run, off the worker unless onWorker.
type registryPass struct {
	gate     *registryReadGate
	read     registryRead
	started  time.Time
	onWorker bool
}

// enter admits read, or returns the *registryBusyError that says how long to
// wait.
func (g *registryReadGate) enter(read registryRead) (*registryPass, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	now := g.now()
	g.forget(now)
	busy := &registryBusyError{host: read.host}
	if h := g.hosts[read.host]; h != nil {
		busy.atProxy = h.atProxy
	}
	onWorker, ok := g.place(read)
	if closed := g.closedFor(read, now); closed > 0 || !ok {
		g.line(read)
		busy.retryAfter = cmp.Or(closed, registryBusyRetry)
		return nil, busy
	}
	g.waiting = slices.DeleteFunc(g.waiting, func(other registryRead) bool { return other.app == read.app })
	return g.take(read, onWorker, now), nil
}

// closedFor is how long the host or the rate limit of read stays closed.
func (g *registryReadGate) closedFor(read registryRead, now time.Time) time.Duration {
	h := cmp.Or(g.hosts[read.host], &registryHost{})
	q := cmp.Or(g.quotas[read.quota()], &registryQuota{})
	return max(h.closed.until.Sub(now), q.closed.until.Sub(now), q.next.Sub(now), 0)
}

// place reports whether read may start, and whether it may hold a worker.
func (g *registryReadGate) place(read registryRead) (onWorker, ok bool) {
	h := cmp.Or(g.hosts[read.host], &registryHost{})
	q := cmp.Or(g.quotas[read.quota()], &registryQuota{})
	w := cmp.Or(g.workspaces[read.workspace], &workspaceReads{})
	onWorker = !read.background && !h.onWorker && !w.onWorker
	return onWorker, h.running < maxRegistryReadsPerHost && w.running < maxRegistryReadsPerWorkspace &&
		(h.answered || h.running == 0 && w.running == 0) &&
		(q.closed.until.IsZero() || q.running == q.streaming) &&
		(onWorker || read.background || g.offWorker < maxRegistryReadsOffWorker)
}

// take gives read its place.
func (g *registryReadGate) take(read registryRead, onWorker bool, now time.Time) *registryPass {
	h, q, w := g.hosts[read.host], g.quotas[read.quota()], g.workspaces[read.workspace]
	if h == nil {
		h = &registryHost{}
		g.hosts[read.host] = h
	}
	if q == nil {
		q = &registryQuota{}
		g.quotas[read.quota()] = q
	}
	if w == nil {
		w = &workspaceReads{}
		g.workspaces[read.workspace] = w
	}
	h.running++
	q.running++
	w.running++
	switch {
	case onWorker:
		h.onWorker, w.onWorker = true, true
	case read.background:
		q.streaming++
	default:
		g.offWorker++
	}
	return &registryPass{gate: g, read: read, started: now, onWorker: onWorker}
}

// giveBack frees p's place, and forgets what it leaves without a record.
func (g *registryReadGate) giveBack(p *registryPass) {
	h, q, w := g.hosts[p.read.host], g.quotas[p.read.quota()], g.workspaces[p.read.workspace]
	h.running--
	q.running--
	w.running--
	switch {
	case p.onWorker:
		h.onWorker, w.onWorker = false, false
	case p.read.background:
		q.streaming--
	default:
		g.offWorker--
	}
	if h.running == 0 && !h.answered && h.closed.until.IsZero() {
		delete(g.hosts, p.read.host)
	}
	if q.running == 0 && q.closed.until.IsZero() {
		delete(g.quotas, p.read.quota())
	}
	if w.running == 0 {
		delete(g.workspaces, p.read.workspace)
	}
}

// run makes the admitted read and reports its end to the gate. A read that got
// no answer (a transient status or a failed request) counts against its host,
// and a 429 against its rate limit. One that bex stopped, that needs a decoder
// or that panicked did not reach its end, and says nothing.
func (p *registryPass) run(ctx context.Context, ask func() error) error {
	verdict := context.Canceled
	defer func() { p.leave(verdict) }()
	err := ask()
	if ctx.Err() == nil && !errors.Is(err, registry.ErrNeedsLayerDecoder) {
		verdict = nil
		if transient, ok := errors.AsType[*registry.TransientError](err); ok {
			verdict = transient
		}
	}
	return err
}

// leave ends the read: failure is the error of one that got no answer,
// context.Canceled for one without a verdict, nil for any other.
func (p *registryPass) leave(failure error) {
	g := p.gate
	g.mu.Lock()
	now := g.now()
	h, q := g.hosts[p.read.host], g.quotas[p.read.quota()]
	h.lastRead = now
	transient, _ := errors.AsType[*registry.TransientError](failure)
	switch {
	case errors.Is(failure, context.Canceled):
	case failure == nil:
		if !h.closed.outrun(p.started) {
			h.answered, h.atProxy = true, false
		}
		h.closed.answer(p.started)
		q.closed.answer(p.started)
		if !q.closed.until.IsZero() {
			q.next = now.Add(registryThrottledSpacing)
		}
	case transient != nil && transient.Status == http.StatusTooManyRequests && now.Sub(p.started) < registryPromptAnswer:
		h.atProxy = false
		q.closed.fail(p.started, now, func(refusals int) time.Duration {
			return min(max(transient.RetryAfter, throttleDelay(refusals)), registry.RetryMost)
		})
	default:
		h.answered, h.atProxy = false, netutil.ProxyFailed(failure)
		h.closed.fail(p.started, now, registry.RetryDelay)
	}
	reopens := g.closedFor(p.read, now)
	g.giveBack(p)
	g.mu.Unlock()
	g.wakeNext()
	if reopens > 0 {
		g.after(reopens, g.wakeNext)
	}
}

// wakeNext wakes the Apps in line whose reads may start now. Each counts against
// those behind it in the line; the place itself goes to whoever enters first.
func (g *registryReadGate) wakeNext() {
	g.mu.Lock()
	now := g.now()
	var next []*registryPass
	var waiting []registryRead
	for _, read := range g.waiting {
		if onWorker, ok := g.place(read); ok && g.closedFor(read, now) == 0 {
			next = append(next, g.take(read, onWorker, now))
		} else {
			waiting = append(waiting, read)
		}
	}
	g.waiting = waiting
	for _, p := range next {
		g.giveBack(p)
	}
	g.mu.Unlock()
	for _, p := range next {
		g.wake(p.read.app)
	}
}

// line puts read in the line, or keeps the turn its App has. Workspaces take
// turns: a read goes ahead of those that have more of their own workspace's
// before them.
func (g *registryReadGate) line(read registryRead) {
	if read.app == (client.ObjectKey{}) {
		return
	}
	own, ahead := 0, map[string]int{}
	for i, other := range g.waiting {
		if other.app == read.app {
			g.waiting[i] = read
			return
		}
		if other.workspace == read.workspace {
			own++
		}
	}
	at := slices.IndexFunc(g.waiting, func(other registryRead) bool {
		ahead[other.workspace]++
		return ahead[other.workspace] > own+1
	})
	if at < 0 {
		at = len(g.waiting)
	}
	g.waiting = slices.Insert(g.waiting, at, read)
}

// forget drops the hosts and rate limits that have been quiet for longer than
// the gate's memory, so that tenant-chosen host names cannot grow it without
// bound.
func (g *registryReadGate) forget(now time.Time) {
	quiet := func(since time.Time) bool { return now.After(since.Add(registryHostMemory)) }
	for host, h := range g.hosts {
		if h.running == 0 && quiet(h.lastRead) && quiet(h.closed.until) {
			delete(g.hosts, host)
		}
	}
	for key, q := range g.quotas {
		if q.running == 0 && quiet(q.closed.until) {
			delete(g.quotas, key)
		}
	}
}

// appReadFailures counts an App's failed reads in a row: those that got no
// answer, and the 429s.
type appReadFailures struct{ unanswered, throttled int }

// appFailed counts one more consecutive read of the App's that got no answer and
// returns the count.
func (g *registryReadGate) appFailed(app string) int {
	g.mu.Lock()
	defer g.mu.Unlock()
	failures := g.appFailures[app]
	failures.unanswered++
	g.appFailures[app] = failures
	return failures.unanswered
}

// appThrottled is appFailed for a read answered 429.
func (g *registryReadGate) appThrottled(app string) int {
	g.mu.Lock()
	defer g.mu.Unlock()
	failures := g.appFailures[app]
	failures.throttled++
	g.appFailures[app] = failures
	return failures.throttled
}

// appSucceeded forgets the App's failures: its read answered, or the App is gone.
func (g *registryReadGate) appSucceeded(app string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	delete(g.appFailures, app)
}

// registryBusyError is the answer to a read the gate did not admit, or that runs
// off the worker. It is not a failure of the registry or of the App's read, so it
// is retried soon and does not count toward the App's backoff.
type registryBusyError struct {
	host       string
	retryAfter time.Duration
	atProxy    bool // registryHost.atProxy
}

func (e *registryBusyError) Error() string {
	return fmt.Sprintf("image registry %s is being read already or is backing off; retrying", e.host)
}

func (e *registryBusyError) busyRequeue() time.Duration { return spread(e.retryAfter) }

func (r *AppReconciler) registryReads() *registryReadGate {
	r.registryReadsOnce.Do(func() {
		r.registryReadGate = newRegistryReadGate()
		r.registryReadGate.wake = func(app client.ObjectKey) { r.wakeApp(app) }
	})
	return r.registryReadGate
}

// externalRegistryHTTPClient returns the client for external OCI registry reads
// (falling back to HTTPClient when no separate proxy client is configured).
// Internal Zot reads always use HTTPClient directly.
func (r *AppReconciler) externalRegistryHTTPClient() *http.Client {
	if r.ExternalRegistryHTTPClient != nil {
		return r.ExternalRegistryHTTPClient
	}
	return r.HTTPClient
}

// readExternalImageConfig reads the config of app's image from its tenant-named
// registry, through the read gate. A read that may not hold the worker runs off
// it: this pass gets a *registryBusyError, and the one that the read's end wakes
// finds the answer here.
func (r *AppReconciler) readExternalImageConfig(ctx context.Context, app *appv1alpha1.App, image, host, repo, reference, authorization string) (registry.ImageConfig, error) {
	running := &registryBusyError{host: host, retryAfter: registryBusyRetry}
	if read := imageReadOf[registry.ImageConfig](&r.imageConfigReads, app, image); read != nil {
		if read.running() {
			return registry.ImageConfig{}, running
		}
		dropImageRead[registry.ImageConfig](&r.imageConfigReads, client.ObjectKeyFromObject(app))
		return read.answer, read.err
	}
	pass, err := r.registryReads().enter(registryRead{
		host: host, workspace: app.Namespace, credentialed: authorization != "", app: client.ObjectKeyFromObject(app),
	})
	if err != nil {
		return registry.ImageConfig{}, err
	}
	ask := func(ctx context.Context) (config registry.ImageConfig, err error) {
		err = pass.run(ctx, func() (err error) {
			config, err = registry.ReadImageConfig(ctx, r.externalRegistryHTTPClient(), host, repo, reference, authorization)
			return err
		})
		return config, err
	}
	if pass.onWorker {
		return ask(ctx)
	}
	startImageRead(ctx, r, &r.imageConfigReads, app, image, ask)
	return registry.ImageConfig{}, running
}

// readExternalImageUser resolves a tenant-named registry image's runtime
// UID/GID through the same read gate, off the worker (imageUserRead).
func (r *AppReconciler) readExternalImageUser(ctx context.Context, app client.ObjectKey, host, repo, reference, authorization string, decoder *registry.LayerDecoder) (registry.ImageUser, error) {
	var user registry.ImageUser
	read := registryRead{host: host, workspace: app.Namespace, credentialed: authorization != "", background: true, app: app}
	err := gatedRegistryRead(ctx, r.registryReads(), read, func() (err error) {
		user, err = registry.ReadImageUser(ctx, r.externalRegistryHTTPClient(), host, repo, reference, authorization, decoder)
		return err
	})
	return user, err
}

// gatedRegistryRead makes read with ask once gate admits it, or returns a
// *registryBusyError.
func gatedRegistryRead(ctx context.Context, gate *registryReadGate, read registryRead, ask func() error) error {
	pass, err := gate.enter(read)
	if err != nil {
		return err
	}
	return pass.run(ctx, ask)
}
