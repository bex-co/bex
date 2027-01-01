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
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/operator/internal/build/dockertest"
	"github.com/bex-co/bex/lego/operator/internal/cachesave"
	"github.com/bex-co/bex/lego/operator/internal/cachesave/cachesavetest"
	"github.com/bex-co/bex/lego/operator/internal/execution"
	"github.com/bex-co/bex/lego/operator/internal/publish"
)

const (
	testCacheSecret    = "bex-build-cache-s3"
	testCacheSaveImage = "bex:cache-save"
)

// s3CacheOpts is a source build with BEX_BUILD_CACHE=s3.
func s3CacheOpts() Options {
	o := cacheOpts()
	o.CacheStore = CacheStore{
		Endpoint: "https://s3.eu-central-2.wasabisys.com",
		Bucket:   "bex-build-cache",
		Region:   "eu-central-2",
		Secret:   testCacheSecret,
	}
	o.CacheSaveImage = testCacheSaveImage
	return o
}

// cacheSaveUnderTest makes this test binary cache-save (TestMain), as the rig
// runs it (cacheScriptRig.cacheSave).
const cacheSaveUnderTest = "BEX_CACHE_SAVE_UNDER_TEST"

func TestMain(m *testing.M) {
	if os.Getenv(cacheSaveUnderTest) == "1" {
		os.Exit(cachesave.Main())
	}
	dockertest.Isolate()
	os.Exit(m.Run())
}

func s3Spec(o Options) corev1.PodSpec {
	return BuildJob(o, o.ImageRef()).Spec.Template.Spec
}

func TestS3BuildCacheKeepsEveryCredentialOutOfBuildKit(t *testing.T) {
	// ADR060 D3's founding invariant, restated for a store whose credential is
	// bucket-wide: the container that runs tenant RUN steps must hold no part of
	// it, and the credentialed phases must hold nothing else.
	for _, skip := range []bool{false, true} {
		o := s3CacheOpts()
		o.SkipCacheImport = skip
		spec := s3Spec(o)

		bk := cachePhaseIn(&spec, "buildkit")
		if bk == nil {
			t.Fatal("buildkit phase missing")
		}
		raw, err := json.Marshal(bk)
		if err != nil {
			t.Fatal(err)
		}
		for _, token := range []string{testCacheSecret, "AWS_", "s3://", o.CacheStore.Endpoint} {
			if strings.Contains(string(raw), token) {
				t.Errorf("skipImport=%v: the buildkit container carries %q", skip, token)
			}
		}
		if len(bk.EnvFrom) != 0 {
			t.Errorf("skipImport=%v: buildkit has envFrom %v", skip, bk.EnvFrom)
		}

		phases := []string{cacheCheckPhase, cacheRestorePhase, cacheSavePhase}
		if skip {
			phases = []string{cachePurgePhase, cacheSavePhase}
		}
		for _, name := range phases {
			c := cachePhaseIn(&spec, name)
			if c == nil {
				t.Fatalf("skipImport=%v: %s phase missing", skip, name)
			}
			// cache-save runs beside BuildKit, so it is bex's own, which reads
			// tenant files only inside its trees (internal/cachesave); the
			// phases ahead of BuildKit run aws-cli.
			if name == cacheSavePhase {
				if c.Image != testCacheSaveImage || !slices.Equal(c.Command, []string{CacheSaveBinary}) {
					t.Errorf("%s runs %q %q, want bex's %s", name, c.Image, c.Command, CacheSaveBinary)
				}
			} else if c.Image != publish.DefaultAWSCLIImage {
				t.Errorf("%s runs %q, want the pinned aws-cli image", name, c.Image)
			}
			if len(c.EnvFrom) != 1 || c.EnvFrom[0].SecretRef == nil || c.EnvFrom[0].SecretRef.Name != testCacheSecret {
				t.Fatalf("%s envFrom = %+v, want exactly the cache Secret", name, c.EnvFrom)
			}
			// A missing Secret must cost the cache, never the build: a required
			// envFrom would hold the pod in CreateContainerConfigError.
			if opt := c.EnvFrom[0].SecretRef.Optional; opt == nil || !*opt {
				t.Errorf("%s requires the cache Secret; a missing one would wedge the build", name)
			}
			if mountByName(c.VolumeMounts, "push-registry-cred") != nil {
				t.Errorf("%s mounts the registry push credential, which an S3 phase never needs", name)
			}
			if *c.SecurityContext.AllowPrivilegeEscalation || len(c.SecurityContext.Capabilities.Drop) == 0 {
				t.Errorf("%s is not restricted: %+v", name, c.SecurityContext)
			}
		}
	}
}

func TestS3BuildCacheTargetsOnlyThisAppLifetime(t *testing.T) {
	// The prefix is the isolation boundary inside a bucket the credential can
	// read whole: it must carry the workspace and the App's UID, so neither a
	// same-named App in another workspace nor this App's recreation can read
	// the layers.
	o := s3CacheOpts()
	const want = "s3://bex-build-cache/bc-tea-w1/uid-hello/layer-cache/"
	spec := s3Spec(o)
	for _, name := range []string{cacheCheckPhase, cacheRestorePhase, cacheSavePhase} {
		if got := envValue(cachePhaseIn(&spec, name).Env, "BEX_CACHE_URI"); got != want {
			t.Errorf("%s BEX_CACHE_URI = %q, want %q", name, got, want)
		}
	}
	other := s3CacheOpts()
	other.Workspace = "tea-w2"
	recreated := s3CacheOpts()
	recreated.AppUID = "uid-hello-2"
	for label, alt := range map[string]Options{"another workspace": other, "a recreated App": recreated} {
		if alt.layerCachePrefix() == o.layerCachePrefix() {
			t.Errorf("%s shares the cache prefix %q", label, o.layerCachePrefix())
		}
	}
	// The values reach the script as env, never as script text.
	for _, name := range []string{cacheCheckPhase, cacheRestorePhase} {
		if c := cachePhaseIn(&spec, name); strings.Contains(scriptOf(t, c), "bex-build-cache") {
			t.Errorf("%s splices the bucket into its script", name)
		}
	}
	if c := cachePhaseIn(&spec, cacheSavePhase); len(c.Command) != 1 || len(c.Args) != 0 {
		t.Errorf("cache-save takes more than its env: %q %q", c.Command, c.Args)
	}
}

