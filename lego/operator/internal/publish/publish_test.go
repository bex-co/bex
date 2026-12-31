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
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/validation"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/bex-co/bex/lego/operator/internal/execution"
	"github.com/bex-co/bex/lego/operator/internal/execution/executiontest"
	"github.com/bex-co/bex/lego/operator/internal/identity"
	"github.com/bex-co/bex/lego/types/renderlog"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func testOptions() Options {
	return Options{
		Image:       "zot.bex-registry.svc:5000/mysite:gen-3",
		PublishPath: "dist",
		AppID:       "mysite",
		AppUID:      "uid-mysite",
		Revision:    "rev-3",
		Store: Store{
			Bucket:   "bex-static",
			Endpoint: "https://s3.eu-central-2.wasabisys.com",
			Secret:   "bex-static-publish-s3",
		},
		Namespace: "bex-system",
	}
}

func TestStoreConfigured(t *testing.T) {
	cases := []struct {
		name string
		s    Store
		want bool
	}{
		{"all set", Store{Bucket: "b", Endpoint: "e", Secret: "s"}, true},
		{"no bucket", Store{Endpoint: "e", Secret: "s"}, false},
		{"no endpoint", Store{Bucket: "b", Secret: "s"}, false},
		{"no secret", Store{Bucket: "b", Endpoint: "e"}, false},
		{"empty", Store{}, false},
	}
	for _, c := range cases {
		if got := c.s.Configured(); got != c.want {
			t.Errorf("%s: Configured() = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestCredentialBearingPublishImagesAreDigestPinned(t *testing.T) {
	for name, image := range map[string]string{"aws": DefaultAWSCLIImage, "git": DefaultGitImage} {
		if !strings.Contains(image, "@sha256:") {
			t.Errorf("%s image is mutable: %q", name, image)
		}
	}
}

func TestPrefixAndDest(t *testing.T) {
	o := testOptions()
	if got := o.Prefix(); got != "mysite/rev-3/" {
		t.Errorf("Prefix() = %q, want mysite/rev-3/", got)
	}
	if got := o.destURI(); got != "s3://bex-static/mysite/rev-3/" {
		t.Errorf("destURI() = %q, want s3://bex-static/mysite/rev-3/", got)
	}
}

func TestPrefixWorkspaceScoped(t *testing.T) {
	o := testOptions()
	o.Workspace = "tea-aaaaaaaaaaaaaaaaaaaa"
	if got, want := o.Prefix(), "tea-aaaaaaaaaaaaaaaaaaaa/mysite/rev-3/"; got != want {
		t.Errorf("Prefix() = %q, want %q", got, want)
	}
	o.Workspace = ""
	if got, want := o.Prefix(), "mysite/rev-3/"; got != want {
		t.Errorf("unlabeled Prefix() = %q, want %q", got, want)
	}
}

// testPurgeJob is the purge Job of one App lifetime in testOptions' store.
func testPurgeJob(t *testing.T, app, uid, workspace string, prefixes ...string) *batchv1.Job {
	t.Helper()
	job, err := PurgeJob(app, uid, workspace, workspace, testOptions().Store, "bex-system", "", "", prefixes...)
	if err != nil {
		t.Fatal(err)
	}
	return job
}

// TestPurgeJobNameBoundary pins Kubernetes' 63-char DNS-label cap for the
// terminal static-site purge Job (w4/064). Parent length 48 still fits the
// short form; 49+ must use the budgeted fallback (44-char parent + 12-hex
// UID hash), never the old %.45s off-by-one that produced 64-char names.
func TestPurgeJobNameBoundary(t *testing.T) {
	const uid = "15c840e0-ff4c-46bf-aec6-b7de5dfa78e9"
	const otherUID = "aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee"

	for _, n := range []int{48, 49, 50, 63} {
		parent := strings.Repeat("a", n)
		job := testPurgeJob(t, parent, uid, "tea-aaaaaaaaaaaaaaaaaaaa")
		name := job.Name
		if len(name) > 63 {
			t.Errorf("parent length %d: Job name %q is %d chars, want ≤63", n, name, len(name))
		}
		if errs := validation.IsDNS1123Label(name); len(errs) > 0 {
			t.Errorf("parent length %d: Job name %q is not a DNS label: %v", n, name, errs)
		}
		if n == 48 {
			if len(name) != 63 {
				t.Errorf("parent length 48: want short-form length 63, got %d (%q)", len(name), name)
			}
			if !strings.HasPrefix(name, "purge-"+parent+"-") {
				t.Errorf("parent length 48: short form must keep the full parent, got %q", name)
			}
		}
		if n >= 49 {
			if !strings.HasPrefix(name, "purge-") || len(name) != 63 {
				t.Errorf("parent length %d: fallback must be exactly 63 chars, got %d (%q)", n, len(name), name)
			}
			// 6 ("purge-") + 44 (parent budget) + 1 ("-") + 12 (hex) = 63
			if got := name[len("purge-") : len("purge-")+44]; got != parent[:44] {
				t.Errorf("parent length %d: truncated parent = %q, want %q", n, got, parent[:44])
			}
		}
	}

	// Real tenant-prefixed static-site shape from the live 064 fixture (50 chars).
	tenantParent := "tea-d98210cbbpdc73dcrkvg-qa-20260911-b83d2f-static"
	if len(tenantParent) != 50 {
		t.Fatalf("fixture parent length = %d, want 50", len(tenantParent))
	}
	a := testPurgeJob(t, tenantParent, uid, "tea-d98210cbbpdc73dcrkvg")
	b := testPurgeJob(t, tenantParent, uid, "tea-d98210cbbpdc73dcrkvg")
	c := testPurgeJob(t, tenantParent, otherUID, "tea-d98210cbbpdc73dcrkvg")
	if len(a.Name) > 63 {
		t.Errorf("tenant-prefixed Job name %q is %d chars, want ≤63", a.Name, len(a.Name))
	}
	if errs := validation.IsDNS1123Label(a.Name); len(errs) > 0 {
		t.Errorf("tenant-prefixed Job name %q is not a DNS label: %v", a.Name, errs)
	}
	if a.Name != b.Name {
		t.Errorf("same UID must be deterministic: %q vs %q", a.Name, b.Name)
	}
	if a.Name == c.Name {
		t.Errorf("different UIDs must produce distinct Job names, both %q", a.Name)
	}

	// Short parents keep the untruncated form (UID separation via 8 hex).
	short := testPurgeJob(t, "web", uid, "tea-aaaaaaaaaaaaaaaaaaaa")
	if wantPrefix := "purge-web-"; !strings.HasPrefix(short.Name, wantPrefix) || len(short.Name) != len(wantPrefix)+8 {
		t.Errorf("short parent name = %q, want purge-web-<8hex>", short.Name)
	}
}

// runPurge runs the purge Job's own command as the kubelet starts it, with a
// stub aws that fails on the root failOn. It returns the arguments of every aws
// call and the Job's exit code.
func runPurge(t *testing.T, job *batchv1.Job, failOn string) ([][]string, int) {
	t.Helper()
	dir := t.TempDir()
	calls := filepath.Join(dir, "calls")
	// Each argument ends with NUL, and each call with a newline and NUL.
	const stub = `#!/bin/sh
printf '%s\0' "$@" >>"$CALLS"; printf '\n\0' >>"$CALLS"
[ "$3" != "$FAIL_ON" ] || exit 7
`
	if err := os.WriteFile(filepath.Join(dir, "aws"), []byte(stub), 0o755); err != nil {
		t.Fatal(err)
	}
	purge := job.Spec.Template.Spec.Containers[0]
	env := map[string]string{}
	for _, e := range purge.Env {
		env[e.Name] = executiontest.Expand(e.Value, env)
	}
	command := make([]string, len(purge.Command))
	for i, arg := range purge.Command {
		command[i] = executiontest.Expand(arg, env)
	}
	cmd := exec.Command(command[0], command[1:]...)
	cmd.Env = []string{"PATH=" + dir + ":" + os.Getenv("PATH"), "CALLS=" + calls, "FAIL_ON=" + failOn}
	for name, value := range env {
		cmd.Env = append(cmd.Env, name+"="+value)
	}
	code := 0
	if out, err := cmd.CombinedOutput(); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			t.Fatalf("%v: %s", err, out)
		}
		code = exit.ExitCode()
	}
	recorded, err := os.ReadFile(calls)
	if err != nil {
		t.Fatalf("the purge made no aws call: %v", err)
	}
	var got [][]string
	for call := range strings.SplitSeq(strings.TrimSuffix(string(recorded), "\n\x00"), "\n\x00") {
		got = append(got, strings.Split(strings.TrimSuffix(call, "\x00"), "\x00"))
	}
	return got, code
}

// purgeCall is the one aws call that deletes prefix from testOptions' store.
func purgeCall(prefix string) []string {
	store := testOptions().Store
	return []string{"s3", "rm", "s3://" + store.Bucket + "/" + prefix, "--recursive", "--endpoint-url", store.Endpoint}
}

func TestPurgeJobHitsOnlyOwningPrefixes(t *testing.T) {
	const ws = "tea-aaaaaaaaaaaaaaaaaaaa"
	for _, tc := range []struct {
		name, workspace string
		prefixes, want  []string
	}{
		{"the prefix it is given", ws, []string{ws + "/web/"}, []string{ws + "/web/"}},
		{"both roots of a site labeled after it was published", ws, []string{ws + "/web/", "web/"}, []string{ws + "/web/", "web/"}},
		{"no prefix is the App's own root", ws, nil, []string{ws + "/web/"}},
		{"no prefix is an unlabeled App's own root", "", nil, []string{"web/"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			want := make([][]string, 0, len(tc.want))
			for _, prefix := range tc.want {
				want = append(want, purgeCall(prefix))
			}
			if got, code := runPurge(t, testPurgeJob(t, "web", "uid-a", tc.workspace, tc.prefixes...), ""); code != 0 || !reflect.DeepEqual(got, want) {
				t.Errorf("aws calls = %q, exit %d; want %q", got, code, want)
			}
		})
	}
}

// A prefix is data: aws gets every character of it, whatever a shell or the
// kubelet would read into it.
func TestPurgeJobHandsAWSEachPrefixWhole(t *testing.T) {
	for name, prefix := range map[string]string{
		"separator":            "web; touch MADE #/",
		"command substitution": "$(touch MADE)/",
		"backquotes":           "`touch MADE`/",
		"quotes and globs":     `a "quoted" 'name' \ * ?/`,
		"variables":            "a$$b/$(ENDPOINT)/${ENDPOINT}/",
	} {
		t.Run(name, func(t *testing.T) {
			made := filepath.Join(t.TempDir(), "made")
			prefix := strings.ReplaceAll(prefix, "MADE", made)
			got, code := runPurge(t, testPurgeJob(t, "web", "uid-a", "", prefix, "web/"), "")
			if want := [][]string{purgeCall(prefix), purgeCall("web/")}; code != 0 || !reflect.DeepEqual(got, want) {
				t.Errorf("aws calls = %q, exit %d; want %q", got, code, want)
			}
			if _, err := os.Stat(made); !os.IsNotExist(err) {
				t.Fatalf("the purge made a file (stat: %v)", err)
			}
		})
	}
}

// The Job's exit status is the first failure's, so the finalizer never reads a
// purge that left a root behind as complete.
func TestPurgeJobStopsAtItsFirstFailure(t *testing.T) {
	const failing = "s3://bex-static/first/"
	got, code := runPurge(t, testPurgeJob(t, "web", "uid-a", "", "first/", "second/"), failing)
	if want := [][]string{purgeCall("first/")}; code != 7 || !reflect.DeepEqual(got, want) {
		t.Errorf("aws calls = %q, exit %d; want %q and aws's own status 7", got, code, want)
	}
	got, code = runPurge(t, testPurgeJob(t, "web", "uid-a", "", "zeroth/", "first/"), failing)
	if want := [][]string{purgeCall("zeroth/"), purgeCall("first/")}; code != 7 || !reflect.DeepEqual(got, want) {
		t.Errorf("aws calls = %q, exit %d; want %q and aws's own status 7", got, code, want)
	}
}

// Every static site shares one bucket, so a prefix that names no App makes no
// Job at all, whatever the other prefixes are.
func TestPurgeJobRefusesAPrefixThatNamesNoApp(t *testing.T) {
	store := testOptions().Store
	for _, prefixes := range [][]string{{""}, {"/"}, {"//"}, {" "}, {" /"}, {"web/", ""}, {"", "web/"}} {
		if job, err := PurgeJob("web", "uid-a", "", "default", store, "bex-system", "", "", prefixes...); err == nil || job != nil {
			t.Errorf("prefixes %q: Job returned %t, err %v; want a refusal", prefixes, job != nil, err)
		}
	}
	if job, err := PurgeJob("", "uid-a", "", "default", store, "bex-system", "", ""); err == nil || job != nil {
		t.Errorf("no App name and no prefix: Job returned %t, err %v; want a refusal", job != nil, err)
	}
}

// TestPurgeJobSatisfiesBuildJobShapePolicy pins the two bex-build-job-shape
// ValidatingAdmissionPolicy (deploy/gitops/base/operator-workload-admission.yaml)
// requirements a bare purge Job silently failed: it must declare at least one
// emptyDir/non-crown-Secret volume, and no container may allow privilege
// escalation or add capabilities. A Job that regresses on either fails to
// create in bex-build, and the App finalizer that creates it retries forever
// (observed live 2026-08: qa-* static-site Apps stuck Terminating for days).
func TestPurgeJobSatisfiesBuildJobShapePolicy(t *testing.T) {
	job := testPurgeJob(t, "web", "uid-a", "tea-aaaaaaaaaaaaaaaaaaaa", "tea-aaaaaaaaaaaaaaaaaaaa/web/")

	spec := job.Spec.Template.Spec
	if len(spec.Volumes) == 0 {
		t.Fatal("purge Job declares no volumes; bex-build-job-shape requires has(pod.volumes)")
	}
	crownSecrets := map[string]bool{"bex-kubeconfig": true, "bex-ca": true, "bex-etcd": true, "bex-proxy": true, "bex-sa": true}
	for _, v := range spec.Volumes {
		switch {
		case v.EmptyDir != nil:
		case v.Secret != nil:
			if crownSecrets[v.Secret.SecretName] {
				t.Errorf("volume %q mounts a crown Secret %q; bex-build-job-shape forbids it", v.Name, v.Secret.SecretName)
			}
		default:
			t.Errorf("volume %q is neither emptyDir nor secret; bex-build-job-shape forbids it", v.Name)
		}
	}

	for _, c := range spec.Containers {
		sc := c.SecurityContext
		if sc != nil && sc.AllowPrivilegeEscalation != nil && *sc.AllowPrivilegeEscalation {
			t.Errorf("container %q allows privilege escalation; bex-build-job-shape forbids it", c.Name)
		}
		if sc != nil && sc.Capabilities != nil && len(sc.Capabilities.Add) > 0 {
			t.Errorf("container %q adds capabilities %v; bex-build-job-shape forbids it for non-buildkit containers", c.Name, sc.Capabilities.Add)
		}
	}
}

func TestPublishJobShape(t *testing.T) {
	job := PublishJob(testOptions())

	if job.Name != "pub-mysite-rev-3" {
		t.Errorf("job name = %q, want pub-mysite-rev-3", job.Name)
	}
	if job.Namespace != "bex-system" {
		t.Errorf("namespace = %q, want bex-system", job.Namespace)
	}
	if job.Labels["app.bex.co/app-uid"] != "uid-mysite" || job.Spec.Template.Labels["app.bex.co/app-uid"] != "uid-mysite" {
		t.Fatalf("publish artifact missing App UID labels: job=%v pod=%v", job.Labels, job.Spec.Template.Labels)
	}

	pod := job.Spec.Template.Spec
	if len(pod.InitContainers) != 1 {
		t.Fatalf("init containers = %d, want 1", len(pod.InitContainers))
	}
	extract := pod.InitContainers[0]
	if extract.Image != "zot.bex-registry.svc:5000/mysite:gen-3" {
		t.Errorf("extract image = %q, want the built image", extract.Image)
	}
	// PublishPath is passed via env, never interpolated into the shell string.
	if got := strings.Join(extract.Command, " "); strings.Contains(got, "dist") {
		t.Errorf("extract command %q must not embed publishPath (injection risk)", got)
	}
	var sawPublishEnv bool
	for _, e := range extract.Env {
		if e.Name == "PUBLISH_PATH" && e.Value == "dist" {
			sawPublishEnv = true
		}
	}
	if !sawPublishEnv {
		t.Errorf("extract missing PUBLISH_PATH=dist env")
	}

	if len(pod.Containers) != 1 {
		t.Fatalf("containers = %d, want 1", len(pod.Containers))
	}
	upload := pod.Containers[0]
	wantArgs := []string{
		"s3", "sync", "/out", "s3://bex-static/mysite/rev-3/",
		"--endpoint-url", "https://s3.eu-central-2.wasabisys.com", "--no-follow-symlinks", "--delete",
	}
	if !slices.Equal(upload.Args, wantArgs) {
		t.Errorf("upload args = %v, want %v", upload.Args, wantArgs)
	}
	// Credentials come from the S3 Secret via envFrom.
	if len(upload.EnvFrom) != 1 || upload.EnvFrom[0].SecretRef == nil ||
		upload.EnvFrom[0].SecretRef.Name != "bex-static-publish-s3" {
		t.Errorf("upload must envFrom the S3 secret bex-static-publish-s3, got %+v", upload.EnvFrom)
	}

	// Both containers share the /out emptyDir.
	if len(pod.Volumes) != 1 || pod.Volumes[0].EmptyDir == nil {
		t.Fatalf("want one emptyDir volume, got %+v", pod.Volumes)
	}
	if pod.RestartPolicy != "Never" {
		t.Errorf("restart policy = %q, want Never", pod.RestartPolicy)
	}
	if pod.AutomountServiceAccountToken == nil || *pod.AutomountServiceAccountToken {
		t.Error("publish pod must disable the Kubernetes API token")
	}
	if pod.HostUsers == nil || *pod.HostUsers {
		t.Error("publish pod must use a Pod user namespace (spec.hostUsers=false)")
	}
	if pod.NodeSelector["bex.co/pool"] != "tenant" {
		t.Errorf("publish node selector = %v", pod.NodeSelector)
	}
}

func TestPublishJobIdentityAndVerificationLabels(t *testing.T) {
	o := testOptions()
	o.Namespace = "bex-build"
	o.AppNamespace = "default"
	o.Workspace = "tea-1"
	o.VerifyImage = true
	labels := PublishJob(o).Spec.Template.Labels
	for key, want := range map[string]string{
		"app.bex.co/app":           "mysite",
		"app.bex.co/app-uid":       "uid-mysite",
		"app.bex.co/component":     "publish",
		"app.bex.co/workspace":     "tea-1",
		"app.bex.co/app-namespace": "default",
		"app.bex.co/verify-image":  "enabled",
	} {
		if labels[key] != want {
			t.Errorf("label %s = %q, want %q", key, labels[key], want)
		}
	}
	o.Image = ""
	o.Repo = "https://github.com/bex-co/bex"
	if _, ok := PublishJob(o).Spec.Template.Labels["app.bex.co/verify-image"]; ok {
		t.Error("direct-clone publish must not select the tenant-image webhook")
	}
}

func TestPublishJobNameTruncation(t *testing.T) {
	long := strings.Repeat("a", 80)
	if n := JobName(long, "rev-1"); len(n) > 63 {
		t.Errorf("job name len = %d, want ≤63", len(n))
	}
}

// TestPublishJobPullSecret pins w7/m8: the extract initContainer pulls the built
// image from an auth-enabled registry, so the publish pod carries an
// imagePullSecret when one is configured, and omits it (byte-identical default)
// when unset.
func TestPublishJobPullSecret(t *testing.T) {
	// Unset → no imagePullSecret (dev default).
	if got := PublishJob(testOptions()).Spec.Template.Spec.ImagePullSecrets; got != nil {
		t.Errorf("unset pull secret = %+v; want nil", got)
	}
	// Set → attached so kubelet authenticates the extract pull.
	o := testOptions()
	o.PullSecret = "bex-registry-pull"
	got := PublishJob(o).Spec.Template.Spec.ImagePullSecrets
	if len(got) != 1 || got[0].Name != "bex-registry-pull" {
		t.Errorf("pull secret = %+v; want [bex-registry-pull]", got)
	}
}

func TestRegionEnvOptional(t *testing.T) {
	o := testOptions()
	o.Store.Region = "eu-central-2"
	up := PublishJob(o).Spec.Template.Spec.Containers[0]
	var sawRegion bool
	for _, e := range up.Env {
		if e.Name == "AWS_DEFAULT_REGION" && e.Value == "eu-central-2" {
			sawRegion = true
		}
	}
	if !sawRegion {
		t.Errorf("region set => AWS_DEFAULT_REGION env expected")
	}
	// Unset region => no AWS_DEFAULT_REGION env (comes from the secret if present).
	up = PublishJob(testOptions()).Spec.Template.Spec.Containers[0]
	for _, e := range up.Env {
		if e.Name == "AWS_DEFAULT_REGION" {
			t.Errorf("region unset => no AWS_DEFAULT_REGION env, got %q", e.Value)
		}
	}
}

// TestPublishJobCloneMode pins the direct (no-Dockerfile) publish shape
// (w9/010): a Repo-sourced Options builds a "clone" initContainer on the
// pinned git image — shallow init+fetch (branch OR sha), checkout FETCH_HEAD,
// copy rootDir/publishPath into the emptyDir — with every value passed via
// env, an optional CloneSecret token env for private repos, and NO
// imagePullSecrets (clone mode pulls only public platform images).
func TestPublishJobCloneMode(t *testing.T) {
	o := testOptions()
	o.Image = ""
	o.Repo = "https://github.com/bex-co/bex"
	o.Ref = "main"
	o.RootDir = "examples/static-site"
	o.PublishPath = "."
	o.PullSecret = "bex-registry-pull" // must be dropped in clone mode
	job := PublishJob(o)

	pod := job.Spec.Template.Spec
	if len(pod.ImagePullSecrets) != 0 {
		t.Errorf("imagePullSecrets = %v, want none in clone mode", pod.ImagePullSecrets)
	}
	if len(pod.InitContainers) != 1 || pod.InitContainers[0].Name != "clone" {
		t.Fatalf("initContainers = %+v, want exactly one named clone", pod.InitContainers)
	}
	clone := pod.InitContainers[0]
	if clone.Image != DefaultGitImage {
		t.Errorf("clone image = %q, want %q", clone.Image, DefaultGitImage)
	}
	script := clone.Command[len(clone.Command)-1]
	for _, frag := range []string{"git init", `fetch -q --depth 1 origin -- "$REF"`, "checkout -q --progress FETCH_HEAD", `cd "/work/$SRC_DIR"`, "cp -RP . /out/"} {
		if !strings.Contains(script, frag) {
			t.Errorf("clone script missing %q:\n%s", frag, script)
		}
	}
	env := map[string]string{}
	for _, e := range clone.Env {
		env[e.Name] = e.Value
	}
	if env["REPO"] != o.Repo || env["REF"] != "main" || env["SRC_DIR"] != "examples/static-site" {
		t.Errorf("clone env = %v, want REPO/REF/SRC_DIR set (SRC_DIR joins rootDir+publishPath cleaned)", env)
	}

	// Private repo: the token arrives via a Secret-backed env, key "token".
	o.CloneSecret = "web-clone"
	clone = PublishJob(o).Spec.Template.Spec.InitContainers[0]
	found := false
	for _, e := range clone.Env {
		if e.Name == "GIT_AUTH_TOKEN" && e.ValueFrom != nil && e.ValueFrom.SecretKeyRef != nil &&
			e.ValueFrom.SecretKeyRef.Name == "web-clone" && e.ValueFrom.SecretKeyRef.Key == "token" {
			found = true
		}
	}
	if !found {
		t.Errorf("clone env %v missing GIT_AUTH_TOKEN from Secret web-clone key token", clone.Env)
	}

	// Empty Ref falls back to the remote default branch (HEAD).
	o.Ref = ""
	clone = PublishJob(o).Spec.Template.Spec.InitContainers[0]
	for _, e := range clone.Env {
		if e.Name == "REF" && e.Value != "HEAD" {
			t.Errorf("empty Ref => REF = %q, want HEAD", e.Value)
		}
	}
}

// TestPublishSourceValidation pins Ensure's source rules (w9/010): exactly one
// of Image/Repo, and a rootDir/publishPath that cannot escape the checkout.
func TestPublishSourceValidation(t *testing.T) {
	ctx := context.Background()
	both := testOptions()
	both.Repo = "https://github.com/x/y"
	both.Client = fake.NewClientBuilder().Build()
	if _, err := Ensure(ctx, both); err == nil || !strings.Contains(err.Error(), "exactly one") {
		t.Errorf("both sources => %v, want the exactly-one error", err)
	}
	neither := testOptions()
	neither.Image = ""
	neither.Client = fake.NewClientBuilder().Build()
	if _, err := Ensure(ctx, neither); err == nil || !strings.Contains(err.Error(), "exactly one") {
		t.Errorf("no source => %v, want the exactly-one error", err)
	}
	escape := testOptions()
	escape.Image = ""
	escape.Repo = "https://github.com/x/y"
	escape.RootDir = ".."
	escape.PublishPath = "etc"
	escape.Client = fake.NewClientBuilder().Build()
	// w21/050: a publish directory that leaves the checkout is the tenant's own
	// source, so it fails the build in plain words naming what they typed, not
	// the platform's "publish: rootDir/publishPath ... escapes" text.
	obs, err := Ensure(ctx, escape)
	if err != nil || obs.Phase != PhaseFailed || !obs.UserError {
		t.Fatalf("escaping path => %+v, %v; want a failed user-source observation", obs, err)
	}
	for _, internal := range []string{"publish:", "rootDir/publishPath", "escapes"} {
		if strings.Contains(obs.Message, internal) {
			t.Errorf("message %q carries the internal %q", obs.Message, internal)
		}
	}
	if want := `the publish directory "etc" is outside the repository (it is resolved from the Root Directory "..")`; obs.Message != want {
		t.Errorf("message = %q, want %q", obs.Message, want)
	}

	// With no Root Directory the sentence names the typed value alone, and a
	// publish directory that stays inside the checkout is not an escape.
	typed := testOptions()
	typed.Image = ""
	typed.Repo = "https://github.com/x/y"
	typed.PublishPath = "../../../x"
	typed.Client = fake.NewClientBuilder().Build()
	if obs, err := Ensure(ctx, typed); err != nil || !obs.UserError || obs.Message != `the publish directory "../../../x" is outside the repository` {
		t.Errorf("typed escape => %+v, %v", obs, err)
	}
	inside := testOptions()
	inside.Image = ""
	inside.Repo = "https://github.com/x/y"
	inside.RootDir = "examples/hello-node"
	inside.PublishPath = "../static-site"
	inside.Client = fake.NewClientBuilder().Build()
	if err := validate(inside); err != nil {
		t.Errorf("a path that stays inside the repository was refused: %v", err)
	}
	// The internal wording stays for logs.
	if err := validate(escape); err == nil || !strings.Contains(err.Error(), "escapes the repository checkout") {
		t.Errorf("validate(escape) = %v, want the escape error", err)
	}
}

func TestPublishRequiresAppUID(t *testing.T) {
	o := testOptions()
	o.AppUID = ""
	o.Client = fake.NewClientBuilder().Build()
	if _, err := Ensure(context.Background(), o); err == nil || !strings.Contains(err.Error(), "empty App UID") {
		t.Fatalf("Ensure error = %v, want missing-identity rejection", err)
	}
}

// TestEnsureNeverBlocks (round-13 #6): Ensure reports an in-flight Job as
// PhasePublishing immediately — no poll loop owns the reconcile worker — and
// reports terminal Jobs by their conditions. The Job's own
// activeDeadlineSeconds owns the wall-clock bound the old blocking loop held.
func TestEnsureNeverBlocks(t *testing.T) {
	ctx := context.Background()
	o := testOptions()
	cl := fake.NewClientBuilder().Build()
	o.Client = cl

	obs, err := Ensure(ctx, o)
	if err != nil {
		t.Fatalf("Ensure: %v", err)
	}
	if obs.Phase != PhasePublishing {
		t.Fatalf("fresh Job phase = %q, want %q (no blocking wait)", obs.Phase, PhasePublishing)
	}

	// Drive the Job to Complete: Ensure then reports success without re-creating.
	job := &batchv1.Job{}
	if err := cl.Get(ctx, client.ObjectKeyFromObject(PublishJob(o)), job); err != nil {
		t.Fatalf("get dispatched Job: %v", err)
	}
	job.Status.Conditions = append(job.Status.Conditions, batchv1.JobCondition{
		Type: batchv1.JobComplete, Status: corev1.ConditionTrue,
	})
	if err := cl.Status().Update(ctx, job); err != nil {
		t.Fatalf("complete Job: %v", err)
	}
	obs, err = Ensure(ctx, o)
	if err != nil {
		t.Fatalf("Ensure on completed Job: %v", err)
	}
	if obs.Phase != PhaseSucceeded {
		t.Fatalf("completed Job phase = %q, want %q", obs.Phase, PhaseSucceeded)
	}

	// A failed Job surfaces its message.
	job.Status.Conditions = []batchv1.JobCondition{{
		Type: batchv1.JobFailed, Status: corev1.ConditionTrue, Reason: "DeadLineExceeded",
		Message: "Job was active longer than specified deadline",
	}}
	if err := cl.Status().Update(ctx, job); err != nil {
		t.Fatalf("fail Job: %v", err)
	}
	obs, err = Ensure(ctx, o)
	if err != nil {
		t.Fatalf("Ensure on failed Job: %v", err)
	}
	if obs.Phase != PhaseFailed || !strings.Contains(obs.Message, "deadline") {
		t.Fatalf("failed Job = %+v, want PhaseFailed with the deadline message", obs)
	}
}

// w32/028: an in-flight direct publish says which step it is in, so the
// reconciler can report its clone as the site's build: waiting until a pod is
// on a node, cloning until a pod's clone step exits 0, then publishing. A
// retried attempt never takes it back to cloning.
func TestDirectPublishReportsItsCloneStep(t *testing.T) {
	ctx := context.Background()
	o := testOptions()
	o.Image, o.Repo = "", "https://github.com/bex-co/site"
	cl := fake.NewClientBuilder().Build()
	o.Client = cl
	observe := func(want Phase, says string) {
		t.Helper()
		obs, err := Ensure(ctx, o)
		if err != nil {
			t.Fatalf("Ensure: %v", err)
		}
		if obs.Phase != want || !strings.Contains(obs.Message, says) {
			t.Fatalf("observation = %+v, want %q saying %q", obs, want, says)
		}
	}
	observe(PhaseWaiting, "waiting for its build pod to be created")

	job := PublishJob(o)
	addJobPod(t, cl, job, "pending", "", nil)
	observe(PhaseWaiting, "no build node has room for it yet")
	addJobPod(t, cl, job, "failed-clone", "node-1", &corev1.ContainerStatus{
		Name: cloneStep, State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{ExitCode: 1}},
	})
	observe(PhaseCloning, "")
	addJobPod(t, cl, job, "cloned", "node-2", &corev1.ContainerStatus{
		Name: cloneStep, State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{ExitCode: 0}},
	})
	observe(PhasePublishing, "")

	// An image-backed publish has no clone to report.
	extract := testOptions()
	extract.Client = fake.NewClientBuilder().Build()
	if obs, err := Ensure(ctx, extract); err != nil || obs.Phase != PhasePublishing {
		t.Fatalf("extract publish = %+v, %v; want publishing", obs, err)
	}
}

