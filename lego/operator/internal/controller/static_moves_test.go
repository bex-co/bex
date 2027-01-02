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
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/bex-co/bex/lego/operator/internal/identity"
	"github.com/bex-co/bex/lego/operator/internal/publish"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

const moveWorkspace = cacheKeyWorkspace

var errMoveStopped = errors.New("stopped")

// memStore is the static-site store in memory, one object at a time, as
// staticpublish.Roots goes through it (its own tests hold that to the store's
// requests). before, when set, runs ahead of each object and stops the call
// with its error.
type memStore struct {
	objects map[string]string
	before  func() error
	// copied are the prefixes copied from, in order.
	copied []string
}

func (s *memStore) CopyRevision(_ context.Context, from, to string) error {
	s.copied = append(s.copied, from)
	for _, tree := range [][2]string{{from, to}, {identity.StaticVariantPrefix(from), identity.StaticVariantPrefix(to)}} {
		for _, key := range s.under(tree[0]) {
			if err := s.step(); err != nil {
				return err
			}
			s.objects[tree[1]+strings.TrimPrefix(key, tree[0])] = s.objects[key]
		}
	}
	return nil
}

func (s *memStore) Erase(_ context.Context, prefix string) error {
	for _, key := range s.under(prefix) {
		if err := s.step(); err != nil {
			return err
		}
		delete(s.objects, key)
	}
	return nil
}

func (s *memStore) step() error {
	if s.before == nil {
		return nil
	}
	return s.before()
}

func (s *memStore) under(prefix string) []string {
	var keys []string
	for key := range s.objects {
		if strings.HasPrefix(key, prefix) {
			keys = append(keys, key)
		}
	}
	slices.Sort(keys)
	return keys
}

// publish stores a revision of two files and its manifest under prefix, each
// naming the revision.
func (s *memStore) publish(prefix string) {
	maps.Copy(s.objects, revisionFiles(prefix))
}

func revisionFiles(prefix string) map[string]string {
	revision := strings.Split(prefix, "/")[strings.Count(prefix, "/")-1]
	return map[string]string{
		prefix + "index.html": "home of " + revision, prefix + "a/b.js": "script of " + revision,
		identity.StaticManifestKey(prefix): "manifest of " + revision,
	}
}

func (s *memStore) whole(prefix string) bool {
	for name, body := range revisionFiles(prefix) {
		if s.objects[name] != body {
			return false
		}
	}
	return true
}

// publicationRecord is app's record of the publication of generation at prefix.
func publicationRecord(app *appv1alpha1.App, generation int64, prefix string) *corev1.Secret {
	return &corev1.Secret{ObjectMeta: metav1.ObjectMeta{
		Name: appv1alpha1.StaticPublicationRecordName(app.Name, generation), Namespace: app.Namespace,
		Labels:          map[string]string{appv1alpha1.ReleaseSnapshotOfLabel: staticPublicationsOf(app)},
		OwnerReferences: []metav1.OwnerReference{{APIVersion: appv1alpha1.SchemeGroupVersion.String(), Kind: "App", Name: app.Name, UID: app.UID, Controller: new(true)}},
	}, Data: map[string][]byte{appv1alpha1.StaticPublicationPrefixKey: []byte(prefix)}}
}

// moveHarness is a site published three times before workspace keys: rev-3
// before it had a workspace, rev-4, and rev-5, which serves. rev-2 is past its
// plan's count, so no record names it. Another workspace's old site shares its
// name.
type moveHarness struct {
	*testing.T
	cl    client.Client
	store *memStore
	moves *StaticMoves
	app   *appv1alpha1.App
	// write, when set, runs ahead of each write to the API server.
	write func() error
}