func TestS3BuildCacheAddsOnlyWhatItClaimsToAdd(t *testing.T) {
	// The S3 backend changes only the phases that carry the layout: with them,
	// their volumes, the buildkit mounts and the export flag stripped, the Job is
	// the gate-off Job exactly. The BuildKit half is shared with the registry
	// backend, so the same strip must work for both. A native build also
	// carries $XDG_CACHE_HOME (w9/m493): its two volumes, their buildkit
	// mounts and the env pointing buildctl-daemonless.sh at the wrapper, and
	// tells its resolve phase where to see whether one was restored (w8/429).
	for _, tc := range []struct {
		name string
		o    Options
	}{
		{"dockerfile", s3CacheOpts()},
		{"native+signing", func() Options {
			o := s3CacheOpts()
			o.Builder, o.Runtime, o.BuildCommand, o.StartCommand = BuilderNative, "node", "npm ci", "npm start"
			o.RuntimeEnvSecret, o.SignKeySecret, o.NativeResolverImage = "env", "signing", "bex:resolver"
			return o
		}()},
		{"clear-cache", func() Options { o := s3CacheOpts(); o.SkipCacheImport = true; return o }()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			off := tc.o
			off.BuildCache = false
			want := BuildJob(off, off.ImageRef())
			got := BuildJob(tc.o, tc.o.ImageRef())
			withoutCacheSaveRule(got)
			spec := &got.Spec.Template.Spec
			withoutCachePhasesBesideBuildKit(t, spec, &want.Spec.Template.Spec)
			spec.Volumes = slices.DeleteFunc(spec.Volumes, func(v corev1.Volume) bool {
				return v.Name == cacheInVolume || v.Name == cacheOutVolume || v.Name == xdgInVolume || v.Name == xdgOutVolume
			})
			if c := containerByName(spec.InitContainers, nativeResolveContainer); c != nil {
				c.VolumeMounts = slices.DeleteFunc(c.VolumeMounts, func(m corev1.VolumeMount) bool { return m.Name == xdgInVolume })
				c.Env = slices.DeleteFunc(c.Env, func(e corev1.EnvVar) bool { return e.Name == NativeCacheTransferEnv })
			}
			if c := cachePhaseIn(spec, buildkitPhase); c != nil {
				c.VolumeMounts = slices.DeleteFunc(c.VolumeMounts, func(m corev1.VolumeMount) bool {
					return m.MountPath == cacheInMount || m.MountPath == cacheOutMount || m.MountPath == xdgInMount || m.MountPath == xdgOutMount
				})
				c.Command[scriptIndex(t, c)] = buildkitScriptWithoutCache(off)
			}
			for _, pod := range []*corev1.PodSpec{&want.Spec.Template.Spec, &got.Spec.Template.Spec} {
				for _, cs := range [][]corev1.Container{pod.InitContainers, pod.Containers} {
					for i := range cs {
						cs[i].Env = slices.DeleteFunc(cs[i].Env, func(e corev1.EnvVar) bool { return e.Name == "BEX_MESSAGE_BYTES" })
					}
				}
			}
			// A native recipe also carries the kept directories' mount, seed and
			// save step (depscache.go).
			if prep := containerByName(spec.InitContainers, "prepare-native-build"); prep != nil {
				mount, seed, save := nativeDepsRecipe(tc.o.depsCache())
				for i := range prep.Env {
					if prep.Env[i].Name == "BEX_NATIVE_DOCKERFILE" {
						prep.Env[i].Value = strings.NewReplacer(execution.KubernetesLiteral(seed), "", execution.KubernetesLiteral(save), "", mount, "").Replace(prep.Env[i].Value)
					}
				}
			}
			if !reflect.DeepEqual(want, got) {
				wantJSON, _ := json.MarshalIndent(want, "", "  ")
				gotJSON, _ := json.MarshalIndent(got, "", "  ")
				t.Errorf("the S3 cache changed something outside its seams\ngate off:\n%s\n\ngate on, seams stripped:\n%s", wantJSON, gotJSON)
			}
		})
	}
}

func TestS3BuildCacheShareTheRegistryBackendsBuildKitSide(t *testing.T) {
	// Only the carriers differ: BuildKit's flags, mounts and import guard are
	// the ones measured against a real BuildKit for the registry backend.
	// BEX_MESSAGE_BYTES follows the pod's container count (w8/295), which
	// includes S3's cache-check phase (w6/222).
	s3, reg := s3CacheOpts(), cacheOpts()
	bkS3 := cachePhaseIn(new(s3Spec(s3)), "buildkit")
	bkReg := cachePhaseIn(new(s3Spec(reg)), "buildkit")
	for _, c := range []*corev1.Container{bkS3, bkReg} {
		c.Env = slices.DeleteFunc(c.Env, func(e corev1.EnvVar) bool { return e.Name == "BEX_MESSAGE_BYTES" })
	}
	if !reflect.DeepEqual(bkS3, bkReg) {
		t.Errorf("the buildkit phase differs between backends:\ns3:       %+v\nregistry: %+v", bkS3, bkReg)
	}
}

func TestS3BuildCacheOffUnlessEverythingItNeedsIsThere(t *testing.T) {
	plain := opts()
	plain.Workspace = "tea-w1"
	plain.PushSecret = "reg-pull-tea-w1-hello"
	baseline, err := json.Marshal(BuildJob(plain, plain.ImageRef()))
	if err != nil {
		t.Fatal(err)
	}
	// A configured store behind a closed gate is the gate-off Job, byte for byte.
	gateOff := s3CacheOpts()
	gateOff.BuildCache = false
	if got, _ := json.Marshal(BuildJob(gateOff, gateOff.ImageRef())); string(got) != string(baseline) {
		t.Error("a configured store with BuildCache off changed the Job")
	}
	// No App UID means no prefix of its own: uncached, and never silently on
	// the registry the S3 store exists to keep caches out of.
	noUID := s3CacheOpts()
	noUID.AppUID = ""
	plain.AppUID = ""
	want, _ := json.Marshal(BuildJob(plain, plain.ImageRef()))
	if got, _ := json.Marshal(BuildJob(noUID, noUID.ImageRef())); string(got) != string(want) {
		t.Errorf("an S3 cache with no App UID still adds cache seams:\n%s", got)
	}
	// No image to run bex's cache-save from: the build runs uncached rather
	// than on another saver or the registry.
	noSaver := s3CacheOpts()
	noSaver.CacheSaveImage = ""
	if got, _ := json.Marshal(BuildJob(noSaver, noSaver.ImageRef())); string(got) != string(baseline) {
		t.Errorf("an S3 cache with no cache-save image still adds cache seams:\n%s", got)
	}
	// A store with no key for this build (its workspace's own key is not
	// minted yet) runs uncached, never on the registry or another key.
	keyless := s3CacheOpts()
	keyless.CacheStore.Secret = ""
	if got, _ := json.Marshal(BuildJob(keyless, keyless.ImageRef())); string(got) != string(baseline) {
		t.Errorf("an S3 cache with no key still adds cache seams:\n%s", got)
	}
	// A half-configured store is not an S3 store: the registry backend stays.
	half := s3CacheOpts()
	half.CacheStore.Endpoint = ""
	if c := cachePhaseIn(new(s3Spec(half)), cacheRestorePhase); c == nil || c.Image != defaultPushImage {
		t.Errorf("a store with no endpoint did not leave the registry backend in place: %+v", c)
	}
}

func TestS3BuildCacheClearPurgesInsteadOfRestoring(t *testing.T) {
	o := s3CacheOpts()
	o.SkipCacheImport = true
	spec := s3Spec(o)
	if cachePhaseIn(&spec, cacheCheckPhase) != nil {
		t.Fatal("a clear-cache rebuild checks for a prior cache")
	}
	if cachePhaseIn(&spec, cacheRestorePhase) != nil {
		t.Fatal("a clear-cache rebuild restores prior layers")
	}
	purge := cachePhaseIn(&spec, cachePurgePhase)
	if purge == nil || !strings.Contains(scriptOf(t, purge), `rm "$BEX_CACHE_URI" --recursive`) {
		t.Fatalf("a clear-cache rebuild does not purge the App's prefix: %+v", purge)
	}
	if cachePhaseIn(&spec, cacheSavePhase) == nil {
		t.Fatal("a clear-cache rebuild must still save a fresh cache")
	}
	if volByName(spec.Volumes, cacheInVolume) != nil {
		t.Fatal("a clear-cache rebuild mounts cache-in")
	}
	order := map[string]int{}
	for i, name := range phaseNames(&spec) {
		order[name] = i
	}
	if order[cachePurgePhase] < order["clone"] || order[cachePurgePhase] > order["buildkit"] {
		t.Errorf("purge must run after the clone and before buildkit: %v", phaseNames(&spec))
	}
}

