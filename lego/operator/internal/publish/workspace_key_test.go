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

package publish

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/bex-co/bex/lego/operator/internal/identity"
)

const (
	keyedWorkspace = "tea-aaaaaaaaaaaaaaaaaaaa"
	builtImage     = "zot.bex-registry.svc:5000/tea-x/site:gen-3"
)

// storeJobs is every kind of Job that holds a key to the store, as the App
// reconciler asks for them with the workspace's own key, or the shared one.
func storeJobs(t *testing.T, workspace string, own bool) map[string]*batchv1.Job {
	t.Helper()
	base := testOptions()
	base.HelperImage, base.Workspace, base.AppNamespace, base.Image = testHelperImage, workspace, workspace, ""
	id := identity.ForApp(base.AppID, workspace)
	if own {
		base.Store, id = base.Store.OfWorkspace(workspace), id.OwnStatic()
	}
	with := func(change func(*Options)) Options { o := base; change(&o); return o }
	retained := func(o *Options) { o.SourcePrefix = id.StaticPrefix("rev-1") }
	purge, err := PurgeJob(base.AppID, base.AppUID, workspace, workspace, base.Store, base.Namespace, "", id.StaticAppPrefix()+"/")
	if err != nil {
		t.Fatal(err)
	}
	return map[string]*batchv1.Job{
		"a Dockerfile build":             PublishJob(with(func(o *Options) { o.Image = builtImage })),
		"a native build":                 PublishJob(with(func(o *Options) { o.Image, o.Carrier = builtImage, true })),
		"a direct publish":               PublishJob(with(func(o *Options) { o.Repo = "https://github.com/x/y" })),
		"a rollback":                     PublishJob(with(retained)),
		"an image pass":                  ImagesJob(with(func(o *Options) { o.PublishPath = "" }), 1, time.Unix(0, 0)),
		"a purge":                        purge,
		"a build without bex's image":    PublishJob(with(func(o *Options) { o.Image, o.HelperImage = builtImage, "" })),
		"a rollback without bex's image": PublishJob(with(func(o *Options) { retained(o); o.HelperImage = "" })),
	}
}

// keysOf is the Secrets c takes its environment from.
func keysOf(c corev1.Container) (names []string) {
	for _, e := range c.EnvFrom {
		if e.SecretRef != nil {
			names = append(names, e.SecretRef.Name)
		}
	}
	return names
}

// Every Job of a workspace with its own key holds that one alone, and names no
// place in the store but the workspace's own root.
func TestEveryStoreJobHoldsItsWorkspacesKeyAndStaysUnderItsRoot(t *testing.T) {
	for _, workspace := range []string{keyedWorkspace, "tea-bbbbbbbbbbbbbbbbbbbb"} {
		for name, job := range storeJobs(t, workspace, true) {
			pod, holders := job.Spec.Template.Spec, 0
			for _, c := range append(slices.Clone(pod.InitContainers), pod.Containers...) {
				keys := keysOf(c)
				if len(keys) > 0 {
					holders++
				}
				if len(keys) > 0 && !slices.Equal(keys, []string{"static-publish-" + workspace}) {
					t.Errorf("%s: %s holds %q", name, c.Name, keys)
				}
			}
			if holders == 0 {
				t.Errorf("%s: no step holds a key", name)
			}
			spec, err := json.Marshal(pod)
			if err != nil {
				t.Fatal(err)
			}
			if got := strings.ReplaceAll(string(spec), "st-"+workspace+"/", ""); strings.Contains(got, workspace+"/") {
				t.Errorf("%s names a place outside st-%s/", name, workspace)
			}
			if name != "a purge" && StoresUnder(job) != "st-"+workspace+"/mysite/rev-3/" {
				t.Errorf("%s stores under %q", name, StoresUnder(job))
			}
		}
	}
}

