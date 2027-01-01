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

package build

import (
	"archive/tar"
	"bytes"
	"cmp"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/operator/internal/execution"
	"github.com/bex-co/bex/lego/operator/internal/execution/githubtest"
	"github.com/bex-co/bex/lego/operator/internal/registry"
)

// kpack_source_test.go is w41/m14. A buildpack build's source comes from the
// build clone: a source Job runs it, writes the checkout as a one-layer image
// and pushes it, and kpack builds that image by digest.

// testSourceDigest is a source image digest as a source Job's push reports it.
const testSourceDigest = "sha256:" + "5e" + "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcd"

// assertNoSecretHolds fails when a Secret in namespace other than except
// holds token in any of its values.
func assertNoSecretHolds(t *testing.T, cl client.Client, namespace string, token []byte, except string) {
	t.Helper()
	var secrets corev1.SecretList
	if err := cl.List(context.Background(), &secrets, client.InNamespace(namespace)); err != nil {
		t.Fatal(err)
	}
	for _, s := range secrets.Items {
		for key, value := range s.Data {
			if s.Name != except && bytes.Contains(value, token) {
				t.Errorf("Secret %s holds the clone token under %s", s.Name, key)
			}
		}
	}
}

func sourceContainer(t *testing.T, spec corev1.PodSpec, name string) corev1.Container {
	t.Helper()
	for _, c := range append(slices.Clone(spec.InitContainers), spec.Containers...) {
		if c.Name == name {
			return c
		}
	}
	t.Fatalf("the source Job has no %s container", name)
	return corev1.Container{}
}

// The source Job is the build Job of its release: its name, its labels, the
// build clone's own script, the build pod's hardening and placement, and a
// push of the checkout to the App's repository under a source- tag. Only the
// clone reads the clone token.
func TestBuildpackSourceJobIsTheReleasesBuildClone(t *testing.T) {
	for _, repo := range []string{"https://github.com/o/r.git", "git@github.com:o/r.git", "ssh://git@github.com/o/r.git"} {
		o := opts()
		o.Builder = BuilderBuildpack
		o.Repo, o.RootDir, o.Workspace = repo, "services/api", "tea-a"
		o.CloneSecret, o.PushSecret = "hello-clone", "bex-registry-push"
		job := kpackSourceJob(o)

		if job.Name != JobName(o.Name, o.Revision) {
			t.Errorf("source Job %q, want the release's build Job name %q", job.Name, JobName(o.Name, o.Revision))
		}
		for key, value := range buildJobLabels(o) {
			if job.Labels[key] != value || job.Spec.Template.Labels[key] != value {
				t.Errorf("label %s = %q on the Job, %q on its pods; want the build Job's %q", key, job.Labels[key], job.Spec.Template.Labels[key], value)
			}
		}
		spec := job.Spec.Template.Spec
		names := make([]string, 0, len(spec.InitContainers)+len(spec.Containers))
		for _, c := range append(slices.Clone(spec.InitContainers), spec.Containers...) {
			names = append(names, c.Name)
		}
		if want := []string{clonePhase, sourcePackPhase, sourcePushPhase}; !slices.Equal(names, want) {
			t.Fatalf("source Job phases %v, want %v", names, want)
		}

		clone := sourceContainer(t, spec, clonePhase)
		want := buildCloneContainer(o, defaultGitImage)
		if !strings.HasSuffix(clone.Args[0], want.Args[0]) || clone.Image != want.Image {
			t.Errorf("the source Job's clone runs another script or image than the build clone")
		}
		if !strings.Contains(clone.Args[0], "git read-tree HEAD") || strings.Contains(clone.Args[0], "rm -rf .git\n") {
			t.Errorf("the clone does not leave the cleaned depth-1 .git kpack's go-git checkout had")
		}
		assertCredentialCustody(t, spec, o.CloneSecret)
		push := sourceContainer(t, spec, sourcePushPhase)
		if dst := push.Args[len(push.Args)-1]; dst != "docker://zot.bex-registry.svc:5000/tea-a/hello:"+registry.SourceTagPrefix+"gen-7" {
			t.Errorf("the source push goes to %q", dst)
		}
		if !slices.Contains(push.Args, "--digestfile") {
			t.Errorf("the source push reports no digest: %v", push.Args)
		}

		if spec.HostUsers == nil || *spec.HostUsers || spec.NodeSelector[execution.NodePoolLabel] != execution.UntrustedNodePool ||
			spec.AutomountServiceAccountToken == nil || *spec.AutomountServiceAccountToken || *spec.EnableServiceLinks {
			t.Errorf("the source pod is not hardened and placed as a build pod: %+v", spec)
		}
		if got, want := job.Spec.PodFailurePolicy, clonePodFailurePolicy(); len(got.Rules) != len(want.Rules) {
			t.Errorf("pod failure policy %+v, want the clone's %+v", got, want)
		}
		if *job.Spec.BackoffLimit != 2 || *job.Spec.ActiveDeadlineSeconds != int64(BuildTimeout/time.Second) {
			t.Errorf("backoff %d, deadline %d", *job.Spec.BackoffLimit, *job.Spec.ActiveDeadlineSeconds)
		}
	}
}

