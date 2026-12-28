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
	"fmt"
	"reflect"
	"slices"
	"sync"
	"testing"
	"time"

	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/github"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// listingStore is recordingStore with the deploy history the Wait rule reads.
type listingStore struct {
	*recordingStore
	open []store.Deploy
}

func (s *listingStore) ListDeploys(context.Context, string, store.DeployFilter) ([]store.Deploy, error) {
	return s.open, nil
}

// w8/390: a git push behind a deploy the operator has not adopted yet waits
// at the row level (deploys.Service.DeferNewCommit, the rule every deploy
// trigger follows): the App, its rollback override and its history are left
// alone, so the deploy ahead runs. Behind nothing, the push writes through.
func TestAPushThatWaitsLeavesTheAppAlone(t *testing.T) {
	rec := &recordingStore{}
	svc, cl := newService(rec, manage(autoDeployApp("web", "https://github.com/acme/web"), "srv-web"))
	before := getApp(t, cl, "web")
	var waited []string
	waits := true
	svc.DeferNewCommit = func(_ context.Context, a *appv1alpha1.App, commit store.CommitInfo) (bool, error) {
		waited = append(waited, a.Name+"@"+commit.Hash)
		return waits, nil
	}
	if _, err := svc.redeployFetched(context.Background(), getApp(t, cl, "web"), store.CommitInfo{Hash: shaA}); err != nil {
		t.Fatal(err)
	}
	if got := getApp(t, cl, "web"); got.ResourceVersion != before.ResourceVersion || len(rec.deployCalls)+len(rec.imageCalls) != 0 {
		t.Fatalf("a waiting push wrote the App (buildCommit %q), %d deploy rows and %d image writes; want none", got.Spec.BuildCommit, len(rec.deployCalls), len(rec.imageCalls))
	}
	if len(waited) != 1 || waited[0] != "web@"+shaA {
		t.Fatalf("waiting deploys = %v, want web's push of %s", waited, shaA)
	}

	waits = false
	if _, err := svc.redeployFetched(context.Background(), getApp(t, cl, "web"), store.CommitInfo{Hash: shaA}); err != nil {
		t.Fatal(err)
	}
	if got := getApp(t, cl, "web"); got.Spec.BuildCommit != shaA || len(rec.deployCalls) != 1 || rec.deployCalls[0].Trigger != store.TriggerNewCommit {
		t.Fatalf("a push behind nothing: buildCommit %q, rows %+v; want it written through", got.Spec.BuildCommit, rec.deployCalls)
	}
}

// w8/390: a checksPass push whose checks passed behind a deploy the operator
// has not adopted stays pending, and the recovery poll dispatches it once
// that deploy is adopted, to pend behind it.
func TestACheckedPushBehindAnUnadoptedDeployStaysPending(t *testing.T) {
	ls := &listingStore{recordingStore: &recordingStore{}, open: []store.Deploy{{ID: "dep-ahead", Status: store.DeployCreated, Generation: 2}}}
	a := checksApp("api", checksRepo, shaA)
	a.Generation = 2
	a.Labels = map[string]string{core.LabelAppID: "srv-check", store.LabelManagedBy: store.ManagedByValue}
	a.Status.ReleaseGeneration = 1
	svc, cl := newService(ls, a)
	svc.Checks = &fakeChecks{permitted: true, runs: []github.CheckRun{run("completed", "success")}}
	w := &CheckedDeployWorker{Svc: svc}
	if err := w.tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := getApp(t, cl, "api"); got.Spec.BuildCommit != "" || got.Annotations[annotChecksPendingCommit] != shaA || len(ls.deployCalls) != 0 {
		t.Fatalf("checked push behind a deploy not adopted yet: buildCommit %q, pending %q, rows %d; want it still pending",
			got.Spec.BuildCommit, got.Annotations[annotChecksPendingCommit], len(ls.deployCalls))
	}

	adopted := getApp(t, cl, "api")
	adopted.Status.ReleaseGeneration = 2
	if err := cl.Update(context.Background(), adopted); err != nil {
		t.Fatal(err)
	}
	if err := w.tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := getApp(t, cl, "api"); got.Spec.BuildCommit != shaA || got.Annotations[annotChecksPendingCommit] != "" {
		t.Fatalf("checked push once the deploy ahead was adopted: buildCommit %q, pending %q; want it dispatched",
			got.Spec.BuildCommit, got.Annotations[annotChecksPendingCommit])
	}
}