func newMoveHarness(t *testing.T, held ...client.Object) *moveHarness {
	t.Helper()
	h := &moveHarness{T: t, store: &memStore{objects: map[string]string{}}}
	h.app = &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{
		Name: "web", Namespace: moveWorkspace, UID: types.UID("uid-web"), Labels: map[string]string{labelWorkspace: moveWorkspace},
		Annotations: map[string]string{annotStaticPublishDispatched: "uid-web"},
	}}
	h.app.Spec.Type = appv1alpha1.TypeStaticSite
	h.app.Status.ActiveRevision, h.app.Status.StaticPrefix = "rev-5", moveWorkspace+"/web/rev-5/"
	for generation, prefix := range map[int64]string{3: "web/rev-3/", 4: moveWorkspace + "/web/rev-4/", 5: moveWorkspace + "/web/rev-5/"} {
		h.store.publish(prefix)
		held = append(held, publicationRecord(h.app, generation, prefix))
	}
	h.store.publish(moveWorkspace + "/web/rev-2/")
	h.store.publish("web/rev-9/")
	h.store.publish(moveWorkspace + "/web-2/rev-1/")
	write := func() error {
		if h.write == nil {
			return nil
		}
		return h.write()
	}
	h.cl = fake.NewClientBuilder().WithScheme(deletionScheme(t)).
		WithObjects(append(held, h.app, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cacheTestBuildNamespace, Name: "shared"},
			Data: map[string][]byte{backupAccessKey: []byte("a"), backupSecretKey: []byte("s")}})...).
		WithStatusSubresource(&appv1alpha1.App{}, &batchv1.Job{}).
		WithInterceptorFuncs(interceptor.Funcs{
			Update: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.UpdateOption) error {
				return errors.Join(write(), c.Update(ctx, obj, opts...))
			},
			Patch: func(ctx context.Context, c client.WithWatch, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
				if err := write(); err != nil {
					return err
				}
				return c.Patch(ctx, obj, patch, opts...)
			},
			SubResourcePatch: func(ctx context.Context, c client.Client, sub string, obj client.Object, patch client.Patch, opts ...client.SubResourcePatchOption) error {
				if err := write(); err != nil {
					return err
				}
				return c.SubResource(sub).Patch(ctx, obj, patch, opts...)
			},
		}).Build()
	h.moves = &StaticMoves{Apps: h.cl, Client: h.cl, Namespace: cacheTestBuildNamespace,
		Store: publish.Store{Endpoint: "https://s3.example", Bucket: "bex-static", Secret: "shared"},
		open:  func(*corev1.Secret) staticRoots { return h.store }}
	return h
}

func (h *moveHarness) move(now time.Time) error {
	return h.moves.move(context.Background(), client.ObjectKeyFromObject(h.app), h.app.UID, func() time.Time { return now })
}

// stored is the App as it is now.
func (h *moveHarness) stored() *appv1alpha1.App {
	h.Helper()
	app := &appv1alpha1.App{}
	if err := h.cl.Get(context.Background(), client.ObjectKeyFromObject(h.app), app); err != nil {
		h.Fatal(err)
	}
	return app
}

// targets is the prefix each record names, by generation.
func (h *moveHarness) targets() map[int64]string {
	h.Helper()
	named := map[int64]string{}
	for generation := int64(1); generation <= 9; generation++ {
		var rec corev1.Secret
		key := client.ObjectKey{Namespace: h.app.Namespace, Name: appv1alpha1.StaticPublicationRecordName(h.app.Name, generation)}
		if err := h.cl.Get(context.Background(), key, &rec); client.IgnoreNotFound(err) != nil {
			h.Fatal(err)
		} else if err == nil {
			named[generation] = string(rec.Data[appv1alpha1.StaticPublicationPrefixKey])
		}
	}
	return named
}

// served is where the site is served from.
func (h *moveHarness) served() string {
	app := h.stored()
	return identity.ServedStaticPrefix(app.Status.StaticPrefix, app.Name, app.Status.ActiveRevision)
}

// A move that is stopped at any of its steps leaves the site and every rollback
// target a whole revision, and the next looks finish it: everything lies under
// the workspace's own root, and nothing of the site is left anywhere else.
func TestStaticMoveStoppedAtAnyStep(t *testing.T) {
	start := time.Date(2027, 1, 2, 0, 0, 0, 0, time.UTC)
	for stop := 1; ; stop++ {
		h := newMoveHarness(t)
		steps := 0
		step := func() error {
			if steps++; steps == stop {
				return errMoveStopped
			}
			return nil
		}
		h.store.before, h.write = step, step
		check := func(when string) {
			t.Helper()
			if served := h.served(); !h.store.whole(served) {
				t.Fatalf("stopped at step %d, %s: the site is served from %s, which is not whole", stop, when, served)
			}
			for generation, prefix := range h.targets() {
				if !h.store.whole(prefix) {
					t.Fatalf("stopped at step %d, %s: a rollback to %d copies %s, which is not whole", stop, when, generation, prefix)
				}
			}
		}
		now := start
		for look := range 8 {
			err := h.move(now)
			if err != nil && !errors.Is(err, errMoveStopped) {
				t.Fatal(err)
			}
			check(fmt.Sprintf("look %d", look))
			if now.Sub(start) < staticMoveWait && len(h.store.under(moveWorkspace+"/web/rev-5/")) != 2 {
				t.Fatalf("stopped at step %d: files went %s after the move began", stop, now.Sub(start))
			}
			now = now.Add(25 * time.Minute)
		}
		if layout := h.stored().Annotations[annotStaticLayout]; layout != string(staticLayoutOwn) {
			t.Fatalf("stopped at step %d: layout %q after every look", stop, layout)
		}
		own := "st-" + moveWorkspace + "/web/"
		if want := map[int64]string{3: own + "rev-3/", 4: own + "rev-4/", 5: own + "rev-5/"}; !maps.Equal(h.targets(), want) || h.served() != want[5] {
			t.Fatalf("stopped at step %d: records name %v and the site is served from %s", stop, h.targets(), h.served())
		}
		if left := slices.Concat(h.store.under(moveWorkspace+"/web/"), h.store.under("web/rev-3")); len(left) != 0 {
			t.Fatalf("stopped at step %d: left %q", stop, left)
		}
		if !h.store.whole("web/rev-9/") || !h.store.whole(moveWorkspace+"/web-2/rev-1/") {
			t.Fatalf("stopped at step %d: another site's files are gone", stop)
		}
		if steps < stop {
			if stop < 20 {
				t.Fatalf("a whole move took %d steps", steps)
			}
			return
		}
	}
}

