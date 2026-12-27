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
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// w22/m1174: the image first, then the cache. These run the wrapper, the
// push and cache-save as their scripts are, against stand-ins for buildctl,
// skopeo and aws.

func dockerfileCacheOpts() Options { return s3CacheOpts() }

// nativeRegistryCacheOpts is a native build on the registry's layer cache,
// which keeps no $XDG_CACHE_HOME (xdgCache).
func nativeRegistryCacheOpts() Options {
	o := cacheOpts()
	o.Builder, o.Runtime, o.BuildCommand, o.StartCommand = BuilderNative, "node", "npm ci && npm run build", "npm start"
	return o
}

// A native build's image solve is exactly the build asked for, with no
// --export-cache; the cache's is the same build with --export-cache in place
// of --output.
func TestTheImagesSolveCarriesNoCacheExport(t *testing.T) {
	for name, o := range map[string]Options{"native on S3": xdgOpts(), "native on the registry": nativeRegistryCacheOpts()} {
		t.Run(name, func(t *testing.T) {
			spec := s3Spec(o)
			bk := cachePhaseIn(&spec, buildkitPhase)
			if slices.Contains(bk.Args, "--export-cache") || strings.Contains(scriptOf(t, bk), "--export-cache") && !strings.Contains(scriptOf(t, bk), cacheSolve) {
				t.Fatalf("the image's solve exports the cache: %q", bk.Args)
			}
			r := newWrapperRig(t, "FROM "+wrapperBase+"\n")
			r.opts = o
			args := append(slices.Clone(wrapperBuildArgs), "--opt", "label:x=y", "--import-cache", "type=local,src=/cache-in")
			if out, err := r.run(args); err != nil {
				t.Fatalf("wrapper: %v\n%s", err, out)
			}
			var image, cache []string
			for _, c := range r.calls() {
				switch callTarget(c) {
				case "image":
					image = append(image, c)
				case "cache":
					cache = append(cache, c)
				}
			}
			addr := "--addr=unix:///run/buildkit/buildkitd.sock "
			if want := addr + strings.Join(args, " "); len(image) != 1 || image[0] != want {
				t.Errorf("image solves = %q, want exactly %q", image, want)
			}
			withoutOutput := slices.Delete(slices.Clone(args), 5, 7)
			export := strings.Replace(cacheExport, cacheOutMount, r.cacheOut, 1)
			if want := addr + strings.Join(withoutOutput, " ") + " --export-cache " + export; len(cache) != 1 || cache[0] != want {
				t.Errorf("cache solves = %q, want exactly %q", cache, want)
			}
		})
	}
}

// A Dockerfile build exports the layer cache in the image's own solve, the
// build asked for with --export-cache added, and runs no other (w22/117):
// Render's log shows the cache's export between the image's and the push.
func TestADockerfileBuildExportsItsCacheInTheImagesSolve(t *testing.T) {
	for name, o := range map[string]Options{"on S3": dockerfileCacheOpts(), "on the registry": cacheOpts()} {
		t.Run(name, func(t *testing.T) {
			spec := s3Spec(o)
			if bk := cachePhaseIn(&spec, buildkitPhase); slices.Contains(bk.Args, "--export-cache") {
				t.Fatalf("the cache's export is in the phase's arguments, not the wrapper's: %q", bk.Args)
			}
			r := newWrapperRig(t, "FROM "+wrapperBase+"\n")
			r.opts = o
			args := append(slices.Clone(wrapperBuildArgs), "--opt", "label:x=y", "--import-cache", "type=local,src=/cache-in")
			if out, err := r.run(args); err != nil {
				t.Fatalf("wrapper: %v\n%s", err, out)
			}
			export := strings.Replace(cacheExport, cacheOutMount, r.cacheOut, 1)
			want := "--addr=unix:///run/buildkit/buildkitd.sock " + strings.Join(args, " ") + " --export-cache " + export
			if calls := r.calls(); len(calls) != 1 || calls[0] != want {
				t.Errorf("solves = %q, want exactly %q", calls, want)
			}
			if !strings.Contains(export, ",ignore-error=true") {
				t.Errorf("a failed export would fail the image's solve: %s", export)
			}
		})
	}
}