// w6/038: a Publish Directory that does not exist in the built image is the most
// common first-time-setup mistake on this surface, and the only thing shown for
// it was Kubernetes' own "BackoffLimitExceeded: Job has reached the specified
// backoff limit" — while the extract step's `cp` had already printed exactly
// what was wrong. The failing container's words now win over the Job's.
func TestFailedPublishReportsTheFailingContainerNotTheJobBackoff(t *testing.T) {
	ctx := context.Background()
	o := testOptions()
	cl := fake.NewClientBuilder().Build()
	o.Client = cl

	if _, err := Ensure(ctx, o); err != nil {
		t.Fatalf("Ensure: %v", err)
	}
	job := &batchv1.Job{}
	if err := cl.Get(ctx, client.ObjectKeyFromObject(PublishJob(o)), job); err != nil {
		t.Fatalf("get dispatched Job: %v", err)
	}
	job.Status.Conditions = []batchv1.JobCondition{{
		Type: batchv1.JobFailed, Status: corev1.ConditionTrue,
		Reason:  "BackoffLimitExceeded",
		Message: "Job has reached the specified backoff limit",
	}}
	if err := cl.Status().Update(ctx, job); err != nil {
		t.Fatalf("fail Job: %v", err)
	}

	// Without a pod to read, the Job-level reason is still the fallback.
	obs, err := Ensure(ctx, o)
	if err != nil {
		t.Fatalf("Ensure on failed Job: %v", err)
	}
	if !strings.Contains(obs.Message, "BackoffLimitExceeded") {
		t.Fatalf("no-pod message = %q, want the Job-level reason as fallback", obs.Message)
	}

	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:      job.Name + "-abcde",
			Namespace: job.Namespace,
			Labels:    map[string]string{jobNameLabel: job.Name},
		},
		Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: "upload", Image: "x"}}},
	}
	if err := cl.Create(ctx, pod); err != nil {
		t.Fatalf("create pod: %v", err)
	}
	pod.Status.InitContainerStatuses = []corev1.ContainerStatus{{
		Name: "extract",
		State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{
			ExitCode: 1,
			Message:  "cp: can't stat '/totally-nonexistent-output-dir-xyz/.': No such file or directory" + "\n",
		}},
	}}
	if err := cl.Status().Update(ctx, pod); err != nil {
		t.Fatalf("set pod status: %v", err)
	}

	obs, err = Ensure(ctx, o)
	if err != nil {
		t.Fatalf("Ensure on failed Job with pod: %v", err)
	}
	if obs.Phase != PhaseFailed {
		t.Fatalf("phase = %q, want %q", obs.Phase, PhaseFailed)
	}
	for _, want := range []string{"extract", "No such file or directory", "exit 1"} {
		if !strings.Contains(obs.Message, want) {
			t.Fatalf("message = %q, want it to contain %q", obs.Message, want)
		}
	}
	if strings.Contains(obs.Message, "BackoffLimitExceeded") {
		t.Fatalf("message = %q, want the container's reason INSTEAD of the Job's", obs.Message)
	}
}

