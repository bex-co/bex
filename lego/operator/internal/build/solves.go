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
	"slices"
	"strconv"
	"strings"

	corev1 "k8s.io/api/core/v1"

	"github.com/bex-co/bex/lego/operator/internal/cachesave"
)

// The image first, then the cache (w22/m1174).
//
// One `buildctl build` used to carry both the image's archive (--output) and
// the layer cache (--export-cache), and BuildKit ran as the last init
// container, so the push, a regular container, began only once the cache had
// been exported too: over 7 days to 2026-12-15, p50 7.1 s and p90 66 s of
// cache export on a Dockerfile build and p50 10.9 s on a native one, between
// the image being whole and its upload starting.
//
// BuildKit now runs as a regular container beside push and cache-save, and
// its wrapper (buildctlWrapper) runs a native build's image solve on its own.
// Once the archive is whole it writes imageReadyFile, and the push, which
// waited for that, uploads it. The build succeeds at its push as before
// (w33/m569), now seconds to a minute sooner. Once the push has ended, the
// same daemon exports the layer cache and the $XDG_CACHE_HOME archive in
// solves of their own, then writes cacheReadyFile, and cache-save stores what
// they left.
//
// A Dockerfile build still exports the layer cache in the image's own solve,
// ahead of the push (w22/117). Its log is BuildKit's transcript, and Render's
// ends that transcript with the cache's export step and only then reads
// `Pushing image to registry...` (docs/ADR018/logs.md, Build logs). A native
// build's log hides BuildKit's steps, on Render as on bex, so its push can go
// first unseen.
//
// No transfer that carries a credential overlaps a solve, as none did while
// the phases ran one after another (docs/ADR034): a solve can run the
// tenant's code again (a Dockerfile's own `# syntax` frontend), in the pod's
// network namespace, where the push's registry credential crosses the
// in-cluster registry's plain HTTP. So the push uploads while BuildKit waits
// for it, and cache-save stores once every solve is done.
//
// The phases cannot see each other's containers end, so each that is waited
// for says it runs: BuildKit holds buildkitAliveFile, a FIFO, open for as
// long as it runs, and the push holds pushAliveFile. Opening a FIFO to read
// returns at once while anything holds it and blocks once nothing does, however
// its holder ended, a kernel OOM kill included, and whether the reader looks
// before or after (fifoEnded). A push that saw BuildKit end without the image
// exits exitImageNotBuilt, which decides nothing: the buildkit phase's own
// exit fails the build as it always did (decidesAttempt). A cache-save that saw
// it end without the cache stores nothing and exits 0.
//
// A native build's BuildKit container itself stays up, idle, while the push
// runs (a Dockerfile build's has ended by then). A RUN step that escaped
// BuildKit's process sandbox into it could then read the push's traffic,
// whose credential reaches this App's own repositories alone (per-App
// registry users, docs/ADR022). A build whose push or cache-save holds a
// credential that reaches more, or that signs its image, keeps BuildKit ahead
// of both, as before (buildkitBesidePush): BuildKit exports the cache without
// waiting, and the push and cache-save find their files already there.
const (
	// imageReadyFile says the image's archive is whole: written once the
	// image's solve has written imageOutput, before any other solve.
	imageReadyFile = outputMount + "/bex-image-ready"
	// cacheReadyFile says the layer cache's export is done, so the cache in
	// /cache-out and a native build's archive in /xdg-out are whole.
	cacheReadyFile = outputMount + "/bex-cache-ready"
	// buildkitAliveFile is the FIFO the buildkit phase holds open while it
	// runs (buildkitAlive).
	buildkitAliveFile = outputMount + "/bex-buildkit-alive"
	// pushStateVolume is where the push says it runs, the one volume it
	// writes; BuildKit reads it.
	pushStateVolume = "push-state"
	pushStateMount  = "/push-state"
	// pushAliveFile is the FIFO the push holds open while it runs
	// (pushAlive).
	pushAliveFile = pushStateMount + "/bex-push-alive"
	// buildctlWrapperFile is where the buildkit phase writes buildctlWrapper.
	buildctlWrapperFile = "/tmp/bex-buildctl"
	// exitImageNotBuilt is a push's exit when BuildKit ended without the
	// image. Reserved beside ExitTenantError and ExitTransient, and named by
	// no failure policy rule: the buildkit phase's exit decides the attempt.
	exitImageNotBuilt = 92
	// waitedLine heads the termination message line on which push and
	// cache-save report the whole seconds they waited for BuildKit, so their
	// own seconds are what the operator meters (pushSignal,
	// cachePhaseSignals).
	waitedLine = cachesave.WaitedLine
	// cacheExport is the layer cache's export. mode=max because bex builds
	// are typically multi-stage (the native path always is: build stage +
	// runtime copy) and the default min mode discards exactly the
	// intermediate layers worth keeping. image-manifest=true stores the cache
	// as an OCI image manifest rather than an index, which is what lets
	// skopeo carry it and what OCI-strict registries accept. ignore-error=true
	// keeps a failed export (a full volume) from failing its solve: the
	// cache's own after the push on a native build, the image's on a
	// Dockerfile build, and the cache changes only speed.
	cacheExport = "type=local,dest=" + cacheOutMount + ",mode=max,image-manifest=true,compression=zstd,ignore-error=true"
	// noBuildkitGC keeps the daemon's garbage collector off: between the
	// image's solve and the next, the image's steps (and a native build's
	// cache mounts) are in use by no solve, which is exactly what GC prunes
	// first, and a pruned step would run again. The daemon dies with the pod.
	noBuildkitGC = "--oci-worker-gc=false"
)