// With the cache off there is no cache solve and nothing for cache-save.
func TestABuildWithoutTheCacheRunsTheImagesSolveAlone(t *testing.T) {
	o := opts()
	r := newWrapperRig(t, "FROM "+wrapperBase+"\n")
	r.opts = o
	if out, err := r.run(wrapperBuildArgs); err != nil || len(r.calls()) != 1 || callTarget(r.calls()[0]) != "image" {
		t.Fatalf("err=%v calls=%v\n%s", err, r.calls(), out)
	}
	if _, err := os.Stat(filepath.Join(r.output, filepath.Base(imageReadyFile))); err != nil {
		t.Errorf("the image's file is missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(r.output, filepath.Base(cacheReadyFile))); err == nil {
		t.Error("a build without the cache says its cache is ready")
	}
}

// A native build's push can start the moment the image is whole: its file is
// there when the cache's solve begins, and the cache's only once every solve
// is done. A Dockerfile build's push waits for the cache's export, as
// Render's does (w22/117): neither file is there while it runs.
func TestTheImageIsReadyBeforeTheCacheIsExported(t *testing.T) {
	for name, o := range map[string]Options{"dockerfile": dockerfileCacheOpts(), "native": xdgOpts()} {
		t.Run(name, func(t *testing.T) {
			r := newWrapperRig(t, "FROM "+wrapperBase+"\n")
			r.opts = o
			if out, err := r.run(wrapperBuildArgs); err != nil {
				t.Fatalf("wrapper: %v\n%s", err, out)
			}
			atCache, err := os.ReadFile(r.output + ".at-cache")
			if err != nil {
				t.Fatal(err)
			}
			listed := strings.Fields(string(atCache))
			imageFirst := o.Builder == BuilderNative
			if slices.Contains(listed, filepath.Base(imageReadyFile)) != imageFirst || slices.Contains(listed, filepath.Base(cacheReadyFile)) {
				t.Errorf("when the cache's export began, the output volume held %v; want the image's file there: %v, the cache's: false", listed, imageFirst)
			}
			for _, file := range []string{imageReadyFile, cacheReadyFile} {
				if _, err := os.Stat(filepath.Join(r.output, filepath.Base(file))); err != nil {
					t.Errorf("%s is missing after the cache's export: %v", file, err)
				}
			}
		})
	}
}

// A Dockerfile build's log is BuildKit's transcript, and it shows the cache's
// export right after the image's, as Render's does (w22/117). A native
// build's cache solve stays out of its log, which hands its display the
// seconds alone.
func TestTheCachesExportShowsInADockerfileBuildsLogOnly(t *testing.T) {
	r := newWrapperRig(t, "FROM "+wrapperBase+"\n")
	r.opts = dockerfileCacheOpts()
	out, err := r.run(wrapperBuildArgs)
	want := "#9 the image's solve\n#26 exporting cache to client directory\n#26 preparing build cache for export\n#26 writing layer sha256:77aa01 3.1s done\n#26 DONE 12.3s\n"
	if err != nil || out != want {
		t.Errorf("dockerfile: err=%v\n%s\nwant\n%s", err, out, want)
	}
	r = newWrapperRig(t, "FROM "+wrapperBase+"\n")
	out, err = r.run(wrapperBuildArgs)
	if err != nil || strings.Contains(out, "#26") || !strings.Contains(out, exportLine+" "+ExportCache+" 12.3\n") {
		t.Errorf("native: err=%v\n%s", err, out)
	}
}

// A native build's cache solve that fails leaves the build what it was, a
// success, and cache-save nothing to store (a Dockerfile build's export is
// BuildKit's to ignore, TestADockerfileBuildExportsItsCacheInTheImagesSolve);
// an image's solve that fails says no image, and no cache either.
func TestAFailedCacheExportLeavesTheBuildSuccessful(t *testing.T) {
	r := newWrapperRig(t, "FROM "+wrapperBase+"\n")
	if out, err := r.run(wrapperBuildArgs, "FAKE_CACHE_FAIL=1"); err != nil {
		t.Fatalf("a failed cache export failed the build: %v\n%s", err, out)
	}
	for _, file := range []string{imageReadyFile, cacheReadyFile} {
		if _, err := os.Stat(filepath.Join(r.output, filepath.Base(file))); err != nil {
			t.Errorf("%s: %v", file, err)
		}
	}
	if entries, _ := os.ReadDir(r.cacheOut); len(entries) != 0 {
		t.Errorf("the failed export's remains were left for cache-save: %v", entries)
	}
	for name, o := range map[string]Options{"dockerfile": dockerfileCacheOpts(), "native": xdgOpts()} {
		r := newWrapperRig(t, "FROM "+wrapperBase+"\n")
		r.opts = o
		if _, err := r.run(wrapperBuildArgs, "FAKE_BUILD_RC=7"); err == nil {
			t.Fatalf("%s: a failed image's solve succeeded", name)
		}
		if entries, _ := os.ReadDir(r.output); len(entries) != 0 {
			t.Errorf("%s: a failed image's solve left %v", name, entries)
		}
		if calls := r.calls(); len(calls) != 1 {
			t.Errorf("%s: solves after a failed image's = %q", name, calls)
		}
	}
}

// No solve runs while the push uploads: a solve can run the tenant's code
// again, in the pod's network, which the push's registry credential crosses.
// A native build's BuildKit exports the cache once the push has ended, its
// holder gone as busybox's timeout says it. A Dockerfile build's, whose one
// solve exported it, and a signed build's, whose push runs after BuildKit, do
// not wait for it.
func TestNoSolveRunsWhileThePushUploads(t *testing.T) {
	for name, o := range map[string]Options{"native": xdgOpts(), "native on the registry": nativeRegistryCacheOpts()} {
		t.Run(name, func(t *testing.T) {
			r := newWrapperRig(t, "FROM "+wrapperBase+"\n")
			r.opts = o
			fifo := filepath.Join(r.pushState, filepath.Base(pushAliveFile))
			if err := os.Remove(fifo); err != nil {
				t.Fatal(err)
			}
			push := holdFIFOAt(t, fifo)
			if err := os.WriteFile(filepath.Join(r.bin, "timeout"), []byte(timeoutShim), 0o755); err != nil {
				t.Fatal(err)
			}
			type result struct {
				out string
				err error
			}
			done := make(chan result, 1)
			go func() {
				out, err := r.run(wrapperBuildArgs)
				done <- result{out, err}
			}()
			deadline := time.Now().Add(10 * time.Second)
			for {
				if _, err := os.Stat(filepath.Join(r.output, filepath.Base(imageReadyFile))); err == nil {
					break
				}
				if time.Now().After(deadline) {
					t.Fatal("the image's file never came")
				}
				time.Sleep(50 * time.Millisecond)
			}
			time.Sleep(1500 * time.Millisecond)
			if slices.ContainsFunc(r.calls(), func(c string) bool { return callTarget(c) != "image" && callTarget(c) != "bex-xdg-seed" }) {
				t.Fatalf("a solve ran while the push uploaded: %v", r.calls())
			}
			_ = push.Close()
			var res result
			select {
			case res = <-done:
			case <-time.After(15 * time.Second):
				t.Fatal("BuildKit still waits for a push that has ended")
			}
			if res.err != nil || !slices.ContainsFunc(r.calls(), func(c string) bool { return callTarget(c) == "cache" }) {
				t.Fatalf("err=%v calls=%v\n%s", res.err, r.calls(), res.out)
			}
			if _, err := os.Stat(filepath.Join(r.output, filepath.Base(cacheReadyFile))); err != nil {
				t.Errorf("the cache's file is missing: %v", err)
			}
		})
	}
	signed := dockerfileCacheOpts()
	signed.SignKeySecret = "cosign"
	shared := xdgOpts()
	shared.SharedPushCredential = true
	for name, o := range map[string]Options{"signed": signed, "shared credential": shared, "dockerfile": dockerfileCacheOpts()} {
		if strings.Contains(buildctlWrapper(o), pushAliveFile) {
			t.Errorf("%s: BuildKit waits for a push that runs after its last solve", name)
		}
	}
}

// --- the phases beside BuildKit ---

// buildkitRig stands in for the buildkit phase as the phases beside it see
// it: an output volume, and the FIFO it holds while it runs.
type buildkitRig struct {
	t      *testing.T
	output string
	holder *os.File
	bin    string
}

func newBuildkitRig(t *testing.T) *buildkitRig {
	t.Helper()
	r := &buildkitRig{t: t, output: t.TempDir(), bin: t.TempDir()}
	// timeout(1), as every phase's image ships it; a stand-in where the host
	// has none.
	if _, err := exec.LookPath("timeout"); err != nil {
		if err := os.WriteFile(filepath.Join(r.bin, "timeout"), []byte(timeoutShim), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return r
}

// timeoutShim is timeout(1) as busybox's: the command, killed after $1
// seconds with SIGTERM, which is then its status, 143.
const timeoutShim = "#!/bin/sh\nbex_s=$1\nshift\n\"$@\" &\nbex_p=$!\n( sleep \"$bex_s\"; kill \"$bex_p\" 2>/dev/null ) >/dev/null 2>&1 &\nbex_w=$!\n" +
	"wait \"$bex_p\"\nbex_rc=$?\nkill \"$bex_w\" 2>/dev/null\nexit \"$bex_rc\"\n"

// holdFIFOAt makes a FIFO at path and holds it, as a phase that runs does,
// until the returned file is closed.
func holdFIFOAt(t *testing.T, path string) *os.File {
	t.Helper()
	if err := syscall.Mkfifo(path, 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })
	return f
}

func (r *buildkitRig) path(file string) string {
	return filepath.Join(r.output, strings.TrimPrefix(file, outputMount+"/"))
}

// start is the buildkit phase starting: it makes the FIFO and holds it.
func (r *buildkitRig) start() {
	r.t.Helper()
	r.holder = holdFIFOAt(r.t, r.path(buildkitAliveFile))
}

// write is the buildkit phase writing one of its files.
func (r *buildkitRig) write(file string) { writeFile(r.t, r.path(file), "") }

// end is the buildkit phase ending, however: the FIFO loses its holder.
func (r *buildkitRig) end() { _ = r.holder.Close() }

// pushCommand is o's push phase against the rig, with a skopeo that notes
// when it ran.
func (r *buildkitRig) pushCommand(o Options, ran string) (*exec.Cmd, string) {
	r.t.Helper()
	spec := BuildJob(o, o.ImageRef()).Spec.Template.Spec
	push := cachePhaseIn(&spec, pushContainer)
	skopeo := "#!/bin/sh\ndate +%s > " + ran + "\n"
	if err := os.WriteFile(filepath.Join(r.bin, "skopeo"), []byte(skopeo), 0o755); err != nil {
		r.t.Fatal(err)
	}
	message := filepath.Join(r.t.TempDir(), "termination-log")
	script := strings.NewReplacer(outputMount+"/", r.output+"/", pushStateMount+"/", r.t.TempDir()+"/", "/dev/termination-log", message).Replace(push.Command[2])
	cmd := exec.Command("sh", append([]string{"-c", script, pushContainer}, push.Args...)...)
	cmd.Env = append(os.Environ(), "PATH="+r.bin+":"+os.Getenv("PATH"))
	return cmd, message
}

// The push starts once the image is whole, not when BuildKit ends, and says
// how long it waited, which is not its own time.
func TestThePushWaitsForTheImageAlone(t *testing.T) {
	for name, o := range map[string]Options{"dockerfile": dockerfileCacheOpts(), "native": xdgOpts()} {
		t.Run(name, func(t *testing.T) {
			r := newBuildkitRig(t)
			r.start()
			// The push's date reads this clock, so no host's load moves its wait.
			clock := filepath.Join(t.TempDir(), "clock")
			writeFile(t, clock, "1000\n")
			date := "#!/bin/sh\ncat " + clock + "\n: > " + clock + ".read\n"
			if err := os.WriteFile(filepath.Join(r.bin, "date"), []byte(date), 0o755); err != nil {
				t.Fatal(err)
			}
			ran := filepath.Join(t.TempDir(), "ran")
			cmd, message := r.pushCommand(o, ran)
			var out strings.Builder
			cmd.Stdout, cmd.Stderr = &out, &out
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			for deadline := time.Now().Add(30 * time.Second); ; time.Sleep(20 * time.Millisecond) {
				if _, err := os.Stat(clock + ".read"); err == nil {
					break
				}
				if time.Now().After(deadline) {
					_ = cmd.Process.Kill()
					t.Fatal("the push never began to wait")
				}
			}
			time.Sleep(500 * time.Millisecond)
			if _, err := os.Stat(ran); err == nil {
				t.Fatal("the push ran before the image was whole")
			}
			writeFile(t, clock, "1070\n")
			r.write(imageReadyFile)
			if err := cmd.Wait(); err != nil {
				t.Fatalf("push: %v\n%s", err, out.String())
			}
			// BuildKit is still exporting the cache: it holds the FIFO yet.
			raw, _ := os.ReadFile(message)
			if waited, ok := waitedSeconds(string(raw)); !ok || waited != 70 {
				t.Errorf("termination message %q, want the 70 s the push waited", raw)
			}
			if strings.Contains(out.String(), "Uploading build failed") {
				t.Errorf("log:\n%s", out.String())
			}
		})
	}
}

// BuildKit that ends without the image, killed between its start and the
// image's file or failed, leaves the push nothing to push: it says nothing
// and exits exitImageNotBuilt, whether it was waiting already or starts late.
func TestAPushWithoutAnImageEndsWithoutAWord(t *testing.T) {
	for name, late := range map[string]bool{"waiting when BuildKit ends": false, "starting after BuildKit ended": true} {
		t.Run(name, func(t *testing.T) {
			r := newBuildkitRig(t)
			r.start()
			ran := filepath.Join(t.TempDir(), "ran")
			cmd, message := r.pushCommand(dockerfileCacheOpts(), ran)
			var out strings.Builder
			cmd.Stdout, cmd.Stderr = &out, &out
			if late {
				r.end()
			}
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			if !late {
				time.Sleep(500 * time.Millisecond)
				r.end()
			}
			done := make(chan error, 1)
			go func() { done <- cmd.Wait() }()
			var err error
			select {
			case err = <-done:
			case <-time.After(15 * time.Second):
				_ = cmd.Process.Kill()
				t.Fatal("the push still waits for a BuildKit that has ended")
			}
			ee, ok := errors.AsType[*exec.ExitError](err)
			if !ok || ee.ExitCode() != exitImageNotBuilt {
				t.Fatalf("push: %v, want exit %d\n%s", err, exitImageNotBuilt, out.String())
			}
			if _, err := os.Stat(ran); err == nil {
				t.Error("the push pushed without an image")
			}
			if raw, _ := os.ReadFile(message); out.String() != "" || len(raw) != 0 {
				t.Errorf("log %q, message %q: want neither", out.String(), raw)
			}
		})
	}
}

// BuildKit that wrote the image's file and then ended still leaves the push
// its image: one that sees BuildKit gone looks for the file again. The
// stand-in timeout is BuildKit writing it and ending between the two looks.
func TestAPushSeesAnImageWrittenJustBeforeBuildKitEnded(t *testing.T) {
	r := newBuildkitRig(t)
	r.start()
	between := "#!/bin/sh\n: > " + r.path(imageReadyFile) + "\nexit 124\n"
	if err := os.WriteFile(filepath.Join(r.bin, "timeout"), []byte(between), 0o755); err != nil {
		t.Fatal(err)
	}
	ran := filepath.Join(t.TempDir(), "ran")
	cmd, _ := r.pushCommand(dockerfileCacheOpts(), ran)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("push: %v\n%s", err, out)
	}
	if _, err := os.Stat(ran); err != nil {
		t.Error("the push did not push")
	}
}

// cache-save stores what BuildKit exported once it has, and nothing when
// BuildKit ended first. How long it says it waited, and its budget from then
// on, are internal/cachesave TestTheBudgetStartsOnceTheCacheIsExported's.
func TestCacheSaveWaitsForTheCachesSolve(t *testing.T) {
	o := dockerfileCacheOpts()
	spec := s3Spec(o)
	save := cachePhaseIn(&spec, cacheSavePhase)
	if m := mountByName(save.VolumeMounts, "output"); m == nil || !m.ReadOnly || m.MountPath != outputMount {
		t.Fatalf("cache-save mounts the output volume %+v, want it read-only at %s", m, outputMount)
	}

	cache := newCacheScriptRig(t)
	r := newBuildkitRig(t)
	cache.output = r.output
	for _, f := range []string{"timeout"} {
		if body, err := os.ReadFile(filepath.Join(r.bin, f)); err == nil {
			writeFile(t, filepath.Join(cache.bin, f), string(body))
			_ = os.Chmod(filepath.Join(cache.bin, f), 0o755)
		} else if _, err := exec.LookPath("timeout"); err == nil {
			_ = os.Remove(filepath.Join(cache.bin, f))
		}
	}
	r.start()
	cache.writeLayout(cache.out)
	cmd := cache.command(save)
	var out strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(1200 * time.Millisecond)
	if calls, _ := os.ReadFile(cache.logf); len(calls) != 0 {
		t.Fatalf("cache-save stored before the cache's solve was done: %s", calls)
	}
	r.write(cacheReadyFile)
	if err := cmd.Wait(); err != nil {
		t.Fatalf("cache-save: %v\n%s", err, out.String())
	}
	if !strings.HasPrefix(cache.outcomeLine(), CacheSaved+" ") {
		t.Errorf("outcome %q, want the layout saved", cache.outcomeLine())
	}
	raw, _ := os.ReadFile(cache.outcome)
	if _, ok := waitedSeconds(string(raw)); !ok {
		t.Errorf("termination message %q, want the seconds cache-save waited", raw)
	}

	// BuildKit ended without exporting: nothing stored, nothing reported.
	r = newBuildkitRig(t)
	cache.output = r.output
	r.start()
	r.end()
	if out, err := cache.run(save); err != nil {
		t.Fatalf("cache-save: %v\n%s", err, out)
	}
	if calls, _ := os.ReadFile(cache.logf); len(calls) != 0 || cache.outcomeLine() != "" {
		t.Errorf("cache-save after a BuildKit that ended without the cache: calls %q, outcome %q", calls, cache.outcomeLine())
	}
}

// --- the pod ---

// effectiveRequests is what the scheduler reserves for spec: the larger of
// its largest init container's and its containers' sum.
func effectiveRequests(spec *corev1.PodSpec) corev1.ResourceList {
	out := corev1.ResourceList{}
	for _, name := range []corev1.ResourceName{corev1.ResourceCPU, corev1.ResourceMemory, corev1.ResourceEphemeralStorage} {
		var sum, most resource.Quantity
		for _, c := range spec.Containers {
			sum.Add(c.Resources.Requests[name])
		}
		for _, c := range spec.InitContainers {
			if q := c.Resources.Requests[name]; q.Cmp(most) > 0 {
				most = q
			}
		}
		if sum.Cmp(most) > 0 {
			most = sum
		}
		out[name] = most
	}
	return out
}

// BuildKit runs beside the push, and the pod still asks for what the build
// asked for alone, so it still fits the nodes builds run on. A build that
// signs its image, pushes with a credential that reaches every App's
// repository, or saves its cache with one that reaches every workspace's, runs
// BuildKit whole before its push, on that request too.
func TestBuildKitRunsBesideThePushOnTheSameRequest(t *testing.T) {
	signed := cacheOpts()
	signed.SignKeySecret = "cosign"
	shared := dockerfileCacheOpts()
	shared.SharedPushCredential = true
	sharedCache := xdgOpts()
	sharedCache.SharedCacheCredential = true
	for name, o := range map[string]Options{
		"no cache": opts(), "registry cache": cacheOpts(), "s3 cache": dockerfileCacheOpts(), "native": xdgOpts(), "signed": signed,
		"shared credential": shared, "shared cache credential": sharedCache,
	} {
		t.Run(name, func(t *testing.T) {
			spec := s3Spec(o)
			if got := effectiveRequests(&spec); got.Cpu().Cmp(resource.MustParse(buildCPURequest)) != 0 ||
				got.Memory().Cmp(resource.MustParse(buildMemoryRequest)) != 0 ||
				got.StorageEphemeral().Cmp(resource.MustParse(buildEphemeralRequest)) != 0 {
				t.Errorf("the pod asks for %v, want the build's own %s CPU, %s, %s", got, buildCPURequest, buildMemoryRequest, buildEphemeralRequest)
			}
			bk := containerByName(spec.Containers, buildkitPhase)
			if o.SignKeySecret != "" {
				if bk != nil || containerByName(spec.InitContainers, buildkitPhase) == nil || containerByName(spec.InitContainers, pushContainer) == nil {
					t.Fatal("a signed build no longer runs BuildKit and the push ahead of the signature")
				}
				return
			}
			if o.SharedPushCredential || o.SharedCacheCredential {
				if bk != nil || containerByName(spec.InitContainers, buildkitPhase) == nil || spec.Containers[0].Name != pushContainer {
					t.Fatalf("a build with a shared credential runs BuildKit beside its push: init %v, containers %v",
						containerNames(spec.InitContainers), containerNames(spec.Containers))
				}
				return
			}
			if bk == nil || spec.Containers[0].Name != buildkitPhase || containerByName(spec.InitContainers, buildkitPhase) != nil {
				t.Fatalf("BuildKit is not the first container beside the push: %v", containerNames(spec.Containers))
			}
			if bk.Resources.Limits.Memory().Cmp(resource.MustParse(buildMemoryLimit)) != 0 {
				t.Errorf("BuildKit's memory limit is %v, want the build's %s", bk.Resources.Limits.Memory(), buildMemoryLimit)
			}
			push := containerByName(spec.Containers, pushContainer)
			if m := mountByName(push.VolumeMounts, "output"); m == nil || !m.ReadOnly {
				t.Errorf("the push mounts the output volume %+v, want it read-only", m)
			}
		})
	}
}

// cache-save holds the bucket-wide key only once BuildKit's container has
// ended, whichever way the image was built and whether or not the build
// restored its cache. With its workspace's own key it runs beside BuildKit.
func TestCacheSaveHoldsTheBucketWideKeyOnlyAfterBuildKit(t *testing.T) {
	for name, o := range map[string]Options{"dockerfile": dockerfileCacheOpts(), "native": xdgOpts()} {
		for _, clearCache := range []bool{false, true} {
			o.SkipCacheImport = clearCache
			t.Run(fmt.Sprintf("%s, clear cache %v", name, clearCache), func(t *testing.T) {
				o.SharedCacheCredential = true
				spec := s3Spec(o)
				if last := spec.InitContainers[len(spec.InitContainers)-1].Name; last != buildkitPhase ||
					!slices.Equal(containerNames(spec.Containers), []string{pushContainer, cacheSavePhase}) {
					t.Errorf("bucket-wide key: init %v, containers %v, want BuildKit ended before the push and cache-save start",
						containerNames(spec.InitContainers), containerNames(spec.Containers))
				}
				o.SharedCacheCredential = false
				spec = s3Spec(o)
				if !slices.Equal(containerNames(spec.Containers), []string{buildkitPhase, pushContainer, cacheSavePhase}) {
					t.Errorf("workspace key: containers %v, want cache-save beside BuildKit", containerNames(spec.Containers))
				}
			})
		}
	}
}

// Only a cache-save that holds the store's key moves BuildKit: a build with no
// S3 cache-save is the same Job whichever key the store has.
func TestABuildWithoutAnS3CacheSaveIgnoresTheStoresKey(t *testing.T) {
	gateOff, noSaver, keyless := xdgOpts(), xdgOpts(), xdgOpts()
	gateOff.BuildCache = false
	noSaver.CacheSaveImage = ""
	keyless.CacheStore.Secret = ""
	for name, o := range map[string]Options{
		"cache off": gateOff, "no cache-save image": noSaver, "no key": keyless, "registry cache": nativeRegistryCacheOpts(),
	} {
		want := BuildJob(o, o.ImageRef())
		o.SharedCacheCredential = true
		if got := BuildJob(o, o.ImageRef()); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: init %v, containers %v, want the Job unchanged", name,
				containerNames(got.Spec.Template.Spec.InitContainers), containerNames(got.Spec.Template.Spec.Containers))
		}
	}
}