// w8/390: a Blueprint sync that changes a service behind a deploy the
// operator has not adopted yet waits for that adoption, then writes its
// release, which pends behind the deploy in flight instead of replacing it. It
// waits as well for a deploy that lands once the sync has begun to write
// (w36/033).
func TestABlueprintSyncWaitsForTheDeployAheadToBeAdopted(t *testing.T) {
	for name, landsLate := range map[string]bool{"requested before the sync": false, "requested beside its marker": true} {
		t.Run(name, func(t *testing.T) {
			ls := &listingStore{recordingStore: &recordingStore{}}
			existing := managedApp("web", "srv-1")
			existing.Spec.Image = "old:1"
			existing.Generation = 1
			existing.Status.ReleaseGeneration = 1
			svc, cl := newService(ls, existing)
			ctx := context.Background()
			update := func(change func(a *appv1alpha1.App)) error {
				live := &appv1alpha1.App{}
				if err := cl.Get(ctx, client.ObjectKeyFromObject(existing), live); err != nil {
					return err
				}
				change(live)
				return cl.Update(ctx, live)
			}
			adopted := make(chan error, 1)
			requestDeploy := func() error {
				ls.open = []store.Deploy{{ID: "dep-ahead", Status: store.DeployCreated, Generation: 2}}
				err := update(func(a *appv1alpha1.App) {
					a.Generation = 2
					resourcemeta.StampRelease(a, 2, time.Now())
				})
				go func() {
					time.Sleep(300 * time.Millisecond)
					adopted <- update(func(a *appv1alpha1.App) { a.Status.ReleaseGeneration = 2 })
				}()
				return err
			}
			var patches, patchedAt int64
			svc.Client = interceptor.NewClient(cl.(client.WithWatch), interceptor.Funcs{
				Patch: func(ctx context.Context, c client.WithWatch, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
					if patches++; patches == 1 && landsLate {
						if err := requestDeploy(); err != nil {
							return err
						}
					}
					if err := c.Patch(ctx, obj, patch, opts...); err != nil {
						return err
					}
					patchedAt = obj.(*appv1alpha1.App).Status.ReleaseGeneration
					return nil
				},
			})
			if !landsLate {
				if err := requestDeploy(); err != nil {
					t.Fatal(err)
				}
			}
			changed := "services:\n  - {name: web, type: web, runtime: image, image: {url: new:1}}\n"
			if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: changed}); err != nil {
				t.Fatalf("DeployStack: %v", err)
			}
			if err := <-adopted; err != nil {
				t.Fatal(err)
			}
			if got := getApp(t, cl, "web"); got.Spec.Image != "new:1" || len(ls.deployCalls) != 1 || ls.deployCalls[0].Trigger != store.TriggerBlueprintSync || ls.deployCalls[0].Generation != 3 {
				t.Fatalf("sync: image %q, rows %+v; want the changed service redeployed once, as release 3", got.Spec.Image, ls.deployCalls)
			}
			if patchedAt != 2 {
				t.Fatalf("the sync's release reached the App with release %d adopted; want it after the operator adopted release 2", patchedAt)
			}
		})
	}
}

// w8/396: a push, a checked push and a Blueprint sync that write through name
// the release the App reports adopted to the row they open, so the row waits
// behind a waiting deploy the operator already runs instead of replacing it.
func TestWritesThroughNameTheReleaseTheAppAdopted(t *testing.T) {
	ctx := context.Background()
	named := func(t *testing.T, rec *recordingStore, want int64) {
		t.Helper()
		if len(rec.adopted) != 1 || rec.adopted[0] != want {
			t.Fatalf("adopted releases named = %v, want [%d]", rec.adopted, want)
		}
	}
	t.Run("push", func(t *testing.T) {
		rec := &recordingStore{}
		a := manage(autoDeployApp("web", "https://github.com/acme/web"), "srv-web")
		a.Status.ReleaseGeneration = 3
		svc, cl := newService(rec, a)
		if _, err := svc.redeployFetched(ctx, getApp(t, cl, "web"), store.CommitInfo{Hash: shaA}); err != nil {
			t.Fatal(err)
		}
		named(t, rec, 3)
	})
	t.Run("checked push", func(t *testing.T) {
		ls := &listingStore{recordingStore: &recordingStore{}}
		a := checksApp("api", checksRepo, shaA)
		a.Generation = 2
		a.Labels = map[string]string{core.LabelAppID: "srv-check", store.LabelManagedBy: store.ManagedByValue}
		a.Status.ReleaseGeneration = 2
		svc, _ := newService(ls, a)
		svc.Checks = &fakeChecks{permitted: true, runs: []github.CheckRun{run("completed", "success")}}
		if err := (&CheckedDeployWorker{Svc: svc}).tick(ctx); err != nil {
			t.Fatal(err)
		}
		named(t, ls.recordingStore, 2)
	})
	t.Run("blueprint sync", func(t *testing.T) {
		ls := &listingStore{recordingStore: &recordingStore{}}
		existing := managedApp("web", "srv-1")
		existing.Spec.Image = "old:1"
		existing.Generation = 2
		existing.Status.ReleaseGeneration = 2
		svc, _ := newService(ls, existing)
		changed := "services:\n  - {name: web, type: web, runtime: image, image: {url: new:1}}\n"
		if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: changed}); err != nil {
			t.Fatalf("DeployStack: %v", err)
		}
		named(t, ls.recordingStore, 2)
	})
}