// The extract step must be able to report its own stderr; the two containers
// that hold credentials must not (w6/038).
func TestOnlyTheCredentialFreeStagingContainerEchoesItsLogs(t *testing.T) {
	job := PublishJob(testOptions())
	pod := job.Spec.Template.Spec
	for _, c := range pod.InitContainers {
		if c.Name == "extract" && c.TerminationMessagePolicy != corev1.TerminationMessageFallbackToLogsOnError {
			t.Fatalf("extract policy = %q, want FallbackToLogsOnError", c.TerminationMessagePolicy)
		}
	}
	for _, c := range pod.Containers {
		if c.TerminationMessagePolicy == corev1.TerminationMessageFallbackToLogsOnError {
			t.Fatalf("%s echoes its logs; it carries the object-store credentials", c.Name)
		}
	}

	clone := testOptions()
	clone.Image = ""
	clone.Repo = "https://github.com/bex-co/site"
	clone.CloneSecret = "clone-token"
	for _, c := range PublishJob(clone).Spec.Template.Spec.InitContainers {
		if c.TerminationMessagePolicy == corev1.TerminationMessageFallbackToLogsOnError {
			t.Fatalf("%s echoes its logs; it carries GIT_AUTH_TOKEN", c.Name)
		}
	}
}

// TestCloneStepsExplainTheirOwnFailures is w6/038's direct-publish half. The
// `clone` step carries GIT_AUTH_TOKEN, so it must never echo its log tail the
// way `extract` does — but the failures worth explaining are known in advance,
// so it writes an operator-authored line to /dev/termination-log instead. The
// one that matters most is the same first-time-setup mistake the note was filed
// for, on the path that has no built image: a Publish Directory that does not
// exist in the repository.
func TestCloneStepsExplainTheirOwnFailures(t *testing.T) {
	o := testOptions()
	o.Image = ""
	o.Repo = "https://github.com/bex-co/site"
	o.CloneSecret = "web-clone"
	clone := PublishJob(o).Spec.Template.Spec.InitContainers[0]
	script := clone.Command[len(clone.Command)-1]

	// Every step that can fail on the tenant's own input routes through fail().
	for _, frag := range []string{
		`fail() { fail_code=$1; shift; printf '%s\n' "$@" > /dev/termination-log;`,
		`fetch -q --depth 1 origin -- "$REF" || fail 66`,
		`fail "$bex_checkout_rc" "fetched \"$REF\" but could not check it out"`,
		`cd "/work/$ROOT_DIR" || fail 65`,
		`cd "/work/$SRC_DIR" || fail 65`,
		`cp -RP . /out/ || fail $?`,
	} {
		if !strings.Contains(script, frag) {
			t.Errorf("clone script missing %q:\n%s", frag, script)
		}
	}
	// A missing publish directory reads as Render's sentence, naming the path
	// as configured (w8/395), and a missing root directory as Render's line
	// and its builder's (w6/219).
	for _, frag := range []string{
		`fail 65 "Publish directory $PUBLISH_PATH does not exist!"`,
		`fail 65 "Root directory \"$ROOT_DIR\" does not exist. Verify the Root Directory configured in your service settings." "builder.sh: line 51: cd: /opt/render/project/src/$ROOT_DIR: No such file or directory"`,
	} {
		if !strings.Contains(script, frag) {
			t.Errorf("clone script does not explain a missing directory with %q:\n%s", frag, script)
		}
	}
	// And it must stay on the default policy: a self-authored line is exactly
	// what makes echoing git's output unnecessary here.
	if clone.TerminationMessagePolicy == corev1.TerminationMessageFallbackToLogsOnError {
		t.Error("clone must not echo its logs — it holds GIT_AUTH_TOKEN")
	}
	// Nothing tenant-controlled is interpolated into the script text itself;
	// SRC_DIR/REF/REPO reach it only as environment variables.
	if strings.Contains(script, o.Repo) {
		t.Errorf("repo URL interpolated into the script instead of passed via env:\n%s", script)
	}
}

