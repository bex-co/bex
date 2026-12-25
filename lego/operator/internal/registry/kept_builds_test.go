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

package registry

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/bex-co/bex/lego/operator/internal/identity"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// kept_builds_test.go is w7/m429 t003: Render keeps 5 builds for rollback on
// Hobby, 15 on Pro and 30 on Scale and Enterprise, each besides the live one
// (w41/m5), and the registry's retention follows the count bex-api labels
// each App with.

// keptApp is an App of workspace ws carrying kept as its kept-builds label
// ("" for none).
func keptApp(ws, name, kept string) *appv1alpha1.App {
	app := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{
		Name: name, Namespace: ws,
		Labels: map[string]string{appv1alpha1.LabelWorkspace: ws},
	}}
	if kept != "" {
		app.Labels[appv1alpha1.LabelKeptBuilds] = kept
	}
	return app
}

// keptBuildsCreds is a Creds whose App list is a fake cluster holding apps.
func keptBuildsCreds(t *testing.T, apps ...*appv1alpha1.App) *Creds {
	t.Helper()
	scheme := testScheme(t)
	if err := appv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	objs := make([]client.Object, 0, 1+len(apps))
	objs = append(objs, htpasswdSecret())
	for _, app := range apps {
		objs = append(objs, app)
	}
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(objs...).Build()
	c := newTestCreds(t)
	c.Client, c.Apps = cl, cl
	return c
}

// retentionPolicies is a storage block's retention policies as Zot reads them.
func retentionPolicies(t *testing.T, storage map[string]any) []map[string]any {
	t.Helper()
	retention, _ := storage["retention"].(map[string]any)
	raw, _ := retention["policies"].([]any)
	out := make([]map[string]any, 0, len(raw))
	for _, p := range raw {
		policy, _ := p.(map[string]any)
		out = append(out, policy)
	}
	return out
}

// policyShape is one policy reduced to what decides retention: its
// repositories, then each keepTags entry as "<pattern>=<count>" in order.
func policyShape(policy map[string]any) string {
	rawRepos := policy["repositories"].([]any)
	repos := make([]string, 0, len(rawRepos))
	for _, r := range rawRepos {
		repos = append(repos, r.(string))
	}
	keepTags := policy["keepTags"].([]any)
	rules := make([]string, 0, len(keepTags))
	for _, e := range keepTags {
		entry := e.(map[string]any)
		var patterns []string
		for _, p := range entry["patterns"].([]any) {
			patterns = append(patterns, p.(string))
		}
		rules = append(rules, fmt.Sprintf("%s=%v", strings.Join(patterns, "|"), entry["mostRecentlyPushedCount"]))
	}
	return strings.Join(repos, ",") + " " + strings.Join(rules, " ")
}