// w22/m787: Render's Update Service (REST PATCH /v1/services/{id}, MCP
// update_service) answers at once behind a deploy the operator has not
// adopted yet: 200 in 0.98 s in Render's own recording of the Terraform
// provider's TestWebServiceResource_RuntimeUpdate, whose step 3 sends a new
// repo and runtime seconds after a deploy queued behind a build in progress.
// bex-api waited up to 15 s for that adoption per held setting, so the two
// answered 503 after 28 s and left the service half changed (w22/037). Each
// held setting now saves at once, and the patch's one App write records the
// spec the queued deploy was requested with, which the operator runs it on
// (w6/163). The operator here never adopts the deploy. A saved setting, a
// saved source (Update Source) and a plan (w6/m609) hold alike.
func TestAnUpdateServiceSaveBehindAnUnadoptedDeployAnswersAtOnce(t *testing.T) {
	delay, image, plan, repo, runtime := int32(120), "new:1", "standard", "https://github.com/render-examples/bun-docker", "docker"
	imageApp := func() *appv1alpha1.App {
		a := managedApp("web", "srv-1")
		a.Spec.Image = "old:1"
		return a
	}
	nativeApp := func() *appv1alpha1.App {
		a := manage(repoApp("web", "https://github.com/render-examples/express-hello-world", "main"), "srv-1")
		a.Spec.Runtime, a.Spec.Builder, a.Spec.StartCommand = "node", "buildpacks", "node app.js"
		return a
	}
	for name, tc := range map[string]struct {
		app   func() *appv1alpha1.App
		patch ServicePatch
		saved func(appv1alpha1.AppSpec) bool
	}{
		"setting": {imageApp, ServicePatch{MaxShutdownDelaySeconds: &delay},
			func(s appv1alpha1.AppSpec) bool {
				return s.MaxShutdownDelaySeconds != nil && *s.MaxShutdownDelaySeconds == delay
			}},
		"source": {imageApp, ServicePatch{Image: &image}, func(s appv1alpha1.AppSpec) bool { return s.Image == image }},
		"plan":   {imageApp, ServicePatch{Plan: &plan}, func(s appv1alpha1.AppSpec) bool { return s.Tier == plan }},
		"repo and runtime": {nativeApp, ServicePatch{Repo: &repo, Runtime: &runtime},
			func(s appv1alpha1.AppSpec) bool { return s.Repo == repo && s.Runtime == runtime }},
	} {
		t.Run(name, func(t *testing.T) {
			// Release 2 builds, and release 3 waits behind it in the
			// latest-pending slot.
			ls := &listingStore{recordingStore: &recordingStore{}, open: []store.Deploy{
				{ID: "dep-building", Status: store.DeployBuildInProgress, Generation: 2},
				{ID: "dep-queued", Status: store.DeployQueued, Generation: 3, OverlapPending: true},
			}}
			a := tc.app()
			a.Generation = 3
			a.Annotations = map[string]string{appv1alpha1.AnnotationReleaseGeneration: "3"}
			a.Status.ReleaseGeneration = 2
			svc, cl := newService(ls, a)
			requested := getApp(t, cl, "web").Spec
			svc.GitHub = &fakeCloneTokens{ok: true}
			var mu sync.Mutex
			var specWrites int
			svc.Client = interceptor.NewClient(cl.(client.WithWatch), interceptor.Funcs{
				Patch: func(ctx context.Context, c client.WithWatch, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
					before := &appv1alpha1.App{}
					if err := c.Get(ctx, client.ObjectKeyFromObject(obj), before); err != nil {
						return err
					}
					if err := c.Patch(ctx, obj, patch, opts...); err != nil {
						return err
					}
					// The preflight's admission dry-run writes nothing.
					var po client.PatchOptions
					if po.ApplyOptions(opts); len(po.DryRun) == 0 && !reflect.DeepEqual(before.Spec, obj.(*appv1alpha1.App).Spec) {
						mu.Lock()
						specWrites++
						mu.Unlock()
					}
					return nil
				},
			})
			start := time.Now()
			if _, err := svc.ApplyServicePatch(context.Background(), "web", tc.patch); err != nil {
				t.Fatalf("ApplyServicePatch: %v", err)
			}
			if took := time.Since(start); took > 2*time.Second {
				t.Fatalf("the save took %s; want Render's answer at once", took)
			}
			got := getApp(t, cl, "web")
			mu.Lock()
			defer mu.Unlock()
			if !tc.saved(got.Spec) || specWrites != 1 {
				t.Fatalf("spec %+v in %d spec writes; want every setting saved in one App write", got.Spec, specWrites)
			}
			if got.Annotations[appv1alpha1.AnnotationReleaseGeneration] != "3" || got.Annotations[appv1alpha1.AnnotationPendingSourceGeneration] != "4" || len(ls.deployCalls) != 0 {
				t.Fatalf("annotations %v, rows %d; want release 3 still stamped and the save pending at 4, with no deploy of its own", got.Annotations, len(ls.deployCalls))
			}
			rec, err := appv1alpha1.RequestedReleaseOf(got)
			if err != nil || rec == nil || rec.Generation != 3 {
				t.Fatalf("record %+v, %v; want the spec release 3 was requested with", rec, err)
			}
			if !reflect.DeepEqual(rec.Spec, requested) {
				t.Fatalf("recorded spec %+v; want the spec before the patch %+v", rec.Spec, requested)
			}
		})
	}
}