func TestS3BuildCachePhasesAreBoundedBelowTheBuild(t *testing.T) {
	// A hung store connection never exits, so the best-effort wrapper cannot
	// catch it; the phase-wide deadline is what does.
	spec := s3Spec(s3CacheOpts())
	for _, name := range []string{cacheCheckPhase, cacheRestorePhase, cacheSavePhase} {
		c := cachePhaseIn(&spec, name)
		secs := envValue(c.Env, "BEX_CACHE_BUDGET_SECONDS")
		d, err := time.ParseDuration(secs + "s")
		if err != nil || d <= 0 || d >= BuildTimeout {
			t.Errorf("%s budget %q does not bound the phase below the %s build", name, secs, BuildTimeout)
		}
		if name != cacheSavePhase && !strings.Contains(scriptOf(t, c), `timeout "$bex_left" aws`) {
			t.Errorf("%s runs aws without the shared deadline", name)
		}
	}
	if got := envValue(cachePhaseIn(&spec, cacheSavePhase).Env, "BEX_CACHE_MAX_BYTES"); got != "8000000000" {
		t.Errorf("cache-save bound = %q, want the 8G volume bound", got)
	}
}

func TestCachePurgeJobDeletesTheWholeAppLifetimeAndOnlyIt(t *testing.T) {
	store := s3CacheOpts().CacheStore
	job, err := CachePurgeJob("hello", "uid-hello", "tea-w1", "tea-w1-ns", store, false, "bex-build", "cache-purge-hello-1234")
	if err != nil {
		t.Fatal(err)
	}
	c := job.Spec.Template.Spec.Containers[0]
	if got := envValue(c.Env, "BEX_CACHE_URI"); got != "s3://bex-build-cache/bc-tea-w1/uid-hello/" {
		t.Errorf("purge URI = %q, want the App's whole root", got)
	}
	if got := envValue(c.Env, "BEX_LEGACY_CACHE_URI"); got != "" {
		t.Errorf("a purge with a workspace key names the root before workspace keys, %q, which that key cannot reach", got)
	}
	// Not best-effort: the finalizer must see a failure to retry it.
	if strings.Contains(c.Command[len(c.Command)-1], "||") {
		t.Errorf("the finalizer purge swallows its failure: %q", c.Command)
	}
	if ref := c.EnvFrom[0].SecretRef; ref.Name != testCacheSecret || (ref.Optional != nil && *ref.Optional) {
		t.Errorf("purge credential = %+v, want the cache Secret, required", ref)
	}
	if job.Labels[execution.LabelAppUID] != "uid-hello" || job.Labels[execution.LabelComponent] != CachePurgeComponent {
		t.Errorf("purge Job labels %v cannot be tied to its App lifetime", job.Labels)
	}
	pod := job.Spec.Template.Spec
	// bex-build-job-shape admission: pod user namespace, no token, a volume.
	if pod.HostUsers == nil || *pod.HostUsers || pod.AutomountServiceAccountToken == nil || *pod.AutomountServiceAccountToken || len(pod.Volumes) == 0 {
		t.Errorf("purge pod fails the bex-build Job shape: %+v", pod)
	}
	if _, err := CachePurgeJob("hello", "", "tea-w1", "", store, false, "bex-build", "x"); err == nil {
		t.Error("an empty App UID would purge the whole bucket, and was accepted")
	}
	keyless := store
	keyless.Secret = ""
	if _, err := CachePurgeJob("hello", "uid-hello", "tea-w1", "", keyless, false, "bex-build", "x"); err == nil {
		t.Error("a purge with no key to hold was accepted")
	}
}

// Before workspace keys a scoped App's caches lived at <workspace>/<app-uid>/.
// While the bucket-wide key that reaches that root remains, App deletion
// removes it too, and fails when either removal fails.
func TestCachePurgeJobAlsoRemovesTheRootBeforeWorkspaceKeys(t *testing.T) {
	store := s3CacheOpts().CacheStore
	job, err := CachePurgeJob("hello", "uid-hello", "tea-w1", "tea-w1-ns", store, true, "bex-build", "cache-purge-hello-1234")
	if err != nil {
		t.Fatal(err)
	}
	c := job.Spec.Template.Spec.Containers[0]
	if got := envValue(c.Env, "BEX_LEGACY_CACHE_URI"); got != "s3://bex-build-cache/tea-w1/uid-hello/" {
		t.Errorf("legacy purge URI = %q, want the App's root before workspace keys", got)
	}
	script := c.Command[len(c.Command)-1]
	if !strings.Contains(script, `"$BEX_CACHE_URI" --recursive`) || !strings.Contains(script, `"$BEX_LEGACY_CACHE_URI" --recursive`) ||
		strings.Contains(script, "||") {
		t.Errorf("the purge does not remove both roots, failing on either: %q", script)
	}
	// An unlabeled App's root never moved: there is nothing else to remove.
	job, err = CachePurgeJob("hello", "uid-hello", "", "", store, true, "bex-build", "x")
	if err != nil {
		t.Fatal(err)
	}
	if got := envValue(job.Spec.Template.Spec.Containers[0].Env, "BEX_LEGACY_CACHE_URI"); got != "" {
		t.Errorf("an unlabeled App's purge names a legacy root %q", got)
	}
}

func TestCachePhaseSignalsReadOnlyOurOwnOutcomes(t *testing.T) {
	start := metav1.NewTime(time.Unix(1000, 0))
	term := func(name, msg string, secs int64) corev1.ContainerStatus {
		return corev1.ContainerStatus{Name: name, State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{
			Message: msg, StartedAt: start, FinishedAt: metav1.NewTime(start.Add(time.Duration(secs) * time.Second)),
		}}}
	}
	pod := &corev1.Pod{Status: corev1.PodStatus{
		InitContainerStatuses: []corev1.ContainerStatus{
			term("clone", "hit 5", 1),
			term(cacheRestorePhase, "hit 1048576\n", 4),
		},
		ContainerStatuses: []corev1.ContainerStatus{
			term(pushContainer, "", 2),
			term(cacheSavePhase, "saved 2097152", 9),
		},
	}}
	got := cachePhaseSignals(pod)
	want := []CachePhaseSignal{
		{Phase: cacheRestorePhase, Kind: CacheKindLayer, Outcome: CacheHit, Seconds: 4, Bytes: 1 << 20},
		{Phase: cacheSavePhase, Kind: CacheKindLayer, Outcome: CacheSaved, Seconds: 9, Bytes: 2 << 20},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("cachePhaseSignals = %+v, want %+v", got, want)
	}
	// A native build's phase reports its $XDG_CACHE_HOME archive on a line of
	// its own, in either order, with the archive's own seconds: the layer
	// line keeps the phase's, since the two transfers run side by side.
	native := &corev1.Pod{Status: corev1.PodStatus{
		InitContainerStatuses: []corev1.ContainerStatus{
			term(cacheRestorePhase, "xdg hit 3145728 2\nmiss\n", 5),
		},
		ContainerStatuses: []corev1.ContainerStatus{
			term(cacheSavePhase, "saved 10\nxdg skipped 0 0\n", 3),
		},
	}}
	got = cachePhaseSignals(native)
	want = []CachePhaseSignal{
		{Phase: cacheRestorePhase, Kind: CacheKindXDG, Outcome: CacheHit, Seconds: 2, Bytes: 3 << 20},
		{Phase: cacheRestorePhase, Kind: CacheKindLayer, Outcome: CacheMiss, Seconds: 5},
		{Phase: cacheSavePhase, Kind: CacheKindLayer, Outcome: CacheSaved, Seconds: 3, Bytes: 10},
		{Phase: cacheSavePhase, Kind: CacheKindXDG, Outcome: CacheSkipped},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("native cachePhaseSignals = %+v, want %+v", got, want)
	}
	// Each phase may report only its own outcomes, and a registry-backend
	// phase, which writes nothing, reports none.
	for _, status := range []corev1.ContainerStatus{
		term(cacheRestorePhase, "saved 10", 1),
		term(cacheSavePhase, "hit", 1),
		term(cachePurgePhase, "purged everything now", 1),
		term(cacheRestorePhase, "", 1),
		term(cacheRestorePhase, "pwned 1", 1),
		// The archive's lines carry exactly their four fields, its own
		// outcomes (a layer restore's "incomplete" is no archive's), and a
		// whole number of seconds.
		term(cacheRestorePhase, "xdg hit 10", 1),
		term(cacheRestorePhase, "xdg incomplete 0 1", 1),
		term(cachePurgePhase, "xdg hit 0 1", 1),
		term(cacheSavePhase, "xdg saved 10 -1", 1),
		term(cacheSavePhase, "xdg saved 10 1 extra", 1),
		term(cacheSavePhase, "layer saved 10", 1),
	} {
		p := &corev1.Pod{Status: corev1.PodStatus{InitContainerStatuses: []corev1.ContainerStatus{status}}}
		if got := cachePhaseSignals(p); len(got) != 0 {
			t.Errorf("%s %q was read as %+v", status.Name, status.State.Terminated.Message, got)
		}
	}
	// One outcome per kind: a second line of a kind already read is not a
	// second observation.
	twice := &corev1.Pod{Status: corev1.PodStatus{ContainerStatuses: []corev1.ContainerStatus{
		term(cacheSavePhase, "saved 1\nsaved 2\nxdg saved 3 1\nxdg error 0 1", 1),
	}}}
	if got := cachePhaseSignals(twice); len(got) != 2 || got[0].Bytes != 1 || got[1].Bytes != 3 {
		t.Errorf("repeated lines read as %+v", got)
	}
}