// A revision published while the one that served is being copied stays the one
// that serves.
func TestStaticMoveYieldsToANewerRelease(t *testing.T) {
	h := newMoveHarness(t)
	published := "st-" + moveWorkspace + "/web/rev-6/"
	h.store.before = func() error {
		if app := h.stored(); app.Status.ActiveRevision == "rev-5" {
			h.store.publish(published)
			app.Status.ActiveRevision, app.Status.StaticPrefix = "rev-6", published
			if err := h.cl.Status().Update(context.Background(), app); err != nil {
				t.Fatal(err)
			}
		}
		return nil
	}
	for range 2 {
		_ = h.move(time.Now())
	}
	if got := h.served(); got != published {
		t.Errorf("served from %s, want the newer release at %s", got, published)
	}
	if got := h.targets()[5]; got != "st-"+moveWorkspace+"/web/rev-5/" {
		t.Errorf("the revision that served before is recorded at %s", got)
	}
}

// A stale status write that names the old root again is repaired without another
// copy, and nothing is erased while it does.
func TestStaticMoveRepairsAStatusThatNamesTheOldRoot(t *testing.T) {
	h := newMoveHarness(t)
	start := time.Now()
	if err := h.move(start); err != nil {
		t.Fatal(err)
	}
	app := h.stored()
	app.Status.StaticPrefix = moveWorkspace + "/web/rev-5/"
	if err := h.cl.Status().Update(context.Background(), app); err != nil {
		t.Fatal(err)
	}
	h.store.before = func() error { return errors.New("the copy is there already") }
	if err := h.move(start.Add(2 * staticMoveWait)); err != nil {
		t.Fatal(err)
	}
	if got := h.served(); got != "st-"+moveWorkspace+"/web/rev-5/" {
		t.Errorf("served from %s", got)
	}
	if !h.store.whole(moveWorkspace + "/web/rev-5/") {
		t.Error("the old root was erased in the look that found it served")
	}
}

// A site whose status names a prefix that is not its own is left alone.
func TestStaticMoveRefusesAPrefixOfAnotherSite(t *testing.T) {
	h := newMoveHarness(t)
	app := h.stored()
	app.Status.StaticPrefix = cacheKeyOther + "/web/rev-5/"
	if err := h.cl.Status().Update(context.Background(), app); err != nil {
		t.Fatal(err)
	}
	before := maps.Clone(h.store.objects)
	if err := h.move(time.Now()); err == nil || !strings.Contains(err.Error(), "no root of its own") {
		t.Errorf("move = %v", err)
	}
	if !maps.Equal(h.store.objects, before) {
		t.Error("the move changed the store")
	}
}

