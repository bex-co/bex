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
	"fmt"
	"slices"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// retentionFixture is one service whose releases are written by the operator's
// own writers, each with its record, its own variables and files, a linked
// group's copy and a Key Value link's.
type retentionFixture struct {
	t   *testing.T
	r   *AppReconciler
	app *appv1alpha1.App
	// deleted is every Secret the collector deleted, in order.
	deleted []string
}

func newRetentionFixture(t *testing.T, app *appv1alpha1.App) *retentionFixture {
	t.Helper()
	app.Namespace, app.UID = snapshotTestNS, "app-uid"
	app.Spec.EnvFromSecret, app.Spec.FilesFromSecrets = app.Name+"-env", []string{app.Name + "-files"}
	app.Spec.EnvFromSecrets = []string{"evg-shared-env"}
	f := &retentionFixture{t: t, app: app}
	cl := interceptor.NewClient(fake.NewClientBuilder().WithScheme(deletionScheme(t)).WithObjects(app,
		secret(app.Name+"-env", "own"), secret(app.Name+"-files", "file"), secret("evg-shared-env", "group"),
	).Build(), interceptor.Funcs{Delete: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.DeleteOption) error {
		f.deleted = append(f.deleted, obj.GetName())
		return c.Delete(ctx, obj, opts...)
	}})
	f.r = &AppReconciler{Client: cl, Scheme: cl.Scheme(), Registry: "zot.test"}
	return f
}

// release writes generation gen as a release that ran image, live or not.
func (f *retentionFixture) release(gen int64, image string, live bool) {
	f.t.Helper()
	ctx := context.Background()
	f.app.Status.ReleaseGeneration = gen
	if err := f.r.snapshotReleaseConfig(ctx, f.app, gen); err != nil {
		f.t.Fatal(err)
	}
	if err := f.r.createReleaseSnapshot(ctx, f.app, "red-link", gen, secret("red-link", "uri")); err != nil {
		f.t.Fatal(err)
	}
	tmpl := corev1.PodTemplateSpec{Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: appContainerName, Image: image}}}}
	if err := f.r.recordReleasePodTemplate(ctx, f.app, tmpl); err != nil {
		f.t.Fatal(err)
	}
	if live {
		f.app.Status.ActiveRevision = fmt.Sprintf("rev-%d", gen)
	}
	f.collect()
}

func (f *retentionFixture) collect() {
	f.t.Helper()
	if err := f.r.gcReleaseConfigSnapshots(context.Background(), f.app); err != nil {
		f.t.Fatal(err)
	}
}

// left is what is left of generation gen: the sources of its copies, and
// "podtemplate" for its record.
func (f *retentionFixture) left(gen int64) []string {
	f.t.Helper()
	var list corev1.SecretList
	if err := f.r.List(context.Background(), &list, client.InNamespace(f.app.Namespace),
		client.MatchingLabels{appv1alpha1.ReleaseSnapshotGenerationLabel: fmt.Sprint(gen)}); err != nil {
		f.t.Fatal(err)
	}
	out := make([]string, 0, len(list.Items))
	for _, s := range list.Items {
		out = append(out, strings.TrimPrefix(strings.TrimSuffix(s.Name, fmt.Sprintf("-r%d", gen)), f.app.Name+"-"))
	}
	slices.Sort(out)
	return out
}

func (f *retentionFixture) want(gen int64, why string, want ...string) {
	f.t.Helper()
	if got := f.left(gen); !slices.Equal(got, want) {
		f.t.Errorf("release %d (%s) keeps %v, want %v", gen, why, got, want)
	}
}

func buildDigest(n int64) string { return fmt.Sprintf("sha256:%064d", n) }