// assertCredentialCustody fails when a source Job container other than the
// clone reads the clone Secret, or one other than the push mounts the
// registry credential.
func assertCredentialCustody(t *testing.T, spec corev1.PodSpec, cloneSecret string) {
	t.Helper()
	for _, c := range append(slices.Clone(spec.InitContainers), spec.Containers...) {
		for _, e := range c.Env {
			if e.ValueFrom != nil && e.ValueFrom.SecretKeyRef != nil && e.ValueFrom.SecretKeyRef.Name == cloneSecret && c.Name != clonePhase {
				t.Errorf("container %s reads the clone Secret", c.Name)
			}
		}
		for _, m := range c.VolumeMounts {
			if m.Name == "push-registry-cred" && c.Name != sourcePushPhase {
				t.Errorf("container %s mounts the registry credential", c.Name)
			}
		}
	}
}

// sourcePod is a source Job pod in the given state, owned by job.
func sourcePod(job *batchv1.Job, statuses ...corev1.ContainerStatus) *corev1.Pod {
	pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{
		Name: job.Name + "-x7k2p", Namespace: job.Namespace,
		Labels: map[string]string{jobNameLabel: job.Name},
	}, Spec: corev1.PodSpec{NodeName: "tenant-1"}}
	for _, s := range statuses {
		if s.Name == sourcePushPhase {
			pod.Status.ContainerStatuses = append(pod.Status.ContainerStatuses, s)
		} else {
			pod.Status.InitContainerStatuses = append(pod.Status.InitContainerStatuses, s)
		}
	}
	return pod
}

func exited(name string, code int32, message string) corev1.ContainerStatus {
	return corev1.ContainerStatus{Name: name, State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{
		ExitCode: code, Message: message, FinishedAt: metav1.Now(),
	}}}
}

func finishedJob(job *batchv1.Job, condition batchv1.JobConditionType, reason string) *batchv1.Job {
	job.Status.Conditions = []batchv1.JobCondition{{Type: condition, Status: corev1.ConditionTrue, Reason: reason, LastTransitionTime: metav1.Now()}}
	if condition == batchv1.JobComplete {
		job.Status.CompletionTime = new(metav1.Now())
	}
	return job
}