// A native build with the bucket-wide key exports its cache while no push has
// started, so nothing holds the push's FIFO or has even made it, and leaves
// both files for the push and cache-save that start after it.
func TestBuildKitAheadOfThePushExportsItsCacheWithoutOne(t *testing.T) {
	r := newWrapperRig(t, "FROM "+wrapperBase+"\n")
	r.opts.SharedCacheCredential = true
	if err := os.Remove(filepath.Join(r.pushState, filepath.Base(pushAliveFile))); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		out, err := r.run(wrapperBuildArgs)
		if err != nil {
			err = fmt.Errorf("%w\n%s", err, out)
		}
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("BuildKit waits for a push that starts only after it")
	}
	for _, target := range []string{"cache", "bex-xdg-export"} {
		if !slices.ContainsFunc(r.calls(), func(c string) bool { return callTarget(c) == target }) {
			t.Errorf("no %s solve ran: %v", target, r.calls())
		}
	}
	for _, file := range []string{imageReadyFile, cacheReadyFile} {
		if _, err := os.Stat(filepath.Join(r.output, filepath.Base(file))); err != nil {
			t.Errorf("%s is missing for the phases after BuildKit: %v", file, err)
		}
	}
}

// The push says it runs where BuildKit reads it, in a volume no other phase
// mounts, with BuildKit unable to write there.
func TestOnlyThePushWritesWhereItSaysItRuns(t *testing.T) {
	signed := dockerfileCacheOpts()
	signed.SignKeySecret = "cosign"
	for name, o := range map[string]Options{"s3 cache": dockerfileCacheOpts(), "native": xdgOpts(), "signed": signed} {
		spec := s3Spec(o)
		v := slices.IndexFunc(spec.Volumes, func(v corev1.Volume) bool { return v.Name == pushStateVolume })
		if v < 0 || spec.Volumes[v].EmptyDir == nil || spec.Volumes[v].EmptyDir.SizeLimit == nil {
			t.Errorf("%s: the push's volume is not a bounded emptyDir", name)
		}
		for _, c := range slices.Concat(spec.InitContainers, spec.Containers) {
			m := mountByName(c.VolumeMounts, pushStateVolume)
			switch {
			case c.Name == pushContainer && (m == nil || m.ReadOnly || m.MountPath != pushStateMount):
				t.Errorf("%s: the push mounts its volume %+v, want it writable at %s", name, m, pushStateMount)
			case c.Name == buildkitPhase && (m == nil || !m.ReadOnly || m.MountPath != pushStateMount):
				t.Errorf("%s: BuildKit mounts the push's volume %+v, want it read-only at %s", name, m, pushStateMount)
			case c.Name != pushContainer && c.Name != buildkitPhase && m != nil:
				t.Errorf("%s: %s mounts the push's volume", name, c.Name)
			}
		}
	}
}

