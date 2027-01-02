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
	"strings"
	"testing"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/operator/internal/publish"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// siteHarness is moveHarness's site with the reconciler that publishes it.
type siteHarness struct {
	*moveHarness
	r *AppReconciler
}

// newSiteHarness is a site with workspace keys on, or off. Its workspace's key
// is there when keyed.
func newSiteHarness(t *testing.T, on, keyed bool) *siteHarness {
	t.Helper()
	var held []client.Object
	if keyed {
		held = append(held, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cacheTestBuildNamespace, Name: publish.WorkspaceSecretName(moveWorkspace)},
			Data: map[string][]byte{backupAccessKey: []byte("ws"), backupSecretKey: []byte("ws")}})
	}
	h := &siteHarness{moveHarness: newMoveHarness(t, held...)}
	h.r = &AppReconciler{Client: h.cl, BuildClient: h.cl, BuildNamespace: cacheTestBuildNamespace, Scheme: h.cl.Scheme(), Mode: ModeKubernetes,
		StaticStore: h.moves.Store, BackupHelperImage: "bex"}
	if on {
		h.r.StaticPublishKeys, h.r.StaticMoves = &StaticPublishCredentials{}, h.moves
	}
	return h
}

// fresh makes the site one that was never published.
func (h *siteHarness) fresh() *siteHarness {
	h.Helper()
	app := h.stored()
	app.Annotations = nil
	if err := h.cl.Update(context.Background(), app); err != nil {
		h.Fatal(err)
	}
	app.Status = appv1alpha1.AppStatus{}
	if err := h.cl.Status().Update(context.Background(), app); err != nil {
		h.Fatal(err)
	}
	return h
}

// recordLayout stores app with the annotation layout, served from where a site of
// that layout is.
func (h *siteHarness) recordLayout(app *appv1alpha1.App, layout string) {
	h.Helper()
	status := app.Status
	if layout != "" {
		metav1.SetMetaDataAnnotation(&app.ObjectMeta, annotStaticLayout, layout)
		if !strings.HasPrefix(layout, string(staticLayoutBoth)) {
			status.StaticPrefix = "st-" + moveWorkspace + "/web/rev-5/"
		}
	}
	if err := h.cl.Update(context.Background(), app); err != nil {
		h.Fatal(err)
	}
	app.Status = status
	if err := h.cl.Status().Update(context.Background(), app); err != nil {
		h.Fatal(err)
	}
}

// publishPass is a pass of release rev-6: of image, or a direct publish with none,
// or of the rollback to source.
func (h *siteHarness) publishPass(image, source string) (*appv1alpha1.App, time.Duration, *batchv1.Job) {
	h.Helper()
	app := h.stored()
	app.Spec.PublishPath, app.Spec.Repo = "dist", "https://github.com/bex-co/site"
	app.Status.ReleaseGeneration = 6
	if source != "" {
		app.Status.SelectedReleaseGeneration = 6
		app.Spec.ReleaseConfig = &appv1alpha1.ReleaseConfigReference{Generation: 6, StaticPrefix: source}
	}
	res, err := h.r.publishStaticRevision(context.Background(), app, image, "rev-6")
	if err != nil {
		h.Fatal(err)
	}
	job := &batchv1.Job{}
	if err := h.cl.Get(context.Background(), client.ObjectKey{Namespace: cacheTestBuildNamespace, Name: publish.JobName("web", "rev-6")}, job); apierrors.IsNotFound(err) {
		return app, res.RequeueAfter, nil
	} else if err != nil {
		h.Fatal(err)
	}
	return app, res.RequeueAfter, job
}

func heldKey(job *batchv1.Job) string {
	for _, c := range append(job.Spec.Template.Spec.InitContainers, job.Spec.Template.Spec.Containers...) {
		if len(c.EnvFrom) > 0 {
			return c.EnvFrom[0].SecretRef.Name
		}
	}
	return ""
}