// holdFIFO makes the FIFO path and holds it open on fd 9, which every process
// the phase starts inherits. The FIFO is named only once it is held, so a
// reader never takes a FIFO nothing holds yet for one whose holder has ended.
func holdFIFO(path string) string {
	return `mkfifo -m 644 ` + path + `.new
exec 9<>` + path + `.new
mv ` + path + `.new ` + path + "\n"
}

// buildkitAlive opens the buildkit phase's script, before anything in it can
// fail, and pushAlive the push's.
var (
	buildkitAlive = holdFIFO(buildkitAliveFile)
	pushAlive     = holdFIFO(pushAliveFile)
)

// fifoEnded defines bex_ended, which says whether the phase holding the FIFO
// $1 has ended: the FIFO is there, and an open of it to read is still blocked
// after a second, which only a timeout says, with GNU's 124 (the skopeo and
// aws-cli images) or busybox's 143 (BuildKit's). An open that fails otherwise
// says nothing, and the caller keeps waiting.
const fifoEnded = `bex_ended() {
  [ -p "$1" ] || return 1
  bex_open=0
  timeout 1 sh -c ': < "$1"' sh "$1" 2>/dev/null || bex_open=$?
  case $bex_open in 124|143) return 0 ;; esac
  return 1
}
`

// awaitBuildkit defines bex_await, with which a phase beside BuildKit waits
// for one of its files: it returns 0 once the file exists, and 1 once the
// buildkit phase has ended without writing it. BuildKit writes the file before
// it ends, so the file is looked for again after. It leaves the whole seconds
// it waited in bex_waited. A phase that runs after BuildKit (the push, when
// BuildKit runs whole before it) finds the file there.
const awaitBuildkit = fifoEnded + `bex_await() {
  bex_wait_t0=$(date +%s)
  until [ -e "$1" ]; do
    if bex_ended ` + buildkitAliveFile + `; then
      [ -e "$1" ] || return 1
      break
    fi
    sleep 0.2
  done
  bex_waited=$(( $(date +%s) - bex_wait_t0 ))
}
`