func TestEachPlanCountIsAPolicyAheadOfTheCatchAll(t *testing.T) {
	deleting := keptApp("tea-gone", "web", "30")
	deleting.Finalizers = []string{"app.bex.co/finalizer"}
	carrier := keptApp("tea-pro", "builds", "15")
	carrier.Spec.Type = appv1alpha1.TypeBuildSource
	c := keptBuildsCreds(t,
		keptApp("tea-hobby", "web", "5"), keptApp("tea-hobby", "api", "5"),
		keptApp("tea-pro", "web", "15"), carrier,
		keptApp("tea-scale", "web", "30"), keptApp("tea-ent", "web", "30"),
		// No label, or one that is not a positive count: the default.
		keptApp("tea-old", "web", ""), keptApp("tea-zero", "web", "0"),
		keptApp("tea-neg", "web", "-3"), keptApp("tea-word", "web", "ten"),
		deleting,
	)
	ctx := context.Background()
	if err := c.Client.Delete(ctx, deleting); err != nil {
		t.Fatal(err)
	}

	policies := retentionPolicies(t, c.desiredStorage(ctx))
	got := make([]string, 0, len(policies))
	for _, policy := range policies {
		got = append(got, policyShape(policy))
		if policy["deleteUntagged"] != true {
			t.Errorf("policy %s keeps untagged manifests", policyShape(policy))
		}
	}
	// Fewest first, one glob per workspace sorted, the live rule before the
	// pushed window in each, and the catch-all last with today's ten live
	// builds. Each plan keeps its count of replaced builds plus the serving
	// one: Render's "5 + current live build" (w41/m5). The Build Source
	// carrier shares its workspace's glob, and a workspace whose only App is
	// being deleted has none.
	want := []string{
		"tea-hobby/* ^live-.*=6 ^source-.*=2 .*=5",
		"tea-pro/* ^live-.*=16 ^source-.*=2 .*=5",
		"tea-ent/*,tea-scale/* ^live-.*=31 ^source-.*=2 .*=5",
		"** ^live-.*=10 ^source-.*=2 .*=5",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("retention policies =\n  %s\nwant\n  %s", strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}
}

// With no App carrying a count the block is exactly today's, so the first
// release of this operator changes nothing until bex-api labels the Apps.
func TestNoKeptBuildsLabelKeepsTodaysRetention(t *testing.T) {
	c := keptBuildsCreds(t, keptApp("tea-a", "web", ""), keptApp("tea-b", "web", "0"))
	if got := c.desiredStorage(context.Background()); !reflect.DeepEqual(got, c.canonicalStorage()) {
		t.Fatalf("storage = %v, want the canonical block", got)
	}
}

// The same Apps render the same block whatever order the cache lists them in,
// so a converged Secret is not rewritten every pass.
func TestKeptBuildsPoliciesDoNotDependOnListOrder(t *testing.T) {
	apps := []appv1alpha1.App{
		*keptApp("tea-b", "web", "15"), *keptApp("tea-a", "web", "5"),
		*keptApp("tea-a", "api", "5"), *keptApp("tea-c", "web", "30"),
	}
	first := keptBuildsPolicies(apps, 5)
	slices.Reverse(apps)
	if second := keptBuildsPolicies(apps, 5); !reflect.DeepEqual(first, second) {
		t.Fatalf("policies depend on list order:\n%v\n%v", first, second)
	}
}

func TestTheRegistryKeepsWhatEachPlanKeepsAndADeletedWorkspaceLeaves(t *testing.T) {
	ctx := context.Background()
	hobby, scale := keptApp("tea-a", "web", "5"), keptApp("tea-b", "web", "30")
	hobby.Finalizers = []string{"app.bex.co/finalizer"}
	c := keptBuildsCreds(t, hobby, scale)
	shapes := func() []string {
		t.Helper()
		storage, _ := storedConfig(t, c)["storage"].(map[string]any)
		policies := retentionPolicies(t, storage)
		out := make([]string, 0, len(policies))
		for _, policy := range policies {
			out = append(out, policyShape(policy))
		}
		return out
	}

	if err := c.EnsureCredsFor(ctx, identity.ForApp("web", "tea-a"), "tea-a"); err != nil {
		t.Fatal(err)
	}
	want := []string{"tea-a/* ^live-.*=6 ^source-.*=2 .*=5", "tea-b/* ^live-.*=31 ^source-.*=2 .*=5", "** ^live-.*=10 ^source-.*=2 .*=5"}
	if got := shapes(); !slices.Equal(got, want) {
		t.Fatalf("stored policies = %v, want %v", got, want)
	}
	// A converged config is not written again.
	before := readSecret(t, c, testZotNS, "zot-config").ResourceVersion
	if err := c.EnsureCredsFor(ctx, identity.ForApp("web", "tea-a"), "tea-a"); err != nil {
		t.Fatal(err)
	}
	if after := readSecret(t, c, testZotNS, "zot-config").ResourceVersion; after != before {
		t.Fatalf("a converged config was rewritten: resourceVersion %s -> %s", before, after)
	}

	// The Scale workspace is deleted: its policy leaves at the next write.
	if err := c.Client.Delete(ctx, scale); err != nil {
		t.Fatal(err)
	}
	if err := c.EnsureCredsFor(ctx, identity.ForApp("web", "tea-a"), "tea-a"); err != nil {
		t.Fatal(err)
	}
	want = []string{"tea-a/* ^live-.*=6 ^source-.*=2 .*=5", "** ^live-.*=10 ^source-.*=2 .*=5"}
	if got := shapes(); !slices.Equal(got, want) {
		t.Fatalf("after the Scale workspace's deletion: stored policies = %v, want %v", got, want)
	}

	// The last App's own revoke, while it is being deleted, takes its policy
	// with its grant: no later write is needed.
	if err := c.Client.Delete(ctx, hobby); err != nil {
		t.Fatal(err)
	}
	if err := c.RevokeCredsFor(ctx, identity.ForApp("web", "tea-a")); err != nil {
		t.Fatal(err)
	}
	if got := shapes(); !slices.Equal(got, []string{"** ^live-.*=10 ^source-.*=2 .*=5"}) {
		t.Fatalf("after the last App's revoke: stored policies = %v, want the catch-all alone", got)
	}
}

// A new App in a workspace that already has Apps changes only the ACL. bex-api
// creates its App without the kept-builds label (apps.stampAppIdentity) and
// its projector stamps the plan's count a moment later; neither pass moves the
// storage block, so the App's one config write reloads Zot without restarting
// GC, dedupe or scrub (deploy/zot, w37/m1146). Listing each App's repository
// by name made the label's arrival a second write, and that one moved
// storage.retention: Zot logged `config file changed` twice for one new
// static site on production.
func TestANewAppInAWorkspaceWithAppsWritesOnlyItsACLOnce(t *testing.T) {
	ctx := context.Background()
	c := keptBuildsCreds(t, keptApp("tea-a", "web", "5"))
	if err := c.EnsureCredsFor(ctx, identity.ForApp("web", "tea-a"), "tea-a"); err != nil {
		t.Fatal(err)
	}
	storage := storedConfig(t, c)["storage"]
	version, writes := readSecret(t, c, testZotNS, "zot-config").ResourceVersion, 0
	pass := func() {
		t.Helper()
		if err := c.EnsureCredsFor(ctx, identity.ForApp("api", "tea-a"), "tea-a"); err != nil {
			t.Fatal(err)
		}
		if now := readSecret(t, c, testZotNS, "zot-config").ResourceVersion; now != version {
			version, writes = now, writes+1
		}
	}

	api := keptApp("tea-a", "api", "")
	if err := c.Client.Create(ctx, api); err != nil {
		t.Fatal(err)
	}
	pass()
	api.Labels[appv1alpha1.LabelKeptBuilds] = "5"
	if err := c.Client.Update(ctx, api); err != nil {
		t.Fatal(err)
	}
	pass()

	if writes != 1 {
		t.Fatalf("the new App's passes wrote zot-config %d times, want once", writes)
	}
	cfg := storedConfig(t, c)
	if !reflect.DeepEqual(cfg["storage"], storage) {
		t.Fatalf("the new App moved the storage block:\n%v\nwas\n%v", cfg["storage"], storage)
	}
	if !zotRepoGrantsWith(cfg, "tea-a/api", identity.ForApp("api", "tea-a").ZotUsername(), zotReadWriteActions, nil) {
		t.Fatal("the new App's grant was not written")
	}
}

// A workspace's first App does move the storage block once its count
// arrives: its workspace's glob joins the plan's policy. That is the one new
// App whose config write still restarts Zot's background tasks
// (docs/ADR060 D4), and a later App of the workspace no longer does.
func TestAWorkspacesFirstAppAddsItsGlobWhenItsCountArrives(t *testing.T) {
	ctx := context.Background()
	c := keptBuildsCreds(t, keptApp("tea-a", "web", "5"))
	first := keptApp("tea-new", "web", "")
	if err := c.Client.Create(ctx, first); err != nil {
		t.Fatal(err)
	}
	shapes := func() []string {
		t.Helper()
		if err := c.EnsureCredsFor(ctx, identity.ForApp("web", "tea-new"), "tea-new"); err != nil {
			t.Fatal(err)
		}
		storage, _ := storedConfig(t, c)["storage"].(map[string]any)
		policies := retentionPolicies(t, storage)
		out := make([]string, 0, len(policies))
		for _, policy := range policies {
			out = append(out, policyShape(policy))
		}
		return out
	}
	if got, want := shapes(), []string{"tea-a/* ^live-.*=6 ^source-.*=2 .*=5", "** ^live-.*=10 ^source-.*=2 .*=5"}; !slices.Equal(got, want) {
		t.Fatalf("before the first App's count: policies = %v, want %v", got, want)
	}
	first.Labels[appv1alpha1.LabelKeptBuilds] = "15"
	if err := c.Client.Update(ctx, first); err != nil {
		t.Fatal(err)
	}
	want := []string{"tea-a/* ^live-.*=6 ^source-.*=2 .*=5", "tea-new/* ^live-.*=16 ^source-.*=2 .*=5", "** ^live-.*=10 ^source-.*=2 .*=5"}
	if got := shapes(); !slices.Equal(got, want) {
		t.Fatalf("after the first App's count: policies = %v, want %v", got, want)
	}
}

// An App list that cannot be read never empties the block: that would cut a
// Scale service to the default at the next retention run. The credential
// write itself still succeeds.
func TestAnUnreadableAppListLeavesTheStoredRetention(t *testing.T) {
	ctx := context.Background()
	c := keptBuildsCreds(t, keptApp("tea-b", "web", "30"))
	if err := c.EnsureCredsFor(ctx, identity.ForApp("web", "tea-b"), "tea-b"); err != nil {
		t.Fatal(err)
	}
	stored := storedConfig(t, c)["storage"]
	c.Apps = interceptor.NewClient(c.Apps.(client.WithWatch), interceptor.Funcs{
		List: func(context.Context, client.WithWatch, client.ObjectList, ...client.ListOption) error {
			return errors.New("cache not started")
		},
	})
	if err := c.EnsureCredsFor(ctx, identity.ForApp("other", "tea-c"), "tea-c"); err != nil {
		t.Fatalf("a credential write with the App list unreadable: %v", err)
	}
	cfg := storedConfig(t, c)
	if !reflect.DeepEqual(cfg["storage"], stored) {
		t.Fatalf("storage = %v, want it left as %v", cfg["storage"], stored)
	}
	if !zotRepoGrantsWith(cfg, "tea-c/other", identity.ForApp("other", "tea-c").ZotUsername(), zotReadWriteActions, nil) {
		t.Fatal("the credential's grant was not written")
	}
}

// pushed is one tag push, oldest first.
type pushed struct{ tag, digest string }

// zotRetains is the set of digests Zot v2.1.22 keeps in repo under storage's
// retention, as pkg/retention decides it: the repository's policy is the
// FIRST whose repositories match it (policyManager.getRepoPolicy), each tag
// goes to the first keepTags entry whose pattern matches (getTagPolicy), and
// an entry keeps its mostRecentlyPushedCount newest tags (NewLatestPush). A
// manifest stays while any kept tag names it. The rendered block names
// repositories as "**", as "<workspace>/*", whose "*" doublestar matches
// within one path segment as path.Match does, or exactly, which is all this
// models; scripts/verify-zot-retention.py --kept-builds runs a block of this
// shape on the real registry.
func zotRetains(t *testing.T, storage map[string]any, repo string, pushes []pushed) map[string]bool {
	t.Helper()
	var policy map[string]any
	for _, p := range retentionPolicies(t, storage) {
		for _, r := range p["repositories"].([]any) {
			pattern := r.(string)
			if pattern != "**" && strings.ContainsAny(strings.TrimSuffix(pattern, "/*"), "*?[{\\") {
				t.Fatalf("repository pattern %q is a glob this model does not read", pattern)
			}
			matched, _ := path.Match(pattern, repo)
			if policy == nil && (pattern == "**" || matched) {
				policy = p
			}
		}
	}
	entries := policy["keepTags"].([]any)
	groups := make([][]pushed, len(entries))
	for _, push := range pushes {
		for i, e := range entries {
			pattern := e.(map[string]any)["patterns"].([]any)[0].(string)
			if regexp.MustCompile(pattern).MatchString(push.tag) {
				groups[i] = append(groups[i], push)
				break
			}
		}
	}
	kept := map[string]bool{}
	for i, group := range groups {
		n := int(entries[i].(map[string]any)["mostRecentlyPushedCount"].(float64))
		for _, push := range group[max(0, len(group)-n):] {
			kept[push.digest] = true
		}
	}
	return kept
}

// A Build Source carrier and a build cache share their workspace's glob, and
// keep exactly what the catch-all kept them: neither has a live- tag, so the
// pushed window decides, and both policies keep the newest five pushes.
func TestACarrierAndACacheKeepUnderTheirWorkspacesGlobWhatTheCatchAllKept(t *testing.T) {
	ctx := context.Background()
	carrier := keptApp("tea-pro", "builds", "15")
	carrier.Spec.Type = appv1alpha1.TypeBuildSource
	glob := keptBuildsCreds(t, keptApp("tea-pro", "web", "15"), carrier).desiredStorage(ctx)
	catchAll := keptBuildsCreds(t).desiredStorage(ctx)
	digest := func(n int) string { return fmt.Sprintf("sha256:%064d", n) }
	var builds, caches []pushed
	for n := 1; n <= 12; n++ {
		builds = append(builds, pushed{fmt.Sprintf("gen-%d", n), digest(n)})
		caches = append(caches, pushed{"cache", digest(100 + n)})
	}
	for repo, pushes := range map[string][]pushed{"tea-pro/builds": builds, "tea-pro/web_cache": caches} {
		got, want := zotRetains(t, glob, repo, pushes), zotRetains(t, catchAll, repo, pushes)
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s keeps %v under its workspace's glob, where the catch-all kept %v", repo, got, want)
		}
		if len(got) == 0 {
			t.Errorf("%s keeps nothing", repo)
		}
	}
}