// A publish whose workspace has no key yet asks for it and waits, with a reason
// the deploy shows and no Job. The deploy does not fail, and a direct publish
// reads as a build that has not started.
func TestAPublishWaitsForItsWorkspacesKey(t *testing.T) {
	for name, tc := range map[string]struct {
		image  string
		phase  appv1alpha1.AppPhase
		reason string
	}{
		"built":  {"zot/site:gen-6", appv1alpha1.PhaseDeploying, appv1alpha1.ReasonPublishBlocked},
		"direct": {"", appv1alpha1.PhaseBuilding, appv1alpha1.ReasonBuildQueued},
	} {
		t.Run(name, func(t *testing.T) {
			h := newSiteHarness(t, true, false).fresh()
			app, again, job := h.publishPass(tc.image, "")
			if job != nil || again != settleRequeue {
				t.Errorf("job %v, next look in %s; want none, and soon", job, again)
			}
			ready := meta.FindStatusCondition(h.stored().Status.Conditions, appv1alpha1.ConditionReady)
			if ready == nil || ready.Reason != tc.reason || !strings.Contains(ready.Message, "Waiting for this workspace's storage credential") || app.Status.Phase != tc.phase {
				t.Errorf("phase %s, Ready %+v", app.Status.Phase, ready)
			}
			if strings.Contains(ready.Message, publish.WorkspaceSecretName(moveWorkspace)) || failedPublish(app) != nil {
				t.Errorf("the wait reads %q, failure %v", ready.Message, failedPublish(app))
			}
			if app.Annotations[annotStaticPublishDispatched] != "" {
				t.Error("a publish that waits left evidence of one")
			}
			select {
			case asked := <-h.r.StaticPublishKeys.kickQueue():
				if asked != moveWorkspace {
					t.Errorf("asked for the key of %s", asked)
				}
			default:
				t.Error("the key was not asked for")
			}
		})
	}
}

// The key of a site that has never published is asked for at every pass that
// does not find it, a build's among them, and of no other service.
func TestTheKeyIsAskedForBeforeTheFirstPublish(t *testing.T) {
	ctx := context.Background()
	for name, tc := range map[string]struct {
		on, keyed bool
		change    func(*appv1alpha1.App)
		asked     int
	}{
		"a new site":             {true, false, nil, 1},
		"one whose key is there": {true, true, nil, 0},
		"one published before":   {true, false, func(a *appv1alpha1.App) { a.Status.ActiveRevision = "rev-1" }, 0},
		"a web service":          {true, false, func(a *appv1alpha1.App) { a.Spec.Type = appv1alpha1.TypeWebService }, 0},
		"without workspace keys": {false, false, nil, 0},
	} {
		h := newSiteHarness(t, tc.on, tc.keyed).fresh()
		app := h.stored()
		if tc.change != nil {
			tc.change(app)
		}
		h.r.askForStaticPublishKey(ctx, app)
		asked := 0
		if tc.on {
			asked = len(h.r.StaticPublishKeys.kickQueue())
		}
		if asked != tc.asked {
			t.Errorf("%s: asked %d times, want %d", name, asked, tc.asked)
		}
	}
}

// With workspace keys a publish holds its workspace's and stores under its own
// root, which the App then records: alone for a first one, beside the shared
// roots for a site published before. Without them nothing changes.
func TestAPublishStoresUnderTheRootItsKeyReaches(t *testing.T) {
	for name, tc := range map[string]struct {
		on, first bool
		layout    string
		want      string
		key       string
		prefix    string
	}{
		"a first publish":             {true, true, "", string(staticLayoutOwn), publish.WorkspaceSecretName(moveWorkspace), "st-" + moveWorkspace + "/web/rev-6/"},
		"one after others":            {true, false, "", string(staticLayoutBoth), publish.WorkspaceSecretName(moveWorkspace), "st-" + moveWorkspace + "/web/rev-6/"},
		"one after the move":          {true, false, string(staticLayoutOwn), string(staticLayoutOwn), publish.WorkspaceSecretName(moveWorkspace), "st-" + moveWorkspace + "/web/rev-6/"},
		"without workspace keys":      {false, false, "", "", "shared", moveWorkspace + "/web/rev-6/"},
		"keys given up after a move":  {false, false, string(staticLayoutOwn), string(staticLayoutBoth), "shared", moveWorkspace + "/web/rev-6/"},
		"keys given up while it runs": {false, false, "moved 2027-01-02T00:00:00Z web/rev-3/", "both web/rev-3/", "shared", moveWorkspace + "/web/rev-6/"},
	} {
		t.Run(name, func(t *testing.T) {
			h := newSiteHarness(t, tc.on, true)
			if tc.first {
				h.fresh()
			}
			if tc.layout != "" {
				app := h.stored()
				h.recordLayout(app, tc.layout)
			}
			app, _, job := h.publishPass("zot/site:gen-6", "")
			if job == nil {
				t.Fatal("no publish Job")
			}
			if heldKey(job) != tc.key || publish.StoresUnder(job) != tc.prefix {
				t.Errorf("the Job holds %s and stores under %s, want %s and %s", heldKey(job), publish.StoresUnder(job), tc.key, tc.prefix)
			}
			if got := h.stored().Annotations[annotStaticLayout]; got != tc.want {
				t.Errorf("layout %q, want %q", got, tc.want)
			}
			if h.r.recordStaticRevision(app, "rev-6", true); app.Status.StaticPrefix != tc.prefix {
				t.Errorf("the App serves %s, want what the Job stored", app.Status.StaticPrefix)
			}
		})
	}
}