// reportWaited leaves bex_waited on the phase's termination message.
const reportWaited = `{ printf '%s %s\n' ` + waitedLine + ` "$bex_waited" >> /dev/termination-log; } 2>/dev/null || :
`

// awaitImage opens the push's script: it says it runs, then pushes nothing
// until the image is whole. When BuildKit ended without it, the push runs
// report, shell text of its own line, and ends without a word in the log.
func awaitImage(report string) string {
	return pushAlive + awaitBuildkit + `bex_await ` + imageReadyFile + ` || {
` + report + `exit ` + strconv.Itoa(exitImageNotBuilt) + `
}
`
}

// awaitCache opens the registry backend's cache-save script: it stores
// nothing until the solves after the image are done, and nothing at all when
// BuildKit ended first. What it waited heads its termination message, ahead
// of its outcome lines. The S3 backend's cache-save waits the same way
// (internal/cachesave).
const awaitCache = awaitBuildkit + `bex_await ` + cacheReadyFile + ` || exit 0
` + reportWaited

// awaitPush is the wrapper's wait for the push beside it to end, whatever
// its outcome, before the next solve.
const awaitPush = fifoEnded + `until bex_ended ` + pushAliveFile + `; do sleep 0.2; done
`

// cacheSolve defines bex_cache, the layer cache's solve: the image's build
// exactly as the wrapper was asked for it, with --export-cache in place of
// --output, so the cache's key and contents are the ones one solve carrying
// both gave. After the command every argument is a flag and its value.
const cacheSolve = `bex_cache() {
  bex_command=$1
  shift
  bex_n=$#
  while [ "$bex_n" -ge 2 ]; do
    bex_flag=$1 bex_value=$2
    shift 2
    bex_n=$(( bex_n - 2 ))
    [ "$bex_flag" = --output ] || set -- "$@" "$bex_flag" "$bex_value"
  done
  if [ "$bex_n" = 1 ]; then
    bex_flag=$1
    shift
    set -- "$@" "$bex_flag"
  fi
  buildctl "$bex_addr" "$bex_command" "$@" --export-cache '` + cacheExport + `' 2>&1
}
`

// copyHoldsToolchain is the wrapper's test of whether the ready copy this
// build started from holds the whole toolchain it built with
// (nativeReadyToolchains). The layer cache is then of no use to the next
// build: the toolchain's steps are all it can serve one, as the source's
// archive differs on every checkout and every release runs its build command
// (nativeReleaseRevision). Those steps' layers were 1 GB of a layout, exported,
// stored and fetched again on every build of the service, on a node that has
// them unpacked (w33/m1200).
//
// It asks this build's own copy about this build's own toolchain, so nothing
// an earlier build stored or left out enters into it. No copy, one that failed
// its check, one without the list and a toolchain that is not on it all export
// the cache as before.
const copyHoldsToolchain = `{ grep -qx 'ready yes' ` + nativeReadyFile + ` && [ -n "$bex_deps_key" ] &&
  grep -qxF "${bex_deps_key%-*}" ` + nativeReadyToolchains + `; } 2>/dev/null`

// heldLayerCache is the index such a build exports in place of its layout. It
// names one blob, which no store holds. cache-save stores it as it does any
// layout's, and prunes the layers an earlier build stored. A build that may
// start from the copy knows it (layerCacheIsHeld), fetches nothing else and
// keeps Render's two restore lines. To every other build, an earlier
// operator's among them, it is a layout whose blob is missing, which
// s3CacheRestoreLayer has always refused before BuildKit sees it: given a
// layout with a missing layer, BuildKit v0.30.0 fails the build.
var heldLayerCache = `{"schemaVersion":2,"mediaType":"application/vnd.oci.image.index.v1+json","manifests":[{"mediaType":"application/vnd.oci.image.manifest.v1+json","digest":"sha256:` +
	strings.Repeat("0", 64) + `","size":0}]}`