// After 35 releases and a 36th build still rolling out, each plan keeps
// exactly its count of replaced builds that went live besides the serving
// one, as Render's "5 + current live build" reads (w41/m5), plus the rolling
// one; the serving build and the rolling build are kept whatever the count,
// and so is the build a rollback brings back.
func TestEachPlanKeepsItsBuildsAndNeverTheServingOrRollingOne(t *testing.T) {
	ctx := context.Background()
	c := keptBuildsCreds(t,
		keptApp("tea-hobby", "web", "5"), keptApp("tea-pro", "web", "15"),
		keptApp("tea-scale", "web", "30"), keptApp("tea-ent", "web", "30"),
		keptApp("tea-old", "web", ""),
	)
	storage := c.desiredStorage(ctx)
	digest := func(n int) string { return fmt.Sprintf("sha256:%064d", n) }
	const releases = 35
	var pushes []pushed
	for n := 1; n <= releases; n++ {
		// The build is pushed as gen-<n>, and live-<n> once its release runs.
		pushes = append(pushes, pushed{fmt.Sprintf("gen-%d", n), digest(n)}, pushed{fmt.Sprintf("live-%d", n), digest(n)})
	}
	rolling := releases + 1
	pushes = append(pushes, pushed{fmt.Sprintf("gen-%d", rolling), digest(rolling)})

	for repo, replaced := range map[string]int{
		"tea-hobby/web": 5, "tea-pro/web": 15, "tea-scale/web": 30, "tea-ent/web": 30,
		"tea-old/web": liveRetentionCount - 1, // no label: today's ten live builds
	} {
		kept := replaced + 1 // the serving build besides the replaced ones
		got := zotRetains(t, storage, repo, pushes)
		want := map[string]bool{digest(rolling): true}
		for n := releases - kept + 1; n <= releases; n++ {
			want[digest(n)] = true
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s keeps %d builds, want the serving build, the %d replaced ones before it and the rolling one", repo, len(got), replaced)
		}
		if !got[digest(releases)] || !got[digest(rolling)] {
			t.Errorf("%s lost the serving or the rolling build", repo)
		}

		// A rollback to the oldest kept build pushes live-<next> on it; it is
		// then the serving build, and stays.
		back := releases - kept + 1
		after := zotRetains(t, storage, repo, append(slices.Clone(pushes), pushed{fmt.Sprintf("live-%d", rolling+1), digest(back)}))
		if !after[digest(back)] {
			t.Errorf("%s removed the build a rollback serves", repo)
		}
	}
}