// TestUnrecordedContainerFailureNamesTheStep covers the case no message can be
// read at all — an OOM kill or a SIGKILL records none, and Kubernetes' own
// reason for the ordinary case is the bare word "Error". Quoting that told the
// user nothing; naming the step at least says which half of the publish broke,
// and for `upload` says plainly that it is not their fault.
func TestUnrecordedContainerFailureNamesTheStep(t *testing.T) {
	for _, tc := range []struct{ container, want string }{
		{"clone", "repository"},
		{"extract", "publish directory"},
		{"upload", "platform fault"},
		{"something-new", "without recording a reason"},
	} {
		t.Run(tc.container, func(t *testing.T) {
			got := stepFailureFallback(tc.container)
			if !strings.Contains(got, tc.want) {
				t.Errorf("fallback for %q = %q, want it to mention %q", tc.container, got, tc.want)
			}
			if strings.Contains(got, "Error") {
				t.Errorf("fallback for %q = %q, want words instead of Kubernetes' bare \"Error\"", tc.container, got)
			}
		})
	}
}

// TestFailedPublishNeverQuotesKubernetesBareError runs the unrecorded case
// through the real observation path, where the pre-w6/038 code produced
// "clone: Error (exit 1)".
func TestFailedPublishNeverQuotesKubernetesBareError(t *testing.T) {
	ctx := context.Background()
	o := testOptions()
	o.Image = ""
	o.Repo = "https://github.com/bex-co/site"
	cl := fake.NewClientBuilder().Build()
	o.Client = cl

	if _, err := Ensure(ctx, o); err != nil {
		t.Fatalf("Ensure: %v", err)
	}
	job := &batchv1.Job{}
	if err := cl.Get(ctx, client.ObjectKeyFromObject(PublishJob(o)), job); err != nil {
		t.Fatalf("get dispatched Job: %v", err)
	}
	job.Status.Conditions = []batchv1.JobCondition{{
		Type: batchv1.JobFailed, Status: corev1.ConditionTrue,
		Reason: "BackoffLimitExceeded", Message: "Job has reached the specified backoff limit",
	}}
	if err := cl.Status().Update(ctx, job); err != nil {
		t.Fatalf("fail Job: %v", err)
	}
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name: job.Name + "-abcde", Namespace: job.Namespace,
			Labels: map[string]string{jobNameLabel: job.Name},
		},
		Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: "upload", Image: "x"}}},
	}
	if err := cl.Create(ctx, pod); err != nil {
		t.Fatalf("create pod: %v", err)
	}
	// No termination Message: the container was killed before it could write one.
	pod.Status.InitContainerStatuses = []corev1.ContainerStatus{{
		Name:  "clone",
		State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{ExitCode: 137, Reason: "Error"}},
	}}
	if err := cl.Status().Update(ctx, pod); err != nil {
		t.Fatalf("set pod status: %v", err)
	}

	obs, err := Ensure(ctx, o)
	if err != nil {
		t.Fatalf("Ensure on failed Job: %v", err)
	}
	if !strings.Contains(obs.Message, "repository") || !strings.Contains(obs.Message, "exit 137") {
		t.Errorf("message = %q, want the step named and the exit code kept", obs.Message)
	}
	if strings.Contains(obs.Message, "BackoffLimitExceeded") {
		t.Errorf("message = %q, want the container's step INSTEAD of the Job's backoff reason", obs.Message)
	}
}

