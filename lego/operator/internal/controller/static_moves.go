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
	"maps"
	"path"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
	ctrlmetrics "sigs.k8s.io/controller-runtime/pkg/metrics"

	"github.com/bex-co/bex/lego/operator/internal/execution"
	"github.com/bex-co/bex/lego/operator/internal/publish"
	"github.com/bex-co/bex/lego/operator/internal/staticpublish"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

const (
	// staticMovePoll is how often StaticMoves looks for sites with something to
	// move or erase. A rollback that waits for one is not left to it (Kick).
	staticMovePoll = time.Minute
	// staticMoveWait is how long what was moved stays where it was, too. The
	// static server reads the App's new prefix within a second of the change
	// (internal/appwatch), so what the wait covers is a response it had begun,
	// and a Job an operator without workspace keys started: the longest, an
	// image pass, ends within publish.ImagesTimeout.
	staticMoveWait = time.Hour
	// staticMoveTimeout bounds one look at one site. What it copied or erased
	// stays done, and the next look goes on.
	staticMoveTimeout = 30 * time.Minute
	// staticEraseTimeout is how long one pass of an App's finalizer may erase
	// what was never moved, on a worker other Apps wait for. The next one goes
	// on.
	staticEraseTimeout = 2 * time.Second
)

// staticRoots is what StaticMoves asks of the store (staticpublish.Roots).
type staticRoots interface {
	CopyRevision(ctx context.Context, from, to string) error
	Erase(ctx context.Context, prefix string) error
}

// StaticMoves moves what static sites published before workspaces had publishing
// keys of their own under their workspace's own root
// (docs/ADR029-static-sites.md § Workspace publishing keys). For one site after
// another it copies each publication a rollback can still choose, and the one
// that serves, points its record and the App's status at the copy, and erases
// the shared roots' part staticMoveWait after the last. Each step is safe to
// repeat, and a visitor and a rollback find a whole revision between any two.
//
// The operator makes the requests itself, with the shared key, so that no Job
// holds it. The App reconciler never waits for a move: a rollback to a
// publication that has not been moved kicks it and looks again, and a deletion
// stops it and erases what is left (Purge).
type StaticMoves struct {
	// Apps lists Apps: the manager's cached client.
	Apps client.Reader
	// Client reads and writes one App, its records and the key afresh.
	Client client.Client
	// Store is the store with the shared key's Secret, in Namespace.
	Store     publish.Store
	Namespace string

	// open replaces the store in tests; nil is staticpublish.OpenRoots.
	open func(key *corev1.Secret) staticRoots

	mu sync.Mutex
	// kicked are the Apps whose move someone waits for, and wake says that there
	// is one.
	kicked map[types.UID]client.ObjectKey
	wake   chan struct{}
	// working is how to stop the move of an App that runs, and stopped are the
	// Apps whose deletion has begun: none starts for them any more.
	working map[types.UID]context.CancelFunc
	stopped map[types.UID]bool
	// roots is the store opened with the key rootsKey, so that its connections
	// are used again.
	roots    staticRoots
	rootsKey string

	// left is how many sites still have something to move or to erase.
	left atomic.Int64
}

func (m *StaticMoves) NeedLeaderElection() bool { return true }

// Kick asks for app's move now, beside any other's that runs, and first of all
// for the publication a release of it restores.
func (m *StaticMoves) Kick(app *appv1alpha1.App) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.kicked == nil {
		m.kicked = map[types.UID]client.ObjectKey{}
	}
	m.kicked[app.UID] = client.ObjectKeyFromObject(app)
	select {
	case m.wakeQueue() <- struct{}{}:
	default: // awake already
	}
}

// wakeQueue is wake, made on first use, with mu held.
func (m *StaticMoves) wakeQueue() chan struct{} {
	if m.wake == nil {
		m.wake = make(chan struct{}, 1)
	}
	return m.wake
}

// takeKicked returns the kicked Apps and forgets them.
func (m *StaticMoves) takeKicked() map[types.UID]client.ObjectKey {
	m.mu.Lock()
	defer m.mu.Unlock()
	kicked := m.kicked
	m.kicked = nil
	return kicked
}