func containerNames(cs []corev1.Container) []string {
	names := make([]string, 0, len(cs))
	for _, c := range cs {
		names = append(names, c.Name)
	}
	return names
}

// Every build's BuildKit runs its solves through the wrapper on a daemon
// that keeps every step between them, and says it runs before anything else.
func TestEveryBuildRunsItsSolvesThroughTheWrapper(t *testing.T) {
	withConfig := opts()
	withConfig.RegistryConfig = true
	for name, o := range map[string]Options{"no cache": opts(), "registry config": withConfig, "native": xdgOpts()} {
		bk := cachePhaseIn(new(s3Spec(o)), buildkitPhase)
		if got := envValue(bk.Env, "BUILDCTL"); got != "sh "+buildctlWrapperFile {
			t.Errorf("%s: BUILDCTL=%q, want the wrapper", name, got)
		}
		flags := envValue(bk.Env, "BUILDKITD_FLAGS")
		if !strings.HasSuffix(flags, noBuildkitGC) || o.RegistryConfig && !strings.HasPrefix(flags, "--config ") {
			t.Errorf("%s: BUILDKITD_FLAGS=%q, want the GC off beside the phase's own flags", name, flags)
		}
		script := scriptOf(t, bk)
		alive, wrapper, run := strings.Index(script, buildkitAlive), strings.Index(script, buildctlWrapperSetup(o)), strings.Index(script, "bex_run buildctl-daemonless.sh")
		if alive < 0 || wrapper < 0 || alive > wrapper || wrapper > run {
			t.Errorf("%s: the FIFO and the wrapper do not come before BuildKit runs", name)
		}
	}
}

