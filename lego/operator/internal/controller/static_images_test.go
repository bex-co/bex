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
	"slices"
	"testing"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/bex-co/bex/lego/operator/internal/execution"
	"github.com/bex-co/bex/lego/operator/internal/identity"
	"github.com/bex-co/bex/lego/operator/internal/publish"
	"github.com/bex-co/bex/lego/operator/internal/staticmanifest"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

const imagesNS = "bex-build"

// imagesApp is a static site serving rev-7, whose publish at published left
// images; a zero time is one that left none.
func imagesApp(name string, published time.Time) *appv1alpha1.App {
	app := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "tea-x", UID: "uid-app", Labels: map[string]string{labelWorkspace: "tea-x"}},
		Spec: appv1alpha1.AppSpec{Type: appv1alpha1.TypeStaticSite}}
	app.Status.Phase, app.Status.ActiveRevision = appv1alpha1.PhaseRunning, "rev-7"
	if !published.IsZero() {
		app.Annotations = map[string]string{annotStaticImagesLeft: "rev-7 " + published.UTC().Format(time.RFC3339)}
	}
	return app
}

// imagesPass is an image pass's Job and pod of the App named app, uid, for rev.
func imagesPass(app, uid, rev string, phase corev1.PodPhase) (*batchv1.Job, *corev1.Pod) {
	return workspaceImagesPass("tea-x", app, uid, rev, phase)
}

// workspaceImagesPass is imagesPass for an App of the workspace.
func workspaceImagesPass(workspace, app, uid, rev string, phase corev1.PodPhase) (*batchv1.Job, *corev1.Pod) {
	job := publish.ImagesJob(publish.Options{AppID: app, AppUID: uid, Workspace: workspace, AppNamespace: workspace, Namespace: imagesNS, Revision: rev}, 1, time.Now())
	if phase == corev1.PodSucceeded {
		job.Status.Conditions = []batchv1.JobCondition{{Type: batchv1.JobComplete, Status: corev1.ConditionTrue}}
	}
	pod := &corev1.Pod{ObjectMeta: *job.Spec.Template.ObjectMeta.DeepCopy(), Status: corev1.PodStatus{Phase: phase}}
	pod.Name, pod.Namespace, pod.Finalizers = job.Name+"-x7k2p", imagesNS, []string{"test/hold"}
	pod.Labels[batchv1.JobNameLabel] = job.Name
	return job, pod
}

// passName is the name of the Job of web's image pass number pass over rev-7.
func passName(pass int) string { return publish.ImagesJobName("web", "rev-7", pass) }

type imagesHarness struct {
	*testing.T
	r     *AppReconciler
	app   *appv1alpha1.App
	calls int
	// refuse, when set, is the answer to a create of a Job.
	refuse error
}

func newImagesHarness(t *testing.T, app *appv1alpha1.App, held ...client.Object) *imagesHarness {
	h := &imagesHarness{T: t}
	cl := fake.NewClientBuilder().WithScheme(deletionScheme(t)).WithObjects(append(held, app)...).
		WithStatusSubresource(&appv1alpha1.App{}, &batchv1.Job{}).
		WithInterceptorFuncs(interceptor.Funcs{
			List: func(ctx context.Context, c client.WithWatch, list client.ObjectList, opts ...client.ListOption) error {
				h.calls++
				return c.List(ctx, list, opts...)
			},
			Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
				h.calls++
				return c.Get(ctx, key, obj, opts...)
			},
			Create: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
				h.calls++
				if h.refuse != nil {
					return h.refuse
				}
				return c.Create(ctx, obj, opts...)
			},
		}).Build()
	h.r = &AppReconciler{Client: cl, BuildClient: cl, BuildNamespace: imagesNS, Scheme: cl.Scheme(), StaticStore: staticPurgeStore, BackupHelperImage: "bex"}
	h.app = &appv1alpha1.App{}
	h.must(cl.Get(t.Context(), client.ObjectKeyFromObject(app), h.app))
	h.calls = 0
	return h
}

func (h *imagesHarness) must(err error) {
	h.Helper()
	if err != nil {
		h.Fatal(err)
	}
}

// follow is a pass over the App with rev-7 live, and how soon it asks for the
// next one where nothing else does.
func (h *imagesHarness) follow(published bool) time.Duration {
	h.Helper()
	return h.r.followWithStaticImages(h.Context(), h.app, "rev-7", published, ctrl.Result{}).RequeueAfter
}