// storedTags is what a reading of pushes finds: each tag names the manifest
// of its latest push.
func storedTags(pushes []pushed) map[string]string {
	out := make(map[string]string, len(pushes))
	for _, p := range pushes {
		out[p.tag] = p.digest
	}
	return out
}

// A rollback to a build in the middle of the window releases it again as
// live-<next>, and the operator deletes the older live- tag naming it
// (SupersededLiveTags), so Zot's window of newest live- tags counts each build
// once: after the rollback each plan still keeps its count of replaced builds
// besides the serving one, Render's "5 + current live build" (w41/015).
func TestARollbackToAMiddleBuildKeepsThePlansCountOfReplacedBuilds(t *testing.T) {
	ctx := context.Background()
	c := keptBuildsCreds(t,
		keptApp("tea-hobby", "web", "5"), keptApp("tea-pro", "web", "15"),
		keptApp("tea-scale", "web", "30"), keptApp("tea-old", "web", ""),
	)
	storage := c.desiredStorage(ctx)
	digest := func(n int) string { return fmt.Sprintf("sha256:%064d", n) }
	const releases = 35
	var pushes []pushed
	for n := 1; n <= releases; n++ {
		pushes = append(pushes, pushed{fmt.Sprintf("gen-%d", n), digest(n)}, pushed{fmt.Sprintf("live-%d", n), digest(n)})
	}

	for repo, replaced := range map[string]int{
		"tea-hobby/web": 5, "tea-pro/web": 15, "tea-scale/web": 30,
		"tea-old/web": liveRetentionCount - 1, // no label: today's ten live builds
	} {
		// Release 36 rolls back to the build halfway into those kept.
		back := releases - replaced/2
		serving := fmt.Sprintf("live-%d", releases+1)
		rolled := append(slices.Clone(pushes), pushed{serving, digest(back)})
		if got := len(zotRetains(t, storage, repo, rolled)); got != replaced {
			t.Fatalf("%s: with both live- tags of build %d the window keeps %d builds, want %d: the rollback does not exercise the double count", repo, back, got, replaced)
		}

		older := SupersededLiveTags(storedTags(rolled), serving)
		if want := []string{fmt.Sprintf("live-%d", back)}; !slices.Equal(older, want) {
			t.Fatalf("%s: superseded tags = %v, want %v", repo, older, want)
		}
		cleaned := slices.DeleteFunc(slices.Clone(rolled), func(p pushed) bool { return slices.Contains(older, p.tag) })
		got := zotRetains(t, storage, repo, cleaned)
		// The serving build and the newest builds it replaced. The pushed
		// window's five gen- tags name builds among those already.
		want := map[string]bool{digest(back): true}
		for n := releases; len(want) < replaced+1; n-- {
			want[digest(n)] = true
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s keeps %d builds after the rollback to build %d, want the serving build and the %d replaced ones before it", repo, len(got), back, replaced)
		}
	}
}