// dropCacheExport empties /cache-out after a cache solve that failed, so
// cache-save stores nothing and the store keeps the cache it had.
const dropCacheExport = `rm -rf ` + cacheOutMount + `/* ` + cacheOutMount + `/.[!.]*`

// cacheExportSeconds is the layer cache's export seconds as BuildKit's plain
// progress counts its step, on an exportLine for nativeLogDisplay.
const cacheExportSeconds = `awk '
  $0 ~ /^#[0-9]+ ` + buildkitCacheExport + `$/ { step = $1 }
  step != "" && $1 == step && $2 == "DONE" && $3 ~ /^[0-9]+(\.[0-9]+)?s$/ {
    sub(/s$/, "", $3)
    print "` + exportLine + `", "` + ExportCache + `", $3
    step = ""
  }
'`

// buildctlWrapper is the buildctl buildctl-daemonless.sh runs ($BUILDCTL,
// which the script reads for exactly this): `$BUILDCTL --addr=<socket>
// <command> ...`. Anything but a build is buildctl's. A Dockerfile build with
// the layer cache on runs the image's solve with --export-cache added, as
// Render's does (w22/117): its transcript shows the image's export, then the
// cache's, and only then does the push begin. imageReadyFile and
// cacheReadyFile follow it, and nothing else runs. Any other build runs,
// against the one daemon:
//
//   - on a native build, the snapshotter for its report (snapshotterReport);
//   - on a native build that keeps $XDG_CACHE_HOME, the seed (xdgSeed);
//   - the image's solve, exactly as asked: its archive and nothing else. A
//     failure is the wrapper's exit status, and nothing after it runs. A
//     native build's is asked again while Docker Hub rate-limits one of bex's
//     images (waitingSolve);
//   - imageReadyFile;
//   - with anything after the image and the push beside it, the push's end
//     (awaitPush), so no solve runs while it uploads;
//   - with the layer cache on, the cache's solve (cacheSolve). Every step is
//     the daemon's own by then (noBuildkitGC), so it costs the export alone.
//     Only its seconds reach the native build's display. One that fails
//     leaves nothing to store (dropCacheExport). A native build whose
//     toolchain the ready copy holds runs none and leaves an index alone
//     (copyHoldsToolchain, heldLayerCache);
//   - on a native build that keeps $XDG_CACHE_HOME, the archive (xdgExport);
//   - with the layer cache on, cacheReadyFile.
//
// Nothing after the image decides the phase: the wrapper then exits 0.
func buildctlWrapper(o Options) string {
	var b strings.Builder
	b.WriteString(`bex_addr=$1
shift
[ "${1:-}" = build ] || exec buildctl "$bex_addr" "$@"
`)
	cache := o.cacheBackend() != cacheOff
	if cache && o.Builder != BuilderNative {
		b.WriteString(`buildctl "$bex_addr" "$@" --export-cache '` + cacheExport + `' || exit
: > ` + imageReadyFile + `
: > ` + cacheReadyFile + `
exit 0
`)
		return b.String()
	}
	if o.Builder == BuilderNative {
		b.WriteString(snapshotterReport)
	}
	if o.xdgCache() {
		b.WriteString(xdgSeed)
	}
	if o.Builder == BuilderNative {
		b.WriteString(waitingSolve)
	} else {
		b.WriteString(`buildctl "$bex_addr" "$@" || exit` + "\n")
	}
	b.WriteString(`: > ` + imageReadyFile + "\n")
	if cache && o.buildkitBesidePush() {
		b.WriteString(awaitPush)
	}
	if cache {
		solve := `{ bex_cache "$@" || ` + dropCacheExport + `; } | ` + cacheExportSeconds + "\n"
		if o.mayHoldLayerCache() {
			solve = "if " + copyHoldsToolchain + `; then
  printf '%s\n' '` + heldLayerCache + `' > ` + cacheOutMount + `/index.json || ` + dropCacheExport + `
else
` + solve + "fi\n"
		}
		b.WriteString(cacheSolve + solve)
	}
	if o.xdgCache() {
		b.WriteString(xdgExport)
	}
	if cache {
		b.WriteString(`: > ` + cacheReadyFile + "\n")
	}
	b.WriteString("exit 0\n")
	return b.String()
}

