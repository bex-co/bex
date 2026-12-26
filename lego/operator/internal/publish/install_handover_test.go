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
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

// w6/m786: Render installs a static site's dependencies before it reports
// its publish directory, with no build command (Anaxagorius/S.I.R.E.#24). A
// direct publish whose root directory holds a package.json or a Gemfile
// stages and uploads nothing and exits with the hand-over code, before the
// publish directory is checked, so a missing one still hands over. A site
// with neither, one whose manifest is only inside its publish directory, and
// one publishing its root directory publish as before; a root directory that
// does not exist still fails in Render's line.
func TestDirectPublishHandsAManifestSiteToTheBuild(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	fixtureRepo(t, repo, "main", map[string]string{
		"npm/package.json":             "{}",
		"npm/build/index.html":         "built\n",
		"gems/Gemfile":                 "source 'https://rubygems.org'\n",
		"gems/_site/index.html":        "site\n",
		"raw/public/index.html":        "raw\n",
		"nested/public/package.json":   "{}",
		"nested/public/index.html":     "nested\n",
		"vite/package.json":            "{}",
		"vite/index.html":              "source\n",
		"rootpublish/package.json":     "{}",
		"rootpublish/index.html":       "root\n",
		"rootpublish/node_modules/.ok": "",
	})

	for _, tc := range []struct {
		name, rootDir, publishPath string
		code                       int
		staged                     string // a file the upload would carry, "" for none
	}{
		{name: "package.json", rootDir: "npm", publishPath: "build", code: installHandoverExit},
		{name: "Gemfile", rootDir: "gems", publishPath: "_site", code: installHandoverExit},
		{name: "a publish directory the install has yet to make", rootDir: "vite", publishPath: "dist", code: installHandoverExit},
		{name: "no manifest", rootDir: "raw", publishPath: "public", staged: "index.html"},
		{name: "a manifest only in the publish directory", rootDir: "nested", publishPath: "public", staged: "package.json"},
		{name: "a root publish path", rootDir: "rootpublish", publishPath: ".", staged: "package.json"},
		{name: "a root publish path spelled ./", rootDir: "rootpublish", publishPath: "./", staged: "index.html"},
		{name: "a missing root directory", rootDir: "gone", publishPath: "dist", code: missingDirectoryExit},
	} {
		o := testOptions()
		o.Image, o.Repo, o.Ref, o.RootDir, o.PublishPath = "", "file://"+repo, "main", tc.rootDir, tc.publishPath
		run := filepath.Join(root, strings.ReplaceAll(tc.name, " ", "-"))
		if err := os.MkdirAll(run, 0o755); err != nil {
			t.Fatal(err)
		}
		out, msg, code := runClone(t, run, o)
		if code != tc.code {
			t.Errorf("%s: exit %d (%q), want %d", tc.name, code, msg, tc.code)
			continue
		}
		// A hand-over is no failure after the checkout: its build clones
		// again and says git's output itself (w41/038).
		if code == installHandoverExit && strings.Contains(msg, checkedOutMark) {
			t.Errorf("%s: the hand-over's message %q marks the checkout", tc.name, msg)
		}
		entries, err := os.ReadDir(out)
		if err != nil {
			t.Fatal(err)
		}
		if tc.staged == "" && len(entries) != 0 {
			t.Errorf("%s: staged %d entries, want nothing uploaded", tc.name, len(entries))
		}
		if tc.staged != "" {
			if _, err := os.Stat(filepath.Join(out, tc.staged)); err != nil {
				t.Errorf("%s: %s not staged: %v", tc.name, tc.staged, err)
			}
		}
	}
}