// Only the other live- tags of the serving tag's build are superseded: its
// gen- tags, other builds' tags and the serving tag itself stay, and a reading
// that does not hold the serving tag supersedes nothing.
func TestSupersededLiveTagsAreTheOlderLiveTagsOfTheServingBuild(t *testing.T) {
	a, b := "sha256:"+strings.Repeat("a", 64), "sha256:"+strings.Repeat("b", 64)
	stored := map[string]string{
		"gen-3": a, "live-3": a, "live-5": a, // two earlier releases of build a
		"gen-4": b, "live-4": b,
		"live-6":       a, // the rollback to build a, serving
		"sha256-a.sig": a,
	}
	for newest, want := range map[string][]string{
		"live-6": {"live-3", "live-5"},
		"live-4": nil, // its build has no other live- tag
		"live-9": nil, // not in the reading
		"gen-3":  nil, // not a live- tag
	} {
		if got := SupersededLiveTags(stored, newest); !slices.Equal(got, want) {
			t.Errorf("SupersededLiveTags(%s) = %v, want %v", newest, got, want)
		}
	}
}

// The policies decode into the shape the typed block renders, so the stored
// document compares equal to a fresh rendering and setZotStorage is a no-op.
func TestDesiredStorageRoundTripsThroughTheSecret(t *testing.T) {
	c := keptBuildsCreds(t, keptApp("tea-a", "web", "15"))
	storage := c.desiredStorage(context.Background())
	raw, err := json.Marshal(map[string]any{"storage": storage})
	if err != nil {
		t.Fatal(err)
	}
	if setZotStorage(mustDecode(t, raw), c.desiredStorage(context.Background())) {
		t.Fatal("a stored per-plan block was rewritten")
	}
}