// A buildpack build reports its source Job as a BuildKit build reports its
// Job: running, or failed with the step, the reason and the fault, and a
// tenant refusal fails it once. Only once the source image is pushed does the
// kpack Image appear, naming it by digest.
func TestBuildpackObservesItsSourceJobUntilTheImage(t *testing.T) {
	missing := `could not download the repository's Git LFS files: a file this commit stores in Git LFS does not exist on GitHub: "model.bin"`
	for _, tc := range []struct {
		name  string
		job   func(*batchv1.Job) *batchv1.Job
		pods  func(*batchv1.Job) []client.Object
		phase Phase
		fault Fault
		step  string
		tail  string
		image bool
		gone  bool
	}{
		{name: "running", job: func(j *batchv1.Job) *batchv1.Job { return j },
			pods:  func(j *batchv1.Job) []client.Object { return []client.Object{sourcePod(j, exited(clonePhase, 0, ""))} },
			phase: PhaseBuilding},
		{name: "a missing LFS object", job: func(j *batchv1.Job) *batchv1.Job { return finishedJob(j, batchv1.JobFailed, "PodFailurePolicy") },
			pods: func(j *batchv1.Job) []client.Object {
				return []client.Object{sourcePod(j, exited(clonePhase, ExitTenantError, missing))}
			},
			phase: PhaseFailed, fault: FaultTenant, step: "source checkout", tail: missing},
		{name: "a network fault, retried out", job: func(j *batchv1.Job) *batchv1.Job {
			return finishedJob(j, batchv1.JobFailed, "BackoffLimitExceeded")
		},
			pods: func(j *batchv1.Job) []client.Object {
				return []client.Object{sourcePod(j, exited(clonePhase, ExitTransient, "could not download the repository's Git LFS files: the connection to GitHub failed"))}
			},
			phase: PhaseFailed, fault: FaultInfra, step: "source checkout"},
		{name: "pushed", job: func(j *batchv1.Job) *batchv1.Job { return finishedJob(j, batchv1.JobComplete, "") },
			pods: func(j *batchv1.Job) []client.Object {
				return []client.Object{sourcePod(j, exited(clonePhase, 0, ""), exited(sourcePackPhase, 0, ""), exited(sourcePushPhase, 0, testSourceDigest+"\n"))}
			},
			phase: PhaseBuilding, image: true},
		{name: "pushed, its pod since gone", job: func(j *batchv1.Job) *batchv1.Job { return finishedJob(j, batchv1.JobComplete, "") },
			pods:  func(*batchv1.Job) []client.Object { return nil },
			phase: PhaseBuilding, gone: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o := opts()
			o.Builder, o.KpackRegistry = BuilderBuildpack, "zot.local:5000"
			o.CloneSecret = "hello-clone"
			job := tc.job(kpackSourceJob(o))
			objs := append(tc.pods(job), job,
				&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: o.CloneSecret, Namespace: o.Namespace}, Data: map[string][]byte{"token": []byte("redacted-token")}})
			o.Client = fakeClient(objs...)
			obs, err := EnsureBuild(context.Background(), o)
			if err != nil {
				t.Fatalf("EnsureBuild: %v", err)
			}
			if obs.Phase != tc.phase || obs.Fault != tc.fault || obs.FailedStep != tc.step || !strings.Contains(obs.Tail, tc.tail) {
				t.Errorf("observation = phase %v fault %q step %q tail %q; want %v %q %q %q", obs.Phase, obs.Fault, obs.FailedStep, obs.Tail, tc.phase, tc.fault, tc.step, tc.tail)
			}
			image := newKpackImage()
			err = o.Client.Get(context.Background(), client.ObjectKey{Namespace: o.Namespace, Name: kpackImageName(o)}, image)
			if !tc.image {
				if !apierrors.IsNotFound(err) {
					t.Fatalf("the kpack Image exists before its source image was pushed (%v)", err)
				}
			} else {
				if err != nil {
					t.Fatalf("the kpack Image was not created from the pushed source: %v", err)
				}
				if got, _, _ := unstructured.NestedString(image.Object, "spec", "source", "registry", "image"); got != "zot.local:5000/hello@"+testSourceDigest {
					t.Errorf("the kpack Image builds %q", got)
				}
				assertNoSecretHolds(t, o.Client, o.Namespace, []byte("redacted-token"), o.CloneSecret)
			}
			var cur batchv1.Job
			err = o.Client.Get(context.Background(), client.ObjectKeyFromObject(job), &cur)
			if tc.gone != apierrors.IsNotFound(err) {
				t.Errorf("source Job lookup = %v; want it deleted (%v) when its pods took its digest with them", err, tc.gone)
			}
		})
	}
}