// --- the verdict ---

// besidePod is a failed attempt of o's build with BuildKit beside the push.
func besidePod(t *testing.T, o Options, statuses ...corev1.ContainerStatus) *corev1.Pod {
	t.Helper()
	j := verdictJob(o)
	pod := verdictPod(j, podPhase(corev1.PodFailed))
	pod.Status.ContainerStatuses = statuses
	return pod
}

func oomKilled(name string, start, end time.Duration) corev1.ContainerStatus {
	cs := terminatedStatus(name, exitKilled, "OOMKilled", start, end)
	return cs
}

// The image's solve failing ends the push too, a second later: the failure
// is still BuildKit's, in the tenant's terms, and a retry is classified by it.
func TestAFailedImageSolveIsBuildKitsFailureNotThePushs(t *testing.T) {
	o := dockerfileCacheOpts()
	failed := terminatedStatus(buildkitPhase, ExitTenantError, "Error", 10*time.Second, 60*time.Second)
	failed.State.Terminated.Message = "error: failed to solve: process \"/bin/sh -c make\" did not complete successfully: exit code: 2"
	pod := besidePod(t, o, failed,
		terminatedStatus(cacheSavePhase, 0, "Completed", 10*time.Second, 61*time.Second),
		terminatedStatus(pushContainer, exitImageNotBuilt, "Error", 10*time.Second, 61*time.Second))
	j := failedJob(verdictJob(o), "PodFailurePolicy", 62*time.Second)
	obs := observe(t, o, j, pod)
	if obs.Phase != PhaseFailed || obs.FailedStep != buildStepNames[buildkitPhase] || obs.Fault != FaultTenant || !strings.Contains(obs.Tail, "exit code: 2") {
		t.Errorf("observation = %+v, want BuildKit's tenant failure", obs)
	}
	if got := retryReason(pod); got != RetryTenant {
		t.Errorf("retry reason %q, want %q", got, RetryTenant)
	}

	oom := besidePod(t, o, oomKilled(buildkitPhase, 10*time.Second, 60*time.Second),
		terminatedStatus(pushContainer, exitImageNotBuilt, "Error", 10*time.Second, 61*time.Second))
	obs = observe(t, o, failedJob(verdictJob(o), "PodFailurePolicy", 62*time.Second), oom)
	if !obs.OOMKilled || obs.Fault != FaultTenant || obs.FailedStep != buildStepNames[buildkitPhase] {
		t.Errorf("BuildKit OOM-killed before its image: %+v, want the tenant's out-of-memory failure", obs)
	}
}