// snapshotterFile is where the buildctl wrapper leaves, for a native build's
// report and never its log or transcript, the snapshotter the daemon chose
// (snapshotterReport, w8-routine/m984).
const snapshotterFile = "/tmp/bex-snapshotter"

// snapshotterReport is the wrapper's record of the snapshotter, BuildKit's
// worker label, ahead of a native build's solves: whether the daemon unpacks
// layers into overlay snapshots or copies each parent into the next (native)
// decides what the stretch before the command costs. nativeExportReport puts
// it in the phase's report. It never fails the build, and records nothing
// when the daemon does not say.
const snapshotterReport = `{ timeout 10 buildctl "$bex_addr" debug workers -v |
  sed -n 's/^[[:space:]]*org\.mobyproject\.buildkit\.worker\.snapshotter:[[:space:]]*\([a-z0-9-][a-z0-9-]*\)[[:space:]]*$/snapshotter \1/p' | head -n 1 > ` + snapshotterFile + `; } 2>/dev/null
`

// buildkitBesidePush reports whether o's BuildKit runs beside its push and
// cache-save, rather than whole before them: not when o signs its image (the
// push then runs ahead of the signature), nor when its push credential reaches
// every App's repository or its cache-save's every workspace's caches. A build
// that runs uncached has no cache-save to hold one.
func (o Options) buildkitBesidePush() bool {
	sharedCache := o.SharedCacheCredential && o.cacheBackend() == cacheS3
	return o.SignKeySecret == "" && !o.SharedPushCredential && !sharedCache
}

// placeBuildkit puts BuildKit and the push in spec: side by side as its
// containers, the push starting once the image is whole and BuildKit
// exporting the layer cache once the push has ended, or BuildKit as the last
// init container ahead of the push when it runs whole before it
// (buildkitBesidePush).
func placeBuildkit(spec *corev1.PodSpec, o Options, buildkit, push corev1.Container) {
	if o.buildkitBesidePush() {
		spec.Containers = []corev1.Container{buildkit, push}
		return
	}
	spec.InitContainers = append(spec.InitContainers, buildkit)
	spec.Containers = []corev1.Container{push}
}

// buildctlWrapperSetup writes buildctlWrapper where $BUILDCTL finds it,
// before the phase runs BuildKit. It is fixed platform text.
func buildctlWrapperSetup(o Options) string {
	return "cat > " + buildctlWrapperFile + " <<'BEX_BUILDCTL'\n" + buildctlWrapper(o) + "BEX_BUILDCTL\n"
}

// withBuildctlWrapper points buildctl-daemonless.sh at the wrapper and keeps
// the daemon's garbage collector off, beside any flags the phase already
// gives buildkitd.
func withBuildctlWrapper(buildkit *corev1.Container) {
	flags := noBuildkitGC
	buildkit.Env = slices.DeleteFunc(buildkit.Env, func(e corev1.EnvVar) bool {
		if e.Name != "BUILDKITD_FLAGS" {
			return false
		}
		flags = e.Value + " " + flags
		return true
	})
	buildkit.Env = append([]corev1.EnvVar{
		{Name: "BUILDCTL", Value: "sh " + buildctlWrapperFile},
		{Name: "BUILDKITD_FLAGS", Value: flags},
	}, buildkit.Env...)
}