// lockedStore is recordingStore with the per-app trigger lock. held runs when a
// write waits for the lock: what the trigger holding it did.
type lockedStore struct {
	*recordingStore
	held   func()
	inside bool
	rows   []bool // whether each deploy row was opened under the lock
}

func (s *lockedStore) WithAppAdvisoryLock(ctx context.Context, _ string, fn func(context.Context) error) error {
	if s.held != nil {
		s.held()
	}
	s.inside = true
	defer func() { s.inside = false }()
	return fn(ctx)
}

func (s *lockedStore) CreateDeploy(ctx context.Context, appID, trigger, image string, generation int64, commit store.CommitInfo, triggeredBy string, clearCache ...bool) (store.Deploy, error) {
	s.rows = append(s.rows, s.inside)
	return s.recordingStore.CreateDeploy(ctx, appID, trigger, image, generation, commit, triggeredBy, clearCache...)
}

func (s *lockedStore) EnsureCheckedDeploy(ctx context.Context, appID string, generation int64, commit store.CommitInfo) (store.Deploy, error) {
	s.rows = append(s.rows, s.inside)
	return s.recordingStore.EnsureCheckedDeploy(ctx, appID, generation, commit)
}

// w34-routine/665: a push writes its release and its deploy row under the
// service's trigger lock. A rollback that held the lock first turned auto-deploy
// off, and the push, which had matched the service before that, then deploys
// nothing there, without an error, and deploys the repository's other services.
// A commit whose checks passed is no different.
func TestAPushThatRacesARollbackDeploysNothing(t *testing.T) {
	const repository = "https://github.com/acme/web"
	for _, checked := range []bool{false, true} {
		for _, rolledBack := range []bool{false, true} {
			t.Run(fmt.Sprintf("checked %v, rolled back %v", checked, rolledBack), func(t *testing.T) {
				st := &lockedStore{recordingStore: &recordingStore{}}
				a := manage(autoDeployApp("web", repository), "srv-web")
				if checked {
					a.Spec.AutoDeployTrigger = checksPassTrigger
				}
				svc, cl := newService(st, a, manage(autoDeployApp("api", repository), "srv-api"))
				svc.Checks = &fakeChecks{permitted: true, runs: []github.CheckRun{run("completed", "success")}}
				st.held = func() {
					live := getApp(t, cl, "web")
					if !rolledBack || !live.Spec.AutoDeploy {
						return
					}
					live.Spec.AutoDeploy = false
					if err := cl.Update(context.Background(), live); err != nil {
						t.Fatal(err)
					}
				}
				h := &GitWebhook{Svc: svc}
				var ev pushEvent
				if err := json.Unmarshal([]byte(pushBodyWithPaths(repository+".git", "main", shaA, nil)), &ev); err != nil {
					t.Fatal(err)
				}
				matched, err := h.repoCandidates(context.Background(), ev.Repository, false, "")
				if err != nil {
					t.Fatal(err)
				}
				changes := newPushChanges(ev, keyManual, nil)
				if err := h.prepareCheckedPush(context.Background(), ev, changes, "main", matched); err != nil {
					t.Fatal(err)
				}
				// An error is a push its sender makes again.
				redeployed, _, err := h.redeployCandidates(context.Background(), ev, changes, "main", matched)
				slices.Sort(redeployed)
				want, rows := []string{"api", "web"}, []bool{true, true}
				if rolledBack {
					want, rows = want[:1], rows[:1]
				}
				if err != nil || !slices.Equal(redeployed, want) || !slices.Equal(st.rows, rows) {
					t.Fatalf("the push redeployed %v and opened rows %v, %v; want %v and %v, each under the lock", redeployed, st.rows, err, want, rows)
				}
				if commit := getApp(t, cl, "web").Spec.BuildCommit; (commit == shaA) == rolledBack {
					t.Fatalf("the service builds %q", commit)
				}
			})
		}
	}
}