// w6/m786: the reconciler hears a hand-over as its own phase, never a
// failure: from a pod whose clone step exited with the code while the Job
// still runs, and from the Job its pod failure policy failed. It carries the
// clone's start, where the site's build began.
func TestEnsureReportsAHandOverWithItsCloneStart(t *testing.T) {
	ctx := context.Background()
	started := metav1.NewTime(time.Date(2026, 12, 5, 9, 0, 1, 0, time.UTC))
	o := testOptions()
	o.Image, o.Repo = "", "https://github.com/bex-co/site"
	cl := fake.NewClientBuilder().Build()
	o.Client = cl
	if _, err := Ensure(ctx, o); err != nil {
		t.Fatalf("Ensure: %v", err)
	}
	job := &batchv1.Job{}
	if err := cl.Get(ctx, client.ObjectKeyFromObject(PublishJob(o)), job); err != nil {
		t.Fatalf("get dispatched Job: %v", err)
	}
	rules := job.Spec.PodFailurePolicy
	if rules == nil || len(rules.Rules) != 1 || rules.Rules[0].Action != batchv1.PodFailurePolicyActionFailJob ||
		*rules.Rules[0].OnExitCodes.ContainerName != cloneStep || !slices.Contains(rules.Rules[0].OnExitCodes.Values, installHandoverExit) {
		t.Fatalf("pod failure policy = %+v; want a hand-over to end the Job without a second clone", rules)
	}
	addJobPod(t, cl, job, "handed-over", "node-1", &corev1.ContainerStatus{
		Name: cloneStep, State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{
			ExitCode: installHandoverExit, StartedAt: started, FinishedAt: metav1.NewTime(started.Add(3 * time.Second)),
		}},
	})
	for _, state := range []string{"running", "failed"} {
		if state == "failed" {
			job.Status.Conditions = []batchv1.JobCondition{{Type: batchv1.JobFailed, Status: corev1.ConditionTrue, Reason: batchv1.JobReasonPodFailurePolicy}}
			if err := cl.Status().Update(ctx, job); err != nil {
				t.Fatalf("fail Job: %v", err)
			}
		}
		obs, err := Ensure(ctx, o)
		if err != nil || obs.Phase != PhaseHandedOver || !obs.StartedAt.Equal(started.Time) || obs.UserError || obs.Message != "" {
			t.Fatalf("%s Job: Ensure = %+v, %v; want a hand-over from %v", state, obs, err, started)
		}
	}

	// Its pod swept, the Job's own verdict still reads as the hand-over.
	swept := testOptions()
	swept.Image, swept.Repo, swept.Revision = "", o.Repo, "rev-4"
	swept.Client = cl
	if _, err := Ensure(ctx, swept); err != nil {
		t.Fatalf("Ensure: %v", err)
	}
	lone := &batchv1.Job{}
	if err := cl.Get(ctx, client.ObjectKeyFromObject(PublishJob(swept)), lone); err != nil {
		t.Fatalf("get dispatched Job: %v", err)
	}
	lone.Status.Conditions = []batchv1.JobCondition{{Type: batchv1.JobFailed, Status: corev1.ConditionTrue, Reason: batchv1.JobReasonPodFailurePolicy}}
	if err := cl.Status().Update(ctx, lone); err != nil {
		t.Fatalf("fail Job: %v", err)
	}
	if obs, err := Ensure(ctx, swept); err != nil || obs.Phase != PhaseHandedOver || !obs.StartedAt.IsZero() {
		t.Fatalf("a hand-over with no pod left = %+v, %v; want a hand-over with no clone start", obs, err)
	}

	for name, extract := range map[string]Options{"extract": testOptions(), "fetch": retainedOptions()} {
		if PublishJob(extract).Spec.PodFailurePolicy != nil {
			t.Errorf("%s publish carries a pod failure policy; only a clone hands over", name)
		}
	}
}

// w6/m786: the handed-over release publishes under the same revision, so its
// extract finds the clone's Job under its name. Ensure removes that Job and
// creates its own on the next pass, never reading the clone as its outcome.
func TestExtractReplacesTheHandedOverCloneJob(t *testing.T) {
	ctx := context.Background()
	clone := testOptions()
	clone.Image, clone.Repo = "", "https://github.com/bex-co/site"
	cl := fake.NewClientBuilder().Build()
	clone.Client = cl
	if _, err := Ensure(ctx, clone); err != nil {
		t.Fatalf("Ensure clone: %v", err)
	}
	probe := &batchv1.Job{}
	key := client.ObjectKeyFromObject(PublishJob(clone))
	if err := cl.Get(ctx, key, probe); err != nil {
		t.Fatalf("get clone Job: %v", err)
	}
	probe.Status.Conditions = []batchv1.JobCondition{{Type: batchv1.JobFailed, Status: corev1.ConditionTrue, Reason: batchv1.JobReasonPodFailurePolicy}}
	if err := cl.Status().Update(ctx, probe); err != nil {
		t.Fatalf("fail clone Job: %v", err)
	}

	extract := testOptions()
	extract.Client = cl
	if obs, err := Ensure(ctx, extract); err != nil || obs.Phase != PhasePublishing {
		t.Fatalf("extract over the clone's Job = %+v, %v; want it in flight", obs, err)
	}
	if err := cl.Get(ctx, key, &batchv1.Job{}); !apierrors.IsNotFound(err) {
		t.Fatalf("the clone's Job = %v; want it removed", err)
	}
	if obs, err := Ensure(ctx, extract); err != nil || obs.Phase != PhasePublishing {
		t.Fatalf("extract = %+v, %v; want its own Job in flight", obs, err)
	}
	job := &batchv1.Job{}
	if err := cl.Get(ctx, key, job); err != nil || stageStep(job) != "extract" {
		t.Fatalf("Job under the revision's name stages by %q (%v); want extract", stageStep(job), err)
	}
}