// withPushState gives the push the volume it says it runs in, and BuildKit
// that volume to read, and returns volumes with it added.
func withPushState(buildkit, push *corev1.Container, volumes []corev1.Volume) []corev1.Volume {
	push.VolumeMounts = append(push.VolumeMounts, corev1.VolumeMount{Name: pushStateVolume, MountPath: pushStateMount})
	buildkit.VolumeMounts = append(buildkit.VolumeMounts, corev1.VolumeMount{Name: pushStateVolume, MountPath: pushStateMount, ReadOnly: true})
	return append(volumes, boundedEmptyDirVolume(pushStateVolume, pushStateSizeLimit))
}

// pushStateSizeLimit bounds the push's volume, which holds one FIFO.
const pushStateSizeLimit = "1Mi"

// outputReadOnly is the build's output volume as the phases beside BuildKit
// read it: the image's archive, and the files BuildKit says what it is doing
// in.
var outputReadOnly = corev1.VolumeMount{Name: "output", MountPath: outputMount, ReadOnly: true}

// shareBuildRequests keeps a build pod's request what it was while BuildKit
// ran alone, now that it runs beside the push and cache-save: their requests
// come out of BuildKit's. A pod's request is the sum of its regular
// containers', and a build's 7Gi already leaves a cx33 almost nothing
// (infra/clusterapi bex-tenant-lg), so adding theirs would leave builds
// unschedulable on the nodes that run them. A pod with BuildKit among its
// init containers (buildkitBesidePush) is left as it is.
func shareBuildRequests(spec *corev1.PodSpec) {
	at := slices.IndexFunc(spec.Containers, func(c corev1.Container) bool { return c.Name == buildkitPhase })
	if at < 0 {
		return
	}
	requests := spec.Containers[at].Resources.Requests
	for i, c := range spec.Containers {
		if i == at {
			continue
		}
		for name, q := range c.Resources.Requests {
			if own, ok := requests[name]; ok {
				own.Sub(q)
				requests[name] = own
			}
		}
	}
}

// buildkitBeside reports whether pod runs BuildKit beside its push, as a
// regular container, rather than ahead of it as an init container
// (buildkitBesidePush, or a Job an operator from before w22/m1174 made).
func buildkitBeside(pod *corev1.Pod) bool {
	return slices.ContainsFunc(pod.Spec.Containers, func(c corev1.Container) bool { return c.Name == buildkitPhase })
}

// imageBuilt reports whether pod's push went past its wait for the image: it
// ended with any status but exitImageNotBuilt. The image's solve had then
// succeeded, so anything the buildkit phase did after it (the layer cache's
// export, which a kernel OOM kill can still end) is not why the build failed.
func imageBuilt(pod *corev1.Pod) bool {
	for _, cs := range containerStatuses(pod) {
		if cs.Name == pushContainer && cs.State.Terminated != nil {
			return cs.State.Terminated.ExitCode != exitImageNotBuilt
		}
	}
	return false
}

// decidesAttempt reports whether cs, a phase of pod that ended non-zero, is
// why the attempt failed. cache-save never is (its push beside it decides the
// build, w33/m569), nor a push that never got an image, nor the buildkit
// phase once its image was pushed or tried.
func decidesAttempt(pod *corev1.Pod, cs corev1.ContainerStatus) bool {
	t := cs.State.Terminated
	switch {
	case t == nil || t.ExitCode == 0:
		return false
	case cs.Name == cacheSavePhase:
		return false
	case cs.Name == pushContainer && t.ExitCode == exitImageNotBuilt:
		return false
	case cs.Name == buildkitPhase && imageBuilt(pod):
		return false
	}
	return true
}

// waitedSeconds reads waitedLine off a phase's termination message.
func waitedSeconds(message string) (float64, bool) {
	for line := range strings.SplitSeq(message, "\n") {
		f := strings.Fields(line)
		if len(f) != 2 || f[0] != waitedLine {
			continue
		}
		if n, err := strconv.ParseInt(f[1], 10, 64); err == nil && n >= 0 {
			return float64(n), true
		}
	}
	return 0, false
}