// --- the phase scripts, run against a fake store ---

// fakeAWS stands in for aws-cli, mapping s3://<bucket>/<key> onto $FAKE_S3.
// It honours exactly the flags the phases rely on and nothing more:
// --no-follow-symlinks (without it, symlinks are followed, so a dropped flag
// leaks), the blobs include filter, and --delete. Every call is logged, and
// FAKE_S3_FAIL=<subcommand> makes that subcommand fail, with exit status
// FAKE_S3_FAIL_RC (default 1). FAKE_S3_HOLD=<subcommand> holds that
// subcommand in flight: it creates $FAKE_S3_HOLD_AT.held and waits for
// $FAKE_S3_HOLD_AT.go. ls answers as aws-cli does: one line per matching key,
// and exit 1 when none matches.
const fakeAWS = `#!/bin/sh
shift 2 # --endpoint-url <url>
[ "$1" = s3 ] || exit 64
shift
cmd=$1
shift
echo "$cmd $*" >> "$FAKE_S3_LOG"
if [ -n "$FAKE_S3_CONFIG_WANT" ]; then
  cmp -s "$FAKE_S3_CONFIG_WANT" "$AWS_CONFIG_FILE" || exit 64
fi
[ "$FAKE_S3_FAIL" = "$cmd" ] && exit "${FAKE_S3_FAIL_RC:-1}"
if [ "${FAKE_S3_HOLD:-}" = "$cmd" ]; then
  : > "$FAKE_S3_HOLD_AT.held"
  while [ ! -e "$FAKE_S3_HOLD_AT.go" ]; do sleep 0.05; done
fi
local_of() { printf '%s/%s' "$FAKE_S3" "${1#s3://}"; }
case "$cmd" in
rm)
  rm -rf "$(local_of "$1")"
  ;;
ls)
  f=$(local_of "$1")
  [ -f "$f" ] || exit 1
  printf '2026-11-18 10:00:00 %10s %s\n' "$(wc -c < "$f" | tr -d ' ')" "$(basename "$f")"
  ;;
cp)
  case "$1" in
  s3://*)
    [ -f "$(local_of "$1")" ] || exit 1
    cp "$(local_of "$1")" "$2"
    ;;
  *)
    mkdir -p "$(dirname "$(local_of "$2")")"
    cp "$1" "$(local_of "$2")"
    ;;
  esac
  ;;
sync)
  src=$1 dst=$2
  case "$src" in
  s3://*)
    [ -d "$(local_of "$src")" ] || exit 0
    mkdir -p "$dst"
    cp -R "$(local_of "$src")/." "$dst/"
    # FAKE_CLOCK counts what that took a store that sends FAKE_S3_RATE bytes a
    # second.
    [ -z "$FAKE_S3_RATE" ] || echo $(( $(find "$dst" -type f -exec cat {} + | wc -c) / FAKE_S3_RATE )) >> "$FAKE_CLOCK"
    ;;
  *)
    follow=-L
    case " $* " in *" --no-follow-symlinks "*) follow= ;; esac
    store=$(local_of "$dst")
    mkdir -p "$store/blobs/sha256"
    for f in $(find $follow "$src/blobs/sha256" -type f 2>/dev/null); do
      [ -f "$store/blobs/sha256/$(basename "$f")" ] || cp "$f" "$store/blobs/sha256/"
    done
    case " $* " in *" --delete "*)
      for f in "$store"/blobs/sha256/*; do
        [ -e "$f" ] || continue
        n=$(basename "$f")
        [ -f "$src/blobs/sha256/$n" ] && [ ! -L "$src/blobs/sha256/$n" ] || rm -f "$f"
      done
      ;;
    esac
    ;;
  esac
  ;;
esac
`

type cacheScriptRig struct {
	t                *testing.T
	dir, store, logf string
	in, out, outcome string
	xin, xout        string
	bin, output      string
	env              []string             // what every aws-cli phase gets besides its own
	s3               *cachesavetest.Store // cache-save's endpoint, once it runs
}

// rigSecret is the store credential's secret in every phase the rig runs, as
// the cache Secret's envFrom gives it, which no object may ever hold.
const rigSecret = "rig-secret-never-stored"