func (m *StaticMoves) Start(ctx context.Context) error {
	m.mu.Lock()
	wake := m.wakeQueue()
	m.mu.Unlock()
	var kicks sync.WaitGroup
	defer kicks.Wait()
	kicks.Go(func() {
		for {
			select {
			case <-ctx.Done():
				return
			case <-wake:
				for uid, key := range m.takeKicked() {
					m.look(ctx, key, uid)
				}
			}
		}
	})
	ticker := time.NewTicker(staticMovePoll)
	defer ticker.Stop()
	for {
		m.pass(ctx, time.Now())
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
}

// pass looks at every site that may have files under a shared root.
func (m *StaticMoves) pass(ctx context.Context, now time.Time) {
	var apps appv1alpha1.AppList
	if err := m.Apps.List(ctx, &apps, client.UnsafeDisableDeepCopy); err != nil { // read alone
		logf.Log.WithName("static-moves").Error(err, "listing static sites to move")
		return
	}
	left, due := 0, map[types.UID]client.ObjectKey{}
	for i := range apps.Items {
		app := &apps.Items[i]
		if !staticMoveLeft(app) {
			continue
		}
		left++
		// A moved site has nothing to do until its wait is over.
		if layout := staticLayoutOf(app); layout.state != staticLayoutMoved || now.Sub(layout.since) >= staticMoveWait {
			due[app.UID] = client.ObjectKeyFromObject(app)
		}
	}
	m.left.Store(int64(left))
	for uid, key := range due {
		if ctx.Err() != nil {
			return
		}
		m.look(ctx, key, uid)
	}
}

// staticMoveLeft reports whether app is a static site that may have files under
// a shared root. One that was never published, and one being deleted, whose
// purge erases them, have none to move.
func staticMoveLeft(app *appv1alpha1.App) bool {
	return app.Spec.Type == appv1alpha1.TypeStaticSite && app.DeletionTimestamp.IsZero() &&
		canonicalWorkspace.MatchString(app.Labels[labelWorkspace]) &&
		staticPublishRecorded(app) && staticLayoutOf(app).state != staticLayoutOwn
}

// look is move, unless one runs for the App or its deletion has begun, and logs
// what it returns.
func (m *StaticMoves) look(ctx context.Context, key client.ObjectKey, uid types.UID) {
	ctx, cancel := context.WithTimeout(ctx, staticMoveTimeout)
	defer cancel()
	if !m.begin(uid, cancel) {
		return
	}
	defer m.end(uid)
	log := logf.Log.WithName("static-moves").WithValues("namespace", key.Namespace, "name", key.Name)
	if err := m.move(logf.IntoContext(ctx, log), key, uid, time.Now); err != nil && !errors.Is(ctx.Err(), context.Canceled) {
		log.Error(err, "moving a static site's files under its workspace's own root; the next look goes on")
	}
}

func (m *StaticMoves) begin(uid types.UID, cancel context.CancelFunc) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, runs := m.working[uid]; runs || m.stopped[uid] {
		return false
	}
	if m.working == nil {
		m.working = map[types.UID]context.CancelFunc{}
	}
	m.working[uid] = cancel
	return true
}

func (m *StaticMoves) end(uid types.UID) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.working, uid)
}

// stop ends the move of an App whose deletion has begun and lets none start
// again. It reports whether none runs, so nothing is stored any more.
func (m *StaticMoves) stop(uid types.UID) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.stopped == nil {
		m.stopped = map[types.UID]bool{}
	}
	m.stopped[uid] = true
	cancel, runs := m.working[uid]
	if runs {
		cancel()
	}
	return !runs
}

// Forget drops what Purge remembers of an App that is gone.
func (m *StaticMoves) Forget(uid types.UID) {
	if m == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.stopped, uid)
}

// Purge erases what an App whose deletion has begun still has under the shared
// roots, and reports whether nothing is left there. It ends the App's move first,
// and runs within one pass of the finalizer, so it stops after staticEraseTimeout.
func (m *StaticMoves) Purge(ctx context.Context, app *appv1alpha1.App) (bool, error) {
	if !m.stop(app.UID) {
		return false, nil
	}
	shared, err := m.sharedPublications(ctx, app)
	if err != nil {
		return false, err
	}
	store, err := m.openStore(ctx)
	if err != nil {
		return false, err
	}
	ctx, cancel := context.WithTimeout(ctx, staticEraseTimeout)
	defer cancel()
	if err := eraseSharedRoots(ctx, store, app, staticLayoutOf(app).withBare(app, shared)); err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			err = nil // the next pass goes on
		}
		return false, err
	}
	return true, nil
}