// An image pass that still stores beside a revision holds its copy back, and
// nothing else's. A rollback that waits for that revision does not wait for it.
func TestStaticMoveWaitsForAnImagePass(t *testing.T) {
	app := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "web"}}
	pass := publish.ImagesJob(publish.Options{AppID: app.Name, AppUID: "uid-web", Revision: "rev-5", Workspace: moveWorkspace,
		AppNamespace: moveWorkspace, Namespace: cacheTestBuildNamespace, HelperImage: "bex"}, 1, time.Now())
	h := newMoveHarness(t, pass)
	if err := h.move(time.Now()); err != nil {
		t.Fatal(err)
	}
	own := "st-" + moveWorkspace + "/web/"
	if h.served() != moveWorkspace+"/web/rev-5/" || h.targets()[4] != own+"rev-4/" || h.targets()[3] != own+"rev-3/" {
		t.Errorf("served from %s with records %v, want the revision the pass stores beside left, and the others moved", h.served(), h.targets())
	}
	if layout := staticLayoutOf(h.stored()); layout.state != staticLayoutBoth {
		t.Errorf("layout = %+v, want both while one is left", layout)
	}
	waiting := h.stored()
	waiting.Spec.ReleaseConfig = &appv1alpha1.ReleaseConfigReference{Generation: 6, StaticPrefix: moveWorkspace + "/web/rev-5/"}
	waiting.Status.ReleaseGeneration, waiting.Status.SelectedReleaseGeneration = 6, 6
	status := waiting.Status
	if err := h.cl.Update(context.Background(), waiting); err != nil {
		t.Fatal(err)
	}
	waiting.Status = status
	if err := h.cl.Status().Update(context.Background(), waiting); err != nil {
		t.Fatal(err)
	}
	if err := h.move(time.Now()); err != nil {
		t.Fatal(err)
	}
	if got := h.targets()[5]; got != own+"rev-5/" {
		t.Errorf("the revision a rollback waits for is recorded at %s", got)
	}
}

// stop ends the move that runs, and none starts for the App again until it is
// forgotten.
func TestStaticMoveStopsForADeletion(t *testing.T) {
	h := newMoveHarness(t)
	look := func() { h.moves.look(context.Background(), client.ObjectKeyFromObject(h.app), h.app.UID) }
	running, done := make(chan struct{}), make(chan struct{})
	h.moves.open = func(*corev1.Secret) staticRoots { return blockedStore{running} }
	go func() {
		defer close(done)
		look()
	}()
	<-running
	if h.moves.stop(h.app.UID) {
		t.Error("stop said nothing runs while a copy did")
	}
	<-done
	if !h.moves.stop(h.app.UID) {
		t.Error("the move goes on after stop")
	}
	h.moves.open = func(*corev1.Secret) staticRoots { return h.store }
	before := maps.Clone(h.store.objects)
	look()
	if !maps.Equal(h.store.objects, before) {
		t.Error("a move began after stop")
	}
	h.moves.Forget(h.app.UID)
	look()
	if maps.Equal(h.store.objects, before) {
		t.Error("no move began after Forget")
	}
}

// What someone waits for goes before the rest: a rollback's target before the
// other revisions, also when it is asked for while one of them is copied.
func TestStaticMoveTakesARollbacksTargetFirst(t *testing.T) {
	h := newMoveHarness(t)
	h.store.before = func() error {
		if len(h.store.copied) > 1 {
			return nil
		}
		app := h.stored()
		app.Spec.ReleaseConfig = &appv1alpha1.ReleaseConfigReference{Generation: 6, StaticPrefix: "web/rev-3/"}
		status := app.Status
		if err := h.cl.Update(context.Background(), app); err != nil {
			t.Fatal(err)
		}
		app.Status = status
		app.Status.ReleaseGeneration, app.Status.SelectedReleaseGeneration = 6, 6
		if err := h.cl.Status().Update(context.Background(), app); err != nil {
			t.Fatal(err)
		}
		return nil
	}
	if err := h.move(time.Now()); err != nil {
		t.Fatal(err)
	}
	if want := []string{moveWorkspace + "/web/rev-5/", "web/rev-3/", moveWorkspace + "/web/rev-4/"}; !slices.Equal(h.store.copied, want) {
		t.Errorf("copied %q, want %q", h.store.copied, want)
	}
}

// A kicked site does not wait until another's move, which may take long, is over.
func TestAKickedMoveWaitsForNoOther(t *testing.T) {
	h := newMoveHarness(t)
	ctx, cancel := context.WithCancel(context.Background())
	taken := func() bool {
		h.moves.mu.Lock()
		defer h.moves.mu.Unlock()
		return len(h.moves.kicked) == 0
	}
	kicked := make(chan bool, 1)
	h.store.before = func() error {
		if len(h.store.copied) > 1 || len(kicked) > 0 {
			return nil
		}
		h.moves.Kick(&appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "other", Namespace: moveWorkspace, UID: "uid-other"}})
		for deadline := time.Now().Add(10 * time.Second); !taken() && time.Now().Before(deadline); {
			time.Sleep(5 * time.Millisecond)
		}
		kicked <- taken()
		return nil
	}
	stopped := make(chan error, 1)
	go func() { stopped <- h.moves.Start(ctx) }()
	if !<-kicked {
		t.Error("the kick waited for the copy of another site")
	}
	cancel()
	if err := <-stopped; err != nil {
		t.Fatal(err)
	}
}