// jobs is every image pass's Job, by name.
func (h *imagesHarness) jobs() []string {
	h.Helper()
	var list batchv1.JobList
	h.must(h.r.List(h.Context(), &list, client.InNamespace(imagesNS)))
	names := make([]string, len(list.Items))
	for i := range list.Items {
		names[i] = list.Items[i].Name
	}
	slices.Sort(names)
	return names
}

func (h *imagesHarness) wantJobs(want ...string) {
	h.Helper()
	if got := h.jobs(); !slices.Equal(got, want) {
		h.Fatalf("image passes = %q, want %q", got, want)
	}
}

// release lets the pod go that its finalizer held.
func (h *imagesHarness) release(pod *corev1.Pod) {
	h.Helper()
	held := &corev1.Pod{}
	h.must(h.r.Get(h.Context(), client.ObjectKeyFromObject(pod), held))
	held.Finalizers = nil
	h.must(h.r.Update(h.Context(), held))
	if err := h.r.Delete(h.Context(), held); client.IgnoreNotFound(err) != nil {
		h.Fatal(err)
	}
}

// restart has the operator read the App again, as one that has just started does.
func (h *imagesHarness) restart() {
	h.Helper()
	stored := &appv1alpha1.App{}
	h.must(h.r.Get(h.Context(), client.ObjectKeyFromObject(h.app), stored))
	h.app = stored
}

// end has web's pass number pass end ago, its last step having said that it left
// left images, or as a failure with left below 0.
func (h *imagesHarness) end(pass, left int, ago time.Duration) {
	h.Helper()
	job := &batchv1.Job{}
	h.must(h.r.Get(h.Context(), client.ObjectKey{Namespace: imagesNS, Name: passName(pass)}, job))
	ended := metav1.NewTime(time.Now().Add(-ago))
	pod := &corev1.Pod{ObjectMeta: *job.Spec.Template.ObjectMeta.DeepCopy(), Status: corev1.PodStatus{Phase: corev1.PodSucceeded}}
	pod.Name, pod.Namespace, pod.Labels[batchv1.JobNameLabel] = job.Name+"-x7k2p", imagesNS, job.Name
	store := &corev1.ContainerStateTerminated{}
	condition := batchv1.JobCondition{Type: batchv1.JobComplete, Status: corev1.ConditionTrue, LastTransitionTime: ended}
	if left < 0 {
		condition.Type, store.ExitCode, pod.Status.Phase = batchv1.JobFailed, 1, corev1.PodFailed
	} else {
		job.Status.CompletionTime = &ended
		if left > 0 {
			store.Message = identity.ImagesLeftReport(left)
		}
	}
	job.Status.Conditions = []batchv1.JobCondition{condition}
	pod.Status.ContainerStatuses = []corev1.ContainerStatus{{Name: job.Spec.Template.Spec.Containers[0].Name, State: corev1.ContainerState{Terminated: store}}}
	h.must(h.r.Status().Update(h.Context(), job))
	h.must(h.r.Create(h.Context(), pod))
}

// followed has the operator go on from a pass that ended, and fails unless the
// pass number next, and no other, starts.
func (h *imagesHarness) followed(next int) {
	h.Helper()
	before := h.jobs()
	if again := h.follow(false); again != settleRequeue {
		h.Fatalf("before pass %d: asks to run again in %v, want %v", next, again, settleRequeue)
	}
	h.restart()
	if again := h.follow(false); again != 0 {
		h.Fatalf("with pass %d started: asks to run again in %v", next, again)
	}
	want := append(before, passName(next))
	slices.Sort(want)
	h.wantJobs(want...)
}

// A revision whose publish left images gets one pass where that reaches all of
// them, and no other once its Job was removed, by a restarted operator either.
func TestARevisionsImagePassStartsOnce(t *testing.T) {
	h := newImagesHarness(t, imagesApp("web", time.Now()))
	if again := h.follow(true); again != 0 {
		t.Errorf("a pass that started asks to run again in %v", again)
	}
	h.wantJobs(passName(1))
	job := &batchv1.Job{}
	h.must(h.r.Get(t.Context(), client.ObjectKey{Namespace: imagesNS, Name: passName(1)}, job))
	if job.Labels[execution.LabelAppUID] != "uid-app" || job.Labels[execution.LabelAppNamespace] != "tea-x" || job.Spec.Template.Spec.Containers[0].Image != "bex" {
		t.Errorf("Job = %+v", job.ObjectMeta)
	}
	for range 2 {
		if again := h.follow(false); again != 0 {
			t.Errorf("a pass that runs asks to run again in %v", again)
		}
		h.restart()
	}
	h.wantJobs(passName(1))

	h.end(1, 0, 0)
	if again := h.follow(false); again != 0 {
		t.Errorf("a pass that left nothing asks to run again in %v", again)
	}
	h.must(h.r.Delete(t.Context(), job))
	ended := h.app
	h.restart()
	for _, app := range []*appv1alpha1.App{ended, h.app} {
		h.app = app
		h.follow(false)
		h.follow(true)
	}
	h.wantJobs()
}