func eraseSharedRoots(ctx context.Context, store staticRoots, app *appv1alpha1.App, layout staticLayout) error {
	for _, root := range layout.sharedRoots(app) {
		if err := store.Erase(ctx, root); err != nil {
			return fmt.Errorf("erase %s: %w", root, err)
		}
	}
	return nil
}

func (m *StaticMoves) openStore(ctx context.Context) (staticRoots, error) {
	key, err := awsCredentialSecret(ctx, m.Client, m.Namespace, m.Store.Secret)
	if err != nil {
		return nil, fmt.Errorf("shared static publish %w", err)
	}
	if m.open != nil {
		return m.open(key), nil
	}
	access, secret := string(key.Data[backupAccessKey]), string(key.Data[backupSecretKey])
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.roots == nil || m.rootsKey != access+"/"+secret {
		m.roots, m.rootsKey = staticpublish.OpenRoots(m.Store.Endpoint, m.Store.Bucket, m.Store.Region, access, secret), access+"/"+secret
	}
	return m.roots, nil
}

// sharedPublication is a publication of an App that something still names under
// a shared root.
type sharedPublication struct {
	// from is its prefix there, and revision the last segment of it.
	from, revision string
	// record is the publication's record if that names from, and served whether
	// the App's status does.
	record *corev1.Secret
	served bool
	// copied is whether the record names the copy already.
	copied bool
}

// move does what is left to do for the App key names. It reads the App and its
// records again before each publication, so what a visitor or a release needs
// first goes first, however long the one before it took.
func (m *StaticMoves) move(ctx context.Context, key client.ObjectKey, uid types.UID, now func() time.Time) error {
	for {
		app := &appv1alpha1.App{}
		if err := m.Client.Get(ctx, key, app); err != nil {
			return client.IgnoreNotFound(err)
		}
		if app.UID != uid || !staticMoveLeft(app) {
			return nil
		}
		shared, err := m.sharedPublications(ctx, app)
		if err != nil {
			return err
		}
		if len(shared) == 0 {
			return m.finish(ctx, app, now())
		}
		layout := staticLayoutOf(app).withBare(app, shared)
		layout.state = staticLayoutBoth
		ready, err := m.withoutImagePasses(ctx, app, shared)
		if err != nil || len(ready) == 0 {
			return err
		}
		// Before the first copy: from now on a purge has to look under both roots.
		if err := setStaticLayout(ctx, m.Client, app, layout); err != nil {
			return fmt.Errorf("record where the site's files are: %w", err)
		}
		p, to := ready[0], appIdentity(app).OwnStatic().StaticPrefix(ready[0].revision)
		if !p.copied {
			store, err := m.openStore(ctx)
			if err != nil {
				return err
			}
			if err := store.CopyRevision(ctx, p.from, to); err != nil {
				return err
			}
		}
		if err := m.pointAt(ctx, app, p, to); err != nil {
			return err
		}
	}
}

// finish is the end of a move, once nothing names a shared root: it notes the
// time, and staticMoveWait later erases what is still there.
func (m *StaticMoves) finish(ctx context.Context, app *appv1alpha1.App, now time.Time) error {
	layout := staticLayoutOf(app)
	switch {
	case layout.state != staticLayoutMoved:
		layout.state, layout.since = staticLayoutMoved, now
		logf.FromContext(ctx).Info("a static site's files are under its workspace's own root")
	case now.Sub(layout.since) < staticMoveWait:
		return nil
	default:
		store, err := m.openStore(ctx)
		if err != nil {
			return err
		}
		if err := eraseSharedRoots(ctx, store, app, layout); err != nil {
			return err
		}
		layout = staticLayout{state: staticLayoutOwn}
	}
	if err := setStaticLayout(ctx, m.Client, app, layout); err != nil {
		return fmt.Errorf("record where the site's files are: %w", err)
	}
	return nil
}