// failedPublishObservation runs Ensure over a Job whose one container ended with
// the given exit code and termination message.
func failedPublishObservation(t *testing.T, container string, exit int32, message string) Observation {
	t.Helper()
	ctx := context.Background()
	o := testOptions()
	o.Image = ""
	o.Repo = "https://github.com/bex-co/site"
	cl := fake.NewClientBuilder().Build()
	o.Client = cl
	if _, err := Ensure(ctx, o); err != nil {
		t.Fatalf("Ensure: %v", err)
	}
	job := &batchv1.Job{}
	if err := cl.Get(ctx, client.ObjectKeyFromObject(PublishJob(o)), job); err != nil {
		t.Fatalf("get dispatched Job: %v", err)
	}
	job.Status.Conditions = []batchv1.JobCondition{{
		Type: batchv1.JobFailed, Status: corev1.ConditionTrue,
		Reason: "BackoffLimitExceeded", Message: "Job has reached the specified backoff limit",
	}}
	if err := cl.Status().Update(ctx, job); err != nil {
		t.Fatalf("fail Job: %v", err)
	}
	addJobPod(t, cl, job, job.Name+"-abcde", "", &corev1.ContainerStatus{
		Name:  container,
		State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{ExitCode: exit, Message: message}},
	})
	obs, err := Ensure(ctx, o)
	if err != nil {
		t.Fatalf("Ensure on failed Job: %v", err)
	}
	return obs
}

// addJobPod creates one of job's pods on node ("" = not placed), with init
// container status init when it is non-nil.
func addJobPod(t *testing.T, cl client.Client, job *batchv1.Job, name, node string, init *corev1.ContainerStatus) {
	t.Helper()
	ctx := context.Background()
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: job.Namespace, Labels: map[string]string{jobNameLabel: job.Name}},
		Spec:       corev1.PodSpec{NodeName: node, Containers: []corev1.Container{{Name: "upload", Image: "x"}}},
	}
	if err := cl.Create(ctx, pod); err != nil {
		t.Fatalf("create pod: %v", err)
	}
	if init == nil {
		return
	}
	pod.Status.InitContainerStatuses = []corev1.ContainerStatus{*init}
	if err := cl.Status().Update(ctx, pod); err != nil {
		t.Fatalf("set pod status: %v", err)
	}
}

// w4/493: a missing publish directory is the tenant's own source error. It is
// reported without the internal container name or exit code and flagged so the
// deploy closes build_failed; a platform fault keeps its diagnostic prefix and
// stays an update failure. Since w8/395 it reads as the build's own failure,
// with Render's sentence as the publish step's output, so the deploy's log
// closes as Render's does, and since w6/219 so does a missing root directory;
// the clone's other user-source failures keep their bare sentence.
func TestMissingPublishDirectoryIsAUserSourceError(t *testing.T) {
	const missing = "Publish directory dist does not exist!"
	for _, container := range []string{cloneStep, "extract"} {
		obs := failedPublishObservation(t, container, missingDirectoryExit, missing+"\n")
		output, ok := appv1alpha1.PublishOutput(obs.Message)
		if !obs.UserError || !appv1alpha1.IsBuildFailed(obs.Message) || !ok || output != missing {
			t.Errorf("%s: observation = %+v, want the publish step's build failure saying %q, flagged as a user error", container, obs, missing)
		}
	}
	root := renderlog.MissingRootDirectory("nope") + "\n" + renderlog.RootDirectoryCdFailure("nope")
	obs := failedPublishObservation(t, cloneStep, missingDirectoryExit, root+"\n")
	if output, ok := appv1alpha1.PublishOutput(obs.Message); !obs.UserError || !appv1alpha1.IsBuildFailed(obs.Message) || !ok || output != root {
		t.Errorf("missing root directory: observation = %+v, want the publish step's build failure saying %q, flagged as a user error", obs, root)
	}
	const said = `could not fetch "nope" from this service's repository — check that the branch or commit exists and that bex still has access to the repo`
	if obs := failedPublishObservation(t, cloneStep, userSourceExit, said); !obs.UserError || obs.Message != said {
		t.Errorf("unfetchable ref: observation = %+v, want the bare message flagged as a user error", obs)
	}
	upload := failedPublishObservation(t, "upload", 1, "")
	if upload.UserError || !strings.HasPrefix(upload.Message, "upload: ") || !strings.Contains(upload.Message, "(exit 1)") {
		t.Errorf("upload fault = %+v, want an unflagged, prefixed platform message", upload)
	}
	killed := failedPublishObservation(t, cloneStep, 137, "")
	if killed.UserError || !strings.Contains(killed.Message, "(exit 137)") {
		t.Errorf("killed clone = %+v, want an unflagged platform message", killed)
	}
}

// w41/032: a direct publish whose Git LFS download failed on the tenant's
// source says git's own lines and then its sentence. It reads as the build's
// own failure with those lines as the publish step's output, so the deploy's
// log writes them above Render's verdict as a build's log shows them. Output
// past the reason's bound keeps its end, whole lines and the sentence.
func TestAFailedGitLFSDownloadSaysGitsLinesAsThePublishStepsOutput(t *testing.T) {
	const said = `could not download the repository's Git LFS files: a file this commit stores in Git LFS does not exist on GitHub: "model.bin"`
	const git = "Downloading model.bin (12 B)\n" +
		"Error downloading object: model.bin (ad45bbf): Smudge error: Error downloading model.bin (ad45bbf): [ad45bbf] Object does not exist on the server: [404] Object does not exist on the server\n" +
		"error: external filter 'git-lfs filter-process' failed\n" +
		"fatal: model.bin: smudge filter lfs failed"
	obs := failedPublishObservation(t, cloneStep, userSourceExit, git+"\n"+said+"\n")
	if output, ok := appv1alpha1.PublishOutput(obs.Message); !obs.UserError || !appv1alpha1.IsBuildFailed(obs.Message) || !ok || output != git+"\n"+said {
		t.Errorf("observation = %+v, want the publish step's build failure saying git's lines and then %q, flagged as a user error", obs, said)
	}

	many := strings.Repeat("Downloading asset.bin (1.2 MB)\n", 100) + git + "\n" + said
	obs = failedPublishObservation(t, cloneStep, userSourceExit, many)
	output, ok := appv1alpha1.PublishOutput(obs.Message)
	if !ok || !obs.UserError || len(output) > execution.FailureTailBytes || !strings.HasSuffix(output, git+"\n"+said) || !strings.HasPrefix(output, "Downloading asset.bin (1.2 MB)\n") {
		t.Errorf("long output read as %q (%d bytes); want its whole last lines within %d bytes, ending with git's error and the sentence", output, len(output), execution.FailureTailBytes)
	}
}