// As long as a pass leaves images another follows it, each with the time of its
// number, up to the last one allowed. One whose pod is gone is taken to have
// left some: the next one finds out.
func TestAPassThatLeftImagesIsFollowedByAnother(t *testing.T) {
	h := newImagesHarness(t, imagesApp("web", time.Now()))
	h.follow(true)
	for pass := 1; pass < publish.MaxImagesPasses; pass++ {
		h.end(pass, 100, 0)
		if pass == 2 {
			h.must(h.r.DeleteAllOf(t.Context(), &corev1.Pod{}, client.InNamespace(imagesNS)))
		}
		h.followed(pass + 1)
		job := &batchv1.Job{}
		h.must(h.r.Get(t.Context(), client.ObjectKey{Namespace: imagesNS, Name: passName(pass + 1)}, job))
		if encode := job.Spec.Template.Spec.InitContainers[1].Command; !slices.Contains(encode, publish.ImagesEncodeTime(pass+1).String()) {
			t.Errorf("pass %d encodes by %q", pass+1, encode)
		}
	}
	h.end(publish.MaxImagesPasses, 100, 0)
	for range 2 {
		if again := h.follow(false); again != 0 {
			t.Errorf("the last pass allowed asks to run again in %v", again)
		}
		h.restart()
	}
	if got := len(h.jobs()); got != publish.MaxImagesPasses || h.app.Annotations[annotStaticImagesLeft] != "" {
		t.Errorf("%d passes, and the note %q", got, h.app.Annotations[annotStaticImagesLeft])
	}
}

// A pass that failed is followed by another, but not before the time it had to
// encode has passed, so a store that is out does not use the passes up.
func TestAFailedImagePassIsTriedAgainLater(t *testing.T) {
	for _, pass := range []int{1, 4} {
		app := imagesApp("web", time.Now())
		app.Annotations[annotStaticImagesLeft] += fmt.Sprintf(" %d", pass)
		h := newImagesHarness(t, app)
		h.follow(false)
		h.end(pass, -1, 20*time.Second)
		if again, want := h.follow(false), publish.ImagesEncodeTime(pass)-20*time.Second; again > want || again < want-10*time.Second {
			t.Errorf("after pass %d: asks to run again in %v, want %v", pass, again, want)
		}
		h.wantJobs(passName(pass))

		h = newImagesHarness(t, app)
		h.follow(false)
		h.end(pass, -1, publish.ImagesEncodeTime(pass))
		h.followed(pass + 1)
	}
}

// A site whose pass left images has its next one at once while there is a place
// for another site's too. When there is none, it leaves its own for long enough
// that whoever waits has tried.
func TestASiteLeavesItsPlaceBetweenTwoPasses(t *testing.T) {
	if staticImagesPause <= staticImagesRequeue {
		t.Errorf("a site pauses for %v, and one that waits tries every %v", staticImagesPause, staticImagesRequeue)
	}
	for name, tc := range map[string]struct {
		workspace string
		running   int
		waits     bool
	}{
		"a place for all":                    {"tea-other", maxStaticImagePasses - 2, false},
		"the last place of all":              {"tea-other", maxStaticImagePasses - 1, true},
		"a place for the workspace":          {"tea-x", maxWorkspaceImagePasses - 2, false},
		"the last place of its workspace's ": {"tea-x", maxWorkspaceImagePasses - 1, true},
	} {
		t.Run(name, func(t *testing.T) {
			held := make([]client.Object, 0, tc.running)
			for i := range tc.running {
				job, _ := workspaceImagesPass(tc.workspace, fmt.Sprintf("site-%d", i), fmt.Sprintf("uid-%d", i), "rev-1", corev1.PodRunning)
				held = append(held, job)
			}
			h := newImagesHarness(t, imagesApp("web", time.Now()), held...)
			h.follow(true)
			if !tc.waits {
				h.end(1, 9, 0)
				h.followed(2)
				return
			}
			h.end(1, 9, 5*time.Second)
			if again := h.follow(false); again > staticImagesPause-5*time.Second || again < staticImagesPause-15*time.Second {
				t.Errorf("asks to run again in %v, want what is left of %v", again, staticImagesPause)
			}
			if slices.Contains(h.jobs(), passName(2)) {
				t.Error("took its place again at once")
			}

			h = newImagesHarness(t, imagesApp("web", time.Now()), held...)
			h.follow(true)
			h.end(1, 9, staticImagesPause)
			h.followed(2)
		})
	}
}