// sharedPublications are app's publications that a record of a rollback's
// target, or the App's status, still names under a shared root, in the order
// they are moved: the one a release under way restores, the one that serves,
// then the newest first.
func (m *StaticMoves) sharedPublications(ctx context.Context, app *appv1alpha1.App) ([]sharedPublication, error) {
	id := appIdentity(app)
	records, err := staticPublicationRecords(ctx, m.Client, app)
	if err != nil {
		return nil, err
	}
	named, copied := map[string]sharedPublication{}, map[string]bool{}
	for i := range records {
		prefix := string(records[i].Data[appv1alpha1.StaticPublicationPrefixKey])
		revision := path.Base(prefix)
		switch {
		case !id.OwnsStatic(prefix):
		case id.InOwnStatic(prefix):
			copied[revision] = true
		default:
			named[revision] = sharedPublication{from: prefix, revision: revision, record: &records[i]}
		}
	}
	if served := servedStaticPrefix(app); served != "" && !id.InOwnStatic(served) {
		if !id.OwnsStatic(served) {
			return nil, fmt.Errorf("the site is served from %q, which is no root of its own", served)
		}
		p := named[path.Base(served)]
		p.from, p.revision, p.served, p.copied = served, path.Base(served), true, copied[path.Base(served)]
		named[p.revision] = p
	}
	restored := ""
	if ref := staticRestoreSelection(app); ref != nil {
		restored = path.Base(ref.StaticPrefix)
	}
	shared := slices.Collect(maps.Values(named))
	generationOf := func(p sharedPublication) int64 { n, _ := appv1alpha1.StaticPrefixGeneration(p.from); return n }
	slices.SortFunc(shared, func(a, b sharedPublication) int {
		return cmp.Or(
			trueFirst(a.revision == restored, b.revision == restored),
			trueFirst(a.served, b.served),
			cmp.Compare(generationOf(b), generationOf(a)),
		)
	})
	return shared, nil
}

func trueFirst(a, b bool) int {
	switch {
	case a == b:
		return 0
	case a:
		return -1
	}
	return 1
}

// pointAt makes what names p name its copy at to instead: the record first, so
// that a rollback and this site's next look know of the copy.
func (m *StaticMoves) pointAt(ctx context.Context, app *appv1alpha1.App, p sharedPublication, to string) error {
	if p.record != nil {
		p.record.Data[appv1alpha1.StaticPublicationPrefixKey] = []byte(to)
		if _, sized := p.record.Annotations[snapshotBytesAnnotation]; sized {
			stampSnapshotSize(p.record)
		}
		if err := m.Client.Update(ctx, p.record); client.IgnoreNotFound(err) != nil { // the collector may have deleted it
			return fmt.Errorf("point a publication's record at its copy: %w", err)
		}
	}
	if !p.served {
		return nil
	}
	// The copy took a while: the App may serve a newer revision by now.
	if err := m.Client.Get(ctx, client.ObjectKeyFromObject(app), app); err != nil {
		return client.IgnoreNotFound(err)
	}
	if servedStaticPrefix(app) != p.from {
		return nil
	}
	if err := patchAppStatus(ctx, m.Client, app, func(s *appv1alpha1.AppStatus) { s.StaticPrefix = to }); err != nil {
		return fmt.Errorf("point the site at its copy: %w", err)
	}
	return nil
}

// withoutImagePasses is shared without the publications beside which an image
// pass that an operator without workspace keys started still stores forms, which
// a copy made now would lack. One that a release restores stays: that waits.
func (m *StaticMoves) withoutImagePasses(ctx context.Context, app *appv1alpha1.App, shared []sharedPublication) ([]sharedPublication, error) {
	var jobs batchv1.JobList
	if err := m.Client.List(ctx, &jobs, client.InNamespace(m.Namespace),
		client.MatchingLabels{execution.LabelComponent: publish.ImagesComponent, execution.LabelAppUID: string(app.UID)}); err != nil {
		return nil, fmt.Errorf("list image passes: %w", err)
	}
	ref := staticRestoreSelection(app)
	return slices.DeleteFunc(shared, func(p sharedPublication) bool {
		return (ref == nil || path.Base(ref.StaticPrefix) != p.revision) && slices.ContainsFunc(jobs.Items, func(job batchv1.Job) bool {
			return !execution.JobFinished(&job) && publish.StoresUnder(&job) == p.from
		})
	}), nil
}

// RegisterStaticMovesMetrics wires bex_static_sites_to_move into the controller
// metrics registry.
func RegisterStaticMovesMetrics(m *StaticMoves) {
	ctrlmetrics.Registry.MustRegister(prometheus.NewGaugeFunc(prometheus.GaugeOpts{
		Name: "bex_static_sites_to_move",
		Help: "How many static sites may still have files under a root of the store from before workspace publishing keys, the last hour's moved ones included. 0 on a replica that is not the leader. Exported only where static sites are published with workspace keys (BEX_STATIC_PUBLISH_KEYS=workspace).",
	}, func() float64 { return float64(m.left.Load()) }))
}