// The annotation is taken at its word only as far as the site bears it out: what
// an operator from before workspace keys published since lies under a shared
// root, and nothing that is no revision of this site's under the bare root is
// ever erased because the annotation names it.
func TestStaticLayoutIsCheckedAgainstTheSite(t *testing.T) {
	own, shared := "st-"+moveWorkspace+"/web/rev-5/", moveWorkspace+"/web/rev-5/"
	for _, tc := range []struct {
		annotation, served string
		state              staticLayoutState
		bare               []string
	}{
		{"", shared, staticLayoutShared, nil},
		{"own", own, staticLayoutOwn, nil},
		{"own", "", staticLayoutOwn, nil},
		{"own", shared, staticLayoutBoth, nil},
		{"both web/rev-3/", shared, staticLayoutBoth, []string{"web/rev-3/"}},
		{"moved 2027-01-02T00:00:00Z web/rev-3/", own, staticLayoutMoved, []string{"web/rev-3/"}},
		{"moved", own, staticLayoutBoth, nil},
		{"moved soon", own, staticLayoutBoth, nil},
		{"both " + cacheKeyOther + "/web/ st-" + cacheKeyOther + "/web/rev-1/ web/ / web/rev-3 api/rev-1/", own, staticLayoutBoth, nil},
		{"anything else", own, staticLayoutBoth, nil},
	} {
		app := newMoveHarness(t).app
		app.Annotations[annotStaticLayout], app.Status.StaticPrefix = tc.annotation, tc.served
		if tc.served == "" {
			app.Status.ActiveRevision = ""
		}
		if l := staticLayoutOf(app); l.state != tc.state || !slices.Equal(l.bare, tc.bare) {
			t.Errorf("%q served from %q reads %+v, want %q and %q", tc.annotation, tc.served, l, tc.state, tc.bare)
		}
	}
}

// A status write that lost a race to the move is made again with the prefix the
// move set, unless the pass has published since.
func TestAStatusRetryKeepsWhereTheSiteWasMoved(t *testing.T) {
	moved := appv1alpha1.AppStatus{ActiveRevision: "rev-5", StaticPrefix: "st-" + moveWorkspace + "/web/rev-5/"}
	pass := appv1alpha1.AppStatus{ActiveRevision: "rev-5", StaticPrefix: moveWorkspace + "/web/rev-5/"}
	if keepIndependentStatus(&moved, &pass); pass.StaticPrefix != moved.StaticPrefix {
		t.Errorf("the retry writes %s", pass.StaticPrefix)
	}
	newer := "st-" + moveWorkspace + "/web/rev-6/"
	published := appv1alpha1.AppStatus{ActiveRevision: "rev-6", StaticPrefix: newer}
	if keepIndependentStatus(&moved, &published); published.StaticPrefix != newer {
		t.Errorf("the retry writes %s over a newer revision", published.StaticPrefix)
	}
}

// blockedStore is a store whose copies last until they are canceled.
type blockedStore struct{ running chan struct{} }

func (s blockedStore) CopyRevision(ctx context.Context, _, _ string) error {
	close(s.running)
	<-ctx.Done()
	return ctx.Err()
}

func (blockedStore) Erase(context.Context, string) error { return nil }

// A pass counts the sites that have something left, and leaves alone the ones
// that have not: another type, one never published, one moved, one being
// deleted and one of no workspace.
func TestStaticMovesCountWhatIsLeft(t *testing.T) {
	site := func(name string, change func(*appv1alpha1.App)) client.Object {
		app := cacheKeyApp(name, moveWorkspace, "")
		app.Spec.Type = appv1alpha1.TypeStaticSite
		app.Annotations = map[string]string{annotStaticPublishDispatched: string(app.UID)}
		change(app)
		return app
	}
	h := newMoveHarness(t,
		site("unpublished", func(a *appv1alpha1.App) { a.Annotations = nil }),
		site("moved", func(a *appv1alpha1.App) { a.Annotations[annotStaticLayout] = string(staticLayoutOwn) }),
		site("service", func(a *appv1alpha1.App) { a.Spec.Type = appv1alpha1.TypeWebService }),
		site("unlabeled", func(a *appv1alpha1.App) { a.Labels = nil }),
		site("deleted", func(a *appv1alpha1.App) { a.Finalizers, a.DeletionTimestamp = []string{finalizer}, new(metav1.Now()) }),
	)
	h.moves.pass(context.Background(), time.Now())
	if got := h.moves.left.Load(); got != 1 {
		t.Errorf("%d sites left, want the one alone", got)
	}
	if layout := staticLayoutOf(h.stored()); layout.state != staticLayoutMoved {
		t.Errorf("layout = %+v after the pass, want moved", layout)
	}
}