// A suspended site's images wait until it is resumed.
func TestASuspendedSiteStartsNoImagePass(t *testing.T) {
	h := newImagesHarness(t, imagesApp("web", time.Now()))
	h.app.Spec.Suspended = true
	if again := h.follow(false); again != 0 || h.calls != 0 {
		t.Errorf("asked the API server %d times, and to run again in %v", h.calls, again)
	}
	h.app.Spec.Suspended = false
	h.follow(false)
	h.wantJobs(passName(1))
}

// A site with no image left starts nothing, and a pass over one that is live
// asks the API server for nothing.
func TestNoImageLeftStartsNothing(t *testing.T) {
	stale := imagesApp("web", time.Now())
	stale.Annotations[annotStaticImagesLeft] = "rev-6 " + time.Now().UTC().Format(time.RFC3339)
	unreadable := imagesApp("web", time.Now())
	unreadable.Annotations[annotStaticImagesLeft] = "rev-7 yesterday"
	numbered := imagesApp("web", time.Now().Add(-staticImagesStartWindow-time.Second))
	numbered.Annotations[annotStaticImagesLeft] += " 3"
	miscounted := imagesApp("web", time.Now())
	miscounted.Annotations[annotStaticImagesLeft] += " third"
	for name, app := range map[string]*appv1alpha1.App{
		"none left": imagesApp("web", time.Time{}), "an earlier revision's": stale, "no time": unreadable,
		"a publish too long ago": imagesApp("web", time.Now().Add(-staticImagesStartWindow-time.Second)),
		"a later pass of it":     numbered, "no number": miscounted,
	} {
		h := newImagesHarness(t, app)
		if again := h.follow(false); again != 0 || h.calls != 0 {
			t.Errorf("%s: a live site asked the API server %d times, and to run again in %v", name, h.calls, again)
		}
		h.follow(true)
		h.wantJobs()
	}
}

// A revision that goes live stops the pass of the one before it, and its own
// starts once that one's pod is gone, so a site never has two. Another App's
// pass goes on.
func TestANewRevisionReplacesTheImagePass(t *testing.T) {
	oldJob, oldPod := imagesPass("web", "uid-app", "rev-6", corev1.PodRunning)
	otherJob, otherPod := imagesPass("blog", "uid-blog", "rev-1", corev1.PodRunning)
	namesake, _ := imagesPass("web", "uid-before", "rev-2", corev1.PodRunning)
	h := newImagesHarness(t, imagesApp("web", time.Now()), oldJob, oldPod, otherJob, otherPod, namesake)
	for range 2 {
		if again := h.follow(true); again != settleRequeue {
			t.Errorf("asks to run again in %v, want %v", again, settleRequeue)
		}
		h.wantJobs(otherJob.Name, namesake.Name)
	}
	h.release(oldPod)
	h.follow(false)
	h.wantJobs(otherJob.Name, namesake.Name, passName(1))

	h = newImagesHarness(t, imagesApp("web", time.Time{}), oldJob.DeepCopy(), otherJob.DeepCopy())
	if again := h.follow(true); again != 0 {
		t.Errorf("a revision with nothing left asks to run again in %v", again)
	}
	h.wantJobs(otherJob.Name)
}

// Only so many passes run at once over all sites, and fewer over one workspace's,
// those that have ended aside. The next waits, and starts when one ends.
func TestImagePassesWaitTheirTurn(t *testing.T) {
	for name, tc := range map[string]struct {
		workspace string
		running   int
	}{
		"all sites":       {"tea-other", maxStaticImagePasses},
		"one workspace's": {"tea-x", maxWorkspaceImagePasses},
	} {
		t.Run(name, func(t *testing.T) {
			var held []client.Object
			for i := range tc.running {
				job, _ := workspaceImagesPass(tc.workspace, fmt.Sprintf("site-%d", i), fmt.Sprintf("uid-%d", i), "rev-1", corev1.PodRunning)
				ended, _ := workspaceImagesPass(tc.workspace, fmt.Sprintf("ended-%d", i), fmt.Sprintf("uid-e%d", i), "rev-1", corev1.PodSucceeded)
				held = append(held, job, ended)
			}
			h := newImagesHarness(t, imagesApp("web", time.Now()), held...)
			if again := h.follow(true); again != staticImagesRequeue || slices.Contains(h.jobs(), passName(1)) {
				t.Fatalf("a pass past the cap: %q, again in %v", h.jobs(), again)
			}
			if sooner := h.r.followWithStaticImages(t.Context(), h.app, "rev-7", false, ctrl.Result{RequeueAfter: time.Second}).RequeueAfter; sooner != time.Second {
				t.Errorf("a pass that waits put the next one off to %v", sooner)
			}
			h.must(h.r.Delete(t.Context(), held[0]))
			if again := h.follow(false); again != 0 || !slices.Contains(h.jobs(), passName(1)) {
				t.Errorf("after one ended: %q, again in %v", h.jobs(), again)
			}
		})
	}
}