// A push that exited 0 without a digest is not a source kpack can build.
func TestBuildpackRefusesASourcePushWithoutADigest(t *testing.T) {
	o := opts()
	o.Builder = BuilderBuildpack
	job := finishedJob(kpackSourceJob(o), batchv1.JobComplete, "")
	o.Client = fakeClient(job, sourcePod(job, exited(sourcePushPhase, 0, "oops")))
	if _, err := EnsureBuild(context.Background(), o); err == nil {
		t.Fatal("EnsureBuild accepted a source push that reported no digest")
	}
}

// TestKpackRefusesASourceItCannotFetchOverHTTPS: a repository bex-api would
// not admit (an App CR written some other way) fails the build for good,
// naming the forms that build, before any source Job or kpack object is
// created. A GitHub SSH spelling is not such a repository: the build clone
// fetches it over HTTPS (execution.GitHTTPSTransport).
func TestKpackRefusesASourceItCannotFetchOverHTTPS(t *testing.T) {
	for _, repo := range []string{
		"http://github.com/o/r.git",
		"git@gitlab.com:o/r.git",
		"ssh://git@github.com:22/o/r.git",
		"/srv/git/r.git",
		"",
	} {
		o := opts()
		o.Builder = BuilderBuildpack
		o.Repo = repo
		o.Client = fakeClient()
		obs, err := EnsureBuild(context.Background(), o)
		if err != nil {
			t.Fatalf("Repo %q: EnsureBuild: %v (want a terminal failure, not a retried error)", repo, err)
		}
		if obs.Phase != PhaseFailed || obs.Fault != FaultTenant || !strings.Contains(obs.Tail, "git@github.com:owner/repo.git") {
			t.Errorf("Repo %q: observation = %+v; want a tenant build failure naming the supported forms", repo, obs)
		}
		var job batchv1.Job
		if err := o.Client.Get(context.Background(), client.ObjectKey{Namespace: o.Namespace, Name: JobName(o.Name, o.Revision)}, &job); !apierrors.IsNotFound(err) {
			t.Errorf("Repo %q: source Job lookup = %v; want none created", repo, err)
		}
	}

	o := opts()
	o.Builder = BuilderBuildpack
	o.Repo = "git@github.com:o/r.git"
	o.Client = fakeClient()
	if obs, err := EnsureBuild(context.Background(), o); err != nil || obs.Phase == PhaseFailed {
		t.Fatalf("GitHub SSH spelling: EnsureBuild = %+v, %v; want the source Job dispatched", obs, err)
	}
	var job batchv1.Job
	if err := o.Client.Get(context.Background(), client.ObjectKey{Namespace: o.Namespace, Name: JobName(o.Name, o.Revision)}, &job); err != nil {
		t.Fatalf("GitHub SSH spelling: source Job: %v", err)
	}
}

// runSourcePack runs o's pack step, its real script and environment, on the
// checkout at dir under the host's sh, and returns its output and the layout
// it wrote.
func runSourcePack(t *testing.T, o Options, dir string) (string, string) {
	t.Helper()
	layout := filepath.Join(t.TempDir(), "image")
	pack := sourceContainer(t, kpackSourceJob(o).Spec.Template.Spec, sourcePackPhase)
	script := strings.NewReplacer(
		"cd "+sourceMount+"\n", "cd \"$BEX_TEST_SOURCE\"\n",
		sourceLayoutDir, layout+"/oci",
		"/tmp/bex-links", filepath.Join(t.TempDir(), "links"),
	).Replace(pack.Command[len(pack.Command)-1])
	cmd := exec.Command("sh", "-eu", "-c", script)
	// COPYFILE_DISABLE keeps macOS's tar from adding a ._ file per entry.
	cmd.Env = append(os.Environ(), "BEX_TEST_SOURCE="+dir, "COPYFILE_DISABLE=1")
	for _, e := range pack.Env {
		cmd.Env = append(cmd.Env, e.Name+"="+strings.Replace(e.Value, sourceMount, dir, 1))
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("pack step: %v\n%s", err, out)
	}
	return string(out), filepath.Join(layout, "oci")
}

