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
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

// retainedOptions restores mysite's rev-1 publication into rev-4 (w4/m197).
func retainedOptions() Options {
	o := testOptions()
	o.Image = ""
	o.PublishPath = "a-directory-that-no-longer-exists"
	o.SourcePrefix = "mysite/rev-1/"
	o.Revision = "rev-4"
	return o
}

func TestRetainedCopyJobNeverReadsTheImageOrPublishPath(t *testing.T) {
	o := retainedOptions()
	o.PullSecret = "bex-registry-pull"
	job := PublishJob(o)
	pod := job.Spec.Template.Spec
	if len(pod.InitContainers) != 1 || pod.InitContainers[0].Name != "fetch" {
		t.Fatalf("init containers = %+v, want one fetch step", pod.InitContainers)
	}
	fetch := pod.InitContainers[0]
	if fetch.Image != DefaultAWSCLIImage {
		t.Fatalf("fetch image = %q, want the pinned uploader image", fetch.Image)
	}
	env := map[string]string{}
	for _, e := range fetch.Env {
		env[e.Name] = e.Value
	}
	if env["SOURCE_URI"] != "s3://bex-static/mysite/rev-1/" || env["ENDPOINT"] != o.Store.Endpoint {
		t.Fatalf("fetch env = %v, want the retained rev-1 prefix on the configured store", env)
	}
	if strings.Contains(strings.Join(fetch.Command, " "), o.PublishPath) || env["PUBLISH_PATH"] != "" {
		t.Fatal("a retained copy must not consult the saved publish directory")
	}
	if len(fetch.EnvFrom) != 1 || fetch.EnvFrom[0].SecretRef.Name != o.Store.Secret {
		t.Fatalf("fetch envFrom = %+v, want the publish credential", fetch.EnvFrom)
	}
	if fetch.TerminationMessagePolicy == corev1.TerminationMessageFallbackToLogsOnError {
		t.Fatal("fetch holds object-store credentials and must not echo its logs")
	}
	if len(pod.ImagePullSecrets) != 0 {
		t.Fatal("a retained copy pulls only the public uploader image")
	}
	upload := pod.Containers[0]
	if got := strings.Join(upload.Args, " "); !strings.Contains(got, "s3://bex-static/mysite/rev-4/") {
		t.Fatalf("upload args = %q, want the new rev-4 prefix", got)
	}
	if job.Name != JobName("mysite", "rev-4") {
		t.Fatalf("job name = %q, want the new revision's publish Job", job.Name)
	}
}

func TestRetainedCopyValidation(t *testing.T) {
	ctx := context.Background()
	for name, tc := range map[string]struct {
		mutate func(*Options)
		want   string
	}{
		"image and source":        {func(o *Options) { o.Image = "img" }, "exactly one"},
		"repo and source":         {func(o *Options) { o.Repo = "https://github.com/x/y" }, "exactly one"},
		"another app's prefix":    {func(o *Options) { o.SourcePrefix = "othersite/rev-1/" }, "not one of this App's revisions"},
		"other workspace":         {func(o *Options) { o.Workspace = "tea-a"; o.SourcePrefix = "tea-b/mysite/rev-1/" }, "not one of this App's revisions"},
		"path escape":             {func(o *Options) { o.SourcePrefix = "mysite/rev-1/../../x/" }, "not one of this App's revisions"},
		"the revision being made": {func(o *Options) { o.SourcePrefix = "mysite/rev-4/" }, "the revision being published"},
	} {
		t.Run(name, func(t *testing.T) {
			o := retainedOptions()
			tc.mutate(&o)
			o.Client = fake.NewClientBuilder().Build()
			if _, err := Ensure(ctx, o); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Ensure = %v, want %q", err, tc.want)
			}
		})
	}
	for name, mutate := range map[string]func(*Options){
		"own bare root":    func(o *Options) { o.Workspace = "tea-a" },
		"own scoped root":  func(o *Options) { o.Workspace = "tea-a"; o.SourcePrefix = "tea-a/mysite/rev-1/" },
		"empty publishDir": func(o *Options) { o.PublishPath = "" },
	} {
		t.Run(name, func(t *testing.T) {
			o := retainedOptions()
			mutate(&o)
			o.Client = fake.NewClientBuilder().Build()
			if _, err := Ensure(ctx, o); err != nil {
				t.Fatalf("Ensure = %v, want an accepted retained copy", err)
			}
		})
	}
}