// BuildKit killed exporting the cache, after its image: the build is the
// push's, a success when it pushed and the platform's failure when it did
// not, never the tenant's out-of-memory build.
func TestAnOOMKillAfterTheImageLeavesTheBuildToThePush(t *testing.T) {
	o := dockerfileCacheOpts()
	pushed := besidePod(t, o, oomKilled(buildkitPhase, 10*time.Second, 90*time.Second),
		terminatedStatus(pushContainer, 0, "Completed", 10*time.Second, 70*time.Second))
	if obs := observe(t, o, failedJob(verdictJob(o), "PodFailurePolicy", 91*time.Second), pushed); obs.Phase != PhaseSucceeded {
		t.Errorf("a pushed image's build reads %+v, want it succeeded", obs)
	}

	refused := terminatedStatus(pushContainer, 1, "Error", 10*time.Second, 70*time.Second)
	refused.State.Terminated.Message = "==> Uploading build failed"
	failed := besidePod(t, o, oomKilled(buildkitPhase, 10*time.Second, 90*time.Second), refused)
	obs := observe(t, o, failedJob(verdictJob(o), "PodFailurePolicy", 91*time.Second), failed)
	if obs.Phase != PhaseFailed || obs.OOMKilled || obs.Fault != FaultInfra || obs.FailedStep != buildStepNames[pushContainer] {
		t.Errorf("observation = %+v, want the push's own failure, the platform's", obs)
	}
	if got := retryReason(failed); got != RetryUnclassified {
		t.Errorf("retry reason %q, want the push's %q", got, RetryUnclassified)
	}
}