// kpackExtract reads the layout's one image as kpack v0.18.0's registry fetch
// does (pkg/registry/fetch.go, pkg/archive ExtractTar): every layer's
// directories and regular files, and nothing else. It checks each digest
// and size the layout names.
func kpackExtract(t *testing.T, layout string) map[string]string {
	t.Helper()
	blob := func(d struct {
		MediaType, Digest string
		Size              int64
	}) []byte {
		b, err := os.ReadFile(filepath.Join(layout, "blobs", "sha256", strings.TrimPrefix(d.Digest, "sha256:")))
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(b)
		if "sha256:"+hex.EncodeToString(sum[:]) != d.Digest || int64(len(b)) != d.Size {
			t.Fatalf("blob %s has digest %x and size %d, want its descriptor's %d", d.Digest, sum, len(b), d.Size)
		}
		return b
	}
	type descriptor = struct {
		MediaType, Digest string
		Size              int64
	}
	var index struct{ Manifests []descriptor }
	raw, err := os.ReadFile(filepath.Join(layout, "index.json"))
	if err != nil || json.Unmarshal(raw, &index) != nil || len(index.Manifests) != 1 {
		t.Fatalf("index.json = %s (%v)", raw, err)
	}
	var manifest struct {
		Config descriptor
		Layers []descriptor
	}
	if err := json.Unmarshal(blob(index.Manifests[0]), &manifest); err != nil || len(manifest.Layers) != 1 {
		t.Fatalf("manifest: %v, %d layers", err, len(manifest.Layers))
	}
	var config struct {
		RootFS struct {
			DiffIDs []string `json:"diff_ids"`
		} `json:"rootfs"`
	}
	if err := json.Unmarshal(blob(manifest.Config), &config); err != nil {
		t.Fatal(err)
	}
	zr, err := gzip.NewReader(bytes.NewReader(blob(manifest.Layers[0])))
	if err != nil {
		t.Fatal(err)
	}
	uncompressed, err := io.ReadAll(zr)
	if err != nil {
		t.Fatal(err)
	}
	if sum := sha256.Sum256(uncompressed); len(config.RootFS.DiffIDs) != 1 || config.RootFS.DiffIDs[0] != "sha256:"+hex.EncodeToString(sum[:]) {
		t.Fatalf("diff_ids %v, want the uncompressed layer's digest", config.RootFS.DiffIDs)
	}
	files := map[string]string{}
	tr := tar.NewReader(bytes.NewReader(uncompressed))
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		name := strings.TrimPrefix(filepath.Clean("/"+h.Name), "/")
		switch h.Typeflag {
		case tar.TypeDir:
			files[name+"/"] = ""
		case tar.TypeReg:
			b, _ := io.ReadAll(tr)
			files[name] = string(b)
		}
	}
	return files
}

// kpackWorkspace writes the source image's files to a new volume as kpack does
// and returns the directory of it that image's build mounts at /workspace. The
// build pod's fsGroup makes the volume's root writable for the app's group; a
// directory below it is one ExtractTar creates, under umask 022.
func kpackWorkspace(t *testing.T, image *unstructured.Unstructured, files map[string]string) string {
	t.Helper()
	volume := t.TempDir()
	must(t, os.Chmod(volume, 0o777))
	for name, body := range files {
		path := filepath.Join(volume, name)
		if strings.HasSuffix(name, "/") {
			must(t, os.MkdirAll(path, 0o755))
			continue
		}
		must(t, os.MkdirAll(filepath.Dir(path), 0o755))
		must(t, os.WriteFile(path, []byte(body), 0o644))
	}
	subPath, _, _ := unstructured.NestedString(image.Object, "spec", "source", "subPath")
	return filepath.Join(volume, subPath)
}