// A service that builds from its repository keeps the record, the variables and
// the files of a release for as long as the registry holds its build, however
// many releases lie between (w34-routine/653).
func TestRetentionFollowsTheBuildsTheRegistryHolds(t *testing.T) {
	f := newRetentionFixture(t, &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "api"}, Spec: appv1alpha1.AppSpec{Repo: "https://example.com/api"}})
	own := func(n int64) string {
		return "zot.test/" + appIdentity(f.app).Repo() + ":gen-" + fmt.Sprint(n) + "@" + buildDigest(n)
	}
	f.release(1, own(1), true)
	f.release(2, own(2), true)
	f.release(3, own(2), false) // a saved variable whose deploy failed on build 2
	f.release(4, own(2), true)
	f.release(5, "docker.io/acme/elsewhere:v1@"+buildDigest(5), true)
	// The listing holds builds 2 and 45, and was read when release 45 served.
	f.app.Status.StoredImages = &appv1alpha1.StoredImagesStatus{Generation: 45, Digests: []string{buildDigest(2), buildDigest(45)}}
	for gen := int64(6); gen <= 45; gen++ {
		f.release(gen, own(45), true)
	}

	f.want(1, "its build is gone")
	f.want(2, "43 releases back, its build is held", "env", "files", "podtemplate")
	f.want(3, "it never went live, so no rollback targets it")
	f.want(4, "a second deploy of a held build", "env", "files", "podtemplate")
	f.want(5, "an image the listing does not cover", "env", "files", "podtemplate")
	f.want(45, "it serves", "env", "evg-shared-env", "files", "podtemplate", "red-link")
	f.want(26, "inside the window", "env", "evg-shared-env", "files", "podtemplate", "red-link")

	// The registry drops build 2: its records follow, their variables with them.
	f.deleted = nil
	f.app.Status.StoredImages.Digests = []string{buildDigest(45)}
	f.collect()
	f.want(2, "its build is gone")
	f.want(4, "its build is gone")
	if want := []string{"api-podtemplate-r4", "api-env-r4", "api-files-r4", "api-podtemplate-r2", "api-env-r2", "api-files-r2"}; !slices.Equal(f.deleted, want) {
		t.Errorf("deleted %v, want each record before its copies: %v", f.deleted, want)
	}
}

// A prebuilt image is never seen to leave its registry, so its releases are
// bounded by their number.
func TestRetentionBoundsAPrebuiltImagesReleases(t *testing.T) {
	f := newRetentionFixture(t, &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "api"}, Spec: appv1alpha1.AppSpec{Image: "docker.io/acme/api:v1"}})
	const newest = retainedReleaseLimit + 5
	for gen := int64(1); gen <= newest; gen++ {
		f.release(gen, "docker.io/acme/api@"+buildDigest(gen), true)
	}
	f.want(newest-retainedReleaseLimit, "past the limit")
	f.want(newest-retainedReleaseLimit+1, "the last within it", "env", "files", "podtemplate")
}

// A service with large variables keeps fewer older releases, and never fewer
// than the window.
func TestRetentionBoundsTheBytesOfOlderReleases(t *testing.T) {
	f := newRetentionFixture(t, &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "api"}, Spec: appv1alpha1.AppSpec{Image: "docker.io/acme/api:v1"}})
	large := secret("api-env", strings.Repeat("x", 512<<10))
	if err := f.r.Update(context.Background(), large); err != nil {
		t.Fatal(err)
	}
	for gen := int64(1); gen <= 40; gen++ {
		f.release(gen, "docker.io/acme/api@"+buildDigest(gen), true)
	}
	// 512 KiB and a little each: seven fit in 4 MiB, and an eighth does not.
	f.want(21, "inside the window", "env", "evg-shared-env", "files", "podtemplate", "red-link")
	f.want(14, "the seventh older release", "env", "files", "podtemplate")
	f.want(13, "past the room")
	f.want(1, "past the room")
}

// A record written before the annotations is read once and judged like the
// others, as a release that went live: what became of it was not kept.
func TestRetentionReadsAnEarlierOperatorsRecordOnce(t *testing.T) {
	ctx := context.Background()
	f := newRetentionFixture(t, &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "api"}, Spec: appv1alpha1.AppSpec{Image: "docker.io/acme/api:v1"}})
	f.release(1, "docker.io/acme/api@"+buildDigest(1), true)
	for _, name := range []string{"api-podtemplate-r1", "api-env-r1", "api-files-r1"} {
		s := &corev1.Secret{}
		if err := f.r.Get(ctx, client.ObjectKey{Namespace: snapshotTestNS, Name: name}, s); err != nil {
			t.Fatal(err)
		}
		s.Annotations = nil
		if err := f.r.Update(ctx, s); err != nil {
			t.Fatal(err)
		}
	}
	for gen := int64(2); gen <= 30; gen++ {
		f.release(gen, "docker.io/acme/api@"+buildDigest(gen), true)
	}
	f.want(1, "29 releases back", "env", "files", "podtemplate")

	// The operator restarts: metadata decides, and then nothing is read again.
	var gets, lists int
	restarted := interceptor.NewClient(f.r.Client.(client.WithWatch), interceptor.Funcs{
		Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
			gets++
			return c.Get(ctx, key, obj, opts...)
		},
		List: func(ctx context.Context, c client.WithWatch, list client.ObjectList, opts ...client.ListOption) error {
			lists++
			return c.List(ctx, list, opts...)
		},
	})
	f.r = &AppReconciler{Client: restarted, Scheme: restarted.Scheme(), Registry: f.r.Registry}
	f.collect()
	f.collect()
	if gets != 0 || lists != 1 {
		t.Errorf("two passes over a settled App made %d gets and %d lists, want none and one", gets, lists)
	}
}