// A rollback to a publication from before workspace keys waits until it has been
// moved, which it asks for, then copies it from where its record says it is:
// whatever root the selection named, and with the workspace's own key.
func TestARollbackWaitsForItsPublicationsMove(t *testing.T) {
	h := newSiteHarness(t, true, true)
	old := moveWorkspace + "/web/rev-4/"
	app, again, job := h.publishPass("", old)
	if job != nil || again != settleRequeue || app.Status.Phase != appv1alpha1.PhaseDeploying {
		t.Fatalf("job %v, next look in %s, phase %s; want a wait", job, again, app.Status.Phase)
	}
	if asked := h.moves.takeKicked(); len(asked) != 1 || asked[h.app.UID] != client.ObjectKeyFromObject(h.app) {
		t.Errorf("asked for the moves of %v", asked)
	}
	if err := h.move(time.Now()); err != nil {
		t.Fatal(err)
	}
	_, _, job = h.publishPass("", old)
	if job == nil {
		t.Fatal("no Job once the publication was moved")
	}
	command := strings.Join(job.Spec.Template.Spec.Containers[0].Command, " ")
	if !strings.Contains(command, "-source st-"+moveWorkspace+"/web/rev-4/") || heldKey(job) != publish.WorkspaceSecretName(moveWorkspace) {
		t.Errorf("the rollback holds %s and runs %q", heldKey(job), command)
	}
}

// A rollback to a publication whose record went as it was asked for ends and says
// so: nothing would ever move it to where the workspace's key reaches.
func TestARollbackToAnUnrecordedPublicationEnds(t *testing.T) {
	h := newSiteHarness(t, true, true)
	app := h.stored()
	app.Status.ReleaseGeneration, app.Status.SelectedReleaseGeneration = 6, 6
	app.Spec.ReleaseConfig = &appv1alpha1.ReleaseConfigReference{Generation: 6, StaticPrefix: moveWorkspace + "/web/rev-2/"}
	if _, err := h.r.publishStaticRevision(context.Background(), app, "", "rev-6"); !errors.Is(err, errPublicationGone) {
		t.Errorf("publish = %v", err)
	}
	if failedPublish(app) == nil {
		t.Error("the deploy stays open")
	}
}

// Once workspaces have given their keys up, a rollback to what was published
// with them copies it with the shared key.
func TestARollbackAcrossTheRootsWithTheSharedKey(t *testing.T) {
	h := newSiteHarness(t, false, false)
	if err := h.move(time.Now()); err != nil {
		t.Fatal(err)
	}
	_, _, job := h.publishPass("", h.targets()[4])
	if job == nil || heldKey(job) != "shared" || publish.StoresUnder(job) != moveWorkspace+"/web/rev-6/" ||
		!strings.Contains(strings.Join(job.Spec.Template.Spec.Containers[0].Command, " "), "-source st-"+moveWorkspace+"/web/rev-4/") {
		t.Errorf("rollback Job = %+v", job)
	}
}