// An app can write beside its source whether or not it has a root directory:
// NGINX makes its temporary directories in /workspace at start, and a root
// directory it could not write to ended every such deploy (w9-routine/186).
func TestBuildpackAppCanWriteToItsWorkspace(t *testing.T) {
	for _, rootDir := range []string{"", "web-servers/nginx"} {
		o := opts()
		o.Builder, o.RootDir = BuilderBuildpack, rootDir
		dir := t.TempDir()
		must(t, os.MkdirAll(filepath.Join(dir, rootDir), 0o755))
		must(t, os.WriteFile(filepath.Join(dir, rootDir, "nginx.conf"), []byte("daemon off;\n"), 0o644))
		_, layout := runSourcePack(t, o, dir)
		workspace := kpackWorkspace(t, KpackImage(o, testSourceDigest), kpackExtract(t, layout))
		if _, err := os.Stat(filepath.Join(workspace, "nginx.conf")); err != nil {
			t.Errorf("root directory %q: the app's source is not in /workspace: %v", rootDir, err)
		}
		info, err := os.Stat(workspace)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm()&0o020 == 0 {
			t.Errorf("root directory %q: /workspace is %v, which the app's group cannot write to", rootDir, info.Mode())
		}
	}
}

// linkedCheckout is a checkout whose app directory holds links of every kind.
func linkedCheckout(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	write := func(name, body string) {
		must(t, os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755))
		must(t, os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644))
	}
	link := func(target, name string) {
		must(t, os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755))
		must(t, os.Symlink(target, filepath.Join(dir, name)))
	}
	write("README.md", "readme\n")
	write("app/data/model.bin", "weights\n")
	write("app/run.sh", "#!/bin/sh\n")
	must(t, os.Chmod(filepath.Join(dir, "app/run.sh"), 0o755))
	write("shared/config/base.json", "{}\n")
	write(".git/HEAD", "ref: refs/heads/main\n")
	link("data/model.bin", "app/weights.bin")    // a file
	link("data", "app/assets")                   // a directory
	link("../README.md", "app/README.md")        // out of the root directory, in the repository
	link("../shared", "app/shared")              // a directory holding a link
	link("config/base.json", "shared/base.json") // resolved from shared/, not from app/shared/
	link("/etc/hosts", "app/hosts")              // outside the repository
	link("nowhere", "app/dangling")              // nowhere
	link("..", "app/data/up")                    // back into itself
	link("$(touch pwned)\nx", "app/odd")         // a name no log line may carry
	return dir
}

// A root directory's source image holds exactly what the whole checkout's
// image holds under it, its links resolved in the whole repository, and
// nothing beside it: no sibling, no .git. A root directory that is a link
// itself is the directory it points to.
func TestRootDirectorySourceIsThatDirectoryOfTheCheckout(t *testing.T) {
	_, layout := runSourcePack(t, Options{Builder: BuilderBuildpack}, linkedCheckout(t))
	whole := kpackExtract(t, layout)
	for _, rootDir := range []string{"app", "app/data", "app/assets", "app/shared"} {
		want := map[string]string{}
		for name, body := range whole {
			if rel, ok := strings.CutPrefix(name, rootDir+"/"); ok {
				want[cmp.Or(rel, "/")] = body
			}
		}
		_, layout := runSourcePack(t, Options{Builder: BuilderBuildpack, RootDir: rootDir}, linkedCheckout(t))
		if got := kpackExtract(t, layout); len(want) < 2 || !maps.Equal(got, want) {
			t.Errorf("root directory %q: the source image holds %q, want %q", rootDir,
				slices.Sorted(maps.Keys(got)), slices.Sorted(maps.Keys(want)))
		}
	}
}

// kpack keeps only a source image's directories and regular files, so the
// pack step makes each symbolic link a copy of what it points to in the
// repository, resolved from where it was committed, and leaves out one that
// points outside the repository, nowhere, or back into itself. The build log
// gives counts, never the tenant's paths.
func TestSourcePackCopiesWhatEachLinkPointsTo(t *testing.T) {
	dir := linkedCheckout(t)
	out, layout := runSourcePack(t, Options{Builder: BuilderBuildpack}, dir)
	files := kpackExtract(t, layout)
	for name, want := range map[string]string{
		"app/weights.bin":             "weights\n",
		"app/assets/model.bin":        "weights\n",
		"app/README.md":               "readme\n",
		"app/shared/base.json":        "{}\n",
		"app/shared/config/base.json": "{}\n",
		"shared/base.json":            "{}\n",
		"app/run.sh":                  "#!/bin/sh\n",
		".git/HEAD":                   "ref: refs/heads/main\n",
	} {
		if got, ok := files[name]; !ok || got != want {
			t.Errorf("%s = %q (present %v), want %q", name, got, ok, want)
		}
	}
	for _, name := range []string{"app/hosts", "app/dangling", "app/data/up", "app/data/up/", "app/odd"} {
		if _, ok := files[name]; ok {
			t.Errorf("%s reached the source image", name)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "pwned")); err == nil {
		t.Error("a link's name ran as a command")
	}
	if !strings.Contains(out, "keeps no symbolic links: 5 became copies") || !strings.Contains(out, "4 symbolic links point outside the repository or nowhere") {
		t.Errorf("the pack step's log:\n%s", out)
	}
	if strings.Contains(out, "app/") || strings.Contains(out, "pwned") {
		t.Errorf("the log names the tenant's paths:\n%s", out)
	}
}