// No step that runs a customer's image holds a key, nor runs while one that
// does is running, in any kind of Job and with either kind of key. A native
// build's carrier is no customer's image: its programs are bex's own.
func TestNoStepOfACustomersImageRunsBesideAKey(t *testing.T) {
	for _, own := range []bool{true, false} {
		for name, job := range storeJobs(t, keyedWorkspace, own) {
			pod := job.Spec.Template.Spec
			if pod.ShareProcessNamespace != nil && *pod.ShareProcessNamespace {
				t.Errorf("%s: its steps share a process namespace", name)
			}
			for _, c := range append(slices.Clone(pod.InitContainers), pod.Containers...) {
				if c.Image == builtImage && len(keysOf(c)) > 0 {
					t.Errorf("%s: %s runs the built image with a key", name, c.Name)
				}
			}
			for _, c := range pod.InitContainers {
				if c.RestartPolicy != nil {
					t.Errorf("%s: %s goes on beside the steps after it", name, c.Name)
				}
			}
			beside := slices.ContainsFunc(pod.Containers, func(c corev1.Container) bool { return c.Image == builtImage })
			if beside && name != "a native build" {
				t.Errorf("%s: the built image runs beside the steps that hold a key", name)
			}
		}
	}
}

// Two workspaces' Jobs never hold one key, unless they share it.
func TestTwoWorkspacesHoldDifferentKeys(t *testing.T) {
	a, b := storeJobs(t, keyedWorkspace, true), storeJobs(t, "tea-bbbbbbbbbbbbbbbbbbbb", true)
	for name := range a {
		held := func(job *batchv1.Job) (keys []string) {
			for _, c := range append(slices.Clone(job.Spec.Template.Spec.InitContainers), job.Spec.Template.Spec.Containers...) {
				keys = append(keys, keysOf(c)...)
			}
			return keys
		}
		if of := held(a[name]); len(of) == 0 || slices.ContainsFunc(of, func(key string) bool { return slices.Contains(held(b[name]), key) }) {
			t.Errorf("%s: both workspaces hold one of %q", name, of)
		}
	}
}

// With the shared key a Job waits for no new key and stays where it was.
func TestTheSharedKeysJobsAreUnchanged(t *testing.T) {
	for name, job := range storeJobs(t, keyedWorkspace, false) {
		spec, err := json.Marshal(job)
		if err != nil {
			t.Fatal(err)
		}
		for _, added := range []string{"new-key-wait", "st-" + keyedWorkspace, "static-publish-" + keyedWorkspace} {
			if strings.Contains(string(spec), added) {
				t.Errorf("%s holds %q", name, added)
			}
		}
	}
}

// A revision's Job that stores under another root than this publish would is
// not taken for it: what it stored is not where the site is said to be. It goes,
// and the next look makes the right one.
func TestEnsureReplacesAJobThatStoresUnderAnotherRoot(t *testing.T) {
	ctx := context.Background()
	for name, helper := range map[string]string{"bex's image": testHelperImage, "aws-cli": ""} {
		for _, toOwn := range []bool{true, false} {
			o := testOptions()
			o.HelperImage, o.Workspace, o.Namespace = helper, keyedWorkspace, "bex-build"
			before, after := o, o
			if toOwn {
				after.Store = o.Store.OfWorkspace(keyedWorkspace)
			} else {
				before.Store = o.Store.OfWorkspace(keyedWorkspace)
			}
			done := PublishJob(before)
			done.Status.Conditions = []batchv1.JobCondition{{Type: batchv1.JobComplete, Status: corev1.ConditionTrue}}
			cl := fake.NewClientBuilder().WithObjects(done).WithStatusSubresource(&batchv1.Job{}).Build()
			after.Client = cl
			key := client.ObjectKeyFromObject(done)
			if obs, err := Ensure(ctx, after); err != nil || obs.Phase != PhasePublishing {
				t.Fatalf("%s, to its own root %t: %+v, %v; want it still publishing", name, toOwn, obs, err)
			}
			if err := cl.Get(ctx, key, &batchv1.Job{}); !apierrors.IsNotFound(err) {
				t.Fatalf("%s, to its own root %t: the other root's Job was kept: %v", name, toOwn, err)
			}
			if _, err := Ensure(ctx, after); err != nil {
				t.Fatal(err)
			}
			var job batchv1.Job
			if err := cl.Get(ctx, key, &job); err != nil || StoresUnder(&job) != after.Prefix() {
				t.Errorf("%s, to its own root %t: the new Job stores under %q (%v), want %q", name, toOwn, StoresUnder(&job), err, after.Prefix())
			}
		}
	}
}