// A workspace whose sites have as many passes as they may leaves a place for
// another's.
func TestOneWorkspaceLeavesAPlaceForAnothersImages(t *testing.T) {
	held := make([]client.Object, 0, maxWorkspaceImagePasses)
	for i := range maxWorkspaceImagePasses {
		job, _ := workspaceImagesPass("tea-other", fmt.Sprintf("site-%d", i), fmt.Sprintf("uid-%d", i), "rev-1", corev1.PodRunning)
		held = append(held, job)
	}
	h := newImagesHarness(t, imagesApp("web", time.Now()), held...)
	if again := h.follow(true); again != 0 || !slices.Contains(h.jobs(), passName(1)) {
		t.Errorf("image passes = %q, again in %v", h.jobs(), again)
	}
}

// A pass that cannot be created is tried again for a while and then left, and
// the App reads as it did throughout.
func TestAnImagePassThatCannotStartLeavesTheSiteAsItWas(t *testing.T) {
	h := newImagesHarness(t, imagesApp("web", time.Now()))
	h.refuse = apierrors.NewForbidden(schema.GroupResource{Group: "batch", Resource: "jobs"}, "img-web-rev-7", errors.New("refused"))
	before := h.app.DeepCopy()
	for range 2 {
		if again := h.follow(true); again != staticImagesRequeue {
			t.Errorf("asks to run again in %v, want %v", again, staticImagesRequeue)
		}
	}
	if fmt.Sprintf("%+v", h.app) != fmt.Sprintf("%+v", before) {
		t.Errorf("the App changed: %+v", h.app)
	}
	h.refuse = nil
	h.follow(false)
	h.wantJobs(passName(1))
}

// The publish's note is written once a revision, so a pass repeated before the
// revision is live does not put its time off, and a deploy goes on without it
// unless the App changed under it.
func TestTheNoteOfImagesLeft(t *testing.T) {
	ctx := context.Background()
	h := newImagesHarness(t, imagesApp("web", time.Time{}))
	h.must(h.r.recordStaticImagesLeft(ctx, h.app, "rev-8", 0))
	if note, ok := h.app.Annotations[annotStaticImagesLeft]; ok {
		t.Errorf("a publish that left none is noted: %q", note)
	}
	h.must(h.r.recordStaticImagesLeft(ctx, h.app, "rev-8", 3))
	if staticImagesPass(h.app, "rev-8") != 1 || staticImagesPass(h.app, "rev-7") != 0 {
		t.Errorf("note = %q", h.app.Annotations[annotStaticImagesLeft])
	}
	h.app.Annotations[annotStaticImagesLeft] = "rev-8 2026-12-31T00:00:00Z"
	h.must(h.r.recordStaticImagesLeft(ctx, h.app, "rev-8", 3))
	if got := h.app.Annotations[annotStaticImagesLeft]; got != "rev-8 2026-12-31T00:00:00Z" {
		t.Errorf("the note was written again: %q", got)
	}
	gone := imagesApp("gone", time.Time{})
	if err := h.r.recordStaticImagesLeft(ctx, gone, "rev-8", 3); err != nil {
		t.Errorf("a note that cannot be written failed the deploy: %v", err)
	}
	behind := h.app.DeepCopy()
	behind.ResourceVersion = "1"
	if err := h.r.recordStaticImagesLeft(ctx, behind, "rev-9", 3); !apierrors.IsConflict(err) {
		t.Errorf("a note on an App that changed = %v, want the conflict", err)
	}
}

// Every pass that starts can end while the static server still asks for it.
func TestAnImagePassEndsWhileTheServerAsks(t *testing.T) {
	if last := staticImagesStartWindow + publish.ImagesTimeout; last >= staticmanifest.LateWindow {
		t.Errorf("a pass may end %v after its publish, the server asks for %v", last, staticmanifest.LateWindow)
	}
}