// The source image is the build clone's checkout: a private repository's Git
// LFS files with their content and its submodule's files, and a .git that
// names no credential, so the kpack build that extracts it reads what a
// native build reads.
func TestBuildpackSourceImageHoldsLFSFilesAndSubmodules(t *testing.T) {
	s := githubtest.New(t, lfsToken, githubtest.Serve)
	lib := s.Repo(t, "octo/lib", map[string]string{"lib.txt": "lib\n"}, map[string][]byte{"data/table.bin": lfsModel})
	s.Repo(t, "octo/app", map[string]string{"web/Procfile": "web: ./run\n"}, map[string][]byte{"web/model.bin": lfsModel},
		githubtest.Submodule{Path: "web/lib", URL: "https://github.com/octo/lib", Commit: lib})
	o := Options{Builder: BuilderBuildpack, Repo: "https://github.com/octo/app", Ref: "main", RootDir: "web", CloneSecret: "app-clone"}
	dest := t.TempDir()
	out, code, message, _ := lfsClone(t, s, o, dest, cloneGitLimit)
	if code != 0 {
		t.Fatalf("clone exit %d (%q):\n%s", code, message, out)
	}
	_, layout := runSourcePack(t, o, dest)
	files := kpackExtract(t, layout)
	for name, want := range map[string]string{
		"model.bin":          string(lfsModel),
		"lib/data/table.bin": string(lfsModel),
		"lib/lib.txt":        "lib\n",
		"Procfile":           "web: ./run\n",
	} {
		if got := files[name]; got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
	// Without a root directory the image is the whole checkout, .git included.
	o.RootDir = ""
	_, layout = runSourcePack(t, o, dest)
	files = kpackExtract(t, layout)
	if files["web/model.bin"] != string(lfsModel) {
		t.Error("the whole checkout's image lacks the LFS file")
	}
	if _, ok := files[".git/HEAD"]; !ok {
		t.Error("the source image has no .git for Paketo's git buildpack")
	}
	for name, body := range files {
		if strings.HasPrefix(name, ".git/") && (strings.Contains(body, lfsToken) || strings.Contains(body, githubtest.SignedQuery)) {
			t.Errorf("%s holds the clone's credential or a signed link", name)
		}
	}
}

// A buildpack build takes one slot in the active-build gate however far it
// has got: its running source Job, then its kpack Image, which is created
// once the source Job has finished (docs/ADR060 D6).
func TestBuildpackBuildTakesOneActiveBuildSlot(t *testing.T) {
	o := opts()
	o.Builder, o.Workspace = BuilderBuildpack, "tea-a"
	running := kpackSourceJob(o)
	pushed := finishedJob(kpackSourceJob(o), batchv1.JobComplete, "")
	building := KpackImage(o, testSourceDigest)
	for name, objs := range map[string][]client.Object{
		"source Job running":         {running},
		"source pushed, kpack build": {pushed, building},
	} {
		total, byWorkspace, err := ActiveBuildsByWorkspace(context.Background(), fakeClient(objs...), o.namespaces())
		if err != nil {
			t.Fatal(err)
		}
		if total != 1 || byWorkspace["tea-a"] != 1 {
			t.Errorf("%s: %d active builds (%v), want the one build counted once", name, total, byWorkspace)
		}
	}
}