// w32/034: a failed direct publish says when its clone steps ran, from the
// first attempt's start to the last one's finish, read off the pods' own
// statuses, so a deploy first observed already failed still reports the build
// it ran. A clone that recorded no times, and an extract publish, date nothing.
func TestFailedDirectPublishReportsItsCloneWindow(t *testing.T) {
	ctx := context.Background()
	at := func(sec int) metav1.Time { return metav1.NewTime(time.Date(2026, 11, 16, 3, 6, sec, 0, time.UTC)) }
	ended := func(container string, started, finished metav1.Time) *corev1.ContainerStatus {
		return &corev1.ContainerStatus{Name: container, State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{
			ExitCode: userSourceExit, Message: `could not fetch "gone" from this service's repository`, StartedAt: started, FinishedAt: finished,
		}}}
	}
	// failed dispatches o's Job and fails it; observe reads it back.
	failed := func(o Options) *batchv1.Job {
		t.Helper()
		if _, err := Ensure(ctx, o); err != nil {
			t.Fatalf("Ensure: %v", err)
		}
		job := &batchv1.Job{}
		if err := o.Client.Get(ctx, client.ObjectKeyFromObject(PublishJob(o)), job); err != nil {
			t.Fatalf("get dispatched Job: %v", err)
		}
		job.Status.Conditions = []batchv1.JobCondition{{Type: batchv1.JobFailed, Status: corev1.ConditionTrue, Reason: "BackoffLimitExceeded"}}
		if err := o.Client.Status().Update(ctx, job); err != nil {
			t.Fatalf("fail Job: %v", err)
		}
		return job
	}
	observe := func(o Options) Observation {
		t.Helper()
		obs, err := Ensure(ctx, o)
		if err != nil || obs.Phase != PhaseFailed {
			t.Fatalf("Ensure = %+v, %v; want a failed observation", obs, err)
		}
		return obs
	}

	o := testOptions()
	o.Image, o.Repo = "", "https://github.com/bex-co/site"
	cl := fake.NewClientBuilder().Build()
	o.Client = cl
	job := failed(o)
	if obs := observe(o); !obs.StartedAt.IsZero() || !obs.FinishedAt.IsZero() {
		t.Fatalf("no pod = %+v, want no window", obs)
	}
	addJobPod(t, cl, job, "unrecorded", "node-3", ended(cloneStep, metav1.Time{}, metav1.Time{}))
	if obs := observe(o); !obs.UserError || !obs.StartedAt.IsZero() || !obs.FinishedAt.IsZero() {
		t.Fatalf("a clone with no recorded times = %+v, want a user error with no window", obs)
	}
	addJobPod(t, cl, job, "attempt-a", "node-2", ended(cloneStep, at(12), at(15)))
	addJobPod(t, cl, job, "attempt-b", "node-1", ended(cloneStep, at(1), at(2)))
	addJobPod(t, cl, job, "initializing", "node-1", &corev1.ContainerStatus{
		Name: cloneStep, State: corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: "PodInitializing"}},
	})
	obs := observe(o)
	if !obs.UserError || !obs.StartedAt.Equal(at(1).Time) || !obs.FinishedAt.Equal(at(15).Time) {
		t.Fatalf("two clone attempts = %+v, want a user error from the first start %v to the last finish %v", obs, at(1), at(15))
	}

	extract := testOptions()
	extract.Client = fake.NewClientBuilder().Build()
	addJobPod(t, extract.Client, failed(extract), "extract", "node-1", ended("extract", at(1), at(2)))
	if obs := observe(extract); !obs.UserError || !obs.StartedAt.IsZero() || !obs.FinishedAt.IsZero() {
		t.Fatalf("extract publish = %+v, want a user error with no clone window", obs)
	}
}

func TestExtractStepFailsAUserErrorForAMissingPublishDirectory(t *testing.T) {
	o := testOptions()
	o.PublishPath = "/app/dist"
	for _, beside := range []bool{false, true} {
		script := extractContainer(o, beside).Command[2]
		for _, frag := range []string{`[ ! -d "$PUBLISH_PATH" ]`, "/dev/termination-log", "exit 65", `cp -RP "$PUBLISH_PATH"/.`} {
			if !strings.Contains(script, frag) {
				t.Errorf("extract script missing %q:\n%s", frag, script)
			}
		}
	}
}

// w3-routine/259: the reconciler looks again after a second until it has seen
// a direct publish's clone start, so the deploy log can show it as it starts,
// and keeps ObserveInterval for the upload, a wait for a node and every other
// publish.
func TestDirectPublishIsObservedSoonerUntilItsCloneStarts(t *testing.T) {
	started := time.Date(2026, 12, 21, 18, 0, 0, 0, time.UTC)
	for name, tc := range map[string]struct {
		obs    Observation
		direct bool
		want   time.Duration
	}{
		"just dispatched":        {Observation{Phase: PhaseWaiting, Created: true}, true, CloneStartInterval},
		"placed, clone not seen": {Observation{Phase: PhaseCloning}, true, CloneStartInterval},
		"cloning":                {Observation{Phase: PhaseCloning, StartedAt: started}, true, ObserveInterval},
		"waiting for a node":     {Observation{Phase: PhaseWaiting}, true, ObserveInterval},
		"uploading":              {Observation{Phase: PhasePublishing, StartedAt: started}, true, ObserveInterval},
		"an extract, dispatched": {Observation{Phase: PhasePublishing, Created: true}, false, ObserveInterval},
	} {
		if got := tc.obs.NextLook(tc.direct); got != tc.want {
			t.Errorf("%s: next look in %s, want %s", name, got, tc.want)
		}
	}

	o := testOptions()
	o.Image, o.Repo, o.Client = "", "https://github.com/bex-co/site", fake.NewClientBuilder().Build()
	for _, created := range []bool{true, false} {
		obs, err := Ensure(context.Background(), o)
		if err != nil || obs.Created != created {
			t.Fatalf("Ensure = %+v, %v; want Created=%v", obs, err, created)
		}
	}
}

// w6/225: Ensure reports a direct publish's clone start and checkout moments
// across cloning, publishing, completion, and post-checkout vs fetch failures.
func TestDirectPublishEnsureReportsCloneStartAndCheckoutTimes(t *testing.T) {
	ctx := context.Background()
	base := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	at := func(sec int) metav1.Time { return metav1.NewTime(base.Add(time.Duration(sec) * time.Second)) }
	newDirect := func() (Options, client.Client, *batchv1.Job) {
		t.Helper()
		cl := fake.NewClientBuilder().Build()
		o := testOptions()
		o.Image, o.Repo = "", "https://github.com/bex-co/site"
		o.Client = cl
		if _, err := Ensure(ctx, o); err != nil {
			t.Fatalf("dispatch Job: %v", err)
		}
		job := &batchv1.Job{}
		if err := cl.Get(ctx, client.ObjectKeyFromObject(PublishJob(o)), job); err != nil {
			t.Fatalf("get Job: %v", err)
		}
		return o, cl, job
	}

	t.Run("cloning, publishing, and fast completion", func(t *testing.T) {
		o, cl, job := newDirect()
		// Running clone reports StartedAt only.
		addJobPod(t, cl, job, "run", "node-1", &corev1.ContainerStatus{
			Name:  cloneStep,
			State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{StartedAt: at(4)}},
		})
		obs, err := Ensure(ctx, o)
		if err != nil || obs.Phase != PhaseCloning || !obs.StartedAt.Equal(at(4).Time) || !obs.CheckedOutAt.IsZero() {
			t.Fatalf("running clone = %+v, %v; want PhaseCloning started=%v checkedOut=0", obs, err, at(4).Time)
		}

		// Exited 0 reports both StartedAt and CheckedOutAt while uploading.
		pod := &corev1.Pod{}
		if err := cl.Get(ctx, client.ObjectKey{Namespace: job.Namespace, Name: "run"}, pod); err != nil {
			t.Fatal(err)
		}
		pod.Status.InitContainerStatuses = []corev1.ContainerStatus{{
			Name: cloneStep,
			State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{
				ExitCode: 0, StartedAt: at(4), FinishedAt: at(9),
			}},
		}}
		if err := cl.Status().Update(ctx, pod); err != nil {
			t.Fatal(err)
		}
		obs, err = Ensure(ctx, o)
		if err != nil || obs.Phase != PhasePublishing || !obs.StartedAt.Equal(at(4).Time) || !obs.CheckedOutAt.Equal(at(9).Time) {
			t.Fatalf("publishing = %+v, %v; want PhasePublishing started=%v checkedOut=%v", obs, err, at(4).Time, at(9).Time)
		}

		// Completed Job still reports both moments even if observed directly at completion.
		job.Status.Conditions = []batchv1.JobCondition{{Type: batchv1.JobComplete, Status: corev1.ConditionTrue}}
		if err := cl.Status().Update(ctx, job); err != nil {
			t.Fatal(err)
		}
		obs, err = Ensure(ctx, o)
		if err != nil || obs.Phase != PhaseSucceeded || !obs.StartedAt.Equal(at(4).Time) || !obs.CheckedOutAt.Equal(at(9).Time) {
			t.Fatalf("succeeded = %+v, %v; want PhaseSucceeded started=%v checkedOut=%v", obs, err, at(4).Time, at(9).Time)
		}
	})

	t.Run("missing directory after checkout reports CheckedOutAt", func(t *testing.T) {
		o, cl, job := newDirect()
		addJobPod(t, cl, job, "missing-dir", "node-1", &corev1.ContainerStatus{
			Name: cloneStep,
			State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{
				ExitCode: missingDirectoryExit, Message: "Publish directory dist does not exist!",
				StartedAt: at(3), FinishedAt: at(7),
			}},
		})
		job.Status.Conditions = []batchv1.JobCondition{{Type: batchv1.JobFailed, Status: corev1.ConditionTrue, Reason: "BackoffLimitExceeded"}}
		if err := cl.Status().Update(ctx, job); err != nil {
			t.Fatal(err)
		}
		obs, err := Ensure(ctx, o)
		if err != nil || obs.Phase != PhaseFailed || !obs.UserError || !obs.StartedAt.Equal(at(3).Time) || !obs.CheckedOutAt.Equal(at(7).Time) {
			t.Fatalf("missing dir = %+v, %v; want PhaseFailed started=%v checkedOut=%v", obs, err, at(3).Time, at(7).Time)
		}
	})

	t.Run("fetch failure reports StartedAt only", func(t *testing.T) {
		o, cl, job := newDirect()
		addJobPod(t, cl, job, "bad-ref", "node-1", &corev1.ContainerStatus{
			Name: cloneStep,
			State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{
				ExitCode: userSourceExit, Message: `could not fetch "nope"`,
				StartedAt: at(2), FinishedAt: at(6),
			}},
		})
		job.Status.Conditions = []batchv1.JobCondition{{Type: batchv1.JobFailed, Status: corev1.ConditionTrue, Reason: "BackoffLimitExceeded"}}
		if err := cl.Status().Update(ctx, job); err != nil {
			t.Fatal(err)
		}
		obs, err := Ensure(ctx, o)
		if err != nil || obs.Phase != PhaseFailed || !obs.UserError || !obs.StartedAt.Equal(at(2).Time) || !obs.CheckedOutAt.IsZero() {
			t.Fatalf("fetch failure = %+v, %v; want PhaseFailed started=%v checkedOut=0", obs, err, at(2).Time)
		}
	})
}