// --- the signals ---

// The push is metered for its own seconds, not the wait for the image; one
// that never got an image is no push at all.
func TestThePushIsMeteredForItsOwnSeconds(t *testing.T) {
	o := dockerfileCacheOpts()
	j := verdictJob(o)
	pushed := terminatedStatus(pushContainer, 0, "Completed", 10*time.Second, 60*time.Second)
	pushed.State.Terminated.Message = waitedLine + " 35\n"
	if sig := signalsFrom(j, []corev1.Pod{*besidePod(t, o, pushed)}); sig.PushSeconds != 15 || sig.PushFailed {
		t.Errorf("push seconds %v failed %v, want 15 s of its own", sig.PushSeconds, sig.PushFailed)
	}
	refused := terminatedStatus(pushContainer, 1, "Error", 10*time.Second, 60*time.Second)
	if sig := signalsFrom(j, []corev1.Pod{*besidePod(t, o, refused)}); sig.PushSeconds != 0 || !sig.PushFailed {
		t.Errorf("a failed push beside BuildKit: seconds %v failed %v, want counted and not timed", sig.PushSeconds, sig.PushFailed)
	}
	none := terminatedStatus(pushContainer, exitImageNotBuilt, "Error", 10*time.Second, 60*time.Second)
	if sig := signalsFrom(j, []corev1.Pod{*besidePod(t, o, none)}); sig.PushSeconds != 0 || sig.PushFailed {
		t.Errorf("a push without an image: seconds %v failed %v, want neither", sig.PushSeconds, sig.PushFailed)
	}
	save := terminatedStatus(cacheSavePhase, 0, "Completed", 10*time.Second, 100*time.Second)
	save.State.Terminated.Message = waitedLine + " 70\n" + CacheSaved + " 1234\n"
	sig := signalsFrom(j, []corev1.Pod{*besidePod(t, o, save)})
	if len(sig.CachePhases) != 1 || sig.CachePhases[0].Seconds != 20 || sig.CachePhases[0].Outcome != CacheSaved {
		t.Errorf("cache phases %+v, want the save's own 20 s", sig.CachePhases)
	}
}