// A rollback's target is recognized wherever it lies: a Restart of what serves,
// selected before the move, is still one after it.
func TestAPublicationIsTheSameUnderEveryRoot(t *testing.T) {
	app := newMoveHarness(t).app
	app.Status.StaticPrefix = "st-" + moveWorkspace + "/web/rev-5/"
	app.Status.ReleaseGeneration, app.Status.SelectedReleaseGeneration = 6, 6
	for prefix, served := range map[string]bool{
		moveWorkspace + "/web/rev-5/": true, "st-" + moveWorkspace + "/web/rev-5/": true,
		moveWorkspace + "/web/rev-4/": false, cacheKeyOther + "/web/rev-5/": false,
	} {
		app.Spec.ReleaseConfig = &appv1alpha1.ReleaseConfigReference{Generation: 6, StaticPrefix: prefix}
		if got := restoresServedPublication(app); got != served {
			t.Errorf("a restore of %s is of the one serving: %t, want %t", prefix, got, served)
		}
	}
}

// An image pass runs where its revision lies, with a key that reaches it: it
// waits while the revision is still to be moved.
func TestAnImagePassRunsWhereItsRevisionLies(t *testing.T) {
	own := "st-" + moveWorkspace + "/web/rev-5/"
	for name, tc := range map[string]struct {
		on     bool
		served string
		key    string
	}{
		"moved":                      {true, own, publish.WorkspaceSecretName(moveWorkspace)},
		"still to be moved":          {true, moveWorkspace + "/web/rev-5/", ""},
		"without workspace keys":     {false, moveWorkspace + "/web/rev-5/", "shared"},
		"keys given up after a move": {false, own, "shared"},
	} {
		t.Run(name, func(t *testing.T) {
			h := newSiteHarness(t, tc.on, true)
			app := h.stored()
			app.Status.StaticPrefix = tc.served
			app.Annotations[annotStaticImagesLeft] = "rev-5 " + time.Now().UTC().Format(time.RFC3339)
			if err := h.cl.Update(context.Background(), app); err != nil {
				t.Fatal(err)
			}
			app.Status.ActiveRevision, app.Status.StaticPrefix = "rev-5", tc.served
			next := h.r.followWithStaticImages(context.Background(), app, "rev-5", false, ctrl.Result{})
			var job batchv1.Job
			err := h.cl.Get(context.Background(), client.ObjectKey{Namespace: cacheTestBuildNamespace, Name: publish.ImagesJobName("web", "rev-5", 1)}, &job)
			switch {
			case tc.key == "":
				if !apierrors.IsNotFound(err) || next.RequeueAfter != staticImagesRequeue {
					t.Errorf("a pass over a revision to be moved: %v, next look in %s", err, next.RequeueAfter)
				}
			case err != nil:
				t.Fatal(err)
			case heldKey(&job) != tc.key || publish.StoresUnder(&job) != tc.served:
				t.Errorf("the pass holds %s and stores under %s, want %s and %s", heldKey(&job), publish.StoresUnder(&job), tc.key, tc.served)
			}
		})
	}
}