// w41/034: Ensure reads what git printed as the clone checked out off a clone
// step that exited 0, while the site uploads, once it is published and when
// the upload then fails. w41/038: a clone that failed after its checkout
// wrote its failure, then checkedOutMark and git's output: Ensure reads the
// output after the mark, the checkout's moment as the clone's end, and the
// failure reason from the lines above it alone, as with no output. A
// submodule failure under git's delay marks the checkout with nothing after
// it, and a fetch failure, which no checkout came before, marks nothing.
func TestDirectPublishEnsureReadsTheCheckoutsOutput(t *testing.T) {
	const (
		meters = "Updating files:  50% (1/2)\rUpdating files: 100% (2/2), done.\n" +
			"Filtering content:  50% (1/2)\rFiltering content: 100% (2/2), 3.00 MiB | 1.50 MiB/s, done.\n"
		missingDir = "Publish directory dist does not exist!"
		submodule  = `could not fetch the submodule "theme" — check that its repository exists and that bex has access to it`
		fetch      = `could not fetch "main" from this service's repository — check that the branch or commit exists and that bex still has access to the repo`
	)
	started := metav1.NewTime(time.Date(2026, 12, 26, 10, 0, 4, 0, time.UTC))
	ended := metav1.NewTime(time.Date(2026, 12, 26, 10, 0, 9, 0, time.UTC))
	ctx := context.Background()
	for _, tc := range []struct {
		name       string
		exit       int32
		message    string
		condition  batchv1.JobConditionType // "" while the Job runs
		phase      Phase
		want       string
		reason     string // the failure reason, "" for none to check
		checkedOut bool
	}{
		{"uploading", 0, meters, "", PhasePublishing, strings.TrimSpace(meters), "", true},
		{"published", 0, meters, batchv1.JobComplete, PhaseSucceeded, strings.TrimSpace(meters), "", true},
		{"upload failed", 0, meters, batchv1.JobFailed, PhaseFailed, strings.TrimSpace(meters), "", true},
		{"missing directory", missingDirectoryExit, missingDir + "\n", batchv1.JobFailed, PhaseFailed, "",
			appv1alpha1.FormatBuildFailed(appv1alpha1.PublishStep, missingDir), true},
		{"missing directory after git's meters", missingDirectoryExit, missingDir + checkedOutMark + meters, batchv1.JobFailed, PhaseFailed, strings.TrimSpace(meters),
			appv1alpha1.FormatBuildFailed(appv1alpha1.PublishStep, missingDir), true},
		{"submodule after git's meters", userSourceExit, submodule + checkedOutMark + meters, batchv1.JobFailed, PhaseFailed, strings.TrimSpace(meters), submodule, true},
		{"submodule under git's delay", userSourceExit, submodule + checkedOutMark, batchv1.JobFailed, PhaseFailed, "", submodule, true},
		{"fetch failed", userSourceExit, fetch + "\n", batchv1.JobFailed, PhaseFailed, "", fetch, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cl := fake.NewClientBuilder().Build()
			o := testOptions()
			o.Image, o.Repo, o.Client = "", "https://github.com/bex-co/site", cl
			if _, err := Ensure(ctx, o); err != nil {
				t.Fatalf("dispatch Job: %v", err)
			}
			job := &batchv1.Job{}
			if err := cl.Get(ctx, client.ObjectKeyFromObject(PublishJob(o)), job); err != nil {
				t.Fatalf("get Job: %v", err)
			}
			addJobPod(t, cl, job, "attempt", "node-1", &corev1.ContainerStatus{
				Name: cloneStep,
				State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{
					ExitCode: tc.exit, Message: tc.message, StartedAt: started, FinishedAt: ended,
				}},
			})
			if tc.condition != "" {
				job.Status.Conditions = []batchv1.JobCondition{{Type: tc.condition, Status: corev1.ConditionTrue}}
				if err := cl.Status().Update(ctx, job); err != nil {
					t.Fatal(err)
				}
			}
			obs, err := Ensure(ctx, o)
			if err != nil || obs.Phase != tc.phase || obs.CheckoutOutput != tc.want {
				t.Fatalf("Ensure = %s with checkout output %q (%v); want %s with %q", obs.Phase, obs.CheckoutOutput, err, tc.phase, tc.want)
			}
			if tc.reason != "" && (obs.Message != tc.reason || !obs.UserError) {
				t.Errorf("failure reason = %q (user error %v); want the tenant's %q", obs.Message, obs.UserError, tc.reason)
			}
			if obs.CheckedOutAt.Equal(ended.Time) != tc.checkedOut || (!tc.checkedOut && !obs.CheckedOutAt.IsZero()) {
				t.Errorf("checked out at %v; want the clone's end only when it got past its checkout (%v)", obs.CheckedOutAt, tc.checkedOut)
			}
		})
	}
}

// dispatchPublish runs Ensure once on a fake client to create the publish Job
// and stamps the Job's UID, so pods can name it as their controller.
func dispatchPublish(t *testing.T, o Options) (Options, client.Client, *batchv1.Job) {
	t.Helper()
	ctx := context.Background()
	cl := fake.NewClientBuilder().Build()
	o.Client = cl
	if _, err := Ensure(ctx, o); err != nil {
		t.Fatalf("dispatch Job: %v", err)
	}
	job := &batchv1.Job{}
	if err := cl.Get(ctx, client.ObjectKeyFromObject(PublishJob(o)), job); err != nil {
		t.Fatalf("get Job: %v", err)
	}
	job.UID = "uid-publish-job"
	if err := cl.Update(ctx, job); err != nil {
		t.Fatalf("stamp the Job's UID: %v", err)
	}
	return o, cl, job
}

// uploadExited is the upload step's status once it exited with code.
func uploadExited(code int32) corev1.ContainerStatus {
	return corev1.ContainerStatus{Name: uploadStep, State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{ExitCode: code}}}
}

// addPublishPod adds a pod of job's template with the given step statuses,
// controlled by the Job of ownerUID (none when it is empty).
func addPublishPod(t *testing.T, cl client.Client, job *batchv1.Job, name string, ownerUID string, init []corev1.ContainerStatus, main ...corev1.ContainerStatus) {
	t.Helper()
	ctx := context.Background()
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: job.Namespace, Labels: map[string]string{jobNameLabel: job.Name}},
		Spec:       *job.Spec.Template.Spec.DeepCopy(),
	}
	if ownerUID != "" {
		pod.OwnerReferences = []metav1.OwnerReference{{APIVersion: "batch/v1", Kind: "Job", Name: job.Name,
			UID: types.UID(ownerUID), Controller: new(true)}}
	}
	if err := cl.Create(ctx, pod); err != nil {
		t.Fatalf("create pod: %v", err)
	}
	pod.Status.InitContainerStatuses, pod.Status.ContainerStatuses = init, main
	if err := cl.Status().Update(ctx, pod); err != nil {
		t.Fatalf("set pod status: %v", err)
	}
}

// observePublish runs Ensure once more and fails the test on an error.
func observePublish(t *testing.T, o Options) Observation {
	t.Helper()
	obs, err := Ensure(context.Background(), o)
	if err != nil {
		t.Fatalf("Ensure: %v", err)
	}
	return obs
}