// runFetch executes the fetch container's own script against a fake aws CLI
// that serves the object store from a local directory — the actual consumer,
// not the generated options. It returns the staged files, the termination
// message, and the exit code.
func runFetch(t *testing.T, store map[string]string, awsFails bool) ([]string, string, int) {
	t.Helper()
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("no sh")
	}
	dir := t.TempDir()
	out, bin, bucket := filepath.Join(dir, "out"), filepath.Join(dir, "bin"), filepath.Join(dir, "bucket")
	for _, d := range []string{out, bin, bucket} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for key, body := range store {
		p := filepath.Join(bucket, key)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// aws s3 sync s3://<bucket>/<prefix> <dest> ...: copy the prefix's objects;
	// a missing prefix syncs nothing, exactly like S3.
	awsStub := "#!/bin/sh\n"
	if awsFails {
		awsStub += "echo 'AccessDenied' >&2; exit 1\n"
	} else {
		awsStub += `src="${3#s3://bex-static/}"; [ -d "$BUCKET/$src" ] && cp -R "$BUCKET/$src". "$4"/; exit 0` + "\n"
	}
	if err := os.WriteFile(filepath.Join(bin, "aws"), []byte(awsStub), 0o755); err != nil {
		t.Fatal(err)
	}
	fetch := PublishJob(retainedOptions()).Spec.Template.Spec.InitContainers[0]
	term := filepath.Join(dir, "termination-log")
	script := strings.ReplaceAll(fetch.Command[2], outMount, out)
	script = strings.ReplaceAll(script, "/dev/termination-log", term)
	cmd := exec.Command("sh", "-c", script)
	cmd.Env = []string{"PATH=" + bin + ":" + os.Getenv("PATH"), "BUCKET=" + bucket}
	for _, e := range fetch.Env {
		cmd.Env = append(cmd.Env, e.Name+"="+e.Value)
	}
	code := 0
	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			t.Fatal(err)
		}
		code = exit.ExitCode()
	}
	entries, _ := os.ReadDir(out)
	staged := make([]string, 0, len(entries))
	for _, e := range entries {
		staged = append(staged, e.Name())
	}
	msg, _ := os.ReadFile(term)
	return staged, strings.TrimSpace(string(msg)), code
}

func TestRetainedFetchStagesTheTargetsPublishedFiles(t *testing.T) {
	staged, msg, code := runFetch(t, map[string]string{
		"mysite/rev-1/index.html": "qa-a79-v1\n",
		"mysite/rev-3/index.html": "qa-a79-v2\n",
	}, false)
	if code != 0 || msg != "" || len(staged) != 1 || staged[0] != "index.html" {
		t.Fatalf("fetch = staged %v, msg %q, exit %d; want rev-1's index.html", staged, msg, code)
	}
}

// Restoring nothing must fail in its own words; an empty upload would
// otherwise publish a blank site and report it Live.
func TestRetainedFetchRefusesAnEmptyOrMissingSource(t *testing.T) {
	staged, msg, code := runFetch(t, map[string]string{"mysite/rev-3/index.html": "v2"}, false)
	if code == 0 || len(staged) != 0 || !strings.Contains(msg, "mysite/rev-1/ is empty or no longer available") {
		t.Fatalf("fetch = staged %v, msg %q, exit %d; want a named empty-source failure", staged, msg, code)
	}
}

func TestRetainedFetchStoreFailureIsAPlatformFault(t *testing.T) {
	_, msg, code := runFetch(t, map[string]string{"mysite/rev-1/index.html": "v1"}, true)
	if code == 0 || !strings.Contains(msg, "could not be read from the static-site store") || strings.Contains(msg, "AccessDenied") {
		t.Fatalf("fetch = msg %q, exit %d; want the fixed platform-fault line, never aws-cli's output", msg, code)
	}
}