func newCacheScriptRig(t *testing.T) *cacheScriptRig {
	t.Helper()
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("sh unavailable")
	}
	dir := t.TempDir()
	r := &cacheScriptRig{t: t, dir: dir, store: filepath.Join(dir, "store"), logf: filepath.Join(dir, "calls"),
		in: filepath.Join(dir, "in"), out: filepath.Join(dir, "out"), outcome: filepath.Join(dir, "outcome"), bin: filepath.Join(dir, "bin"),
		xin: filepath.Join(dir, "xdg-in"), xout: filepath.Join(dir, "xdg-out"), output: filepath.Join(dir, "output")}
	for _, d := range []string{r.store, r.in, r.out, r.xin, r.xout, r.bin, r.output} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// BuildKit has exported what cache-save stores (awaitCache).
	writeFile(t, r.path(cacheReadyFile), "")
	// GNU timeout and du -b are what the aws-cli image ships; shim both so the
	// scripts run the same on a developer's BSD userland.
	for name, body := range map[string]string{
		"aws":     fakeAWS,
		"timeout": "#!/bin/sh\nshift\nexec \"$@\"\n",
		"du":      "#!/bin/sh\nprintf '%s\\t%s\\n' \"$(find \"$2\" -type f -exec cat {} + | wc -c | tr -d ' ')\" \"$2\"\n",
	} {
		if err := os.WriteFile(filepath.Join(r.bin, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return r
}

// run executes a phase's script with the mounts and the termination log
// retargeted at the rig, returning its exit error and stderr.
func (r *cacheScriptRig) run(phase *corev1.Container, extraEnv ...string) (string, error) {
	r.t.Helper()
	out, err := r.command(phase, extraEnv...).CombinedOutput()
	return string(out), err
}

// command is run's process, not yet started.
func (r *cacheScriptRig) command(phase *corev1.Container, extraEnv ...string) *exec.Cmd {
	r.t.Helper()
	_ = os.Remove(r.outcome)
	_ = os.Remove(r.logf)
	if slices.Equal(phase.Command, []string{CacheSaveBinary}) {
		return r.cacheSave(phase, extraEnv)
	}
	script := r.retarget().Replace(scriptOf(r.t, phase))
	cmd := exec.Command("sh", "-c", script, phase.Name)
	cmd.Env = []string{"PATH=" + r.bin + ":/usr/bin:/bin", "FAKE_S3=" + r.store, "FAKE_S3_LOG=" + r.logf, "AWS_SECRET_ACCESS_KEY=" + rigSecret}
	for _, e := range phase.Env {
		cmd.Env = append(cmd.Env, e.Name+"="+e.Value)
	}
	cmd.Env = append(append(cmd.Env, r.env...), extraEnv...)
	return cmd
}

// retarget moves a phase's mounts and termination log to the rig's.
func (r *cacheScriptRig) retarget() *strings.Replacer {
	return strings.NewReplacer(cacheInMount, r.in, cacheOutMount, r.out, xdgInMount, r.xin, xdgOutMount, r.xout,
		terminationLog, r.outcome, outputMount+"/", r.output+"/")
}

// cacheSave is the cache-save phase's process against the rig: this test
// binary run as cmd/cache-save (TestMain), its paths moved to the rig's and
// its endpoint an S3 store over the rig's store directory. The store answers
// FAKE_S3_FAIL and FAKE_S3_HOLD as the fake aws-cli does, naming each request
// by the aws-cli command aws-cli's script made it with (awsVerb).
func (r *cacheScriptRig) cacheSave(phase *corev1.Container, extraEnv []string) *exec.Cmd {
	r.t.Helper()
	if r.s3 == nil {
		r.s3 = cachesavetest.New(r.t, r.store)
	}
	r.s3.LogTo(r.logf)
	fake := map[string]string{}
	for _, e := range extraEnv {
		if k, v, _ := strings.Cut(e, "="); strings.HasPrefix(k, "FAKE_S3_") {
			fake[k] = v
		}
	}
	r.s3.FailWhen(func(op, key string) bool {
		return fake["FAKE_S3_FAIL"] != "" && awsVerb(op, key) == fake["FAKE_S3_FAIL"]
	})
	var held sync.Once
	r.s3.Before(func(op, key string) {
		if fake["FAKE_S3_HOLD"] == "" || awsVerb(op, key) != fake["FAKE_S3_HOLD"] {
			return
		}
		held.Do(func() {
			at := fake["FAKE_S3_HOLD_AT"]
			_ = os.WriteFile(at+".held", nil, 0o644)
			for deadline := time.Now().Add(30 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
				if _, err := os.Stat(at + ".go"); err == nil {
					return
				}
			}
		})
	})
	cmd := exec.Command(os.Args[0])
	cmd.Env = []string{cacheSaveUnderTest + "=1", "AWS_ACCESS_KEY_ID=rig", "AWS_SECRET_ACCESS_KEY=" + rigSecret}
	retarget := r.retarget()
	for _, e := range phase.Env {
		cmd.Env = append(cmd.Env, e.Name+"="+retarget.Replace(e.Value))
	}
	cmd.Env = append(cmd.Env, cachesave.EnvEndpoint+"="+r.s3.URL)
	cmd.Env = append(cmd.Env, extraEnv...)
	return cmd
}

// awsVerb is the aws-cli command aws-cli's cache-save script made a request
// to the store with: its blob sync for every request about a blob, then ls,
// rm and cp.
func awsVerb(op, key string) string {
	switch {
	case strings.Contains(key, "/blobs/sha256/"):
		return "sync"
	case op == "LIST":
		return "ls"
	case op == "DELETE":
		return "rm"
	}
	return "cp"
}

// path is where the rig keeps a file of the build's output volume.
func (r *cacheScriptRig) path(file string) string {
	return filepath.Join(r.output, strings.TrimPrefix(file, outputMount+"/"))
}

// outcomeLine is the phase's termination message but for what cache-save
// waited (awaitCache), which waitedSeconds reads apart from the outcome.
func (r *cacheScriptRig) outcomeLine() string {
	b, _ := os.ReadFile(r.outcome)
	var lines []string
	for line := range strings.SplitSeq(strings.TrimSpace(string(b)), "\n") {
		if !strings.HasPrefix(line, waitedLine+" ") {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, "\n")
}

func (r *cacheScriptRig) calls() []string {
	b, _ := os.ReadFile(r.logf)
	return strings.Split(strings.TrimSpace(string(b)), "\n")
}

// writeLayout writes the shape BuildKit's local exporter produces: index.json
// names a manifest, which names a config and a layer, and each layer carries
// an uncompressed diff ID that is not a blob.
func (r *cacheScriptRig) writeLayout(dir string) (layer string) {
	r.t.Helper()
	sum := func(c byte) string { return strings.Repeat(string(c), 64) }
	config, layer, manifest, diffID := sum('c'), sum('1'), sum('a'), sum('d')
	blobs := filepath.Join(dir, "blobs", "sha256")
	if err := os.MkdirAll(filepath.Join(dir, "ingest"), 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.MkdirAll(blobs, 0o755); err != nil {
		r.t.Fatal(err)
	}
	files := map[string]string{
		filepath.Join(dir, "oci-layout"): `{"imageLayoutVersion":"1.0.0"}`,
		filepath.Join(dir, "index.json"): `{"schemaVersion":2,"manifests":[{"digest":"sha256:` + manifest + `","annotations":{"org.opencontainers.image.ref.name":"latest"}}]}`,
		filepath.Join(blobs, manifest): `{"config":{"digest":"sha256:` + config + `"},"layers":[{"digest":"sha256:` + layer +
			`","annotations":{"containerd.io/uncompressed":"sha256:` + diffID + `"}}]}`,
		filepath.Join(blobs, config): `{"layers":[{"blob":"sha256:` + layer + `"}]}`,
		filepath.Join(blobs, layer):  "layer bytes",
	}
	for p, body := range files {
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			r.t.Fatal(err)
		}
	}
	return layer
}

// layerCache is where the store keeps the App's layer cache.
func (r *cacheScriptRig) layerCache(rel string) string {
	return filepath.Join(r.store, "bex-build-cache", "bc-tea-w1", "uid-hello", "layer-cache", rel)
}

func (r *cacheScriptRig) stored(rel string) bool {
	_, err := os.Stat(r.layerCache(rel))
	return err == nil
}

func s3Phases(t *testing.T, skip bool) (restoreOrPurge, save *corev1.Container) {
	t.Helper()
	o := s3CacheOpts()
	o.SkipCacheImport = skip
	spec := s3Spec(o)
	first := cacheRestorePhase
	if skip {
		first = cachePurgePhase
	}
	return cachePhaseIn(&spec, first), cachePhaseIn(&spec, cacheSavePhase)
}

func TestS3CacheScriptsRoundTripALayoutUnchanged(t *testing.T) {
	r := newCacheScriptRig(t)
	restore, save := s3Phases(t, false)

	// First build: nothing stored yet.
	if out, err := r.run(restore); err != nil || r.outcomeLine() != CacheMiss {
		t.Fatalf("first restore: err=%v outcome=%q\n%s", err, r.outcomeLine(), out)
	}
	if entries, _ := os.ReadDir(r.in); len(entries) != 0 {
		t.Fatalf("a miss left %d entries in cache-in", len(entries))
	}

	r.writeLayout(r.out)
	if out, err := r.run(save); err != nil || !strings.HasPrefix(r.outcomeLine(), CacheSaved+" ") {
		t.Fatalf("save: err=%v outcome=%q\n%s", err, r.outcomeLine(), out)
	}
	// Blobs before the index: a reader never meets an index ahead of its
	// blobs.
	calls := r.calls()
	const prefix = "bex-build-cache/bc-tea-w1/uid-hello/layer-cache/"
	index := slices.Index(calls, "PUT "+prefix+"index.json")
	if index < 0 || index != len(calls)-1 || slices.Index(calls, "PUT "+prefix+"oci-layout") > index {
		t.Fatalf("save stored its index ahead of its layout: %q", calls)
	}
	if blobs := slices.DeleteFunc(slices.Clone(calls), func(c string) bool { return !strings.HasPrefix(c, "PUT "+prefix+"blobs/sha256/") }); len(blobs) != 3 {
		t.Fatalf("save stored blobs %q, want the layout's three", blobs)
	}
	if r.stored("ingest") {
		t.Error("BuildKit's ingest directory was stored")
	}
	// A blob the store holds at its size is not stored again.
	if _, err := r.run(save); err != nil {
		t.Fatal(err)
	}
	if calls := r.calls(); slices.ContainsFunc(calls, func(c string) bool { return strings.HasPrefix(c, "PUT "+prefix+"blobs/") }) {
		t.Errorf("an unchanged layout uploaded its blobs again: %q", calls)
	}

	if out, err := r.run(restore); err != nil || !strings.HasPrefix(r.outcomeLine(), CacheHit+" ") {
		t.Fatalf("warm restore: err=%v outcome=%q\n%s", err, r.outcomeLine(), out)
	}
	// Byte-identical, index included: the ref.name annotation BuildKit's
	// importer selects on arrives without re-tagging.
	if want, got := treeBytes(t, r.out), treeBytes(t, r.in); !reflect.DeepEqual(got, want) {
		t.Errorf("restored layout differs:\n got %q\nwant %q", got, want)
	}
}

// treeBytes is every regular file under dir, by its path in dir.
func treeBytes(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return err
		}
		b, err := os.ReadFile(p)
		rel, _ := filepath.Rel(dir, p)
		out[rel] = string(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// renderDownloaded is Render's second restore line as its build logs print
// it after "==> Downloading cache...", on native and Docker builds alike: the
// size in Render's units, then the transfer's and the extraction's seconds, in
// Render's shell form (w32/m576, w32/096).
var renderDownloaded = regexp.MustCompile("^" + strings.Replace(regexp.QuoteMeta(rendersShellLine("\x00")), "\x00",
	`Downloaded [0-9]+(\.[0-9])?(B|KB|MB|GB|TB) in [0-9]+s\. Extraction took [0-9]+s\.`, 1) + "$")

// dirBytes is what the rig's du reports for dir: its regular files' bytes.
func dirBytes(t *testing.T, dir string) int64 {
	t.Helper()
	var n int64
	err := filepath.WalkDir(dir, func(_ string, d os.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return err
		}
		info, err := d.Info()
		n += info.Size()
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func dockerfileCacheFixture(t *testing.T) (o Options, head string, spec corev1.PodSpec) {
	t.Helper()
	repo, _ := cloneFixture(t)
	writeFile(t, filepath.Join(repo, "Dockerfile"), "FROM scratch\n")
	git(t, repo, "add", "Dockerfile")
	git(t, repo, "commit", "-q", "-m", "dockerfile")
	head = git(t, repo, "rev-parse", "HEAD")
	o = s3CacheOpts()
	o.Repo, o.Ref, o.Branch = "file://"+repo, "main", "main"
	return o, head, s3Spec(o)
}

func TestS3CacheFirstBuildOpensWithCloningFromOnADockerfileBuild(t *testing.T) {
	o, head, spec := dockerfileCacheFixture(t)
	r := newCacheScriptRig(t)
	check, restore := cachePhaseIn(&spec, cacheCheckPhase), cachePhaseIn(&spec, cacheRestorePhase)

	checkOut, err := r.run(check)
	if err != nil || checkOut != "" {
		t.Errorf("cache-check: err=%v\n%s", err, checkOut)
	}
	if calls := r.calls(); len(calls) != 1 || !strings.HasPrefix(calls[0], "ls ") {
		t.Errorf("cache-check did more than ask the store: %q", calls)
	}
	cloneOut, code := runClone(t, o, t.TempDir())
	if code != 0 {
		t.Fatalf("clone exited %d:\n%s", code, cloneOut)
	}
	restoreOut, err := r.run(restore)
	if err != nil || restoreOut != "" {
		t.Errorf("cache-restore: err=%v\n%s", err, restoreOut)
	}
	if b, _ := os.ReadFile(r.logf); len(b) != 0 {
		t.Errorf("cache-restore called S3 after cache-check already saw a miss: %s", b)
	}
	if entries, _ := os.ReadDir(r.in); len(entries) != 0 {
		t.Errorf("first build left %d entries in cache-in", len(entries))
	}
	lines := arrowLines(checkOut + cloneOut + restoreOut)
	if len(lines) != 2 || !strings.HasPrefix(lines[0], "==> Cloning from ") || !strings.HasPrefix(lines[1], "==> Checking out commit "+head) {
		t.Errorf("first build lines = %q, want Cloning from then Checking out commit", lines)
	}
}

func TestS3CacheRestoreSaysRendersRestoreLinesOnADockerfileBuild(t *testing.T) {
	// Render's cached Docker build log opens with "==> Downloading cache..."
	// before "==> Cloning from", and prints "==> Downloaded 149MB in 9s. Extraction took 0s."
	// after "==> Checking out commit" and before BuildKit's first step (w6/222).
	// cache-check precedes the clone; cache-restore follows it.
	o, head, spec := dockerfileCacheFixture(t)
	names := phaseNames(&spec)
	checkAt, cloneAt, restoreAt, bkAt := slices.Index(names, cacheCheckPhase), slices.Index(names, clonePhase), slices.Index(names, cacheRestorePhase), slices.Index(names, "buildkit")
	if checkAt < 0 || checkAt > cloneAt || restoreAt < cloneAt || restoreAt > bkAt {
		t.Fatalf("phases out of order (want cache-check < clone < cache-restore < buildkit): %v", names)
	}

	r := newCacheScriptRig(t)
	check := cachePhaseIn(&spec, cacheCheckPhase)
	restore := cachePhaseIn(&spec, cacheRestorePhase)
	save := cachePhaseIn(&spec, cacheSavePhase)

	r.writeLayout(r.out)
	if _, err := r.run(save); err != nil {
		t.Fatal(err)
	}

	// Warm build: Downloading cache... before Cloning from, Downloaded ...
	// after Checking out commit.
	checkOut, err := r.run(check)
	if err != nil || checkOut != rendersShellLine("Downloading cache...")+"\n" {
		t.Fatalf("cache-check: err=%v\n%s", err, checkOut)
	}
	if calls := r.calls(); len(calls) != 1 || !strings.HasPrefix(calls[0], "ls ") {
		t.Errorf("cache-check downloaded instead of only listing: %q", calls)
	}
	cloneOut, code := runClone(t, o, t.TempDir())
	if code != 0 {
		t.Fatalf("clone exited %d:\n%s", code, cloneOut)
	}
	restoreOut, err := r.run(restore)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(r.in, ".bex-cache-probe")); !os.IsNotExist(err) {
		t.Errorf("cache-restore left the probe file in cache-in: %v", err)
	}
	size := strconv.FormatInt(dirBytes(t, r.in), 10) + "B in "
	restoreLines := strings.Split(strings.TrimSuffix(restoreOut, "\n"), "\n")
	if len(restoreLines) != 1 || !renderDownloaded.MatchString(restoreLines[0]) ||
		!strings.HasPrefix(shown(restoreLines[0]), "==> Downloaded "+size) || !strings.HasSuffix(shown(restoreLines[0]), " Extraction took 0s.") {
		t.Errorf("warm cache-restore log, want Downloaded line alone:\n%s", restoreOut)
	}
	lines := arrowLines(checkOut + cloneOut + restoreOut)
	if len(lines) != 4 || lines[0] != "==> Downloading cache..." ||
		!strings.HasPrefix(lines[1], "==> Cloning from ") ||
		!strings.HasPrefix(lines[2], "==> Checking out commit "+head) ||
		!strings.HasPrefix(lines[3], "==> Downloaded "+size) {
		t.Errorf("warm Dockerfile log lines out of order:\n%s", strings.Join(lines, "\n"))
	}
}

func TestS3CacheBadRefAndFallbackOnADockerfileBuild(t *testing.T) {
	o, _, spec := dockerfileCacheFixture(t)
	r := newCacheScriptRig(t)
	check := cachePhaseIn(&spec, cacheCheckPhase)
	restore := cachePhaseIn(&spec, cacheRestorePhase)
	save := cachePhaseIn(&spec, cacheSavePhase)

	layer := r.writeLayout(r.out)
	if _, err := r.run(save); err != nil {
		t.Fatal(err)
	}

	// A bad ref on a cached build: cache-check lists only (never syncs), clone
	// fails with ExitTenantError, and cache-restore never runs.
	badRef := o
	badRef.Ref, badRef.Branch = "no-such-branch-w6-222", "no-such-branch-w6-222"
	checkOut, err := r.run(check)
	if err != nil || checkOut != rendersShellLine("Downloading cache...")+"\n" {
		t.Fatalf("cache-check: err=%v\n%s", err, checkOut)
	}
	if calls := r.calls(); len(calls) != 1 || !strings.HasPrefix(calls[0], "ls ") {
		t.Errorf("cache-check did more than list: %q", calls)
	}
	cloneOut, code := runClone(t, badRef, t.TempDir())
	if code != ExitTenantError {
		t.Fatalf("clone exited %d, want ExitTenantError (%d):\n%s", code, ExitTenantError, cloneOut)
	}
	lines := arrowLines(checkOut + cloneOut)
	if len(lines) != 2 || lines[0] != "==> Downloading cache..." || !strings.HasPrefix(lines[1], "==> Cloning from ") {
		t.Errorf("bad-ref lines = %q, want Downloading cache... then Cloning from", lines)
	}

	// An incomplete layout or unreachable store falls back to building clean.
	blob := filepath.Join(r.store, "bex-build-cache", "bc-tea-w1", "uid-hello", "layer-cache", "blobs", "sha256", layer)
	if err := os.Remove(blob); err != nil {
		t.Fatal(err)
	}
	checkOut, _ = r.run(check)
	restoreOut, _ := r.run(restore)
	if checkOut+restoreOut != rendersShellLine("Downloading cache...")+"\nbex: no usable build cache; building clean\n" {
		t.Errorf("an incomplete layout's log:\n%s", checkOut+restoreOut)
	}
	checkOut, _ = r.run(check, "FAKE_S3_FAIL=ls", "FAKE_S3_FAIL_RC=255")
	restoreOut, _ = r.run(restore, "FAKE_S3_FAIL=ls", "FAKE_S3_FAIL_RC=255")
	if checkOut+restoreOut != "bex: no usable build cache; building clean\n" {
		t.Errorf("an unreachable store's log:\n%s", checkOut+restoreOut)
	}
	if b, _ := os.ReadFile(r.logf); len(b) != 0 {
		t.Errorf("unreachable store caused cache-restore to call S3 again: %s", b)
	}
}

// w8/412 + w6/222: a build canceled while cache-check or cache-restore is
// asking the store for a cache exits 143 on SIGTERM without printing
// `==> Downloading cache...` or downloading anything.
func TestS3CacheRestoreStoppedWhileListingSaysAndFetchesNothing(t *testing.T) {
	spec := s3Spec(s3CacheOpts())
	for _, phaseName := range []string{cacheCheckPhase, cacheRestorePhase} {
		t.Run(phaseName, func(t *testing.T) {
			r := newCacheScriptRig(t)
			save := cachePhaseIn(&spec, cacheSavePhase)
			r.writeLayout(r.out)
			if _, err := r.run(save); err != nil {
				t.Fatal(err)
			}
			hold := filepath.Join(r.dir, "hold")
			cmd := r.command(cachePhaseIn(&spec, phaseName), "FAKE_S3_HOLD=ls", "FAKE_S3_HOLD_AT="+hold)
			var out strings.Builder
			cmd.Stdout, cmd.Stderr = &out, &out
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			release := func() { _ = os.WriteFile(hold+".go", nil, 0o644) }
			t.Cleanup(release)
			for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(10 * time.Millisecond) {
				if _, err := os.Stat(hold + ".held"); err == nil {
					break
				}
				if time.Now().After(deadline) {
					release()
					t.Fatalf("the phase never asked the store; it said:\n%s", out.String())
				}
			}
			if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
				t.Fatal(err)
			}
			release()
			err := cmd.Wait()
			if exit, ok := errors.AsType[*exec.ExitError](err); !ok || exit.ExitCode() != 143 {
				t.Errorf("a stopped %s ended with %v, want its trap's exit status 143", phaseName, err)
			}
			if out.Len() != 0 {
				t.Errorf("a stopped %s said:\n%s", phaseName, out.String())
			}
			if calls := r.calls(); len(calls) != 1 || !strings.HasPrefix(calls[0], "ls ") {
				t.Errorf("a stopped %s went on past the listing: %q", phaseName, calls)
			}
		})
	}
}

func TestCacheSizeSpellsRendersUnits(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("sh unavailable")
	}
	for bytes, want := range map[string]string{
		"0": "0B", "999": "999B", "1000": "1.0KB", "2048": "2.0KB", "5399": "5.3KB", "62000": "62KB",
		"2700000": "2.7MB", "149000000": "149MB", "999999999": "999MB", "7000000000": "7.0GB", "12000000000000": "12TB",
	} {
		out, err := exec.Command("sh", "-c", cacheSizeFunc+`bex_size "$1"`, "bex", bytes).CombinedOutput()
		if got := strings.TrimSpace(string(out)); err != nil || got != want {
			t.Errorf("bex_size %s = %q (%v), want %q", bytes, got, err, want)
		}
	}
}

func TestS3CacheRestoreOffersNoLayoutWithAMissingBlob(t *testing.T) {
	// The bucket's expiry removes an old, unchanged blob while the index,
	// rewritten every build, survives. Offering that layout would hand BuildKit
	// a cache naming content it does not have.
	r := newCacheScriptRig(t)
	restore, save := s3Phases(t, false)
	layer := r.writeLayout(r.out)
	if _, err := r.run(save); err != nil {
		t.Fatal(err)
	}
	blob := filepath.Join(r.store, "bex-build-cache", "bc-tea-w1", "uid-hello", "layer-cache", "blobs", "sha256", layer)
	if err := os.Remove(blob); err != nil {
		t.Fatal(err)
	}
	if out, err := r.run(restore); err != nil || r.outcomeLine() != CacheIncomplete {
		t.Fatalf("restore: err=%v outcome=%q\n%s", err, r.outcomeLine(), out)
	}
	if entries, _ := os.ReadDir(r.in); len(entries) != 0 {
		t.Errorf("an incomplete layout was left in cache-in (%d entries)", len(entries))
	}
	// The next save heals it: the layer is uploaded again because it is missing.
	if _, err := r.run(save); err != nil {
		t.Fatal(err)
	}
	if _, err := r.run(restore); err != nil || !strings.HasPrefix(r.outcomeLine(), CacheHit) {
		t.Errorf("after the healing save, restore = %q", r.outcomeLine())
	}
}

func TestS3CacheScriptsNeverFailTheBuild(t *testing.T) {
	r := newCacheScriptRig(t)
	restore, save := s3Phases(t, false)
	purge, _ := s3Phases(t, true)

	r.writeLayout(r.out)
	if out, err := r.run(save, "FAKE_S3_FAIL=sync"); err != nil || r.outcomeLine() != CacheError {
		t.Errorf("failed save: err=%v outcome=%q\n%s", err, r.outcomeLine(), out)
	}
	if r.stored("index.json") {
		t.Error("a save whose blobs failed still published its index")
	}

	// A stored layout whose download fails part-way: nothing of it is offered.
	if _, err := r.run(save); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(r.in, "index.json"), "{}")
	if out, err := r.run(restore, "FAKE_S3_FAIL=sync"); err != nil || r.outcomeLine() != CacheError {
		t.Errorf("failed restore: err=%v outcome=%q\n%s", err, r.outcomeLine(), out)
	}
	if entries, _ := os.ReadDir(r.in); len(entries) != 0 {
		t.Error("a failed restore left a partial layout behind")
	}

	if out, err := r.run(purge, "FAKE_S3_FAIL=rm"); err != nil || r.outcomeLine() != CacheError {
		t.Errorf("failed purge: err=%v outcome=%q\n%s", err, r.outcomeLine(), out)
	}
	// No credential at all: aws cannot even list, the phase still exits 0 and
	// fetches nothing.
	if out, err := r.run(restore, "FAKE_S3_FAIL=ls", "FAKE_S3_FAIL_RC=253"); err != nil || r.outcomeLine() != CacheError {
		t.Errorf("restore without a store: err=%v outcome=%q\n%s", err, r.outcomeLine(), out)
	}
	if calls := r.calls(); len(calls) != 1 || !strings.HasPrefix(calls[0], "ls ") {
		t.Errorf("a store that cannot list was still asked for the layout: %q", calls)
	}
}

func TestS3CacheSaveStoresNothingTheTenantPointedElsewhere(t *testing.T) {
	// /cache-out is written by the container that runs tenant code. A symlink
	// there resolves inside the credentialed save container, where
	// /proc/self/environ holds the bucket credential.
	r := newCacheScriptRig(t)
	_, save := s3Phases(t, false)
	secret := filepath.Join(r.dir, "environ")
	if err := os.WriteFile(secret, []byte("AWS_SECRET_ACCESS_KEY=leak"), 0o600); err != nil {
		t.Fatal(err)
	}
	r.writeLayout(r.out)
	evil := strings.Repeat("e", 64)
	if err := os.Symlink(secret, filepath.Join(r.out, "blobs", "sha256", evil)); err != nil {
		t.Fatal(err)
	}
	if _, err := r.run(save); err != nil || !strings.HasPrefix(r.outcomeLine(), CacheSaved) {
		t.Fatalf("save: %v %q", err, r.outcomeLine())
	}
	if r.stored("blobs/sha256/" + evil) {
		t.Fatal("a symlinked blob became an object")
	}

	for _, link := range []string{"index.json", "blobs"} {
		r := newCacheScriptRig(t)
		r.writeLayout(r.out)
		if err := os.RemoveAll(filepath.Join(r.out, link)); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(secret, filepath.Join(r.out, link)); err != nil {
			t.Fatal(err)
		}
		if out, err := r.run(save); err != nil || r.outcomeLine() != CacheSkipped {
			t.Errorf("symlinked %s: err=%v outcome=%q\n%s", link, err, r.outcomeLine(), out)
		}
		if b, _ := os.ReadFile(r.logf); len(b) != 0 {
			t.Errorf("symlinked %s still reached the store: %s", link, b)
		}
	}
}

// cache-save runs beside the container that wrote everything it stores, and
// that container runs tenant code: a file swapped for a link once cache-save
// has looked at it is never read through the link, whether it points at a
// file outside the layout or at the phase's own environment.
func TestCacheSaveRefusesSymlinkSwappedMidUpload(t *testing.T) {
	_, save := s3Phases(t, false)
	targets := map[string]string{"a file outside the layout": ""}
	if _, err := os.Stat("/proc/self/environ"); err == nil {
		targets["the phase's environment"] = "/proc/self/environ"
	}
	for name, target := range targets {
		t.Run(name, func(t *testing.T) {
			r := newCacheScriptRig(t)
			if target == "" {
				target = filepath.Join(r.dir, "environ")
				writeFile(t, target, "AWS_SECRET_ACCESS_KEY="+rigSecret)
			}
			layer := r.writeLayout(r.out)
			listed := treeBytes(t, r.out)
			hold := filepath.Join(r.dir, "hold")
			cmd := r.command(save, "FAKE_S3_HOLD=sync", "FAKE_S3_HOLD_AT="+hold)
			var out strings.Builder
			cmd.Stdout, cmd.Stderr = &out, &out
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(20 * time.Millisecond) {
				if _, err := os.Stat(hold + ".held"); err == nil {
					break
				}
				if time.Now().After(deadline) {
					t.Fatalf("cache-save never uploaded a blob:\n%s", out.String())
				}
			}
			// The blobs are on their way; everything else is swapped for a link.
			for _, rel := range []string{"index.json", "oci-layout", "blobs/sha256/" + layer} {
				p := filepath.Join(r.out, rel)
				if err := os.Remove(p); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(target, p); err != nil {
					t.Fatal(err)
				}
			}
			writeFile(t, hold+".go", "")
			if err := cmd.Wait(); err != nil {
				t.Fatalf("cache-save: %v\n%s", err, out.String())
			}
			// Nothing is stored but what the layout held before the swap.
			for key, body := range r.s3.Objects(t) {
				rel, ok := strings.CutPrefix(key, "bex-build-cache/bc-tea-w1/uid-hello/layer-cache/")
				if want, held := listed[filepath.FromSlash(rel)]; !ok || !held || body != want {
					t.Errorf("stored %s = %.60q, which the layout did not hold", key, body)
				}
			}
		})
	}
}

func TestS3CacheSavePrunesWhatNoLayoutNames(t *testing.T) {
	r := newCacheScriptRig(t)
	_, save := s3Phases(t, false)
	stale := filepath.Join(r.store, "bex-build-cache", "bc-tea-w1", "uid-hello", "layer-cache", "blobs", "sha256", strings.Repeat("0", 64))
	if err := os.MkdirAll(filepath.Dir(stale), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(stale, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	r.writeLayout(r.out)
	if _, err := r.run(save); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Error("a blob the new layout does not name survived the save")
	}
}

func TestS3CacheSaveRefusesALayoutOverItsBound(t *testing.T) {
	r := newCacheScriptRig(t)
	_, save := s3Phases(t, false)
	r.writeLayout(r.out)
	if out, err := r.run(save, "BEX_CACHE_MAX_BYTES=10"); err != nil || !strings.HasPrefix(r.outcomeLine(), CacheSkipped+" ") {
		t.Fatalf("oversize save: err=%v outcome=%q\n%s", err, r.outcomeLine(), out)
	}
	if b, _ := os.ReadFile(r.logf); len(b) != 0 {
		t.Errorf("an oversize layout reached the store: %s", b)
	}
}

func TestS3CachePurgeEmptiesThePrefix(t *testing.T) {
	r := newCacheScriptRig(t)
	_, save := s3Phases(t, false)
	purge, _ := s3Phases(t, true)
	r.writeLayout(r.out)
	if _, err := r.run(save); err != nil {
		t.Fatal(err)
	}
	if out, err := r.run(purge); err != nil || r.outcomeLine() != CachePurged {
		t.Fatalf("purge: err=%v outcome=%q\n%s", err, r.outcomeLine(), out)
	}
	if r.stored("index.json") {
		t.Error("the purge left the App's layout in the store")
	}
}