// An earlier operator's record from before the pre-deploy command was kept, or
// one that does not decode, is no rollback target (deploys.targetReleaseConfig),
// so it goes with the window and holds up no other.
func TestRetentionDropsARecordNoRollbackAccepts(t *testing.T) {
	ctx := context.Background()
	f := newRetentionFixture(t, &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "api"}, Spec: appv1alpha1.AppSpec{Image: "docker.io/acme/api:v1"}})
	for gen, spec := range []string{`{"version":1,"startCommand":"serve"}`, `not json`} {
		f.release(int64(gen+1), "docker.io/acme/api@"+buildDigest(1), true)
		rec := &corev1.Secret{}
		if err := f.r.Get(ctx, client.ObjectKey{Namespace: snapshotTestNS, Name: fmt.Sprintf("api-podtemplate-r%d", gen+1)}, rec); err != nil {
			t.Fatal(err)
		}
		rec.Annotations = nil
		rec.Data[appv1alpha1.ReleaseRecordSpecKey] = []byte(spec)
		if err := f.r.Update(ctx, rec); err != nil {
			t.Fatal(err)
		}
	}
	for gen := int64(3); gen <= 30; gen++ {
		f.release(gen, "docker.io/acme/api@"+buildDigest(gen), true)
	}
	f.want(1, "a rollback to it is refused")
	f.want(2, "a rollback to it fails")
	f.want(3, "a rollback to it runs it", "env", "files", "podtemplate")
}

// The release a rollback or Restart selects keeps its record until the
// selection has its own.
func TestRetentionKeepsTheSelectedRelease(t *testing.T) {
	f := newRetentionFixture(t, &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "api"}, Spec: appv1alpha1.AppSpec{Repo: "https://example.com/api"}})
	image := "zot.test/" + appIdentity(f.app).Repo() + "@" + buildDigest(1)
	for gen := int64(1); gen <= 30; gen++ {
		f.release(gen, image, true)
	}
	f.app.Spec.ReleaseConfig = &appv1alpha1.ReleaseConfigReference{Generation: 31, SourceGeneration: 2, Image: image}
	f.app.Status.StoredImages = &appv1alpha1.StoredImagesStatus{Generation: 30, Digests: []string{buildDigest(9)}}
	f.collect()
	f.want(3, "its build is gone")
	f.want(2, "the rollback being opened reads it", "env", "files", "podtemplate")
}

// staticRetention is a static site whose releases publish as the operator
// records them, on a plan that keeps the given number of builds.
type staticRetention struct{ *retentionFixture }

func newStaticRetention(t *testing.T, kept string) staticRetention {
	t.Helper()
	f := staticRetention{newRetentionFixture(t, &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "site", Labels: map[string]string{appv1alpha1.LabelKeptBuilds: kept}},
		Spec:       appv1alpha1.AppSpec{Type: appv1alpha1.TypeStaticSite, Repo: "https://example.com/site", PublishPath: "dist"},
	})}
	f.r.Mode = ModeKubernetes
	return f
}

// publish takes generation gen live: with a build of its own, or, as a Rollback
// or Restart, with a copy of what release copied published.
func (f staticRetention) publish(gen, copied int64) {
	f.t.Helper()
	ctx := context.Background()
	f.app.Status.ReleaseGeneration, f.app.Spec.ReleaseConfig = gen, nil
	if copied > 0 {
		f.app.Spec.ReleaseConfig = &appv1alpha1.ReleaseConfigReference{Generation: gen, StaticPrefix: fmt.Sprintf("site/rev-%d/", copied)}
	}
	rev := fmt.Sprintf("rev-%d", gen)
	if err := f.r.recordAdoptedRelease(ctx, f.app); err != nil {
		f.t.Fatal(err)
	}
	if err := f.r.recordStaticPublications(ctx, f.app, rev); err != nil {
		f.t.Fatal(err)
	}
	new(AppReconciler).recordStaticRevision(f.app, rev, true)
	f.collect()
}

// A static site is rolled back to as many replaced builds as its plan keeps,
// however many releases ago they went live and however few those are
// (w34-routine/654): Render's "5 + current live build" on Hobby and 30 on Scale.
func TestRetentionCountsAStaticSitesBuildsByItsPlan(t *testing.T) {
	for _, plan := range []struct {
		name string
		kept int64
		// left is what the last build kept still has: a release past the window
		// keeps no copy of a group's variables, which nothing reads again.
		left []string
	}{
		{"Hobby", 5, []string{"env", "evg-shared-env", "files", "podtemplate", "static"}},
		{"Scale", 30, []string{"env", "files", "podtemplate", "static"}},
	} {
		t.Run(plan.name, func(t *testing.T) {
			f := newStaticRetention(t, fmt.Sprint(plan.kept))
			served := plan.kept + 1
			for gen := int64(1); gen <= served; gen++ {
				f.publish(gen, 0)
			}
			f.want(1, "the last replaced build the plan keeps", plan.left...)
			f.deleted = nil
			f.publish(served+1, 0)
			f.want(1, "one replaced build past the plan")
			f.want(2, "the last replaced build the plan keeps", plan.left...)
			first := slices.IndexFunc(f.deleted, func(name string) bool { return strings.HasSuffix(name, "-r1") })
			if first < 0 || f.deleted[first] != "site-static-r1" {
				t.Errorf("deleted %v, want release 1's record, which offers it, before its copies", f.deleted)
			}
		})
	}
}