// The build is metered at its push while BuildKit still exports the cache:
// the export's parts are counted once BuildKit has reported them, once.
func TestAnExportStillRunningAtTheVerdictIsMeteredOnceItEnds(t *testing.T) {
	o := xdgOpts()
	o.Namespace = censusNS
	j := verdictJob(o)
	pushed := terminatedStatus(pushContainer, 0, "Completed", 10*time.Second, 60*time.Second)
	running := verdictPod(j)
	running.Status.ContainerStatuses = []corev1.ContainerStatus{pushed,
		{Name: buildkitPhase, State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{StartedAt: at(10 * time.Second)}}},
		terminatedStatus(cacheSavePhase, 0, "Completed", 10*time.Second, 50*time.Second)}
	sig := signalsFrom(j, []corev1.Pod{*running})
	if !sig.AfterImagePending || len(sig.Export) != 0 {
		t.Fatalf("signals = %+v, want BuildKit pending and its export unmetered", sig)
	}
	cl := fakeClient(j, running)
	ctx := context.Background()
	if err := StampMetering(ctx, cl, censusNS, j.Name, sig, Observation{Phase: PhaseSucceeded}); err != nil {
		t.Fatal(err)
	}
	ended := terminatedStatus(buildkitPhase, 0, "Completed", 10*time.Second, 80*time.Second)
	ended.State.Terminated.Message = "export image 3.5\nexport cache 12.3\nexport total 40\n"
	stored := &corev1.Pod{}
	if err := cl.Get(ctx, client.ObjectKeyFromObject(running), stored); err != nil {
		t.Fatal(err)
	}
	stored.Status.Phase = corev1.PodSucceeded
	stored.Status.ContainerStatuses[1] = ended
	if err := cl.Status().Update(ctx, stored); err != nil {
		t.Fatal(err)
	}
	finished := &batchv1.Job{}
	if err := cl.Get(ctx, client.ObjectKeyFromObject(j), finished); err != nil {
		t.Fatal(err)
	}
	finished.Status.Conditions = []batchv1.JobCondition{{Type: batchv1.JobComplete, Status: corev1.ConditionTrue}}
	if err := cl.Status().Update(ctx, finished); err != nil {
		t.Fatal(err)
	}
	after, err := PendingAfterImage(ctx, cl, censusNS)
	want := []ExportPart{{ExportImage, 3.5}, {ExportCache, 12.3}, {ExportTotal, 40}}
	if err != nil || !slices.Equal(after.Export, want) {
		t.Fatalf("pending pass: export %v err %v, want %v", after.Export, err, want)
	}
	if after, err := PendingAfterImage(ctx, cl, censusNS); err != nil || len(after.Export) != 0 {
		t.Errorf("second pass: export %v err %v, want it counted once", after.Export, err)
	}

	// BuildKit already done at the verdict: metered then, and never pending.
	done := verdictPod(j)
	done.Status.ContainerStatuses = []corev1.ContainerStatus{pushed, ended, terminatedStatus(cacheSavePhase, 0, "Completed", 10*time.Second, 50*time.Second)}
	if sig := signalsFrom(j, []corev1.Pod{*done}); sig.AfterImagePending || !slices.Equal(sig.Export, want) {
		t.Errorf("signals = %+v, want the export metered at the verdict", sig)
	}
}

// waitedSeconds reads whole non-negative seconds, and nothing else.
func TestWaitedSecondsReadsOnlyItsOwnLine(t *testing.T) {
	for message, want := range map[string]float64{"waited 12\n": 12, "saved 10\nwaited 3": 3, "waited -1\n": -1, "waited 1.5\n": -1, "waiting 4\n": -1, "": -1} {
		got, ok := waitedSeconds(message)
		if want < 0 && ok || want >= 0 && (!ok || got != want) {
			t.Errorf("waitedSeconds(%q) = %v, %v", message, got, ok)
		}
	}
}

// phaseNames is spec's phases in the order they start: its init containers
// one after another, then its containers.
func phaseNames(spec *corev1.PodSpec) []string {
	return append(contNames(spec.InitContainers), contNames(spec.Containers)...)
}