// A publish has succeeded once a pod of its Job finished every step with exit
// 0: the revision is in the store. The Job reads Complete only once the
// kubelet has torn that pod down, 2–3 s later on production (w37/045). A step
// that failed, a step still running and a pod that is not this Job's own do
// not count, and a stored pod outranks a Job the deadline failed after it.
func TestAPublishSucceedsOnceAPodOfItsJobStoredTheRevision(t *testing.T) {
	ctx := context.Background()
	running := corev1.ContainerStatus{Name: uploadStep, State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{}}}

	for name, tc := range map[string]struct {
		owner string
		main  []corev1.ContainerStatus
		want  Phase
	}{
		"the upload exited 0":            {"uid-publish-job", []corev1.ContainerStatus{uploadExited(0)}, PhaseSucceeded},
		"the upload still running":       {"uid-publish-job", []corev1.ContainerStatus{running}, PhasePublishing},
		"the upload failed, a retry due": {"uid-publish-job", []corev1.ContainerStatus{uploadExited(1)}, PhasePublishing},
		"no step recorded yet":           {"uid-publish-job", nil, PhasePublishing},
		"another Job's pod of that name": {"uid-earlier-job", []corev1.ContainerStatus{uploadExited(0)}, PhasePublishing},
		"a pod no Job controls":          {"", []corev1.ContainerStatus{uploadExited(0)}, PhasePublishing},
	} {
		t.Run(name, func(t *testing.T) {
			o, cl, job := dispatchPublish(t, testOptions())
			addPublishPod(t, cl, job, "attempt", tc.owner, nil, tc.main...)
			if got := observePublish(t, o).Phase; got != tc.want {
				t.Errorf("Job not Complete, %s: phase = %q, want %q", name, got, tc.want)
			}
		})
	}

	t.Run("a retry that stored the revision after a failed attempt", func(t *testing.T) {
		o, cl, job := dispatchPublish(t, testOptions())
		addPublishPod(t, cl, job, "first", "uid-publish-job", nil, uploadExited(1))
		addPublishPod(t, cl, job, "second", "uid-publish-job", nil, uploadExited(0))
		if got := observePublish(t, o).Phase; got != PhaseSucceeded {
			t.Errorf("phase = %q, want %q", got, PhaseSucceeded)
		}
	})

	t.Run("the deadline failing the Job after its pod stored the revision", func(t *testing.T) {
		o, cl, job := dispatchPublish(t, testOptions())
		addPublishPod(t, cl, job, "attempt", "uid-publish-job", nil, uploadExited(0))
		job.Status.Conditions = []batchv1.JobCondition{{Type: batchv1.JobFailed, Status: corev1.ConditionTrue, Reason: "DeadlineExceeded"}}
		if err := cl.Status().Update(ctx, job); err != nil {
			t.Fatal(err)
		}
		if got := observePublish(t, o).Phase; got != PhaseSucceeded {
			t.Errorf("phase = %q, want %q: the store holds the revision", got, PhaseSucceeded)
		}
	})

	// With bex's image the variants step runs beside the upload (w37/045),
	// and the staging step beside both (w37/m1147): the revision is stored
	// once all three have exited 0. A step killed while the upload stored
	// the site and exited 0 fails the publish under its own name once the
	// Job fails.
	variants := func(code int32) corev1.ContainerStatus {
		return corev1.ContainerStatus{Name: variantsStep, State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{ExitCode: code}}}
	}
	extracted := corev1.ContainerStatus{Name: extractStep, State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{ExitCode: 0}}}
	for name, tc := range map[string]struct {
		extract, variants corev1.ContainerStatus
		want              Phase
	}{
		"every step beside the upload exited 0": {extracted, variants(0), PhaseSucceeded},
		"the upload exited 0, the variants step still running": {extracted, corev1.ContainerStatus{Name: variantsStep,
			State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{}}}, PhasePublishing},
		"the upload exited 0, the variants step killed": {extracted, variants(137), PhasePublishing},
		"the upload and the variants step exited 0, the staging step still running": {corev1.ContainerStatus{Name: extractStep,
			State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{}}}, variants(0), PhasePublishing},
	} {
		t.Run(name, func(t *testing.T) {
			o := carrierOptions()
			o.HelperImage = "bex:pinned"
			o, cl, job := dispatchPublish(t, o)
			// The kubelet lists a pod's container statuses by name.
			addPublishPod(t, cl, job, "attempt", "uid-publish-job", nil, tc.extract, uploadExited(0), tc.variants)
			if got := observePublish(t, o).Phase; got != tc.want {
				t.Fatalf("phase = %q, want %q", got, tc.want)
			}
			if tc.variants.State.Terminated == nil || tc.variants.State.Terminated.ExitCode == 0 {
				return
			}
			job.Status.Conditions = []batchv1.JobCondition{{Type: batchv1.JobFailed, Status: corev1.ConditionTrue, Reason: "BackoffLimitExceeded"}}
			if err := cl.Status().Update(ctx, job); err != nil {
				t.Fatal(err)
			}
			if obs := observePublish(t, o); obs.Phase != PhaseFailed || obs.UserError || !strings.HasPrefix(obs.Message, variantsStep+": ") {
				t.Errorf("once the Job failed = %+v, want failed under the variants step's name", obs)
			}
		})
	}

	t.Run("a restore's one step copying the retained publication", func(t *testing.T) {
		o := testOptions()
		o.Image, o.PublishPath, o.SourcePrefix, o.HelperImage = "", "", "mysite/rev-2/", "bex:pinned"
		o, cl, job := dispatchPublish(t, o)
		addPublishPod(t, cl, job, "attempt", "uid-publish-job", nil, corev1.ContainerStatus{Name: restoreStep,
			State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{ExitCode: 0}}})
		if got := observePublish(t, o).Phase; got != PhaseSucceeded {
			t.Errorf("phase = %q, want %q", got, PhaseSucceeded)
		}
	})

	t.Run("a direct publish keeps its clone's times", func(t *testing.T) {
		o := testOptions()
		o.Image, o.Repo = "", "https://github.com/bex-co/site"
		o, cl, job := dispatchPublish(t, o)
		started, checkedOut := metav1.NewTime(time.Date(2026, 12, 23, 7, 4, 31, 0, time.UTC)), metav1.NewTime(time.Date(2026, 12, 23, 7, 4, 32, 0, time.UTC))
		addPublishPod(t, cl, job, "attempt", "uid-publish-job", []corev1.ContainerStatus{{Name: cloneStep, State: corev1.ContainerState{
			Terminated: &corev1.ContainerStateTerminated{ExitCode: 0, StartedAt: started, FinishedAt: checkedOut}}}}, uploadExited(0))
		obs := observePublish(t, o)
		if obs.Phase != PhaseSucceeded || !obs.StartedAt.Equal(started.Time) || !obs.CheckedOutAt.Equal(checkedOut.Time) {
			t.Errorf("direct publish = %+v, want succeeded, started %v, checked out %v", obs, started.Time, checkedOut.Time)
		}
	})
}

// A publish that stored its revision reports the files its upload left out
// (w8-routine/m988): the stored attempt's own report, bounded as
// identity.UnpublishedReport bounds it, never a failed attempt's or another
// Job's pod's, and nothing when it left nothing out.
func TestAStoredPublishReportsTheFilesItsUploadLeftOut(t *testing.T) {
	t.Run("the files its upload left out", func(t *testing.T) {
		o, cl, job := dispatchPublish(t, testOptions())
		left := make([]identity.UnpublishedFile, identity.MaxUnpublishedFiles+2)
		for i := range left {
			left[i] = identity.UnpublishedFile{Path: fmt.Sprintf(`%d-caf\xe9.txt`, i), Reason: identity.StaticKeyNotUTF8}
		}
		left[1] = identity.UnpublishedFile{Path: `docs/\xff/`, Reason: identity.StaticKeyNotUTF8}
		left[2] = identity.UnpublishedFile{Path: `a\x0ab.txt`, Reason: identity.StaticKeyLineFeed}
		left[3] = identity.UnpublishedFile{Path: "d/f.txt", Reason: identity.StaticKeyTooLong}
		stored := uploadExited(0)
		stored.State.Terminated.Message = identity.UnpublishedReport(left)
		failed := uploadExited(1)
		failed.State.Terminated.Message = identity.UnpublishedReport([]identity.UnpublishedFile{{Path: "not-this-attempts.txt", Reason: identity.StaticKeyTooLong}})
		addPublishPod(t, cl, job, "first", "uid-publish-job", nil, failed)
		addPublishPod(t, cl, job, "second", "uid-publish-job", nil, stored)
		addPublishPod(t, cl, job, "stray", "uid-earlier-job", nil, failed)
		obs := observePublish(t, o)
		want := &appv1alpha1.UnpublishedFilesStatus{More: 2}
		for _, f := range left[:identity.MaxUnpublishedFiles] {
			want.Files = append(want.Files, appv1alpha1.UnpublishedFile(f))
		}
		if obs.Phase != PhaseSucceeded || !reflect.DeepEqual(obs.Unpublished, want) {
			t.Errorf("succeeded = %+v, want the stored attempt's %d files and 2 more", obs, identity.MaxUnpublishedFiles)
		}
		if got := obs.Unpublished.Files[2]; got.Reason != appv1alpha1.UnpublishedLineFeed || got.Path != `a\x0ab.txt` {
			t.Errorf("a line feed's file = %+v", got)
		}
	})

	t.Run("an upload that left nothing out", func(t *testing.T) {
		o, cl, job := dispatchPublish(t, testOptions())
		addPublishPod(t, cl, job, "attempt", "uid-publish-job", nil, uploadExited(0))
		if obs := observePublish(t, o); obs.Phase != PhaseSucceeded || obs.Unpublished != nil {
			t.Errorf("succeeded = %+v, want nothing left out", obs)
		}
	})
}

// The detail lands in the deploys.failure_reason text column (via the App
// status bex-api stamps): Postgres refuses NUL and invalid UTF-8 there, so
// a publish step whose output carried either would never close its row. The
// detail must drop them under the cap and over it alike, and the 512-byte
// cut must not leave half a character (core.BoundText's rule in bex-api).
func TestFailedContainerDetailIsStorable(t *testing.T) {
	pod := func(message string, exit int32) []corev1.Pod {
		return []corev1.Pod{{Status: corev1.PodStatus{ContainerStatuses: []corev1.ContainerStatus{
			{Name: "extract", State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{
				ExitCode: exit, Message: message,
			}}},
		}}}}
	}
	for name, tc := range map[string]struct {
		message string
		exit    int32
		want    string
	}{
		"under the cap": {message: "can't stat 'x\x00\xff': missing", exit: 1, want: "extract: can't stat 'x': missing (exit 1)"},
		"user source":   {message: "nope\x00here", exit: userSourceExit, want: "nopehere"},
		"over the cap": {message: strings.Repeat("x", maxFailureDetail+10) + "\x00tail", exit: userSourceExit,
			want: strings.Repeat("x", maxFailureDetail) + "…"},
	} {
		got, _ := failedContainerDetail(pod(tc.message, tc.exit))
		if got != tc.want {
			t.Errorf("%s: detail = %q, want %q", name, got, tc.want)
		}
		if strings.ContainsRune(got, 0) || got != strings.ToValidUTF8(got, "") {
			t.Errorf("%s: detail is not storable: %q", name, got)
		}
	}
}