// A Rollback and a Restart copy a build, so they push none out, and the build
// they copied is as recent as they are. Its variables stay with it, for the
// comparison before a rollback to any release that ran it.
func TestRetentionCountsAStaticBuildOnceHoweverOftenItIsCopied(t *testing.T) {
	f := newStaticRetention(t, "5")
	for gen := int64(1); gen <= 6; gen++ {
		f.publish(gen, 0)
	}
	for gen := int64(7); gen <= 36; gen++ {
		f.publish(gen, gen-1) // restarts of build 6
	}
	f.want(1, "the fifth replaced build, 35 releases back", "env", "files", "podtemplate", "static")
	f.want(7, "a copy: its record names the build, whose variables are the ones read", "podtemplate", "static")

	f.publish(37, 2) // a rollback to build 2
	f.want(1, "still the fifth replaced build", "env", "files", "podtemplate", "static")
	f.publish(38, 0)
	f.want(1, "the sixth, now that build 2 was live after it")
	f.want(2, "the newest replaced build", "env", "files", "podtemplate", "static")
	f.want(36, "a restart of a build that is kept", "env", "evg-shared-env", "files", "podtemplate", "static")
}

// A smaller plan lets builds go at the next pass, but never the publication a
// rollback already selected. An unknown plan lets none go.
func TestRetentionFollowsAStaticSitesPlan(t *testing.T) {
	f := newStaticRetention(t, "")
	for gen := int64(1); gen <= 25; gen++ {
		f.publish(gen, 0)
	}
	f.want(1, "the plan is not known", "env", "files", "podtemplate", "static")
	f.app.Labels[appv1alpha1.LabelKeptBuilds] = "15"
	f.app.Status.ReleaseGeneration = 26
	f.app.Spec.ReleaseConfig = &appv1alpha1.ReleaseConfigReference{Generation: 26, StaticPrefix: "site/rev-3/"}
	f.collect()
	f.want(9, "past the plan's 15")
	f.want(10, "the plan's fifteenth", "env", "evg-shared-env", "files", "podtemplate", "static")
	f.want(3, "the rollback being opened copies it", "env", "files", "podtemplate", "static")
	f.want(25, "it serves", "env", "evg-shared-env", "files", "podtemplate", "static")
}

// Large variables bound what is kept of an older static release, never the
// rollback to it, which needs its publication record alone. The number of
// releases bounds both.
func TestRetentionBoundsAStaticSitesOlderReleases(t *testing.T) {
	f := newStaticRetention(t, "30")
	if err := f.r.Update(context.Background(), secret("site-env", strings.Repeat("x", 512<<10))); err != nil {
		t.Fatal(err)
	}
	for gen := int64(1); gen <= 31; gen++ {
		f.publish(gen, 0)
	}
	f.want(5, "the seventh older release", "env", "files", "podtemplate", "static")
	f.want(4, "past the room for variables", "static")
	f.want(1, "past the room for variables", "static")

	f = newStaticRetention(t, "30")
	f.publish(1, 0)
	for gen := int64(2); gen <= retainedReleaseLimit+1; gen++ {
		f.publish(gen, gen-1)
	}
	f.want(2, "the last release within the limit", "podtemplate", "static")
	f.want(1, "past the limit")
}

// A record an earlier operator wrote has no annotation: it counts as a build
// that went live, as another service's does.
func TestRetentionCountsAnEarlierOperatorsStaticRecords(t *testing.T) {
	ctx := context.Background()
	f := newStaticRetention(t, "30")
	for gen := int64(1); gen <= 7; gen++ {
		f.publish(gen, 0)
		rec := &corev1.Secret{}
		key := client.ObjectKey{Namespace: snapshotTestNS, Name: appv1alpha1.StaticPublicationRecordName("site", gen)}
		if err := f.r.Get(ctx, key, rec); err != nil {
			t.Fatal(err)
		}
		rec.Annotations = nil
		if err := f.r.Update(ctx, rec); err != nil {
			t.Fatal(err)
		}
	}
	f.app.Labels[appv1alpha1.LabelKeptBuilds] = "5"
	f.collect()
	f.want(1, "the sixth replaced build")
	f.want(2, "the fifth", "env", "evg-shared-env", "files", "podtemplate", "static")
}