// Deleting a site leaves none of its files, whichever roots hold them and
// whether or not workspaces have keys of their own. No Job is given the shared
// key where they have: the operator erases what that alone reaches.
func TestADeletionPurgesEveryRoot(t *testing.T) {
	own, shared := "s3://bex-static/st-"+moveWorkspace+"/web/", "s3://bex-static/"+moveWorkspace+"/web/"
	for name, tc := range map[string]struct {
		on     bool
		layout string
		// job is what the purge Job deletes, with key; "" for no Job.
		key string
		job []string
		// erased is whether the operator itself erased the shared roots.
		erased bool
	}{
		"before workspace keys":                 {false, "", "shared", []string{shared}, false},
		"never moved":                           {true, "", "", nil, true},
		"half moved":                            {true, "both web/rev-3/", publish.WorkspaceSecretName(moveWorkspace), []string{own}, true},
		"moved, not yet erased":                 {true, "moved 2027-01-02T00:00:00Z web/rev-3/", publish.WorkspaceSecretName(moveWorkspace), []string{own}, true},
		"moved":                                 {true, string(staticLayoutOwn), publish.WorkspaceSecretName(moveWorkspace), []string{own}, false},
		"keys given up, files under both roots": {false, "both web/rev-3/", "shared", []string{own, shared, "s3://bex-static/web/rev-3/", "s3://bex-static/web/rev-3.encoded/"}, false},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			h := newSiteHarness(t, tc.on, true)
			app := h.stored()
			app.Finalizers = []string{finalizer}
			h.recordLayout(app, tc.layout)
			if err := h.cl.Delete(ctx, app); err != nil {
				t.Fatal(err)
			}
			if err := reconcileStaticDeletion(t, h.r, app, 2); err != nil {
				t.Fatal(err)
			}
			purge, err := publish.PurgeJob("web", "uid-web", moveWorkspace, moveWorkspace, h.r.StaticStore, cacheTestBuildNamespace, "")
			if err != nil {
				t.Fatal(err)
			}
			err = h.cl.Get(ctx, client.ObjectKeyFromObject(purge), purge)
			if tc.key == "" {
				if !apierrors.IsNotFound(err) {
					t.Errorf("a purge Job for a site with nothing under its own root: %v", err)
				}
			} else if err != nil {
				t.Fatal(err)
			} else if got := purge.Spec.Template.Spec.Containers[0].Command[4:]; heldKey(purge) != tc.key || strings.Join(got, " ") != strings.Join(tc.job, " ") {
				t.Errorf("the purge holds %s and deletes %q, want %s and %q", heldKey(purge), got, tc.key, tc.job)
			}
			for _, root := range []string{moveWorkspace + "/web/", "web/rev-3"} {
				if erased := len(h.store.under(root)) == 0; erased != tc.erased {
					t.Errorf("the operator erased %s: %t, want %t", root, erased, tc.erased)
				}
			}
			if !h.store.whole("web/rev-9/") || !h.store.whole(moveWorkspace+"/web-2/rev-1/") {
				t.Error("another site's files are gone")
			}
			err = h.cl.Get(ctx, client.ObjectKeyFromObject(app), &appv1alpha1.App{})
			if gone := apierrors.IsNotFound(err); gone != (tc.key == "") {
				t.Errorf("the App is gone: %t", gone)
			}
		})
	}
}

// The operator erases nothing while a Job could still store there, or its own
// move runs, and a deletion whose key is missing says so and asks for it.
func TestADeletionWaitsForWhatStillWrites(t *testing.T) {
	ctx := context.Background()
	h := newSiteHarness(t, true, true)
	app := h.stored()
	before := len(h.store.objects)
	if done, err := h.r.reconcileStaticPurge(ctx, app, cacheTestBuildNamespace, h.cl, "Job pub-web-rev-5"); done || err != nil || len(h.store.objects) != before {
		t.Errorf("with a Job still writing: done %t, %v, %d objects of %d left", done, err, len(h.store.objects), before)
	}
	h = newSiteHarness(t, true, true)
	_, cancel := context.WithCancel(ctx)
	if !h.moves.begin(app.UID, cancel) {
		t.Fatal("no move began")
	}
	if done, err := h.r.reconcileStaticPurge(ctx, app, cacheTestBuildNamespace, h.cl, ""); done || err != nil || len(h.store.objects) != before {
		t.Errorf("with a move running: done %t, %v, %d objects of %d left", done, err, len(h.store.objects), before)
	}

	h = newSiteHarness(t, true, false)
	app.Annotations[annotStaticLayout] = string(staticLayoutOwn)
	if err := h.r.staticPurgeKeys(ctx, app, cacheTestBuildNamespace); err == nil || len(h.r.StaticPublishKeys.kickQueue()) != 1 {
		t.Errorf("a purge without its key: %v, asked %d times", err, len(h.r.StaticPublishKeys.kickQueue()))
	}
}

// A service that belongs to no workspace cannot hold a workspace's key, so its
// publish ends and says why.
func TestAPublishOfNoWorkspaceEnds(t *testing.T) {
	h := newSiteHarness(t, true, true)
	app := h.stored()
	app.Labels = nil
	if _, err := h.r.publishStaticRevision(context.Background(), app, "zot/site:gen-6", "rev-6"); err == nil || !strings.Contains(err.Error(), "belongs to no workspace") {
		t.Errorf("publish = %v", err)
	}
}