// With bex's image a retained copy is one step that copies the publication in
// the store: nothing is staged, downloaded or re-encoded, no image is pulled
// with the registry credential, and the step holds the publish credential as
// the fetch did, writing only fixed sentences. It keeps the fetch's name, so
// its failures read as the fetch's did, and reads and writes no file.
func TestRetainedCopyWithBexsImageCopiesInTheStore(t *testing.T) {
	o := retainedOptions()
	o.PullSecret = "bex-registry-pull"
	o.HelperImage = testHelperImage
	job := PublishJob(o)
	pod := job.Spec.Template.Spec
	if len(pod.InitContainers) != 0 || len(pod.Containers) != 1 || pod.Containers[0].Name != "fetch" {
		t.Fatalf("pod = init %v, containers %v; want one fetch step", containerNames(pod.InitContainers), containerNames(pod.Containers))
	}
	step := pod.Containers[0]
	want := []string{PublishBinary, "copy", "-endpoint", o.Store.Endpoint, "-bucket", "bex-static",
		"-source", "mysite/rev-1/", "-prefix", "mysite/rev-4/", "-termination-log", "/dev/termination-log"}
	if step.Image != testHelperImage || !slices.Equal(step.Command, want) {
		t.Fatalf("step runs %s %q, want bex's image's %q", step.Image, step.Command, want)
	}
	if strings.Contains(strings.Join(step.Command, " "), o.PublishPath) || len(step.VolumeMounts) != 0 {
		t.Fatal("a retained copy must not consult the saved publish directory or a volume")
	}
	if len(step.EnvFrom) != 1 || step.EnvFrom[0].SecretRef.Name != o.Store.Secret || step.TerminationMessagePolicy == corev1.TerminationMessageFallbackToLogsOnError {
		t.Fatalf("step envFrom %+v, policy %q; want the publish credential and no log echo", step.EnvFrom, step.TerminationMessagePolicy)
	}
	sc := step.SecurityContext
	if sc == nil || sc.RunAsNonRoot == nil || !*sc.RunAsNonRoot || sc.ReadOnlyRootFilesystem == nil || !*sc.ReadOnlyRootFilesystem ||
		sc.Capabilities == nil || !slices.Equal(sc.Capabilities.Drop, []corev1.Capability{"ALL"}) {
		t.Fatalf("step security context = %+v, want non-root, read-only, every capability dropped", sc)
	}
	if len(pod.ImagePullSecrets) != 0 {
		t.Fatal("a retained copy pulls only bex's public image")
	}
	// bex-build-job-shape admits no pod without a volume.
	if len(pod.Volumes) != 1 || pod.Volumes[0].EmptyDir == nil || pod.Volumes[0].EmptyDir.SizeLimit == nil {
		t.Fatalf("volumes = %+v, want one bounded emptyDir", pod.Volumes)
	}
	if job.Name != JobName("mysite", "rev-4") || *job.Spec.ActiveDeadlineSeconds != int64(publishTimeout.Seconds()) {
		t.Fatalf("job %q deadline %d, want the revision's publish Job with no variants budget", job.Name, *job.Spec.ActiveDeadlineSeconds)
	}
}

// The copy's own sentences reach the deploy as the fetch's did: an empty
// source is named, under the fetch's step name.
func TestRetainedCopyFailureReadsAsTheFetchsDid(t *testing.T) {
	ctx := context.Background()
	o := retainedOptions()
	o.HelperImage = testHelperImage
	cl := fake.NewClientBuilder().Build()
	o.Client = cl
	if _, err := Ensure(ctx, o); err != nil {
		t.Fatal(err)
	}
	job := &batchv1.Job{}
	if err := cl.Get(ctx, client.ObjectKeyFromObject(PublishJob(o)), job); err != nil {
		t.Fatal(err)
	}
	job.Status.Conditions = []batchv1.JobCondition{{Type: batchv1.JobFailed, Status: corev1.ConditionTrue, Reason: "BackoffLimitExceeded"}}
	if err := cl.Status().Update(ctx, job); err != nil {
		t.Fatal(err)
	}
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: job.Name + "-abcde", Namespace: job.Namespace, Labels: map[string]string{jobNameLabel: job.Name}},
		Status: corev1.PodStatus{ContainerStatuses: []corev1.ContainerStatus{{
			Name: "fetch",
			State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{
				ExitCode: 3, Message: "the retained publication mysite/rev-1/ is empty or no longer available, so there is nothing to restore\n",
			}},
		}}},
	}
	if err := cl.Create(ctx, pod); err != nil {
		t.Fatal(err)
	}
	obs, err := Ensure(ctx, o)
	if err != nil {
		t.Fatal(err)
	}
	if want := "fetch: the retained publication mysite/rev-1/ is empty or no longer available, so there is nothing to restore (exit 3)"; obs.Phase != PhaseFailed || obs.Message != want || obs.UserError {
		t.Fatalf("observation = %+v, want %q as a platform-side failure", obs, want)
	}
}

// A revision's Job the fetch staged keeps its place when the operator that
// copies in the store takes over: both are the fetch's stage, so neither is
// deleted for staging another way.
func TestARetainedCopyJobIsTheFetchsStage(t *testing.T) {
	ctx := context.Background()
	o := retainedOptions()
	cl := fake.NewClientBuilder().Build()
	o.Client = cl
	if _, err := Ensure(ctx, o); err != nil {
		t.Fatal(err)
	}
	o.HelperImage = testHelperImage
	if stageStep(PublishJob(o)) != "fetch" {
		t.Fatalf("stage of a copy Job = %q, want fetch", stageStep(PublishJob(o)))
	}
	if _, err := Ensure(ctx, o); err != nil {
		t.Fatal(err)
	}
	job := &batchv1.Job{}
	if err := cl.Get(ctx, client.ObjectKeyFromObject(PublishJob(o)), job); err != nil {
		t.Fatalf("the fetch's Job was deleted: %v", err)
	}
	if len(job.Spec.Template.Spec.InitContainers) != 1 {
		t.Fatal("the fetch's Job was replaced")
	}
}
