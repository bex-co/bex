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

// Package build is the bex build plane: turn a git repo @ ref into an OCI image
// pushed to the in-cluster registry (Zot), built ENTIRELY IN-CLUSTER by a
// Kubernetes workload — no docker daemon and no host tools, so it works on
// containerd app nodes (w1/m5, w6/m22). Dockerfile builds use a BuildKit Job
// confined by a Kubernetes Pod user namespace; Cloud Native Buildpack builds
// use a kpack Image CR. In both
// cases the operator only dispatches the workload and observes it while the
// heavy lifting stays inside the cluster. See docs/ADR004-app-deployment.md.
package build

import (
	"cmp"
	"context"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	"github.com/bex-co/bex/lego/operator/internal/execution"
	"github.com/bex-co/bex/lego/operator/internal/identity"
	"github.com/bex-co/bex/lego/operator/internal/registry"
	"github.com/bex-co/bex/lego/types/deploybudgets"
	"github.com/bex-co/bex/lego/types/renderlog"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// buildComponent is the app.bex.co/component value every build artifact the
// platform creates carries — the selector every build counter, gauge and trim
// matches on. A literal here and a literal in the selector would be two facts
// that must agree; this is one.
const buildComponent = "build"

// Builder strategies (mirror App.spec.builder).
const (
	BuilderAuto       = appv1alpha1.BuilderAuto
	BuilderDockerfile = appv1alpha1.BuilderDockerfile
	BuilderBuildpack  = appv1alpha1.BuilderBuildpack
	BuilderNative     = appv1alpha1.BuilderNative
	defaultRevision   = appv1alpha1.DefaultRevision
)

// Platform-plane images are pinned and bumped deliberately. BuildKit runs as
// root inside a Kubernetes Pod user namespace: it has the namespaced
// capabilities needed for its OCI worker while remaining unprivileged on the
// node, and its default process sandbox keeps Dockerfile RUN processes out of
// the daemon's PID namespace.
const (
	defaultBuildkitImage = "ghcr.io/bex-co/bex-cnb-run:moby-buildkit-v0.30.0-0168606be231@sha256:0168606be2315b7c807a03b3d8aa79beefdb31c98740cebdffdfeebf31190c9f"
	defaultGitImage      = "ghcr.io/bex-co/bex-cnb-run:alpine-git-v2.52.0-4a0e72d49596@sha256:4a0e72d49596a1f5d3701aeedafdadc5c0da4062be4657c7bdc4017387f591cc"
	// The digest is the OCI IMAGE INDEX quay.io actually stores for v1.22.2.
	// The previous pin (sha256:c7d3c512…) 404s by digest: quay converts an index
	// to a Docker manifest list on the fly when a client asks for that media
	// type, and reports the converted digest in Docker-Content-Digest — but it
	// stores only the index, so the converted digest is not addressable. Pinning
	// it left the push stage naming an image quay would not serve
	// (w7/m85 t007 — caught by scripts/image-pin-validate.sh --verify-digests,
	// which asks the registry whether each digest exists rather than trusting it
	// to look right).
	defaultPushImage = "quay.io/skopeo/stable:v1.22.2@sha256:2b7d76dde38c5924e1945348840c58786fc192201f2fd545832e58b53d26f7b8"
)

// defaultSignImage is the cosign image the signing container runs when tenant
// image signing is enabled (w6/006). Pinned; bump deliberately.
const defaultSignImage = "gcr.io/projectsigstore/cosign:v2.4.1@sha256:b03690aa52bfe94054187142fba24dc54137650682810633901767d8a3e15b31"

// Reserved build-phase exit codes (docs/ADR060 D2). A failing phase exits with
// one of these so the Job's podFailurePolicy can act on the failure CLASS, and
// so the controller can attribute it. WHICH phase failed is already carried by
// the container name in the pod status, so a class plus that name is a complete
// classification without a per-phase code space to keep in sync.
//
// The band must stay below 126 (the shell's "not executable"/"not found") and
// below 128, so a classified failure can never be confused with a 128+N signal
// exit — 137 OOM and 143 SIGTERM in particular.
const (
	// ExitTenantError is a deterministic failure in tenant input; retrying
	// cannot change the outcome, so podFailurePolicy fails the Job at once.
	ExitTenantError = 90
	// ExitTransient is a failure a retry might fix (network, registry 5xx, DNS).
	ExitTransient = 91
	// ExitWaited is the platform's failure of an attempt that waited out a
	// registry's rate limit (registrywait.go): the wait ended without an answer,
	// or a later phase failed with what is otherwise ExitTransient. podFailurePolicy
	// fails the Job at once, as the next attempt could wait as long again.
	ExitWaited = 93
)

// exitKilled is a phase's exit when the kernel killed it with SIGKILL
// (128 + 9): the OOM kill of a container over its memory limit, or the
// kubelet's kill at the end of a stop's grace period.
const exitKilled = 137

// transientLogPattern recognizes failures worth retrying, by matching the
// error text the phase actually printed. Everything unmatched is treated as a
// TENANT error, and that default is deliberate: ADR060 D2's rule is "never
// auto-retry a deterministic user failure; always absorb infrastructure
// disruption", and the two misclassifications are not symmetric. Calling a
// transient failure "tenant" costs one free retry; calling a tenant failure
// "transient" burns two doomed attempts holding a 7 GiB node-exclusive slot.
//
// Infrastructure disruption proper (eviction, preemption, drain) never reaches
// this classifier at all: it surfaces as the DisruptionTarget pod condition,
// which podFailurePolicy ignores before any exit code is considered.
//
// Lines BuildKit prefixes with a step marker ("#12 0.42 …") are excluded before
// matching, because those carry the tenant's own RUN output. Without that, a
// Dockerfile containing `RUN echo "connection refused"` would classify its own
// deterministic failure as transient — earning a free retry, and, once the
// budget is exhausted, landing in infra_failed where it would move the platform
// SLO and feed the correlated-failure page.
const transientLogPattern = `dial tcp|connection refused|connection reset|network is unreachable|` +
	`no route to host|i/o timeout|TLS handshake timeout|context deadline exceeded|` +
	`temporary failure in name resolution|could not resolve host|server misbehaving|` +
	`unexpected status: 5[0-9][0-9]|response status code 5[0-9][0-9]|` +
	`50[0234] (internal server error|bad gateway|service unavailable|gateway time-?out)|` +
	`failed to do request|unexpected eof|early eof|rpc failed|the remote end hung up|` +
	`failed to connect to|operation timed out|unable to access`

// classifyPrelude is prepended to every classifying phase script. It runs the
// phase, streams its output live (so build logs keep reaching the log shipper
// unbuffered — w7/m28), captures a copy for classification, and exits with the
// reserved code for the class.
//
// SECURITY: bex_run passes the phase's arguments through "$@" as discrete
// positional parameters and never interpolates them into the script text, so
// tenant-controlled values (context dir, Dockerfile path, image ref) cannot
// become shell syntax.
//
// The exit code is written inside the brace group rather than read from the
// pipeline, because $? after a pipeline is tee's status and `set -o pipefail`
// is not portable across the busybox shells these images ship. The `set +e`
// around the pipeline is load-bearing: the phases run under `sh -eu`, and
// without it the brace group aborts the instant the command fails, so `echo $?`
// never runs and the exit code is lost.
//
// A phase may redefine bex_display, which turns the stream into what its log
// shows (nativeLogDisplay), and set bex_message so a failure's raw tail still
// reaches the termination message when the log is no longer the raw stream.
//
// The pipeline runs in the background and the phase waits on it, so a stop's
// SIGTERM ends the phase at once (phaseStopTrap): a shell takes its trap during
// `wait`, where a foreground pipeline would hold it until the tenant's build
// or the fetch ended. bex_display is the pipeline's last process, and it reads
// to the end of a stream every other part writes into, so the exit code file
// and the captured tail are written by the time it exits.
//
// The class replaces the command's own exit, which a failed build still
// reports as Render's failure.nonZeroExit (w6/412): the termination message
// opens with it (phaseExitMarker), inside the phase's share of the message,
// ahead of the output's tail.
var classifyPrelude = fmt.Sprintf(`bex_rc_file=/tmp/bex-rc; bex_log=/tmp/bex-phase.log; bex_message=/dev/termination-log
bex_display() { cat; }
bex_run() {
  rm -f "$bex_rc_file" "$bex_log"
  set +e
  { { "$@" 2>&1; echo $? > "$bex_rc_file"; } | tee /dev/stderr | tail -c %d > "$bex_log"; } 2>&1 | bex_display >&2 &
  wait $!
  bex_rc="$(cat "$bex_rc_file" 2>/dev/null || echo missing)"
  set -e
  [ "$bex_rc" = 0 ] && return 0
  [ -z "$bex_message" ] || {
    bex_bytes=${BEX_MESSAGE_BYTES:-%d}
    case $bex_rc in
      '' | *[!0-9]*) ;;
      *) bex_head="%s$bex_rc"; printf '%%s\n' "$bex_head"; bex_bytes=$((bex_bytes - ${#bex_head} - 1)) ;;
    esac
    tail -c "$bex_bytes" "$bex_log"
  } 2>/dev/null > "$bex_message" || :
  if [ "$bex_rc" = missing ]; then
    echo "bex: phase exit status unavailable; treating as retryable" >&2
  elif ! grep -v '^#[0-9][0-9]* ' "$bex_log" 2>/dev/null | grep -qiE %s; then
    exit %d
  fi
  [ ! -e %s ] || exit %d
  exit %d
}
`, classifyBufferBytes, terminationMessageBytes, phaseExitMarker, shellSingleQuote(transientLogPattern), ExitTenantError, RegistryWaitFile, ExitWaited, ExitTransient)

// phaseExitMarker opens the termination message of a phase whose command's
// exit bex replaced with a class (classifyPrelude, bex_fail): `bex-exit <n>`
// on a line of its own, n the command's exit (w6/412). phaseExit reads it
// off, and every reader of a failure's message reads what follows it.
const phaseExitMarker = "bex-exit "

// phaseExit splits a failed phase's termination message into the command's
// exit its first line reports (phaseExitMarker) and the phase's own words
// after it. A message that does not open with the marker and a non-zero exit
// is returned whole.
func phaseExit(message string) (*int32, string) {
	line, rest, _ := strings.Cut(message, "\n")
	digits, ok := strings.CutPrefix(line, phaseExitMarker)
	if !ok {
		return nil, message
	}
	n, err := strconv.ParseInt(digits, 10, 32)
	if err != nil || n <= 0 {
		return nil, message
	}
	return new(int32(n)), rest
}

// terminationMessageBytes is the most of a termination message file the
// kubelet reads into the container status.
const terminationMessageBytes = 4096

// podTerminationMessageBytes is the kubelet's budget for all of a pod's
// termination messages: it divides it evenly among every container in the
// spec, init containers included, and keeps the head of each message
// (status_manager.go normalizeStatus). A phase writes the tail of its output,
// whose end holds the verdict, so it must not write more than its share or
// the verdict is cut off (w8/295).
const podTerminationMessageBytes = 12 * 1024

// nativeStepLogEnv lifts buildkitd's per-step log limits for a native build
// (static sites included), so the build command's whole output reaches the
// build log as it printed it: Render caps no build log (w8/340). BuildKit's
// defaults keep the first 2 MiB of a step and at most 200 KiB for each second
// since it started, and drop the rest after "[output clipped, log limit …]";
// -1 disables each (util/progress/logs/logs.go at v0.30.0). buildkitd keeps a
// solve's progress in memory until it ends, so a step's output counts against
// the build's memory limit. Loki's per-stream limit answers a faster stream
// with 429, which the shipper retries (ADR010 § Per-instance line cap).
// Dockerfile builds keep BuildKit's defaults: Render builds Dockerfiles with
// BuildKit (render.com/docs/docker), and whether it lifts them is unobserved.
var nativeStepLogEnv = []corev1.EnvVar{
	{Name: "BUILDKIT_STEP_LOG_MAX_SIZE", Value: "-1"},
	{Name: "BUILDKIT_STEP_LOG_MAX_SPEED", Value: "-1"},
}

// monotonicNowCommand prints monotonic seconds from /proc/uptime (centisecond
// precision on Linux, shared across every container in the pod), falling back
// to whole epoch seconds when /proc/uptime is absent. Uses no single quotes so
// it embeds directly in both sh scripts and single-quoted awk system() calls.
const monotonicNowCommand = `if [ -r /proc/uptime ] && read -r bex_up _ < /proc/uptime; then echo "$bex_up"; else date +%s; fi`

// nativeLogDisplay is what a native build's tenant log shows of BuildKit's
// plain transcript (w4/m324): Render's narration and the build command's own
// output, as the command printed it. BuildKit's bookkeeping for the Dockerfile
// bex generates (the toolchain and tool layers, the env loader, the secret
// mount, `#N`, elapsed seconds and digests) stays out. A step around the
// command that fails is named with BuildKit's error. A command that exits
// non-zero is not: its output ends the log, as Render's goes from the
// command's last line to `==> Build failed 😞`, which bex-api writes, and the
// failure reason names the exit (nativeCommandFailure, w41/036). What
// buildctl prints before BuildKit's first step (a daemon that never
// started) passes through. A command step BuildKit served from its layer
// cache ran nothing, and says so after the narration (w4/582). A static
// site's step installs its dependencies before the command
// (nativeStaticInstall), and Render announces the command after the install's
// output, so there the narration waits for the install's last line,
// nativeStaticInstallDone, which the log never shows (w8-routine/468); a step
// that ends or fails first prints it then. An install that ends the build
// prints nativeStaticInstallFailed instead, and the log ends with the
// manager's output, as Render's does, never naming the command, which did
// not run (w41/m13, w41/027). Since the log is no
// longer the transcript, bex_run writes the transcript's tail to the
// termination message, which the failure reason and the platform-fetch
// classification read (failureDetail). The command reaches the filter through
// BEX_BUILD_COMMAND, never the script text.
//
// An empty build command runs nothing, and the log reads Render's `==> Empty
// build command; skipping build` where `==> Running build command '…'...`
// would be (w6/m782). Render prints it after any dependency install, which
// runs inside the step, so the filter prints it as the step ends (done or
// cached, which replays nothing) or ahead of a static site's publish check
// line, never as the step starts. With no command, a failure of the step is
// bex's preparation around it, and says so.
//
// Once the command's step is done or cached, the rest of the image is the
// upload, as Render's log has it (w33/m570): `==> Uploading build...` follows
// the command's last line, and the image's remaining steps, its export and
// compression, then its push run under it. The layer cache's export and the
// $XDG_CACHE_HOME archive come after the push (w22/m1174, solves.go). The line is printed only once its moment is in
// uploadStartedFile, from which the push phase counts `Uploaded in` instead of
// printing the line again; the layers' compression seconds go to
// uploadCompressionFile as soon as BuildKit reports them, ahead of the push. A
// phase that fails after it shows nothing of BuildKit's error and ends with
// `==> Uploading build failed`; the reason still quotes the error from the
// termination message.
//
// On a build whose cache restore left the wrapper its totals, the resolve
// phase keeps its version lines back (NativeNarrationFile), and the filter
// prints them where the wrapper says, right after the cache's own line, as
// Render's log has them (w8/429). A static site's build that installs its
// dependencies keeps them back longer (NativeInstallNarrationFile): Render
// prints the Node.js version lines after `==> Installing dependencies with
// npm...` (or Yarn's or pnpm's) and before the install's output, so the
// filter prints them right after that line (w41/029). A step that opens with
// any other line, or ends or fails first, has them printed before that, and a
// phase that never reaches the step at its end, so the log always names the
// versions. A static site's Python lines, with its Poetry's and uv's, wait
// longer (nativePipNarrationFile): Render's static image sets a runtime up
// when it is first run, so they follow the pip install's opening line, after
// any JavaScript or Gemfile install's output (w41/039). An install step that
// ends without that line has them follow the build command's line, where the
// command first runs Python (w41/m16; Render community topic 24069, 2024). A
// failure has them printed with the rest, unless an install ended the build
// first, which on Render never runs Python.
//
// The filter also keeps what the export cost, for the operator and never for
// the log (w33/m571): the seconds of the image's export and of its layers'
// compression within it, and those the wrapper reports on lines of its own
// (exportLine) for the layer cache's export and the $XDG_CACHE_HOME archive's
// solve. It leaves them in exportSecondsFile, which nativeExportReport turns
// into the termination message of a phase that succeeds.
//
// It keeps the same way, for the operator alone, what the stretch before the
// build command's step cost (w8-routine/m984): the phase's seconds to that
// step, those since the version lines (printed here after the cache's line,
// or by the resolve phase before this phase began), and, from the image's
// solve, the layers' downloads, their unpacking and the steps' own seconds
// besides. It leaves them in prepareSecondsFile. The parts are
// PrepareParts; the log shows none of them.
var nativeLogDisplay = `bex_message=/dev/termination-log
bex_display() {
  awk -v stamp=` + uploadStartedFile + ` -v comp_file=` + uploadCompressionFile + ` -v rc_file="$bex_rc_file" -v parts_file=` + exportSecondsFile + ` -v prep_file=` + prepareSecondsFile + ` '
    function seconds(s) {
      sub(/s$/, "", s)
      if (s == "") {
        return "0"
      }
      return (s ~ /^[0-9]+(\.[0-9]+)?$/) ? s : ""
    }
    function now(  c, v) {
      c = "` + strings.ReplaceAll(monotonicNowCommand, `"`, `\"`) + `"
      v = ""
      c | getline v
      close(c)
      return (v ~ /^[0-9]+(\.[0-9]+)?$/) ? v : ""
    }
    # The stretch before the command, once its step starts (w8-routine/m984).
    function prepared(  t, k, own) {
      t = now()
      if (t == "" || t0 == "" || waited) {
        return
      }
      for (k in vstep) {
        own = vdone[k] - vpull[k] - vunpack[k]
        if (own > 0) {
          steps += own
        }
      }
      prep["` + PrepareTotal + `"] = t - t0
      prep["` + PrepareSilent + `"] = t - (said != "" ? said : t0)
      prep["` + PreparePull + `"] = pull + 0
      prep["` + PrepareUnpack + `"] = unpack + 0
      prep["` + PrepareSteps + `"] = steps + 0
    }
    BEGIN {
      t0 = now()
      held = ENVIRON["` + nativeStaticInstallEnv + `"] != ""
      pipheld = held
    }
    # The version lines the resolve phase left in file.
    function narrate(file,  line) {
      while ((getline line < file) > 0) {
        print line
      }
      close(file)
    }
    # The version lines a static site keeps for its install (w41/029).
    function versions() {
      if (held) {
        held = 0
        narrate("` + NativeInstallNarrationFile + `")
      }
    }
    # Those and the Python lines a static site keeps for its pip install
    # (w41/039), which an install that ended the build never reached.
    function pip_versions() {
      versions()
      if (pipheld && !installfailed) {
        pipheld = 0
        narrate("` + nativePipNarrationFile + `")
      }
    }
    function announce() {
      if (ENVIRON["BEX_BUILD_COMMAND"] != "" && !announced) {
        announced = 1
        printf "` + awkString(renderlog.BuildShell, "Running build command %c%s%c...") + `\n", 39, ENVIRON["BEX_BUILD_COMMAND"], 39
      }
    }
    function skipped_build() {
      if (ENVIRON["BEX_BUILD_COMMAND"] == "" && !skipped) {
        skipped = 1
        print "` + awkString(renderlog.BuildShell, renderlog.EmptyBuildCommand) + `"
      }
    }
    /^#[0-9]+ / {
      started = 1
      n = substr($1, 2)
      if ($2 == "exporting" && $0 == "#" n " ` + buildkitImageExport + `") {
        part[n] = "` + ExportImage + `"
      } else if (n in part) {
        p = part[n]
        t = ""
        if ($2 == "DONE") {
          t = seconds($3)
        } else if (p == "` + ExportImage + `" && $2 == "exporting" && $3 == "layers" && $NF == "done") {
          p = "` + ExportLayers + `"
          t = seconds(NF == 5 ? $4 : "")
        }
        if (t != "") {
          secs[p] = t
          if (p == "` + ExportLayers + `" && uploading) {
            print t > comp_file
            close(comp_file)
          }
        }
      }
      command = step == "" && index($0, "] ` + nativeEnvRunMount + `") > 0
      if (step == "" && !command) {
        if ($2 == "extracting" && NF == 5 && $5 == "done") {
          t = seconds($4)
          if (t != "") {
            vunpack[n] += t
            unpack += t
          }
        } else if ($2 ~ /^sha256:/ && NF == 7 && $4 == "/" && $7 == "done") {
          t = seconds($6)
          if (t != "") {
            vpull[n] += t
            pull += t
          }
        } else if ($2 == "DONE" && n in vstep) {
          t = seconds($3)
          if (t != "") {
            vdone[n] = t
          }
        } else if ($2 ~ /^\[/ && $2 != "[internal]" && !(n in vseen)) {
          vseen[n] = 1
          if ($0 !~ /^#[0-9]+ \[[^]]*\] FROM /) {
            vstep[n] = 1
          }
        }
      }
      if (command) {
        prepared()
        step = n
        installing = ENVIRON["` + nativeStaticInstallEnv + `"] != ""
        if (!installing) {
          announce()
          fflush()
        }
        next
      }
      if (n == step && ($2 == "DONE" || $2 == "CACHED")) {
        pip_versions()
        announce()
        if ($2 == "CACHED" && ENVIRON["BEX_BUILD_COMMAND"] != "") {
          print "==> Reusing the cached result: nothing the build command reads has changed since an earlier build"
        }
        skipped_build()
        if (!uploading && system("{ { ` + strings.ReplaceAll(monotonicNowCommand, `"`, `\"`) + `; } > " stamp "; } 2>/dev/null") == 0) {
          uploading = 1
          print "` + awkString(renderlog.BuildRuntime, "Uploading build...") + `"
        }
        fflush()
        next
      }
      if (uploading) {
        next
      }
      if ($2 != "ERROR:") {
        if (n == step && $2 ~ /^[0-9]+\.[0-9]+$/) {
          line = $0
          sub(/^#[0-9]+ [0-9]+\.[0-9]+ ?/, "", line)
          if (installing && line == "` + nativeStaticInstallDone + `") {
            installing = 0
            versions()
            announce()
            pip_versions()
            fflush()
            next
          }
          if (installing && line == "` + nativeStaticInstallFailed + `") {
            installfailed = 1
            next
          }
          if (held && line ~ /^` + nativeStaticInstallOpening + `with (npm|Yarn|pnpm)\.\.\.$/) {
            print line
            versions()
            fflush()
            next
          }
          if (pipheld && line == "` + nativeStaticInstallOpening + nativeStaticPipInstall + `...") {
            versions()
            print line
            pip_versions()
            fflush()
            next
          }
          versions()
          if (index(line, "==> ` + nativePublishMissing + `") == 1) {
            nopublish = 1
            skipped_build()
          }
          print line
          fflush()
        }
        next
      }
      pip_versions()
      line = $0
      sub(/^#[0-9]+ ERROR: /, "", line)
      code = ""
      if (match(line, /exit code: [0-9]+/)) {
        code = substr(line, RSTART + 11, RLENGTH - 11)
      }
      if (n == step && installfailed) {
        # The install ended the build before its command ran (w41/m13), and
        # its output ends the log, as on Render (w41/027).
        failed = 1
        next
      }
      if (n == step) {
        announce()
      }
      if (n == step && nopublish && code == "` + nativePublishCheckExit + `") {
        # The publish check already said why (w8/291).
      } else if (n != step || ENVIRON["BEX_BUILD_COMMAND"] == "") {
        print "==> Preparing the build failed: " line
      } else if (code == "") {
        # A command that exits with a code adds nothing: its output ends
        # the log, as on Render, whose log goes on to "Build failed" with
        # no exit code; the failure reason names the exit (w41/036).
        print "error: " line
      }
      failed = n == step
      fflush()
      next
    }
    /^` + exportLine + ` (` + ExportCache + `|` + ExportXDG + `|` + ExportXDGPack + `|` + ExportXDGCompress + `|` + ExportXDGCopy + `|` + ExportXDGExport + `) [0-9]+(\.[0-9]+)?$/ {
      secs[$2] = $3
      next
    }
    /^` + nativeNarrationLine + `$/ {
      narrate("` + NativeNarrationFile + `")
      fflush()
      said = now()
      next
    }
    # The solve starts over after a wait (waitingSolve), its steps numbered
    # afresh. What came before the command then says nothing of the toolchain.
    /^` + registryWaitLinePrefix + `/ {
      print
      fflush()
      waited = 1
      next
    }
    /^(error|ERROR): / {
      if (!failed && !uploading) {
        pip_versions()
        print "==> " $0
        fflush()
      }
      next
    }
    !started && NF {
      print
      fflush()
    }
    END {
      pip_versions()
      if (uploading && ((getline rc < rc_file) <= 0 || rc != "0")) {
        print "==> Uploading build failed"
      }
      k = split("` + ExportImage + ` ` + ExportLayers + ` ` + ExportCache + ` ` + ExportXDG + ` ` + ExportXDGPack + ` ` + ExportXDGCompress + ` ` + ExportXDGCopy + ` ` + ExportXDGExport + `", order, " ")
      for (i = 1; i <= k; i++) {
        if (order[i] in secs) {
          printf "export %s %s\n", order[i], secs[order[i]] > parts_file
        }
      }
      k = split("` + strings.Join(PrepareParts, " ") + `", order, " ")
      for (i = 1; i <= k; i++) {
        if (order[i] in prep) {
          printf "prepare %s %.2f\n", order[i], prep[order[i]] > prep_file
        }
      }
    }
  '
}
`

// buildCommandEnv carries the build command to nativeLogDisplay, and to a
// static site's resolve phase (NativeBuildCommandEnv). A blank one runs
// nothing, so it reads as an empty one (w6/m782).
func buildCommandEnv(command string) corev1.EnvVar {
	if strings.TrimSpace(command) == "" {
		command = ""
	}
	return corev1.EnvVar{Name: NativeBuildCommandEnv, Value: execution.KubernetesLiteral(command)}
}

// nativeBuildkitEnv is a native build's buildkit phase environment: the
// command nativeLogDisplay names, whether the command's step installs a static
// site's dependencies first (nativeStaticInstall), and BuildKit's step log
// limits lifted.
func nativeBuildkitEnv(o Options) []corev1.EnvVar {
	env := []corev1.EnvVar{buildCommandEnv(o.BuildCommand)}
	if nativeStaticInstalls(o) {
		env = append(env, corev1.EnvVar{Name: nativeStaticInstallEnv, Value: "1"})
	}
	return append(env, nativeStepLogEnv...)
}

// nativeExportReport leaves a native build's export seconds as the
// termination message of its buildkit phase once the phase has succeeded
// (signals.go exportSignals reads it): each part nativeLogDisplay kept, then
// the whole time from `==> Uploading build...` to the phase's end, the solves
// after the image's included. What came before the command follows them,
// with the snapshotter the wrapper read off the daemon (prepareSignals,
// w8-routine/m984). A failed phase never reaches it, and its
// message stays the transcript's tail. It never fails the build.
const nativeExportReport = `
bex_at=$(cat ` + uploadStartedFile + ` 2>/dev/null) || bex_at=
bex_now=$(` + monotonicNowCommand + `)
{
  cat ` + exportSecondsFile + ` 2>/dev/null || :
  LC_ALL=C awk -v at="$bex_at" -v now="$bex_now" 'BEGIN {
    if (at ~ /^[0-9]+(\.[0-9]+)?$/ && now ~ /^[0-9]+(\.[0-9]+)?$/) {
      d = now - at; if (d < 0) d = 0
      printf "export ` + ExportTotal + ` %d\n", int(d)
    }
  }'
  cat ` + prepareSecondsFile + ` ` + snapshotterFile + ` ` + nativeReadyFile + ` 2>/dev/null || :
} > "$bex_message" 2>/dev/null || :
`

// BuildKit's names for a build's two exports, as its plain progress heads
// their steps (v0.30.0: exporter/oci/export.go, which names the image's after
// imageOutput's type, and cache/remotecache/local/local.go).
const (
	buildkitImageExport = "exporting to docker image format"
	buildkitCacheExport = "exporting cache to client directory"
)

// dockerfileLogDisplay is what a Dockerfile build's log shows of BuildKit's
// plain transcript: every line as it comes, but for the image's export step's
// `sending tarball` and `sending tarball <s> done` (w22/127). BuildKit prints
// them while it streams imageOutput's archive to buildctl; none of Render's
// four Dockerfile captures shows them, and the step reads `exporting config
// sha256:… done`, then its `DONE` with BuildKit's own seconds, as Render's
// does. Every other line still reaches the shipper as BuildKit prints it
// (w7/m28): the awk flushes each one, as the BuildKit image's busybox awk
// does unasked. bex_run still keeps the whole transcript for the
// classification and the termination message. A native build's log is
// nativeLogDisplay's.
var dockerfileLogDisplay = `bex_display() {
  awk '
    /^#[0-9]+ / {
      if ($0 == $1 " ` + buildkitImageExport + `") {
        image[$1] = 1
      } else if (($1 in image) && substr($0, length($1) + 2) ~ /^sending tarball( [0-9]+\.[0-9]s)?( done)?$/) {
        next
      }
    }
    { print; fflush() }
  '
}
`

// exportSecondsFile is where nativeLogDisplay leaves the export's parts for
// nativeExportReport.
const exportSecondsFile = "/tmp/bex-export"

// prepareSecondsFile is where nativeLogDisplay leaves what came before the
// command for nativeExportReport (w8-routine/m984).
const prepareSecondsFile = "/tmp/bex-prepare"

// skopeoQuiet defines bex_skopeo, skopeo as every build phase runs it. A
// build pod's output is the tenant's build log, and skopeo's own stderr
// records name the cluster-internal registry host, its address and blob
// digests (w8/286; the rule w4/m236 set for deploy rows and events). Its
// stdout passes through untouched; each retry record becomes one product line
// on stderr, and every other record stays out. The status is skopeo's.
const skopeoQuiet = `bex_skopeo() {
  exec 3>&1
  { skopeo "$@" 2>&1 >&3 3>&-; echo "bex-skopeo-exit=$?"; } | awk '
    /^bex-skopeo-exit=/ { code = substr($0, 17) + 0; next }
    /level=warning/ && /retrying in/ {
      attempt = $0
      sub(/.*\(/, "", attempt)
      sub(/\).*/, "", attempt)
      split(attempt, n, "/")
      printf "==> The transfer to the build registry failed; retrying (%s of %s)\n", n[1], n[2] > "/dev/stderr"
      fflush("/dev/stderr")
    }
    END { exit code }'
  bex_status=$?
  exec 3>&-
  return $bex_status
}
`

// nativePushNarration is a native build's push phase: Render's upload lines
// around the push, then its verdict, which a push that fails never reaches
// (w4/582). It starts once the image is whole (awaitImage). skopeo's
// per-blob transcript stays out, as BuildKit's does, and a failed upload says
// so in product words (bex_skopeo). With image signing on, cosign runs after
// it (it has no shell to print from), so a signing failure follows the
// verdict. The buildkit phase has already said `==> Uploading build...` when
// it left its moment in uploadStartedFile and its layer compression seconds
// in uploadCompressionFile; `Uploaded in` then reports the non-compression
// stretch to the push's end and `Compression took` the layer compression in
// tenths of a second, as Render's captures show (w33/m570, w32/097), falling
// back to `Uploaded in N.Ns` alone when compression was not measured. The
// layer cache's export runs after the push and counts in neither (w22/m1174),
// unless BuildKit runs whole before the push (buildkitBesidePush).
// Render's upload lines and verdict are in its runtime forms (w32/m576); bex's
// own failure line is plain. A push keeps its own exit, which the Job retries,
// but after a build that waited for a registry (ExitWaited).
var nativePushNarration = skopeoQuiet + awaitImage(reportRegistryWait) + `bex_now() { ` + monotonicNowCommand + `; }
bex_started=$(cat ` + uploadStartedFile + ` 2>/dev/null)
bex_stamped=
if LC_ALL=C awk -v s="$bex_started" 'BEGIN { exit !(s ~ /^[0-9]+(\.[0-9]+)?$/) }'; then
  bex_stamped=1
else
  ` + shellLine(renderlog.BuildRuntime, "Uploading build...") + `
  bex_started=$(bex_now)
fi
bex_skopeo "$@" >/dev/null || {
  bex_failed=$?; echo '==> Uploading build failed'
  [ ! -e ` + RegistryWaitFile + ` ] || bex_failed=` + strconv.Itoa(ExitWaited) + `
  exit $bex_failed
}
bex_comp=
[ -z "$bex_stamped" ] || bex_comp=$(cat ` + uploadCompressionFile + ` 2>/dev/null)
bex_summary=$(LC_ALL=C awk -v start="$bex_started" -v end="$(bex_now)" -v comp="$bex_comp" 'BEGIN {
  total = end - start
  if (total < 0) total = 0
  if (comp ~ /^[0-9]+(\.[0-9]+)?$/) {
    c = comp + 0
    u = total - c
    if (u < 0) u = 0
    printf "Uploaded in %.1fs. Compression took %.1fs\n", u, c
  } else {
    printf "Uploaded in %.1fs\n", total
  }
}')
` + reportRegistryWait + reportWaited + shellLine(renderlog.BuildRuntime, "$bex_summary") + `
` + shellLine(renderlog.BuildRuntimeSuccess, "Build successful \U0001F389")

// dockerfilePush is a Dockerfile build's push phase in Render's two lines
// (w8-routine/453): `Pushing image to registry...` before the copy and
// `Upload succeeded` once it is done, plain with no `==>`, as Render's public
// Docker build logs show them right after BuildKit's last step. It starts
// once BuildKit's solve has ended (awaitImage), the layer cache's export
// included, so they follow the cache's export step as on Render (w22/117).
// skopeo's per-blob transcript stays out, as a native push's does, and a
// failed upload says so in product words (bex_skopeo) instead of claiming
// success.
var dockerfilePush = skopeoQuiet + awaitImage("") + `echo 'Pushing image to registry...'
bex_skopeo "$@" >/dev/null || { bex_failed=$?; echo '==> Uploading build failed' >&2; exit $bex_failed; }
` + reportWaited + `echo 'Upload succeeded'`

// classifyBufferBytes bounds the copy of phase output kept for classification.
// The full stream still reaches the container log; only this tail is retained.
//
// Two reasons it must be bounded. The file lives on the container's writable
// layer, which shares the phase's ephemeral-storage limit — and exceeding that
// limit gets the pod evicted with DisruptionTarget set, which buildPodFailurePolicy
// IGNORES, so an unbounded log turns a deterministic disk-filling build into a
// retry loop that stops only at activeDeadlineSeconds. Second, the classifying
// grep is proportional to what it scans, and busybox grep on a multi-hundred-MB
// log would spend minutes of the build's own deadline.
const classifyBufferBytes = 256 * 1024

// shellSingleQuote renders s as a single-quoted shell word, so the pattern
// stays correct if it ever grows a quote.
func shellSingleQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'"'"'`) + "'"
}

// BuildTimeout bounds a single build Job's wall-clock before Build gives up
// waiting (the Job's own activeDeadlineSeconds matches, so a stuck build is
// reaped rather than lingering). It is deploybudgets.BuildBudget — Render's
// build-command timeout (render.com/docs/deploys); the earlier 30 minutes
// failed builds Render completes (beancount-cms-v2, 2026-10-24).
//
// Exported because it is also the floor for the registry's GC delay: a blob
// from an in-flight push must not be collectable while its build can still be
// running (docs/ADR060 D4).
const BuildTimeout = deploybudgets.BuildBudget

// Build execution resources match Render's Starter pipeline tier (2 CPU, 8 GB
// RAM) while remaining schedulable on the baseline 8 GB tenant nodes. The 7 GiB
// memory request leaves allocatable headroom for kubelet and DaemonSets but still
// makes a builder effectively node-exclusive, so Cluster Autoscaler adds a node
// instead of co-locating a memory-hungry build with serving workloads. Use the
// decimal 8G limit because the advertised tier is 8 GB, not 8 GiB.
const (
	buildCPURequest    = "2"
	buildMemoryRequest = "7Gi"
	buildCPULimit      = "2"
	buildMemoryLimit   = "8G"

	// sourceMemoryLimit bounds the steps that write a checkout or its archive.
	// What they use is page cache. Under the 256Mi they had, a checkout as
	// large as bex's was dropped from it as it was written, and the next step
	// waited 7 seconds to read 39,000 small files back from the disk
	// (w33/m984). It is a limit below BuildKit's, so no pod asks for more.
	sourceMemoryLimit = "2Gi"

	// buildNodeLabel is on the nodes of the build pools, which hold the ready
	// copy (native-ready selects it), and buildLargeNodeLabel on those of them
	// with memory for a build at its limit. scripts/clusterapi-validate.sh
	// holds the pools to both.
	buildNodeLabel      = "node.cluster.x-k8s.io/build"
	buildLargeNodeLabel = "node.cluster.x-k8s.io/build-large"

	// Ephemeral-storage bounds (codex-security #3): tenant-controlled build output
	// fills disk-backed emptyDirs that had no SizeLimit, and the containers carried
	// only CPU/memory limits — a malicious repo/Dockerfile/image could fill the
	// node and evict co-tenant workloads. Render cancels builds above 16 GB of disk
	// use, so use the exact decimal limit for the build workspace and every phase
	// that mounts it. In particular, kubelet charges the read-only OCI archive to
	// Skopeo while it pushes; its old light-container limit evicted valid images
	// larger than 2 GiB. Signing does not mount the archive and stays lightweight.
	buildEphemeralRequest = "10Gi"
	buildEphemeralLimit   = "16G"
	pushEphemeralRequest  = "1Gi"
	pushEphemeralLimit    = "16G"
	lightEphemeralRequest = "1Gi"
	lightEphemeralLimit   = "2Gi"

	// The cache phases get their OWN, smaller bound rather than the push
	// phase's. A pod's ephemeral-storage limit is the SUM of its regular
	// containers' limits, so giving cache-save the push phase's 16G would have
	// silently doubled the disk a tenant build can consume before eviction —
	// quietly undoing the 16G ceiling the block above was written to enforce.
	// 8G keeps the pod ceiling at 24G, and a layer cache that cannot fit in 8G
	// is one whose export is not paying for itself anyway.
	cacheEphemeralRequest = "1Gi"
	cacheEphemeralLimit   = "8G"

	// emptyDirSizeLimit bounds each tenant-controlled disk-backed volume.
	emptyDirSizeLimit = "16G"
	// cacheEmptyDirSizeLimit bounds the two cache layouts, matching the phase
	// limit above so a runaway export is stopped by the volume rather than by a
	// node-level eviction (which podFailurePolicy IGNORES, turning a disk-filling
	// build into a retry loop — see classifyBufferBytes for the same hazard).
	cacheEmptyDirSizeLimit = "8G"
)

// mustSizeLimit parses s into a *resource.Quantity for an emptyDir SizeLimit
// (Kubernetes wants a pointer; resource.MustParse returns a value).
func mustSizeLimit(s string) *resource.Quantity {
	q := resource.MustParse(s)
	return &q
}

const (
	dockerConfigMount = "/docker-config"
	sourceMount       = "/source"
	outputMount       = "/output"
	// revisionFile is where the clone step leaves the fetched commit.
	revisionFile = outputMount + "/commit"
	// uploadStartedFile is when a native build's buildkit phase printed
	// `==> Uploading build...`, in monotonic seconds from /proc/uptime (or
	// epoch seconds when /proc/uptime is absent), for the push phase that
	// counts `Uploaded in` from it (w33/m570, w32/097).
	uploadStartedFile = outputMount + "/bex-upload-started"
	// uploadCompressionFile is the image's layer compression seconds from
	// BuildKit's `exporting layers` step, left alongside uploadStartedFile for
	// the push phase's `Compression took` clause (w32/097).
	uploadCompressionFile = outputMount + "/bex-upload-compression"
	// imageOutput is BuildKit's export of the image: an OCI archive whose
	// new layers are zstd (w33/m571, docs/ADR060 D3 amendment). BuildKit's
	// gzip is Go's single-threaded compress/gzip, which took 98 of the 211
	// seconds a 1.4 GB Node image spent after its build command; its zstd
	// runs on every CPU the phase has, writes the blobs the layer cache's
	// zstd export then reuses, and unpacks faster on the node. Base layers
	// keep the gzip they were pulled with: without force-compression BuildKit
	// compresses only the layers it makes.
	//
	// The exporter is BuildKit's docker variant, which names its step
	// `exporting to docker image format` as Render's Dockerfile build logs
	// read (w22/122); the oci variant reads `oci`. Its archive is the oci
	// variant's OCI layout with Docker's manifest.json added (containerd's
	// archive exporter), so the push still reads it as oci-archive:.
	// oci-mediatypes=true keeps the manifest, config and layers the oci
	// variant wrote, byte for byte: without it the docker variant writes a
	// Docker schema2 manifest whose zstd layers carry a non-standard media
	// type.
	imageOutput = "type=docker,dest=" + outputMount + "/image.tar,compression=zstd,oci-mediatypes=true"
	// revisionLabel mirrors registry.RevisionLabel; build does not import
	// registry.
	revisionLabel = "org.opencontainers.image.revision"
	// revisionStamp prefixes every BuildKit invocation.
	revisionStamp = `if [ -s ` + revisionFile + ` ]; then
  bex_commit="$(cat ` + revisionFile + `)"
  set -- "$@" --opt "label:` + revisionLabel + `=$bex_commit" --opt "build-arg:RENDER_GIT_COMMIT=$bex_commit"
fi
`
	// nativeBaseAnnotationsStamp appends the resolved native base OCI manifest
	// annotations from NativeBaseAnnotationsFile onto BuildKit's --output flag
	// at runtime so each built manifest records its base image and runtime line
	// for later rollbacks (w35/m1080).
	nativeBaseAnnotationsStamp = `if [ -s ` + NativeBaseAnnotationsFile + ` ]; then
  bex_ann=
  while IFS= read -r bex_line || [ -n "$bex_line" ]; do
    [ -n "$bex_line" ] || continue
    bex_ann="${bex_ann},annotation-manifest.${bex_line}"
  done < ` + NativeBaseAnnotationsFile + `
  if [ -n "$bex_ann" ]; then
    bex_argc=$#
    bex_next=0
    while [ "$bex_argc" -gt 0 ]; do
      bex_arg=$1
      shift
      bex_argc=$((bex_argc - 1))
      if [ "$bex_next" -eq 1 ]; then
        set -- "$@" "${bex_arg}${bex_ann}"
        bex_next=0
      else
        if [ "$bex_arg" = "--output" ]; then
          bex_next=1
        fi
        set -- "$@" "$bex_arg"
      fi
    done
  fi
fi
`
	// cacheInMount holds the layer cache skopeo restored from the registry, and
	// cacheOutMount the one BuildKit exports for skopeo to store (docs/ADR060 D3).
	// They are separate volumes on purpose: a half-written export must never be
	// mistaken for a restored cache, and BuildKit needs no write access to the
	// restored copy.
	cacheInMount  = "/cache-in"
	cacheOutMount = "/cache-out"

	// Phase and volume names. Constants for the same reason pushContainer is
	// one: signals.go matches phases by name, so a literal here and a literal
	// there would be two facts that must agree.
	clonePhase        = "clone"
	buildkitPhase     = "buildkit"
	cacheCheckPhase   = "cache-check"
	cacheRestorePhase = "cache-restore"
	cacheSavePhase    = "cache-save"
	cachePurgePhase   = "cache-purge"
	cacheInVolume     = "cache-in"
	cacheOutVolume    = "cache-out"

	// dockerAuthFile is where every credentialed phase reads its registry auth.
	dockerAuthFile = dockerConfigMount + "/config.json"

	// cacheCommandTimeout bounds each cache transfer. Without it a hung registry
	// connection cannot be distinguished from a slow one, and the phase would
	// consume the Job's whole deadline and then fail a build whose
	// image had already been pushed — the exact outcome "the cache affects speed,
	// never results" forbids. Generous for an in-cluster transfer, far below the
	// deadline, so the worst case costs minutes rather than the build.
	cacheCommandTimeout = "5m"

	// cacheTag is the single tag the layer cache occupies in <repo>_cache. One
	// tag, rewritten every build: a cache is a rolling artifact, not a history,
	// so nothing is gained by keeping older ones and Zot's retention has less to
	// reason about.
	cacheTag = "cache"

	// kpackCacheTag is the tag kpack's buildpack layer cache occupies in the
	// App's image repository, until a clear-cache rebuild moves it
	// (KpackCacheRef).
	kpackCacheTag = "kpack-cache"

	// cacheLayoutTag is the OCI-layout reference name BuildKit's local cache
	// importer selects on, and it is the one non-obvious part of this path.
	// BuildKit's local cache EXPORTER writes index.json with
	// org.opencontainers.image.ref.name=latest on its manifest descriptor; a
	// registry round-trip drops that annotation, and an untagged layout is one
	// the importer silently reads no cache from — the build then succeeds with
	// zero hits and looks exactly like a working cache. Re-tagging the restored
	// layout is what makes the import land (measured: without it, four of four
	// steps rebuilt; with it, four of four were CACHED).
	cacheLayoutTag = "latest"
)

// mountRegistryCred attaches the docker-config volume (read-only) + DOCKER_CONFIG
// env to one explicitly selected phase. BuildKit receives only an optional
// private-base pull credential; skopeo/cosign receive only the output-repository
// credential. It is a no-op when secret is empty.
func mountRegistryCred(c *corev1.Container, volumeName, secret string) {
	if secret == "" {
		return
	}
	c.VolumeMounts = append(c.VolumeMounts, corev1.VolumeMount{
		Name: volumeName, ReadOnly: true, MountPath: dockerConfigMount,
	})
	c.Env = append(c.Env, corev1.EnvVar{Name: "DOCKER_CONFIG", Value: dockerConfigMount})
}

// Options configures a single in-cluster build.
type Options struct {
	Repo           string // git URL fetched by the credential-isolated clone phase
	Ref            string // branch or commit; defaults to the repo's default branch
	Branch         string // the branch the service deploys, named in the clone's `==> Checking out commit … in branch …` line (w6/m771)
	CloneNarrated  bool   // the deploy log already shows the clone's opening lines, so this build's clone does not write them again (w3-routine/259)
	ExpectedCommit string // optional full object id that the fetched checkout must match
	RootDir        string // subdirectory of Repo the build runs in (App.spec.rootDir); empty = repo root. A Dockerfile build reads only it, a native build the whole repo (w4/m650)
	DockerfilePath string // Dockerfile path relative to RootDir; empty = Dockerfile
	Name           string // image repo name (the service name)
	AppUID         string // immutable App UID; prevents same-name recreation from reusing stale artifacts
	Registry       string // in-cluster registry host, e.g. zot.bex-registry.svc:5000
	// KpackRegistry is an optional alias for Registry used only by kpack. Kpack's
	// upstream registry client deliberately treats *.local names as plain HTTP,
	// which lets the GitOps-provided zot.local alias reach the same development
	// Zot Service without disabling TLS for arbitrary registries. Empty uses
	// Registry (the normal production/TLS path).
	KpackRegistry string
	Revision      string // image tag, operator-supplied (e.g. "gen-7") — deterministic per revision
	Builder       string // auto | dockerfile | buildpack | native (App.spec.builder)
	Runtime       string // Render native runtime: node | python | ruby | go | rust | elixir
	BuildCommand  string // Render native build command (BuilderNative only)
	StartCommand  string // Render native start command (BuilderNative only)
	// StaticSite marks a static_site App's build: a native build then needs no
	// startCommand (the image is only the publish Job's extract source, never
	// run) and an undeclared runtime defaults to the node toolchain — Render's
	// static build environment (ADR029, w8/m19).
	StaticSite bool
	// BuildOnly marks a build source carrier's build (w2/m254, ADR097): every
	// linked service runs the image under its own start command, so a native
	// build needs no startCommand and bakes no CMD.
	BuildOnly bool
	// StaticPublishPath is a static site's publish directory, relative to its
	// root directory; a site publishing the root itself gets no automatic
	// dependency install (w8/m86).
	StaticPublishPath string
	// DockerContext moves the Docker build context to this repo-root-relative
	// directory (Render's dockerContext; independent of RootDir). Empty keeps
	// the RootDir-derived context. Dockerfile builds only.
	DockerContext string
	// BuildEnv carries selected literal build-time environment. Kpack receives
	// BP_*/BPE_* entries in Image.spec.build.env; native builds encode all
	// literals into a BuildKit secret alongside RuntimeEnvSecret; Dockerfile
	// builds pass them as build args after RuntimeEnvSecret's (w1/m178).
	BuildEnv []corev1.EnvVar
	// RuntimeEnvSecret names the Secret whose keys enter a native or Dockerfile
	// build — the operator's App-owned merged projection of linked group Secrets
	// plus the service's own Secret (w4/m93). A Dockerfile build receives each
	// key as a build arg (w1/m178). Empty = no Secret-backed build env.
	RuntimeEnvSecret string
	// NativeEnvRevision is an opaque, non-secret cache key for the effective
	// native build environment (literals + projected Secret sources). It enters
	// the generated Dockerfile's env-dependent RUN so BuildKit cannot reuse a
	// layer baked under a different environment (w7/m87). Secret mount contents
	// alone do not invalidate BuildKit's cache. Empty means "none". It also
	// covers NativeFiles' bytes (w4/m163).
	NativeEnvRevision string
	// NativeFilesSecrets names the operator's App-owned merged projection of the
	// service's secret files (linked groups, then its own), packed into as many
	// Secrets as Kubernetes' per-Secret limit needs (w4/m363) and projected
	// into one directory, and NativeFiles their sorted keys. A native build
	// command reads each at /etc/secrets/<name> through a transient BuildKit
	// secret mount (w4/m163); a Dockerfile build gets each as a build secret
	// under Render's id (renderSecretFileID, w1/m178). Both empty = none.
	NativeFilesSecrets []string
	NativeFiles        []string
	// NativeFileSizes is each NativeFiles entry's size in bytes when the Job
	// is made. A native build carries a file over BuildKit's 500 KiB secret
	// limit in parts (nativeFileParts), and a Dockerfile build cannot pass it
	// as a build secret at all (dockerBuildSecretArgs, w4/699). An absent name
	// counts as small.
	NativeFileSizes map[string]int
	// ManagedOIDCSecret names the build-namespace Secret holding a
	// build's Managed OIDC files, and ManagedOIDC the providers whose files
	// it holds (docs/ADR116-managed-oidc.md D12). Native build commands read the
	// credentials at their runtime paths with platform-set file variables.
	// Dockerfiles select the IDs in their own RUN instructions. Empty = none.
	ManagedOIDCSecret string
	ManagedOIDC       []appv1alpha1.ManagedOIDCProvider
	// NativeResolverImage is bex's own image, whose /native-resolve picks the
	// toolchain line a native build asked for (w8/m51). Empty skips the phase:
	// the build runs on its runtime's default line, as before the resolver.
	NativeResolverImage string
	// NativeReadyImage is the ready copy the build nodes hold (nativeready.go),
	// which a native build's BuildKit starts from. Empty, or not an image a
	// build may mount, starts it empty.
	NativeReadyImage string
	// ServiceCreatedAt is the App's creation time; the resolve phase derives
	// Render's creation-date defaults from it (w8/174). Zero = unknown.
	ServiceCreatedAt time.Time
	Namespace        string // namespace the build Job runs in
	// Workspace is the owning tenant id (app.bex.co/workspace label value) stamped
	// on the build Job so per-workspace concurrent-build counting works (w7/m9).
	// Empty = label omitted (legacy/hand-applied Apps without a workspace label).
	Workspace string
	// AppNamespace is the namespace the App CR lives in — which may differ from
	// Namespace (the build Job's namespace) when BEX_BUILD_NAMESPACE is set. When
	// set and different from Namespace, it is stamped as app.bex.co/app-namespace
	// on the build pod so the log-shipper can attribute logs to the right stream.
	// Empty or equal to Namespace = label omitted (the shipper uses the pod's own
	// namespace, which already matches the App's).
	AppNamespace string
	Client       client.Client // cluster client used to create + watch the Job
	// CloneSecret names a Secret (in Namespace, key "token") whose value is
	// exposed only to the short-lived clone init container. It never enters the
	// BuildKit process boundary. Empty = public clone.
	CloneSecret string
	// GitImage overrides the source-clone image (tests / air-gapped).
	GitImage string
	// BuildkitImage overrides the user-namespace-confined BuildKit image (tests / air-gapped).
	BuildkitImage string
	// SignKeySecret names a Secret (in Namespace, keys "cosign.key",
	// "cosign.password", and "cosign.pub") whose cosign key signs the pushed
	// tenant image after a successful build (w6/006). Empty = unsigned (the
	// default; existing builds are byte-identical). When set, build+push moves
	// to an initContainer and a cosign container signs as the main container
	// (k8s runs init → containers sequentially, so signing only fires on a
	// successful push). Admission-time signature verification is enforced by the
	// /validate-v1-pod webhook when "cosign.pub" is present in this Secret
	// (w7/m11, docs/ADR028-security-review.md).
	SignKeySecret string
	// SignImage overrides the cosign image used by the signing container.
	SignImage string
	// PushImage overrides the skopeo image used by the credential-isolated push
	// phase (tests / air-gapped).
	PushImage string
	// PushSecret authenticates only the post-build skopeo/cosign phases. BuildKit
	// exports an OCI archive and never receives this credential.
	PushSecret string
	// SharedPushCredential says PushSecret reaches every App's repository (the
	// operator's own, without per-App registry users), not this App's alone.
	// Its push then runs after BuildKit's container has ended, as a signed
	// build's does (Options.buildkitBesidePush).
	SharedPushCredential bool
	// PullSecret is the optional, per-App read-only credential for private
	// Dockerfile base images. Unlike PushSecret, it may be mounted only in the
	// BuildKit phase. It never grants access to the platform output repository.
	PullSecret string
	// PullRegistry is the registry PullSecret's login is for when its
	// credential names no host (PullLoginData), empty when it names one.
	PullRegistry string
	// RegistryConfig makes buildkitd consume buildkitd.toml from PullSecret.
	RegistryConfig bool
	// BuildCache turns on the per-App registry layer cache (docs/ADR060 D3,
	// BEX_BUILD_CACHE=registry). False produces the Job spec without the
	// feature — no volumes, no phases, no cache solve after the image's.
	//
	// It does NOT put a registry credential in BuildKit. BuildKit exports its
	// cache to a local OCI layout exactly as it already exports the image to a
	// local archive, and the same credentialed skopeo phases that push the image
	// carry the cache in and out. The container that runs tenant-authored
	// Dockerfile RUN steps still holds nothing that can write to the registry.
	BuildCache bool
	// CacheStore moves the layer cache BuildCache turns on from the registry to
	// an object store (BEX_BUILD_CACHE=s3, w9/m492): unset keeps the registry
	// backend. The BuildKit side of the Job is the same for both; only the
	// phases that carry the layout in and out change.
	CacheStore CacheStore
	// SharedCacheCredential says CacheStore.Secret reaches every workspace's
	// caches (the bucket-wide key), not this build's workspace's alone.
	// cache-save then starts after BuildKit's container has ended, and so does
	// the push (Options.buildkitBesidePush).
	SharedCacheCredential bool
	// CacheSaveImage is bex's own image, whose CacheSaveBinary stores a
	// CacheStore's cache from beside BuildKit (s3CacheSaveContainer). Without
	// it a CacheStore's builds run uncached.
	CacheSaveImage string
	// SkipCacheImport is the clear-cache rebuild contract (w7/m88): when BuildCache
	// is on, the Job still exports and saves a fresh cache, but it does not
	// restore or import prior layers. Empty/false keeps the normal warm path.
	SkipCacheImport bool
	// KpackCacheGeneration is the App's Status.BuildCacheGeneration, the release
	// of its latest clear-cache deploy, which names its kpack cache tag.
	KpackCacheGeneration int64
}

// Phase is the observed lifecycle of a dispatched build (ADR060 §D1: the
// operator observes builds non-blocking, one create + one read per reconcile,
// mirroring internal/predeploy).
type Phase int

const (
	// PhaseBuilding: the build is running — a pod is placed on a node (Dockerfile/
	// native) or kpack reports it building. This is the "build clock is ticking"
	// state.
	PhaseBuilding Phase = iota
	// PhaseWaiting: dispatched, but no pod has been placed on a node yet — waiting
	// for capacity. A build requests 2 CPU + 7Gi and is node-exclusive by design,
	// so it can sit Pending for many minutes; charging that wait to the build's own
	// budget is what let a healthy build be reported failed (2026-08-11: 22 minutes
	// Pending closed the deploy while the build was still running). The control
	// plane maps this to the deploy row's queued status and restarts the build
	// budget on the Waiting→Building edge.
	PhaseWaiting
	// PhaseSucceeded: terminal — Image is set.
	PhaseSucceeded
	// PhaseFailed: terminal — Message explains why; Timeout distinguishes an
	// activeDeadlineSeconds reap from a tenant/infra build failure.
	PhaseFailed
)

// Observation is the non-blocking result of EnsureBuild: the build's current
// phase plus, when terminal, the resolved image or a failure message.
type Observation struct {
	Phase      Phase
	Image      string  // set when Phase == PhaseSucceeded (<registry>/<name>:<revision>, or kpack's canonical digest)
	Message    string  // failure detail (PhaseFailed) or capacity reason (PhaseWaiting)
	RunSeconds float64 // terminal build run duration from the Job's own status timestamps (0 = unknown / kpack)
	// StartedAt/FinishedAt are the terminal build's execution window from the
	// Job's own status (see jobRunWindow); zero when the Job never reported
	// them (and always for kpack). The failure path projects them onto the App
	// status so the deploy row's timestamps stay truthful even when the first
	// observation of the build is already terminal (w6/m123).
	StartedAt  time.Time
	FinishedAt time.Time
	// FailedStep is the tenant-facing name of the build phase whose container
	// failed ("clone", "docker build", "image push", …), read from the failed
	// pod's container statuses. Empty when the pod was already reaped or no
	// failed container was found.
	FailedStep string
	// Tail is the failing container's own captured output (bounded; see
	// execution.FailureTail) from the termination message captureFailureTail
	// arranges. Empty when unavailable — the failure message must stand
	// without it.
	Tail string
	// PlatformFetch is the fetch a native build's failed step was making when
	// it fetched something bex supplies (platformFetchFailure); nil otherwise.
	// Such a failure is FaultInfra.
	PlatformFetch *PlatformFetch
	// OOMKilled reports that the build failed because its buildkit phase ran
	// out of its memory limit (buildkitOutOfMemory, w33/m590), with
	// MemoryLimit that limit ("8G"). Such a failure is FaultTenant, and the
	// tenant reads Render's out-of-memory sentence instead of the step's tail.
	OOMKilled   bool
	MemoryLimit string
	// ExitCode is the failed build's exit status as Render reports it,
	// failure.nonZeroExit (failureExit, w6/396); nil when none was read.
	ExitCode *int32
	// MemoryPressureEvicted distinguishes exhausted node-pressure retries from a container OOM.
	MemoryPressureEvicted bool
	// Fault attributes a PhaseFailed build (docs/ADR060 D2). Empty for
	// non-terminal phases.
	Fault Fault
	// Created reports that THIS call created the build Job, as opposed to
	// adopting one an earlier reconcile already dispatched. It is what makes the
	// admission gate's re-count-after-create honest (docs/ADR060 D6): the caller
	// re-counts only on the pass that actually added a build, so the correction
	// costs nothing on the many observation passes that follow. A buildpack
	// build's Job is its source Job (kpackSourceJob, w41/m14).
	Created bool
	// CloneLines reports that the build Job's clone step writes Render's
	// `==> Cloning from` and `==> Checking out commit` lines (w6/m771). False
	// for a Job an older operator made, and on a buildpack build's passes that
	// see only its kpack Image.
	CloneLines bool
	// CloneNarrated reports that the build Job was dispatched with
	// Options.CloneNarrated: its clone writes no `==> Cloning from`.
	CloneNarrated bool
	// SpentManagedOIDCAttempts is how many of the build's attempts read its
	// Managed OIDC files and failed while the Job runs another
	// (spentManagedOIDCAttempts, w41/021). Set for PhaseWaiting and
	// PhaseBuilding only.
	SpentManagedOIDCAttempts int32
}

// Fault is who a failed build is attributable to. The split is what makes an
// infrastructure-success SLO definable: a tenant's broken Dockerfile is not a
// platform failure and must not burn the error budget.
type Fault string

const (
	// FaultNone is a build that did not fail, or one whose class is not known.
	FaultNone Fault = ""
	// FaultTenant is a deterministic failure in tenant input — a bad git ref, a
	// Dockerfile that does not build. Not retried, not counted against the SLO.
	FaultTenant Fault = appv1alpha1.BuildFaultTenant
	// FaultInfra is a failure the platform owns: a transient that exhausted its
	// retries, or any unclassified failure that did the same.
	FaultInfra Fault = appv1alpha1.BuildFaultInfra
	// FaultTimeout is the build exceeding activeDeadlineSeconds. Its own class
	// rather than a fault of either side: the deadline is a platform policy, but
	// hitting it is usually the tenant's build being slow.
	FaultTimeout Fault = appv1alpha1.BuildFaultTimeout
)

// faultFromJob reads the class off the Job's own failure reason, which needs no
// pod listing: buildPodFailurePolicy's tenant rules match ExitTenantError and
// the buildkit phase's OOM kill, so Kubernetes writing "PodFailurePolicy" as
// the reason is the statement that a tenant-classified phase failed. Its other
// FailJob rule, a failed cache-save, and the OOM rule once BuildKit's image
// was built (its layer cache's export, w22/m1174), fail a build only when the
// push beside them failed too, and EnsureBuild reads that case off the pods
// (failedAfterTheImage). Anything that instead exhausted the backoff budget
// was, by construction, not tenant-classified.
func faultFromJob(reason string) Fault {
	return Fault(appv1alpha1.BuildJobFault(reason))
}

// RepoPath is the OCI repository (no host, no tag) this build pushes to.
func (o Options) RepoPath() string {
	return identity.ForApp(o.Name, o.Workspace).Repo()
}

// ImageRef is the deterministic image reference a build produces — the operator
// knows it before the build runs (registry + name + revision), so it can gate
// rebuilds on the revision changing and set status.image without parsing Job
// output. Labeled Apps use the workspace-scoped repository (docs/ADR074).
func (o Options) ImageRef() string {
	rev := o.Revision
	if rev == "" {
		rev = defaultRevision
	}
	return fmt.Sprintf("%s/%s:%s", o.Registry, o.RepoPath(), rev)
}

// CachePath is the OCI repository (no host, no tag) this build's layer cache
// lives in. It comes from the same identity derivation as RepoPath, so the
// cache and the image it caches can never end up in different workspaces'
// namespaces — the isolation property in docs/ADR034 §6 rests on that.
func (o Options) CachePath() string {
	return identity.ForApp(o.Name, o.Workspace).CacheRepo()
}

// CacheRef is the fully qualified reference of this App's layer cache.
func (o Options) CacheRef() string {
	return fmt.Sprintf("%s/%s:%s", o.Registry, o.CachePath(), cacheTag)
}

// KpackImageRef is the deterministic tag a buildpack build pushes. It normally
// equals ImageRef; the separate registry alias exists for the in-cluster HTTP
// Zot endpoint described on Options.KpackRegistry.
func (o Options) KpackImageRef() string {
	return fmt.Sprintf("%s/%s:%s", o.kpackRegistry(), o.RepoPath(), cmp.Or(o.Revision, defaultRevision))
}

// KpackCacheRef is where every kpack Image of the App caches buildpack layers:
// one tag in the App's image repository, so a release restores the layers the
// previous release cached. kpack reads and writes the one tag and cannot skip
// restoring it, so a clear-cache deploy moves the App to a tag named for its
// release generation (KpackCacheGeneration). Kept beside the release tags
// rather than in CachePath, the tag it leaves is never pushed again and ages
// out of retention with them.
func (o Options) KpackCacheRef() string {
	tag := kpackCacheTag
	if o.KpackCacheGeneration > 0 {
		tag += "-" + appv1alpha1.BuildRevision(o.KpackCacheGeneration)
	}
	return fmt.Sprintf("%s/%s:%s", o.kpackRegistry(), o.RepoPath(), tag)
}

func (o Options) kpackRegistry() string {
	return cmp.Or(o.KpackRegistry, o.Registry)
}

// EnsureBuild dispatches the selected in-cluster builder if it is not already
// running and returns its current Observation without blocking — one create +
// one read per call, the shape internal/predeploy uses (ADR060 §D1). The caller
// requeues while the phase is non-terminal, so a reconcile worker is never
// parked for the minutes a build takes and a newer generation's reconcile can
// run promptly. Re-invocation for one App generation is idempotent: both
// mechanisms use the same deterministic build name and adopt an existing
// Job/Image only after exact UID validation.
func EnsureBuild(ctx context.Context, o Options) (Observation, error) {
	if o.Client == nil {
		return Observation{}, fmt.Errorf("build: nil client (in-cluster builds require a cluster client)")
	}
	if o.AppUID == "" {
		return Observation{}, fmt.Errorf("build: empty App UID")
	}
	if o.Builder == BuilderBuildpack {
		return ensureBuildpack(ctx, o)
	}
	if o.Builder == BuilderNative {
		if err := validateNativeOptions(o); err != nil {
			return Observation{}, err
		}
	} else if err := validateDockerfileInputs(o); err != nil {
		return Observation{}, err
	}

	image := o.ImageRef()
	owned := execution.ArtifactIdentity{Name: o.Name, UID: o.AppUID, Workspace: o.Workspace, Namespace: o.AppNamespace}
	cur, created, err := execution.EnsureOwnedJob(ctx, o.Client, BuildJob(o, image), owned, "build")
	if err != nil {
		return Observation{}, err
	}
	obs := observeBuildJob(ctx, o, cur, image)
	obs.Created, obs.CloneLines, obs.CloneNarrated = created, cloneWritesLines(cur), cloneHasEnv(cur, cloneNarratedEnv)
	return obs, nil
}

// cloneWritesLines reports whether job's clone step writes Render's clone
// lines (w6/m771): it was given the repository's display address, which only
// an operator whose clone writes them passes. A Job an older operator made
// keeps its clone silent until it ends.
func cloneWritesLines(job *batchv1.Job) bool {
	return cloneHasEnv(job, cloneURLEnv)
}

// cloneHasEnv reports whether job's clone step was given the variable name.
func cloneHasEnv(job *batchv1.Job, name string) bool {
	for _, c := range job.Spec.Template.Spec.InitContainers {
		if c.Name != clonePhase {
			continue
		}
		for _, e := range c.Env {
			if e.Name == name {
				return true
			}
		}
	}
	return false
}

const (
	firstMemoryEvictionAnnotation  = "app.bex.co/build-first-memory-eviction"
	memoryEvictionsEndedAnnotation = "app.bex.co/build-memory-evictions-ended-at"
	memoryEvictionsMessage         = "Build stopped after two attempts were evicted because the build node ran low on memory."
)

func memoryPressureEviction(pod *corev1.Pod) bool {
	if pod.Status.Phase != corev1.PodFailed || pod.Status.Reason != "Evicted" {
		return false
	}
	memoryMessage := func(message string) bool {
		return strings.HasPrefix(message, "The node was low on resource: memory.") ||
			strings.HasPrefix(message, "The node had condition: MemoryPressure.")
	}
	return memoryMessage(pod.Status.Message) || slices.ContainsFunc(pod.Status.Conditions, func(c corev1.PodCondition) bool {
		return c.Type == corev1.DisruptionTarget && c.Status == corev1.ConditionTrue &&
			c.Reason == corev1.PodReasonTerminationByKubelet && memoryMessage(c.Message)
	})
}

// stopAfterRepeatedMemoryEviction preserves the first attempt's UID across
// pod GC and controller restarts. Once a distinct second attempt is evicted,
// stop replacements and let the Job controller end the build and apply its TTL.
func stopAfterRepeatedMemoryEviction(ctx context.Context, cl client.Client, job *batchv1.Job, pods []corev1.Pod) time.Time {
	prior := job.Annotations[firstMemoryEvictionAnnotation]
	first := prior
	var finished time.Time
	for i := range pods {
		pod := &pods[i]
		if pod.UID == "" || !metav1.IsControlledBy(pod, job) || !memoryPressureEviction(pod) {
			continue
		}
		switch {
		case first == "":
			first = string(pod.UID)
		case first != string(pod.UID):
			finished = time.Now().UTC()
		}
		if !finished.IsZero() {
			break
		}
	}
	if first == prior && finished.IsZero() {
		return time.Time{}
	}
	patch := job.DeepCopy()
	metav1.SetMetaDataAnnotation(&patch.ObjectMeta, firstMemoryEvictionAnnotation, first)
	if !finished.IsZero() {
		metav1.SetMetaDataAnnotation(&patch.ObjectMeta, memoryEvictionsEndedAnnotation, finished.Format(time.RFC3339Nano))
		patch.Spec.Parallelism = new(int32(0))
		patch.Spec.ActiveDeadlineSeconds = new(int64(1))
	}
	if err := cl.Patch(ctx, patch, client.MergeFromWithOptions(job, client.MergeFromWithOptimisticLock{})); err != nil {
		logf.FromContext(ctx).Error(err, "record build node memory-pressure eviction", "job", job.Name)
		return time.Time{}
	}
	return finished
}

func memoryEvictionFailure(job *batchv1.Job, finished time.Time) Observation {
	start, _ := jobRunWindow(job)
	return Observation{Phase: PhaseFailed, Fault: FaultInfra, Message: memoryEvictionsMessage, MemoryPressureEvicted: true,
		StartedAt: start, FinishedAt: finished, RunSeconds: windowSeconds(start, finished)}
}

const (
	unstartableEndedAnnotation   = "app.bex.co/build-unstartable-ended-at"
	unstartableMessageAnnotation = "app.bex.co/build-unstartable-message"
)

// unstartableContainerMessage explains a build pod container that will never
// start: its image reference is invalid, its image's pull is permanently
// refused past execution.ImagePullGrace, or its container still cannot be
// created execution.ContainerCreateGrace after the pod was scheduled. It is
// "" while the wait may still end — a transient pull error (429, 5xx,
// network) keeps the Job's own deadline as its bound, as a pre-deploy
// step's does. The kubelet's text is logged, never put in the message: it
// names the node's own paths and the cluster-internal registry.
func unstartableContainerMessage(ctx context.Context, pod *corev1.Pod, now time.Time) string {
	for _, cs := range containerStatuses(pod) {
		w := cs.State.Waiting
		if w == nil {
			continue
		}
		step := cmp.Or(buildStepNames[cs.Name], cs.Name)
		switch {
		case w.Reason == appv1alpha1.ReasonInvalidImageName:
			logf.FromContext(ctx).Info("a build container's image reference is invalid", "pod", pod.Name, "container", cs.Name, "kubelet", w.Message)
			return "the build's " + step + " image reference is invalid; the build never ran"
		case execution.PermanentPullFailure(w, pod.CreationTimestamp.Time, now):
			logf.FromContext(ctx).Info("a build container's image cannot be pulled", "pod", pod.Name, "container", cs.Name, "kubelet", w.Message)
			return "the build's " + step + " image could not be pulled: the registry refused it as missing or denied; the build never ran"
		case w.Reason == appv1alpha1.ReasonCreateContainerError:
			at := execution.BoundAt(pod)
			if at.IsZero() || now.Sub(at) < execution.ContainerCreateGrace {
				continue
			}
			logf.FromContext(ctx).Info("a build container could not be created", "pod", pod.Name, "container", cs.Name, "kubelet", w.Message)
			return "the build's " + step + " container could not be created: its image was pulled, but the runtime still cannot create it; the build never ran"
		}
	}
	return ""
}

// stopAfterUnstartableContainer ends a build whose pod is placed but whose
// container will never start, as stopAfterRepeatedMemoryEviction ends one
// the node keeps evicting: the verdict and its cause are annotated on the
// Job first — so pod cleanup or a manager restart cannot lose them — then
// the Job is stopped from replacing pods and reaped by a one-second
// deadline, instead of reading Building until its 120-minute deadline.
// Returns the finish time and message, both zero while no container is
// past its grace.
func stopAfterUnstartableContainer(ctx context.Context, cl client.Client, job *batchv1.Job, pods []corev1.Pod) (time.Time, string) {
	now := time.Now().UTC()
	for i := range pods {
		pod := &pods[i]
		if pod.UID == "" || !pod.DeletionTimestamp.IsZero() || !metav1.IsControlledBy(pod, job) {
			continue
		}
		message := unstartableContainerMessage(ctx, pod, now)
		if message == "" {
			continue
		}
		patch := job.DeepCopy()
		metav1.SetMetaDataAnnotation(&patch.ObjectMeta, unstartableEndedAnnotation, now.Format(time.RFC3339Nano))
		metav1.SetMetaDataAnnotation(&patch.ObjectMeta, unstartableMessageAnnotation, message)
		patch.Spec.Parallelism = new(int32(0))
		patch.Spec.ActiveDeadlineSeconds = new(int64(1))
		if err := cl.Patch(ctx, patch, client.MergeFromWithOptions(job, client.MergeFromWithOptimisticLock{})); err != nil {
			logf.FromContext(ctx).Error(err, "record build container that cannot start", "job", job.Name)
			return time.Time{}, ""
		}
		return now, message
	}
	return time.Time{}, ""
}

func unstartableFailure(job *batchv1.Job, finished time.Time, message string) Observation {
	start, _ := jobRunWindow(job)
	message = cmp.Or(message, job.Annotations[unstartableMessageAnnotation], "a build container could not start; the build never ran")
	return Observation{Phase: PhaseFailed, Fault: FaultInfra, Message: message,
		StartedAt: start, FinishedAt: finished, RunSeconds: windowSeconds(start, finished)}
}

// observeBuildJob reads the build Job's current state, without waiting.
func observeBuildJob(ctx context.Context, o Options, cur *batchv1.Job, image string) Observation {
	// A build has succeeded once its image is in the registry (w33/m569): an
	// attempt's image phase exited 0. cache-save may still be storing the layer
	// cache beside it, and the Job reads Complete only once that exits too,
	// over a minute later on a large cache. Render goes from `Build successful`
	// straight to `Deploying...`. The Job's own verdict decides only what the
	// pods cannot: a pod that is gone, or a push that failed.
	pods, podsErr := listJobPods(ctx, o.Client, o.Namespace, cur.Name)
	if pushedAt, ok := imagePushedAt(pods, imagePhase(o)); ok {
		start, _ := jobRunWindow(cur)
		return Observation{Phase: PhaseSucceeded, Image: image, RunSeconds: windowSeconds(start, pushedAt),
			StartedAt: start, FinishedAt: pushedAt}
	}
	if finish, err := time.Parse(time.RFC3339Nano, cur.Annotations[memoryEvictionsEndedAnnotation]); err == nil {
		return memoryEvictionFailure(cur, finish)
	}
	if finish, err := time.Parse(time.RFC3339Nano, cur.Annotations[unstartableEndedAnnotation]); err == nil {
		return unstartableFailure(cur, finish, "")
	}
	switch {
	case execution.JobHasCondition(cur, batchv1.JobComplete):
		start, finish := jobRunWindow(cur)
		return Observation{Phase: PhaseSucceeded, Image: image, RunSeconds: windowSeconds(start, finish),
			StartedAt: start, FinishedAt: finish}
	case execution.JobHasCondition(cur, batchv1.JobFailed):
		start, finish := jobRunWindow(cur)
		obs := failureDetail(o, pods)
		obs.Phase, obs.Message = PhaseFailed, execution.JobFailureMessage(cur, "unknown build failure")
		obs.StartedAt, obs.FinishedAt, obs.RunSeconds = start, finish, windowSeconds(start, finish)
		obs.Fault = cmp.Or(obs.Fault, faultFromJob(execution.JobFailedReason(cur)))
		if obs.Fault == FaultTenant && failedAfterTheImage(pods) {
			// The push beside the phase that failed after the image was
			// built failed too, on its own: not a tenant-classified failure.
			obs.Fault = FaultInfra
		}
		if obs.PlatformFetch != nil {
			// A toolchain bex supplies failed to arrive: the platform's
			// failure whatever exit the build step chose (w8/m148), so the
			// correlated-failure alert counts it.
			obs.Fault = FaultInfra
		}
		if obs.Fault == FaultTimeout {
			// The deadline reaps the pods, and Render's builds stopped at
			// their time limit read the kill's exit 137 (w6/396).
			obs.ExitCode = new(int32(exitKilled))
		}
		switch {
		case obs.OOMKilled && obs.Fault == FaultTimeout:
			// The deadline ended the build, after an earlier attempt that
			// an older operator's Job retried (w33/m590).
			obs.OOMKilled, obs.MemoryLimit = false, ""
		case obs.OOMKilled:
			// The tenant's build ran out of its memory, whatever the Job's
			// own reason: a Job an older operator made spent its retries on
			// it and reads BackoffLimitExceeded.
			obs.Fault = FaultTenant
		}
		return obs
	}
	if podsErr == nil && !execution.JobHasCondition(cur, batchv1.JobFailureTarget) {
		if finished := stopAfterRepeatedMemoryEviction(ctx, o.Client, cur, pods); !finished.IsZero() {
			return memoryEvictionFailure(cur, finished)
		}
		if finished, message := stopAfterUnstartableContainer(ctx, o.Client, cur, pods); !finished.IsZero() {
			return unstartableFailure(cur, finished, message)
		}
	}
	spent := spentManagedOIDCAttempts(cur, pods)
	if queued, reason := buildQueued(pods, podsErr); queued {
		return Observation{Phase: PhaseWaiting, Message: reason, SpentManagedOIDCAttempts: spent}
	}
	return Observation{Phase: PhaseBuilding, SpentManagedOIDCAttempts: spent}
}

// imagePhase is the build phase whose exit 0 leaves the image in the registry:
// the push, or the signature after it when tenant image signing moves the push
// into the init containers (w6/006).
func imagePhase(o Options) string {
	if o.SignKeySecret != "" {
		return signContainer
	}
	return pushContainer
}

// imagePushedAt is when the first attempt whose image phase exited 0 finished
// it, and whether any has. A later attempt (a disruption retried after the
// push) can only push the same release's image again.
func imagePushedAt(pods []corev1.Pod, phase string) (time.Time, bool) {
	var at time.Time
	for i := range pods {
		for _, cs := range containerStatuses(&pods[i]) {
			t := cs.State.Terminated
			if cs.Name != phase || t == nil || t.ExitCode != 0 || t.FinishedAt.IsZero() {
				continue
			}
			if at.IsZero() || t.FinishedAt.Time.Before(at) {
				at = t.FinishedAt.Time
			}
		}
	}
	return at, !at.IsZero()
}

// IsBuildObject reports whether obj is one of the platform's build artifacts,
// a build Job or its pod (buildComponent).
func IsBuildObject(obj client.Object) bool {
	return obj.GetLabels()[execution.LabelComponent] == buildComponent
}

// PushedImage reports whether pod, a build Job's pod, has finished its image
// phase with exit 0: the push, or the signature after it when the pod signs.
// That, not the Job's end, is when observeBuildJob reads the build succeeded,
// so it is what the App reconciler wakes on (w37/m1139).
func PushedImage(pod *corev1.Pod) bool {
	phase := pushContainer
	signs := func(c corev1.Container) bool { return c.Name == signContainer }
	if slices.ContainsFunc(pod.Spec.InitContainers, signs) || slices.ContainsFunc(pod.Spec.Containers, signs) {
		phase = signContainer
	}
	_, ok := imagePushedAt([]corev1.Pod{*pod}, phase)
	return ok
}

// failedAfterTheImage reports whether buildPodFailurePolicy failed the Job
// on a rule about a phase that fails only after the image was built, rather
// than its tenant rule: a cache-save exited non-zero, or the buildkit phase
// did once its image was built (an OOM kill of the layer cache's export,
// w22/m1174), and no phase exited ExitTenantError. A build gets here only
// when the push beside that phase failed too.
func failedAfterTheImage(pods []corev1.Pod) bool {
	after := false
	for i := range pods {
		for _, cs := range containerStatuses(&pods[i]) {
			t := cs.State.Terminated
			switch {
			case t == nil:
			case t.ExitCode == ExitTenantError:
				return false
			case t.ExitCode != 0 && (cs.Name == cacheSavePhase || cs.Name == buildkitPhase && imageBuilt(&pods[i])):
				after = true
			}
		}
	}
	return after
}

// jobRunWindow is a terminal build Job's execution window from the Job's own
// status: StartTime → CompletionTime for a completed Job, StartTime → the
// JobFailed condition's transition time for a failed one — Kubernetes sets
// CompletionTime only on success, so the failure path used to read a zero
// duration (w6/m123: a 68-second build reported one microsecond). Zero times
// when the Job never reported them. Reading the Job's clock, not the
// operator's, is what makes the window survive a manager restart mid-build.
func jobRunWindow(j *batchv1.Job) (start, finish time.Time) {
	if j.Status.StartTime != nil {
		start = j.Status.StartTime.Time
	}
	if j.Status.CompletionTime != nil {
		return start, j.Status.CompletionTime.Time
	}
	return start, execution.JobFailedAt(j)
}

// windowSeconds is a jobRunWindow's duration (0 = unknown or invalid).
func windowSeconds(start, finish time.Time) float64 {
	if start.IsZero() || finish.IsZero() {
		return 0
	}
	if s := finish.Sub(start).Seconds(); s > 0 {
		return s
	}
	return 0
}

// buildStepNames maps each build container to the tenant-facing name of its
// phase, kept beside the containers themselves so a renamed phase cannot
// silently break the failure message's step attribution.
var buildStepNames = map[string]string{
	"clone":                "source checkout",
	cacheCheckPhase:        "build cache check",
	cacheRestorePhase:      "build cache restore",
	cachePurgePhase:        "build cache purge",
	"prepare-native-build": "build preparation",
	contextFilesContainer:  "secret file copy",
	nativeResolveContainer: "runtime version selection",
	buildkitPhase:          "docker build",
	pushContainer:          "image push",
	signContainer:          "image signing",
	cacheSavePhase:         "build cache save",
	sourcePackPhase:        "source upload",
	sourcePushPhase:        "source upload",
}

// A native build's buildkit phase is named for what failed in it: the tenant's
// build command, or the toolchain bex prepares around it.
const (
	nativeBuildCommandStep     = "build command"
	nativeBuildEnvironmentStep = "build environment"
	nativePublishStep          = "publish directory"
	nativeInstallStep          = "dependency installation"
)

// failureDetail reads the failing phase and its captured output tail off the
// failed build pod's container statuses — the FallbackToLogsOnError capture
// captureFailureTail arranges, which nothing read before w6/m123 — and, for
// the buildkit phase, whether it ran out of its memory (buildkitOutOfMemory,
// w33/m590) or, in a native build, failed fetching a toolchain bex supplies
// (platformFetchFailure). The resolve phase reports an image Docker Hub would
// not let it read the same way. It fills FailedStep, Tail, PlatformFetch,
// OOMKilled, MemoryLimit and ExitCode (failureExit), and Fault where the
// phase's exit says more than the Job's reason (ExitWaited). Best-effort by design: a reaped pod
// (Job TTL, a gone node) or a List error leaves them empty, and the caller's
// message must stand without them. When backoff spent a second attempt, the most recently
// finished failed container wins, among those that decide an attempt
// (decidesAttempt): a failed cache-save never names the failure, since its
// image push beside it decides the build (w33/m569), nor a push that never
// got an image, nor BuildKit once its image was built.
func failureDetail(o Options, pods []corev1.Pod) Observation {
	var (
		at     time.Time
		detail Observation
	)
	for i := range pods {
		for _, cs := range containerStatuses(&pods[i]) {
			t := cs.State.Terminated
			if !decidesAttempt(&pods[i], cs) || t.FinishedAt.Time.Before(at) {
				continue
			}
			at = t.FinishedAt.Time
			detail = Observation{FailedStep: cmp.Or(buildStepNames[cs.Name], cs.Name)}
			ran, said := phaseExit(t.Message)
			if cs.Name == nativeResolveContainer {
				_, said = cutRegistryWaited(said)
			}
			msg, failed := nativeCommandFailure(said)
			detail.Tail = execution.FailureTail(buildkitFailureSummary(msg))
			detail.ExitCode = failureExit(cs.Name, t, failed, ran)
			if t.ExitCode == ExitWaited {
				detail.Fault = FaultInfra // the Job failed on the tenant rule (buildPodFailurePolicy)
				if cs.Name == nativeResolveContainer {
					detail.PlatformFetch = rateLimitedFetch(said)
				}
			}
			if cs.Name != buildkitPhase {
				continue
			}
			if buildkitOutOfMemory(t) {
				detail.OOMKilled, detail.MemoryLimit = true, memoryLimit(&pods[i], cs.Name)
			}
			if o.Builder == BuilderNative {
				// A native build has no Dockerfile of the tenant's: its
				// BuildKit step runs their build command, or prepares bex's
				// toolchain around it (w4/m324).
				detail.FailedStep = cmp.Or(failed, nativeBuildEnvironmentStep)
				if !detail.OOMKilled {
					detail.PlatformFetch = platformFetchFailure(said)
				}
			}
		}
	}
	return detail
}

// buildkitOutOfMemory reports whether t, the buildkit phase's termination,
// is the build running out of its memory limit (w33/m590): the kernel killed
// the container (its reason OOMKilled, whatever its shell then exited with),
// or BuildKit reports that a build step it ran was killed with exit 137, which
// in a container whose steps have no limit of their own is the same kernel
// kill. bex's own phases run under limits bex chose, so their OOM kills are
// the platform's.
func buildkitOutOfMemory(t *corev1.ContainerStateTerminated) bool {
	if t.Reason == "OOMKilled" {
		return true
	}
	for _, m := range buildkitProcessFailure.FindAllStringSubmatch(t.Message, -1) {
		if m[2] == strconv.Itoa(exitKilled) {
			return true
		}
	}
	return false
}

// failureExit is the exit status a failed build reports as Render's
// failure.nonZeroExit (w6/396), read off the phase container that decided the
// attempt: 137 when the kernel killed it for memory; in the buildkit phase,
// the exit BuildKit reports for the process that failed, the tenant's build
// command or Dockerfile step, which is the status Render's own build
// container exits with; otherwise the container's own exit unless it is one
// of bex's reserved codes, which name a failure's class and not what exited.
// A phase that exited a class reads the exit of the command it ran, which its
// message reported as ran (phaseExit, w6/412): buildctl's for a Dockerfile
// BuildKit could not build outside a RUN (one that does not parse, a COPY of
// a missing file), as Render's BuildKit exits, git's for a clone that failed.
// A native static site's missing publish directory (step nativePublishStep)
// exits a code bex chose and reads none, and so does a class whose phase
// reported no command's exit.
func failureExit(name string, t *corev1.ContainerStateTerminated, step string, ran *int32) *int32 {
	if t.Reason == "OOMKilled" {
		return new(int32(exitKilled))
	}
	if name == buildkitPhase {
		if step == nativePublishStep {
			return nil
		}
		if m := buildkitProcessFailure.FindAllStringSubmatch(t.Message, -1); len(m) > 0 {
			if n, err := strconv.ParseInt(m[len(m)-1][2], 10, 32); err == nil && n != 0 {
				return new(int32(n))
			}
		}
	}
	switch t.ExitCode {
	case ExitTenantError, ExitTransient, ExitWaited:
		return ran
	case 0, exitImageNotBuilt:
		return nil
	}
	return new(t.ExitCode)
}

// memoryLimit is the memory limit of pod's container name as its spec set it
// ("8G"), or the build's own when the pod's spec does not say.
func memoryLimit(pod *corev1.Pod, name string) string {
	for _, list := range [2][]corev1.Container{pod.Spec.InitContainers, pod.Spec.Containers} {
		for i := range list {
			if limit := list[i].Resources.Limits.Memory(); list[i].Name == name && !limit.IsZero() {
				return limit.String()
			}
		}
	}
	return buildMemoryLimit
}

// buildkitProcessFailure is BuildKit's verdict on a failed RUN, which quotes
// the process with Go %q: `failed to solve: process "<args joined>" did not
// complete successfully: exit code: N`.
var buildkitProcessFailure = regexp.MustCompile(`(?:failed to solve: )?process ("(?:[^"\\]|\\.)*") did not complete successfully: exit code: ([0-9]+)`)

// buildkitNativeRunStep is BuildKit's step header for the native RUN, mount
// flags and all. The dockerfile frontend prints the exec form after its own
// unquoting, so it is not JSON: quotes and backslashes come out bare and a
// newline stays a literal \n, which a \n the command itself contains reads the
// same as. Group 1 is the command as printed. BuildKit's error summary ends
// the header with a colon (` > [stage-0 5/5] RUN …:`) and its progress log
// does not; group 2 keeps it.
var buildkitNativeRunStep = regexp.MustCompile(`(?m)` + regexp.QuoteMeta(nativeEnvRunMount) + `(?: --mount=\S+)* \["/bin/bash","-c","` +
	printedQuote(nativeEnvLoaderPrefix) +
	`(?:` + printedQuote(nativeStaticInstallStep) + `)?` +
	`(?:` + regexp.QuoteMeta(nativePublishCheckVar+"=") + `.*?` + printedQuote("\n"+nativePublishCheckHead) + `\S+` + printedQuote(nativePublishCheckTail) + `)?(.*)"\](:)?$`)

// printedQuote matches s as BuildKit prints it in a step header, where a
// newline is the two characters \n.
func printedQuote(s string) string {
	return regexp.QuoteMeta(strings.ReplaceAll(s, "\n", `\n`))
}

// nativeCommandFailure rewrites BuildKit's verdict on a native build's RUN
// into the tenant's own terms — "build command '<cmd>' exited with code N",
// and the step header to "RUN build command '<cmd>'" — so the failure summary
// names their command, not bex's env loader or secret mounts (w8/052). The
// verdict quotes the process with Go %q, so it names the command exactly; the
// header names it as BuildKit printed it. Any other process (a Dockerfile
// build's own RUN) is untouched. step names the failing step: the build
// command, a static site's dependency installation that ended the build
// before it (w41/m13), or the publish directory a static site's command did
// not leave (w8/291), whose message is then Render's sentence alone; "" for
// another. A build with no command (w6/m782) names none: its verdict reads
// "the build step exited with code N", the header stays BuildKit's, and step
// is "".
func nativeCommandFailure(msg string) (rewritten, step string) {
	msg = buildkitNativeRunStep.ReplaceAllStringFunc(msg, func(header string) string {
		if m := buildkitNativeRunStep.FindStringSubmatch(header); strings.TrimSpace(m[1]) != "" {
			return nativeCommandStep + m[1] + "'" + m[2]
		}
		return header // no build command to name (w6/m782)
	})
	rewritten = buildkitProcessFailure.ReplaceAllStringFunc(msg, func(match string) string {
		parts := buildkitProcessFailure.FindStringSubmatch(match)
		process, err := strconv.Unquote(parts[1])
		if err != nil {
			return match
		}
		script, ok := strings.CutPrefix(process, "/bin/bash -c ")
		if !ok {
			return match
		}
		command, ok := strings.CutPrefix(script, nativeEnvLoaderPrefix)
		if !ok {
			return match
		}
		command, installs := strings.CutPrefix(command, nativeStaticInstallStep)
		if installs && nativeStaticInstallFailedLine.MatchString(msg) {
			step = nativeInstallStep
			return fmt.Sprintf(nativeStaticInstallVerdict, parts[2])
		}
		checked := false
		if strings.HasPrefix(command, nativePublishCheckVar+"=") {
			if rest, ok := cutPublishCheck(command); ok {
				command, checked = rest, true
			}
		}
		if checked && parts[2] == nativePublishCheckExit && nativePublishMissingLine.MatchString(msg) {
			step = nativePublishStep
			return match
		}
		if strings.TrimSpace(command) == "" {
			// No build command ran (w6/m782): the step is bex's own
			// preparation, which failureDetail names the build environment.
			return fmt.Sprintf(nativeEmptyStepVerdict, parts[2])
		}
		step = nativeBuildCommandStep
		return fmt.Sprintf(nativeCommandVerdict, command, parts[2])
	})
	if step == nativePublishStep {
		if missing := nativePublishMissingLine.FindStringSubmatch(msg); missing != nil {
			return missing[1], step
		}
	}
	return rewritten, step
}

// The verdicts nativeCommandFailure puts in place of BuildKit's on a native
// RUN, formats of its exit: the build command's, or the step's when it had no
// command (w6/m782). A failed install's is nativeStaticInstallVerdict.
const (
	nativeCommandVerdict   = "build command '%s' exited with code %s"
	nativeEmptyStepVerdict = "the build step exited with code %s"
)

// nativeRunVerdict reports whether line is BuildKit's closing line on a native
// RUN once nativeCommandFailure has put it in the tenant's terms.
func nativeRunVerdict(line string) bool {
	verdict, ok := strings.CutPrefix(line, "error: ")
	return ok && slices.ContainsFunc([]string{nativeCommandVerdict, nativeEmptyStepVerdict, nativeStaticInstallVerdict}, func(format string) bool {
		head, _, _ := strings.Cut(format, "%s")
		return strings.HasPrefix(verdict, head)
	})
}

// nativePublishMissingLine finds the publish check's line in a transcript;
// group 1 is Render's sentence without the narration arrow.
var nativePublishMissingLine = regexp.MustCompile(`(?m)==> (` + regexp.QuoteMeta(nativePublishMissing) + `.*` + regexp.QuoteMeta(nativePublishMissingEnd) + `)$`)

// nativeStaticInstallFailedLine finds the install step's failure line in a
// transcript, in BuildKit's progress (`#23 1.204 …`) or its failure summary.
var nativeStaticInstallFailedLine = regexp.MustCompile(`(?m)^(?:#[0-9]+ )?[0-9]+\.[0-9]+ ` + nativeStaticInstallFailed + `$`)

// nativeCommandStep is how nativeCommandFailure renames the build command's
// RUN step, ahead of the command it quotes.
const nativeCommandStep = "RUN build command '"

var buildkitErrorLine = regexp.MustCompile(`^#[0-9]+ ERROR:`)

// buildkitElapsed is the elapsed-seconds stamp BuildKit puts before each line a
// step printed, in its progress and in its failure summary (`2.413 QA84`):
// three decimals under 10 s, two under 100 s and one after (progressui's
// trace.update), then a space. A line that opens with it is whole.
var buildkitElapsed = regexp.MustCompile(`^(?:[0-9]\.[0-9]{3}|[0-9]{2}\.[0-9]{2}|[0-9]{3,}\.[0-9])(?: |$)`)

// buildkitFailureSummary reduces a BuildKit plain-progress transcript of a
// failed step to what a tenant needs, said once (w4/477): the failing
// command's own output, then BuildKit's final verdict. BuildKit narrates the
// failure three times (the `#N ERROR:` progress line, the `------` block with
// its `> [step]` header, the closing `error:` line) after every earlier
// step's `#N DONE` bookkeeping, and the byte-tail would otherwise keep that
// bookkeeping. A transcript the phase's share of the message cut after its
// `#N ERROR:` line is read from what is left of the summary
// (cutBuildkitSummary). Output without that shape (git, push, buildpack, an
// OOM kill with no summary) is returned unchanged.
func buildkitFailureSummary(msg string) string {
	lines := strings.Split(strings.TrimSpace(msg), "\n")
	var errAt, open, closing = -1, -1, -1
	for i, l := range lines {
		switch {
		case errAt < 0 && buildkitErrorLine.MatchString(l):
			errAt = i
		case errAt >= 0 && l == "------":
			if open < 0 {
				open = i
			} else if closing < 0 {
				closing = i
			}
		}
	}
	if errAt < 0 {
		lines, open, closing = cutBuildkitSummary(msg)
	}
	if closing < 0 {
		return msg
	}
	body := lines[open+1 : closing]
	// The native RUN's verdict is nativeCommandFailure's, which a cut that
	// took the step's header leaves in place.
	native := nativeRunVerdict(lines[len(lines)-1])
	if len(body) > 0 && strings.HasPrefix(strings.TrimSpace(body[0]), "> [") {
		native = native || strings.Contains(body[0], "] "+nativeCommandStep) || strings.Contains(body[0], "] "+nativeEnvRunMount)
		body = body[1:]
	}
	// A native build step's output as it printed it: `QA84`, not `2.413 QA84`
	// (w4/m324, a residual of w4/485), without the static install's last
	// line, which is for the log filter (w8-routine/468, w41/m13). A
	// Dockerfile's own step keeps BuildKit's text.
	if native {
		for i, l := range body {
			body[i] = buildkitElapsed.ReplaceAllString(l, "")
		}
		body = slices.DeleteFunc(body, func(l string) bool {
			return l == nativeStaticInstallDone || l == nativeStaticInstallFailed
		})
	}
	out := append(append([]string{}, body...), lines[closing+1:]...)
	return strings.TrimSpace(strings.Join(out, "\n"))
}

// cutBuildkitSummary finds BuildKit's failure summary in msg, a transcript
// whose `#N ERROR:` line the phase's share of the pod's termination messages
// cut off (w41/033): BuildKit prints a native step's whole process, bex's
// env loader, install step and publish check around the command, in that
// line, in the summary's `> [step]` header and in its verdict, and in a pod
// of eight phases (1.5 KiB each) the cut often falls inside one of them.
// msg's first line is what the cut left of a longer one, and lines start
// after it, unless it opens with the stamp of a whole line of output. The
// summary still ends them: its closing `------`, then the verdict, BuildKit's
// last line. open is its opening `------`, or -1 when the cut took it, and
// closing is -1 when lines end any other way.
func cutBuildkitSummary(msg string) (lines []string, open, closing int) {
	if first, rest, _ := strings.Cut(msg, "\n"); !buildkitElapsed.MatchString(first) {
		msg = rest
	}
	lines = strings.Split(strings.TrimSpace(msg), "\n")
	open, closing = -1, -1
	if !strings.HasPrefix(lines[len(lines)-1], "error: ") {
		return lines, open, closing
	}
	for i := len(lines) - 2; i >= 0; i-- {
		if lines[i] != "------" {
			continue
		}
		if closing >= 0 {
			open = i
			break
		}
		closing = i
	}
	return lines, open, closing
}

// jobNameLabel is the label the Job controller stamps on every pod it creates.
const jobNameLabel = "job-name"

// pushContainer names the phase that pushes the built archive to the registry.
// It is the container BuildJob creates AND the one the push SLIs are read off
// (internal/build/signals.go), so the two must be the same string by
// construction rather than by coincidence.
const pushContainer = "push"

// signContainer names the phase that signs the pushed image when tenant image
// signing is on (w6/006). It is then the image's last phase (imagePhase).
const signContainer = "sign"

// buildQueued reports, from a listing of the Job's pods, whether its build is
// still waiting for capacity rather than doing work, and the scheduler's
// reason when it is.
//
// A failed List is reported as NOT queued: guessing "queued" on evidence the
// caller does not have would stall its clock. A List that SUCCEEDS and returns
// nothing is the opposite — positive proof that the Job has not materialised a
// pod yet — and is reported queued (w6/m95). Before that split the no-pods
// window fell in with the error case and surfaced as PhaseBuilding, which
// contradicts PhaseBuilding's own definition ("a pod is placed on a node") and
// let the control plane report a deploy as build_in_progress with nothing
// running underneath it. (The census gauges already made this call the same
// way for the no-pods window — see CountBuilds — because the gap between a
// Job's creation and its first pod is exactly the cold scale-from-zero wait
// the gauge exists to show.)
func buildQueued(pods []corev1.Pod, listErr error) (bool, string) {
	if listErr != nil {
		return false, ""
	}
	if len(pods) == 0 {
		return true, noBuildPodReason
	}
	if podsPlaced(pods) {
		return false, ""
	}
	return true, unschedulableReason(pods)
}

// noBuildPodReason explains the window this milestone made visible: the Job
// object exists but its controller has not created a pod for it — normally
// sub-second, indefinite when pod creation is being rejected (a namespace
// ResourceQuota, an admission webhook, a LimitRange the pod template violates).
// Worded for a tenant reading it on their deploy, since it reaches them.
const noBuildPodReason = "build job dispatched; waiting for its build pod to be created"

// listJobPods returns the pods one Job has created, across all of its attempts.
func listJobPods(ctx context.Context, cl client.Client, namespace, jobName string) ([]corev1.Pod, error) {
	var pods corev1.PodList
	if err := cl.List(ctx, &pods,
		client.InNamespace(namespace),
		client.MatchingLabels{jobNameLabel: jobName},
	); err != nil {
		return nil, fmt.Errorf("list pods for job %s: %w", jobName, err)
	}
	return pods.Items, nil
}

// podsPlaced reports whether any live attempt of a build has been bound to a
// node — the ONE definition of the queued/running boundary, shared by the App's
// Waiting phase and the census gauges so they can never disagree.
//
// "Placed on a node" is that boundary, NOT pod phase: the build starts with
// initContainers (the clone, the cache restore, and BuildKit too when it runs
// whole before the push), so a pod actively working reports phase Pending for
// much of its life, and reading phase would classify a healthy mid-build pod
// as queued. A pod with spec.nodeName set is consuming capacity and making
// progress; one the scheduler could not place is not. A spent attempt
// (Succeeded/Failed) says nothing about the current one.
func podsPlaced(pods []corev1.Pod) bool {
	for i := range pods {
		pod := &pods[i]
		if pod.Status.Phase == corev1.PodSucceeded || pod.Status.Phase == corev1.PodFailed {
			continue
		}
		if pod.Spec.NodeName != "" {
			return true
		}
	}
	return false
}

// unschedulableReason says why a build could not be placed (the controller
// prefixes "Waiting for build capacity: "), in the tenant's terms: which resources the scheduler found short ("not enough cpu, memory
// free"), never its raw verdict, whose node counts and taints describe the
// platform's layout (w6/084).
func unschedulableReason(pods []corev1.Pod) string {
	const waiting = "no build node has room for it yet"
	for i := range pods {
		pod := &pods[i]
		if pod.Status.Phase == corev1.PodSucceeded || pod.Status.Phase == corev1.PodFailed {
			continue
		}
		for _, cond := range pod.Status.Conditions {
			if cond.Type == corev1.PodScheduled && cond.Status == corev1.ConditionFalse && cond.Message != "" {
				if short := ScarceResources(cond.Message); len(short) > 0 {
					return waiting + " (not enough " + strings.Join(short, ", ") + " free)"
				}
				return waiting
			}
		}
	}
	return waiting
}

// ScarceResources lists the resources a scheduler verdict reports as short,
// in tenant-safe words. Shared by build and runtime stall messages.
func ScarceResources(scheduler string) []string {
	var short []string
	for _, verdict := range []struct{ needle, label string }{
		{"Insufficient cpu", "cpu"},
		{"Insufficient memory", "memory"},
		{"Insufficient ephemeral-storage", "ephemeral-storage"},
		{"Too many pods", "pods"},
	} {
		if strings.Contains(scheduler, verdict.needle) {
			short = append(short, verdict.label)
		}
	}
	return short
}

// BuildJob constructs the credential-separated source build Job for o. Its
// phases are strictly serial: clone -> build OCI archive -> push -> optional
// sign. Kubernetes gives each container a separate root filesystem and PID
// namespace, so tenant Dockerfile processes never coexist with clone, platform
// push, or signing credentials. Only an explicitly configured private-base
// pull credential enters BuildKit, and it grants no platform-repository write.
// emptyDirVolume and secretVolume are the two volume shapes every build Job
// mounts; the size limit is uniform so a build cannot fill a node's ephemeral
// storage regardless of which scratch volume it writes to.
func emptyDirVolume(name string) corev1.Volume {
	return boundedEmptyDirVolume(name, emptyDirSizeLimit)
}

func boundedEmptyDirVolume(name, sizeLimit string) corev1.Volume {
	return corev1.Volume{
		Name:         name,
		VolumeSource: corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{SizeLimit: mustSizeLimit(sizeLimit)}},
	}
}

func secretVolume(name, secretName string) corev1.Volume {
	return corev1.Volume{
		Name:         name,
		VolumeSource: corev1.VolumeSource{Secret: &corev1.SecretVolumeSource{SecretName: secretName}},
	}
}

// projectedSecretsVolume merges several Secrets' keys into one directory, as
// the runtime /etc/secrets volume does: how a build's packed secret files
// (NativeFilesSecrets) reach it as one set.
func projectedSecretsVolume(name string, secretNames []string) corev1.Volume {
	sources := make([]corev1.VolumeProjection, 0, len(secretNames))
	for _, secretName := range secretNames {
		sources = append(sources, corev1.VolumeProjection{Secret: &corev1.SecretProjection{
			LocalObjectReference: corev1.LocalObjectReference{Name: secretName}}})
	}
	return corev1.Volume{
		Name:         name,
		VolumeSource: corev1.VolumeSource{Projected: &corev1.ProjectedVolumeSource{Sources: sources}},
	}
}

// boundedSourceDir resolves a repo-relative directory inside the source
// mount, structurally containing traversal input (path.Clean under a rooted
// prefix) — the shared rule for RootDir and DockerContext.
func boundedSourceDir(dir string) string {
	if clean := strings.TrimPrefix(path.Clean("/"+dir), "/"); clean != "." && clean != "" {
		return path.Join(sourceMount, clean)
	}
	return sourceMount
}

// buildctlRecipeArgs is where the build's Dockerfile and its inputs come
// from: the preparer's generated recipe, env bundle, secret files and (for a
// service) native-init for a native build; the repository's own
// Dockerfile and build secrets otherwise.
func buildctlRecipeArgs(o Options, dockerfileDir string) []string {
	if o.Builder != BuilderNative {
		args := []string{"--local", "dockerfile=" + execution.KubernetesLiteral(dockerfileDir)}
		if o.DockerfilePath != "" {
			args = append(args, "--opt", "filename="+execution.KubernetesLiteral(o.DockerfilePath))
		}
		args = append(args, dockerBuildSecretArgs(o)...)
		return append(args, managedOIDCSecretArgs(o)...)
	}
	args := []string{
		"--local", "dockerfile=/native",
		"--opt", "filename=Dockerfile",
		"--secret", "id=render-env,src=/native/render-env",
	}
	for i, name := range o.NativeFiles {
		ids := nativeFileSecretIDs(o, i, name)
		if len(ids) == 1 {
			args = append(args, "--secret", "id="+ids[0]+",src=/native/files/"+name)
			continue
		}
		for p, id := range ids {
			args = append(args, "--secret", fmt.Sprintf("id=%s,src=%s/%s/%d", id, nativeFilePartsDir, name, p))
		}
	}
	args = append(args, managedOIDCSecretArgs(o)...)
	if nativeServingInit(o) {
		args = append(args,
			"--local", nativeInitContext+"="+nativeInitDir,
			"--opt", "context:"+nativeInitContext+"=local:"+nativeInitContext,
		)
	}
	return args
}

// appNamespaceDNS gives a build that runs outside its App's namespace that
// namespace's DNS search path, so the bare `<slug>` a fromService host/hostport
// injects resolves in the build as it does at runtime (docs/ADR041 D2,
// w9/m495). BuildKit's RUN steps inherit the pod's resolv.conf. It adds a name
// only: what the build may reach is decided by the operator's build-reach
// NetworkPolicies.
func appNamespaceDNS(o Options) *corev1.PodDNSConfig {
	if o.AppNamespace == "" || o.AppNamespace == o.Namespace {
		return nil
	}
	return &corev1.PodDNSConfig{Searches: []string{o.AppNamespace + ".svc.cluster.local"}}
}

func BuildJob(o Options, image string) *batchv1.Job {
	buildkitImage := cmp.Or(o.BuildkitImage, defaultBuildkitImage)
	gitImage := cmp.Or(o.GitImage, defaultGitImage)
	pushImage := cmp.Or(o.PushImage, defaultPushImage)
	signImage := cmp.Or(o.SignImage, defaultSignImage)

	// The Dockerfile keeps resolving against RootDir even when DockerContext
	// moves the build context — Docker's own context-vs-dockerfile split, and
	// Render's dockerContext semantics (repo-root-relative, independent of
	// rootDir). A native build reads the whole repository (nativeContextDir).
	dockerfileDir := boundedSourceDir(o.RootDir)
	contextDir := dockerContextDir(o)
	if o.Builder == BuilderNative {
		contextDir = nativeContextDir(o)
	}
	args := append([]string{
		"build",
		"--frontend", "dockerfile.v0",
		"--local", "context=" + execution.KubernetesLiteral(contextDir),
		"--output", imageOutput,
	}, buildctlRecipeArgs(o, dockerfileDir)...)
	// The image carries the commit it was built from as its OCI revision label,
	// which the operator reads back as RENDER_GIT_COMMIT for whichever image a
	// release runs, and the build sees it as Render's build-time variable
	// (w5/m148). It is a git object id, passed positionally.
	buildkitScript := revisionStamp + `bex_run buildctl-daemonless.sh "$@"`
	cache := o.cacheBackend()
	// The layer cache's export is the wrapper's to add (buildctlWrapper): a
	// solve of its own after a native build's push (w22/m1174), the image's
	// own ahead of a Dockerfile build's, as Render's log shows (w22/117). Its
	// import is added here: clear-cache rebuilds still export a fresh cache but
	// must not import prior layers (w7/m88), so the import stanza is omitted
	// entirely, and an empty volume cannot become a spurious --import-cache
	// error either.
	if cache != cacheOff && !o.SkipCacheImport {
		// The import is added by the phase itself rather than here, because
		// whether there IS a cache is only known at run time: the restore phase
		// leaves the volume empty on a first build or a registry miss, and
		// pointing --import-cache at an empty layout is an error. Appending to
		// "$@" keeps every value a discrete positional parameter, so nothing is
		// spliced into shell text (the rule classifyPrelude documents).
		buildkitScript = `if ` + layerCacheToImport(o) + `; then
  set -- "$@" --import-cache "type=local,src=` + cacheInMount + `"
fi
` + buildkitScript
	}
	// A native build keeps $XDG_CACHE_HOME through solves of its own around
	// the image's (xdgcache.go).
	if o.xdgCache() {
		buildkitScript = xdgBuildkitSetup + buildkitScript
	}
	// buildctl-daemonless.sh runs every solve through the wrapper, which says
	// when the image is whole (solves.go).
	buildkitScript = nativeReadyStart(o) + credentialHelperSetup(o.PullRegistry) + buildctlWrapperSetup(o) + buildkitScript

	// A Dockerfile build's env vars and secret files are assembled in the
	// container itself so no Secret-backed value enters the Job spec (w1/m178).
	var dockerLiterals []corev1.EnvVar
	oidcVolume := buildOIDCVolume(o)
	usesDockerBuildInputs := o.Builder != BuilderNative && (len(o.NativeFilesSecrets) > 0 || oidcVolume != nil)
	if o.Builder != BuilderNative {
		dockerLiterals = BuildLiterals(o.BuildEnv)
		// A Dockerfile build keeps BuildKit's output, as Render's log does,
		// but the image export's `sending tarball` lines (w22/127).
		buildkitScript = dockerfileLogDisplay + dockerBuildInputsScript(o, dockerLiterals) + buildkitScript
	} else {
		// A native build's log reads like Render's: the command, its output,
		// and the verdict (w4/m324). What its export cost goes to the operator
		// (w33/m571).
		buildkitScript = nativeSourceContext + nativeLogDisplay + nativeBaseAnnotationsStamp + buildkitScript + nativeExportReport
	}

	// Keep BuildKit's default OCI process sandbox enabled; the Pod user namespace
	// (spec.hostUsers=false) scopes the capabilities it needs without exposing
	// host-root capabilities outside the pod.
	buildkitdFlags := ""
	if o.RegistryConfig {
		buildkitdFlags = "--config " + dockerConfigMount + "/buildkitd.toml"
	}
	var env []corev1.EnvVar
	if buildkitdFlags != "" {
		env = []corev1.EnvVar{{Name: "BUILDKITD_FLAGS", Value: buildkitdFlags}}
	}
	if o.Builder != BuilderNative {
		env = append(env, dockerBuildInputsEnv(o, dockerLiterals)...)
	} else {
		env = append(env, nativeBuildkitEnv(o)...)
	}

	deadline := int64(BuildTimeout / time.Second)
	// Two attempts for an UNCLASSIFIED failure only: podFailurePolicy fails a
	// tenant-classified failure outright, so the extra attempt is spent only
	// where a retry can change the outcome (docs/ADR060 D2).
	backoff := int32(2)
	ttl := int32(3600) // reap the finished Job after an hour

	volumes := []corev1.Volume{emptyDirVolume(sourceVolume), emptyDirVolume("output")}
	if cache != cacheOff {
		volumes = append(volumes, boundedEmptyDirVolume(cacheOutVolume, cacheEmptyDirSizeLimit))
		if !o.SkipCacheImport {
			volumes = append(volumes, boundedEmptyDirVolume(cacheInVolume, cacheEmptyDirSizeLimit))
		}
	}
	if o.PushSecret != "" {
		volumes = append(volumes, secretVolume("push-registry-cred", o.PushSecret))
	}
	if o.PullSecret != "" {
		volumes = append(volumes, secretVolume("pull-registry-cred", o.PullSecret))
	}
	if o.Builder == BuilderNative {
		volumes = append(volumes, emptyDirVolume("native-build"))
	}
	if oidcVolume != nil {
		volumes = append(volumes, *oidcVolume)
	}
	if o.RuntimeEnvSecret != "" {
		volumes = append(volumes, secretVolume(runtimeEnvVolume, o.RuntimeEnvSecret))
	}
	if len(o.NativeFilesSecrets) > 0 {
		volumes = append(volumes, projectedSecretsVolume(secretFilesVolume, o.NativeFilesSecrets))
	}
	if usesDockerBuildInputs {
		volumes = append(volumes, emptyDirVolume(buildInputsVolume))
	}

	clone := buildCloneContainer(o, gitImage)

	// BuildKit receives the checked-out tree and writes an OCI archive. It has no
	// clone, platform push, or signing credential.
	// Tenant code, so it classifies. Args stay positional (see classifyPrelude).
	// It says it is running before it does anything that can fail, so the
	// phases beside it see it end however it ends (buildkitAlive).
	buildkit := corev1.Container{
		Name:    buildkitPhase,
		Image:   buildkitImage,
		Command: []string{"sh", "-eu", "-c", classifyPrelude + buildkitAlive + buildkitScript, "bex-buildkit"},
		Args:    args,
		Env:     env,
		VolumeMounts: []corev1.VolumeMount{
			{Name: sourceVolume, MountPath: sourceMount, ReadOnly: true},
			{Name: "output", MountPath: outputMount},
		},
		// These capabilities are confined to the Pod user namespace
		// (spec.hostUsers=false), so BuildKit can mount snapshots and create nested
		// namespaces without acquiring the corresponding powers on the node.
		// Unconfined seccomp/AppArmor remains scoped to this one container; the
		// default OCI worker process sandbox still isolates Dockerfile RUN PIDs.
		SecurityContext: &corev1.SecurityContext{
			RunAsUser:                new(int64(0)),
			RunAsGroup:               new(int64(0)),
			AllowPrivilegeEscalation: new(true),
			Capabilities: &corev1.Capabilities{Add: []corev1.Capability{
				"AUDIT_WRITE", "CHOWN", "DAC_OVERRIDE", "FOWNER", "FSETID",
				"KILL", "MKNOD", "NET_ADMIN", "NET_BIND_SERVICE", "NET_RAW",
				"SETFCAP", "SETGID", "SETPCAP", "SETUID", "SYS_ADMIN", "SYS_CHROOT",
			}},
			SeccompProfile: &corev1.SeccompProfile{
				Type: corev1.SeccompProfileTypeUnconfined,
			},
		},
		Resources: corev1.ResourceRequirements{
			Requests: corev1.ResourceList{
				corev1.ResourceCPU:              resource.MustParse(buildCPURequest),
				corev1.ResourceMemory:           resource.MustParse(buildMemoryRequest),
				corev1.ResourceEphemeralStorage: resource.MustParse(buildEphemeralRequest),
			},
			Limits: corev1.ResourceList{
				corev1.ResourceCPU:              resource.MustParse(buildCPULimit),
				corev1.ResourceMemory:           resource.MustParse(buildMemoryLimit),
				corev1.ResourceEphemeralStorage: resource.MustParse(buildEphemeralLimit),
			},
		},
	}
	if o.Builder == BuilderNative {
		buildkit.VolumeMounts = append(buildkit.VolumeMounts, corev1.VolumeMount{Name: "native-build", MountPath: "/native"})
	} else {
		if o.RuntimeEnvSecret != "" {
			buildkit.VolumeMounts = append(buildkit.VolumeMounts, corev1.VolumeMount{Name: runtimeEnvVolume, MountPath: dockerBuildEnvMount, ReadOnly: true})
		}
		if len(o.NativeFilesSecrets) > 0 {
			buildkit.VolumeMounts = append(buildkit.VolumeMounts, corev1.VolumeMount{Name: secretFilesVolume, MountPath: dockerBuildFilesMount, ReadOnly: true})
		}
		if usesDockerBuildInputs {
			buildkit.VolumeMounts = append(buildkit.VolumeMounts, corev1.VolumeMount{Name: buildInputsVolume, MountPath: dockerBuildInputsMount})
		}
		if oidcVolume != nil {
			mountBuildOIDC(&buildkit, managedOIDCFiles(o))
		}
	}
	if cache != cacheOff {
		if !o.SkipCacheImport {
			buildkit.VolumeMounts = append(buildkit.VolumeMounts,
				corev1.VolumeMount{Name: "cache-in", MountPath: cacheInMount, ReadOnly: true},
			)
		}
		buildkit.VolumeMounts = append(buildkit.VolumeMounts,
			corev1.VolumeMount{Name: "cache-out", MountPath: cacheOutMount},
		)
	}
	mountRegistryCred(&buildkit, "pull-registry-cred", o.PullSecret)
	withBuildctlWrapper(&buildkit)
	volumes = withXDGBuildkit(o, &buildkit, volumes)
	volumes = withNativeReady(o, &buildkit, volumes)

	pusher := corev1.Container{
		Name:    pushContainer,
		Image:   pushImage,
		Command: []string{"sh", "-c", dockerfilePush, pushContainer},
		// Whole-blob retry, deliberately not chunked-upload resume: resume paths
		// are where registries historically corrupt uploads (docs/ADR060 D4).
		Args:            skopeoCopyArgs(o, "oci-archive:"+outputMount+"/image.tar", "docker://"+image, "--retry-times", "3"),
		VolumeMounts:    []corev1.VolumeMount{outputReadOnly},
		SecurityContext: execution.RestrictedContainerSecurityContext(),
		Resources:       pushPhaseResources(),
	}
	if o.Builder == BuilderNative {
		pusher.Command = []string{"sh", "-c", nativePushNarration, pushContainer}
	}
	mountRegistryCred(&pusher, "push-registry-cred", o.PushSecret)
	volumes = withPushState(&buildkit, &pusher, volumes)

	cacheCheck, cacheIn, cacheSave := cachePhases(o, cache, pushImage)
	podSpec := corev1.PodSpec{
		// No legacy Docker-link env vars (w4/m123) — the build — runs tenant Dockerfile/buildpack code.
		EnableServiceLinks: new(false),
		RestartPolicy:      corev1.RestartPolicyNever,
		// A stopped build stops now (w8/412): see stopGraceSeconds.
		TerminationGracePeriodSeconds: new(int64(stopGraceSeconds)),
		InitContainers:                buildInitContainers(o, clone, cacheCheck, cacheIn, gitImage),
		DNSConfig:                     appNamespaceDNS(o),
	}
	placeBuildkit(&podSpec, o, buildkit, pusher)
	execution.HardenPod(&podSpec)
	execution.TolerateBuildPool(&podSpec)
	// A toleration lets a build onto the build nodes and does not send it
	// there: the scheduler packs, so with room on a serving node it chose that
	// one, whose missing ready copy the pod then waited 90 seconds for
	// (w33/m984). The weights put a large build node first, then any build
	// node, over the packing scores. Neither is required: with every build
	// node full or gone, and on a cluster without the labels, a build runs on
	// another tenant node.
	podSpec.Affinity = &corev1.Affinity{NodeAffinity: &corev1.NodeAffinity{
		PreferredDuringSchedulingIgnoredDuringExecution: []corev1.PreferredSchedulingTerm{
			preferNodes(100, buildNodeLabel), preferNodes(50, buildLargeNodeLabel),
		},
	}}

	podSpec.SecurityContext.FSGroup = new(int64(0))
	// No safe-to-evict pin: buildPodFailurePolicy absorbs eviction rather than
	// preventing it, so pinning would only block node consolidation.
	annotations := map[string]string{
		"container.apparmor.security.beta.kubernetes.io/buildkit": "unconfined",
	}
	// Tenant-image signing (w6/006): when a signing key Secret is configured, the
	// build+push moves to an initContainer and a cosign container signs the pushed
	// image as the main container. k8s runs initContainers → containers
	// sequentially, so cosign only runs after a successful push — no sh -c wrapping
	// of the build (the validated context string stays a discrete container arg).
	if o.SignKeySecret != "" {
		sign := corev1.Container{
			Name:    signContainer,
			Image:   signImage,
			Command: []string{"cosign"},
			Args: []string{
				"sign", "--yes", "--tlog-upload=false", "--allow-http-registry",
				"--key", "/keys/cosign.key", image,
			},
			Env: []corev1.EnvVar{{
				Name: "COSIGN_PASSWORD",
				ValueFrom: &corev1.EnvVarSource{SecretKeyRef: &corev1.SecretKeySelector{
					LocalObjectReference: corev1.LocalObjectReference{Name: o.SignKeySecret},
					Key:                  "cosign.password",
				}},
			}},
			VolumeMounts:    []corev1.VolumeMount{{Name: "cosign-key", ReadOnly: true, MountPath: "/keys"}},
			SecurityContext: execution.RestrictedContainerSecurityContext(),
			Resources: corev1.ResourceRequirements{
				Requests: corev1.ResourceList{
					corev1.ResourceCPU:              resource.MustParse("100m"),
					corev1.ResourceMemory:           resource.MustParse("128Mi"),
					corev1.ResourceEphemeralStorage: resource.MustParse(lightEphemeralRequest),
				},
				Limits: corev1.ResourceList{
					corev1.ResourceCPU:              resource.MustParse("1"),
					corev1.ResourceMemory:           resource.MustParse("512Mi"),
					corev1.ResourceEphemeralStorage: resource.MustParse(lightEphemeralLimit),
				},
			},
		}
		mountRegistryCred(&sign, "push-registry-cred", o.PushSecret)
		podSpec.InitContainers = append(podSpec.InitContainers, pusher)
		podSpec.Containers = []corev1.Container{sign}
		volumes = append(volumes, corev1.Volume{
			Name:         "cosign-key",
			VolumeSource: corev1.VolumeSource{Secret: &corev1.SecretVolumeSource{SecretName: o.SignKeySecret}},
		})
	}
	// Storing the cache comes after the push, or beside it, not before it:
	// cache-save starts once BuildKit has exported the cache, which it does
	// once the push has ended, or ahead of both when it runs whole before them
	// (solves.go). It is off the deploy's critical path: EnsureBuild
	// reports the build succeeded once the image phase exits 0 (w33/m569), not
	// when the Job is Complete, which waits for every regular container. A
	// cache larger than the image (the normal case under mode=max) kept a
	// release 70 s past its `Build successful` before. The pod still holds its
	// build slot until cache-save exits, and the next build restores what it
	// stored.
	if cacheSave != nil {
		podSpec.Containers = append(podSpec.Containers, *cacheSave)
	}
	// Must run AFTER the layout and signing blocks above, which move BuildKit
	// and the push phase into InitContainers and replace Containers wholesale
	// — applying it any earlier silently misses those phases.
	shareBuildRequests(&podSpec)
	captureFailureTail(&podSpec)
	endPhasesOnStop(&podSpec)
	podSpec.Volumes = volumes

	return &batchv1.Job{
		ObjectMeta: metav1.ObjectMeta{
			Name:        JobName(o.Name, o.Revision),
			Namespace:   o.Namespace,
			Labels:      buildJobLabels(o),
			Annotations: staticCarrierAnnotations(o),
		},
		Spec: batchv1.JobSpec{
			BackoffLimit:            &backoff,
			PodFailurePolicy:        buildPodFailurePolicy(cacheSave != nil),
			ActiveDeadlineSeconds:   &deadline,
			TTLSecondsAfterFinished: &ttl,
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{
					Labels:      buildJobLabels(o),
					Annotations: annotations,
				},
				Spec: podSpec,
			},
		},
	}
}

// preferNodes is a preference for the nodes that carry label.
func preferNodes(weight int32, label string) corev1.PreferredSchedulingTerm {
	return corev1.PreferredSchedulingTerm{Weight: weight, Preference: corev1.NodeSelectorTerm{
		MatchExpressions: []corev1.NodeSelectorRequirement{{Key: label, Operator: corev1.NodeSelectorOpExists}},
	}}
}

// buildInitContainers assembles a build pod's sequential init phases in order,
// all ahead of BuildKit: optional pre-clone cache-check (w6/222), clone,
// optional post-clone cache-restore/purge (so a bad ref never downloads the
// cache), native preparer/resolver, and Dockerfile context-file copy.
func buildInitContainers(o Options, clone corev1.Container, cacheCheck, cacheIn *corev1.Container, gitImage string) []corev1.Container {
	init := make([]corev1.Container, 0, 6)
	if cacheCheck != nil {
		init = append(init, *cacheCheck)
	}
	init = append(init, clone)
	if cacheIn != nil {
		init = append(init, *cacheIn)
	}
	if o.Builder == BuilderNative {
		init = append(init, nativeBuildPreparer(o))
		if o.NativeResolverImage != "" {
			init = append(init, nativeVersionResolver(o))
		}
	}
	if copiesContextFiles(o) {
		init = append(init, dockerContextFilesStep(o, gitImage))
	}
	return init
}

// cachePhases are the backend's cache phases: an optional pre-clone check (S3
// restore only, w6/222), the restore/purge ahead of BuildKit and the save
// beside the push, or none with the cache off. A clear rebuild swaps the
// restore for a best-effort purge of the prior cache, so later normal deploys
// cannot warm from layers it was asked to discard (w7/m88).
func cachePhases(o Options, cache cacheBackend, pushImage string) (check, in, save *corev1.Container) {
	switch {
	case cache == cacheS3 && o.SkipCacheImport:
		return nil, new(s3CachePurgeContainer(o)), new(s3CacheSaveContainer(o))
	case cache == cacheS3:
		return new(s3CacheCheckContainer(o)), new(s3CacheRestoreContainer(o)), new(s3CacheSaveContainer(o))
	case cache == cacheRegistry && o.SkipCacheImport:
		return nil, new(cachePurgeContainer(o, pushImage)), new(cacheSaveContainer(o, pushImage))
	case cache == cacheRegistry:
		return nil, new(cacheRestoreContainer(o, pushImage)), new(cacheSaveContainer(o, pushImage))
	}
	return nil, nil, nil
}

// cacheBestEffort wraps a cache phase so it can never fail the build. ADR060
// D3's invariant is that cache loss changes only speed, and both directions can
// fail for reasons that say nothing about the build: a first build has no cache
// to restore, and a cache store can lose a race with registry GC or retention.
// Swallowing the status keeps the reason in the build log — which the tenant
// sees — while leaving the phase's exit code clean. Arguments stay in "$@" as
// discrete positional parameters, never spliced into the script text.
const cacheBestEffort = skopeoQuiet + `bex_skopeo "$@" >/dev/null || echo "bex: build cache step failed; continuing (the cache affects speed, never results)" >&2`

// cacheRestoreBestEffort additionally clears the destination. A restore that
// dies part-way can leave a layout whose index.json is present and whose blobs
// are not — which the import guard's "is there an index?" test would accept, and
// which is a different case from the corrupt-index one that was measured safe.
// Removing the remains turns an ambiguous half-cache into the well-tested
// no-cache path.
const cacheRestoreBestEffort = skopeoQuiet + `bex_skopeo "$@" >/dev/null || { rm -rf ` + cacheInMount + `/* ` + cacheInMount + `/.[!.]*; echo "bex: no usable build cache; building clean" >&2; }`

// cachePurgeBestEffort deletes the App's cache tag. Missing tags and transient
// registry errors must not fail a clear-cache rebuild — the rebuild already
// skips import, so a purge miss only means a later normal deploy may still see
// an older tag until this Job's cache-save replaces it.
const cachePurgeBestEffort = skopeoQuiet + `bex_skopeo "$@" >/dev/null || echo "bex: build cache purge skipped; continuing (clear rebuild does not import)" >&2`

// skopeoCopyArgs assembles one credential-isolated registry copy. The
// TLS-verification flag is derived from which SIDE is the registry rather than
// passed in, so a future phase cannot be given --dest-tls-verify where it needed
// --src-. Only the cluster-local endpoint may skip verification: the credential
// travels with the request, so an external registry must stay authenticated
// (.pm/w1/046.md F11).
func skopeoCopyArgs(o Options, src, dst string, flags ...string) []string {
	args := append([]string{"copy"}, flags...)
	if registry.ClusterLocal(o.Registry) {
		if strings.HasPrefix(dst, "docker://") {
			args = append(args, "--dest-tls-verify=false")
		} else {
			args = append(args, "--src-tls-verify=false")
		}
	}
	if o.PushSecret != "" {
		args = append(args, "--authfile", dockerAuthFile)
	}
	return append(args, src, dst)
}

// skopeoDeleteArgs assembles a credential-isolated registry delete for the
// clear-cache purge phase. Cluster-local registries skip TLS verification the
// same way copies do.
func skopeoDeleteArgs(o Options, ref string) []string {
	args := []string{"delete"}
	if registry.ClusterLocal(o.Registry) {
		args = append(args, "--tls-verify=false")
	}
	if o.PushSecret != "" {
		args = append(args, "--authfile", dockerAuthFile)
	}
	return append(args, ref)
}

// sourceStepResources is the budget of a step that only reads and writes the
// checkout: the clone, and the copy of a Dockerfile build's secret files into
// its context. Shared so the copy asks for no more than the clone does, and
// the pod's effective request stays the clone's.
//
// Both are init steps ahead of BuildKit in a pod that already reserves the
// build's CPUs, so their limit is the build's: under 500m the clone was
// throttled in 75% of its periods on every deploy's critical path (w22/092).
// Their memory is sourceMemoryLimit for the page cache.
func sourceStepResources() corev1.ResourceRequirements {
	return corev1.ResourceRequirements{
		Requests: corev1.ResourceList{
			corev1.ResourceCPU:              resource.MustParse("50m"),
			corev1.ResourceMemory:           resource.MustParse("64Mi"),
			corev1.ResourceEphemeralStorage: resource.MustParse(buildEphemeralRequest),
		},
		Limits: corev1.ResourceList{
			corev1.ResourceCPU:              resource.MustParse(buildCPULimit),
			corev1.ResourceMemory:           resource.MustParse(sourceMemoryLimit),
			corev1.ResourceEphemeralStorage: resource.MustParse(buildEphemeralLimit),
		},
	}
}

// pushPhaseResources is the budget every credentialed skopeo phase runs under.
// Shared rather than repeated because kubelet charges a mounted OCI layout to
// whichever container reads it: if the image push and the cache phases drifted
// apart, a tune to one would leave the others evictable mid-transfer.
func pushPhaseResources() corev1.ResourceRequirements {
	return corev1.ResourceRequirements{
		Requests: corev1.ResourceList{
			corev1.ResourceCPU:              resource.MustParse("100m"),
			corev1.ResourceMemory:           resource.MustParse("128Mi"),
			corev1.ResourceEphemeralStorage: resource.MustParse(pushEphemeralRequest),
		},
		Limits: corev1.ResourceList{
			corev1.ResourceCPU:              resource.MustParse("1"),
			corev1.ResourceMemory:           resource.MustParse("512Mi"),
			corev1.ResourceEphemeralStorage: resource.MustParse(pushEphemeralLimit),
		},
	}
}

// cacheRestoreContainer fetches this App's layer cache into a local OCI layout
// for BuildKit to import. It runs skopeo — not BuildKit — precisely so the
// container that later executes tenant-authored RUN steps never holds a
// credential for the platform registry (docs/ADR060 D3).
//
// The destination carries cacheLayoutTag for the reason recorded on that
// constant: an untagged layout is one BuildKit reads no cache from, silently.
//
// No --retry-times here, unlike the push: "there is no cache yet" is the normal
// first-build case and must stay fast, and skopeo does not retry a 404 anyway.
func cacheRestoreContainer(o Options, image string) corev1.Container {
	return restoreOnBuildCPUs(cachePhase(o, cacheRestorePhase, image, cacheRestoreBestEffort,
		skopeoCopyArgs(o, "docker://"+o.CacheRef(), "oci:"+cacheInMount+":"+cacheLayoutTag, "--all"),
		corev1.VolumeMount{Name: cacheInVolume, MountPath: cacheInMount}))
}

// cachePurgeContainer best-effort deletes this App's registry cache tag before
// a clear-cache rebuild. It is the credentialed twin of cache-restore: BuildKit
// still never holds the credential. A missing tag is success (first clear, or
// a prior purge already landed).
func cachePurgeContainer(o Options, image string) corev1.Container {
	return cachePhase(o, cachePurgePhase, image, cachePurgeBestEffort,
		skopeoDeleteArgs(o, "docker://"+o.CacheRef()))
}

// cacheSaveContainer stores the layer cache BuildKit exported, once it has
// (awaitCache). Whole-blob retry matches the image push for the same reason
// (docs/ADR060 D4).
func cacheSaveContainer(o Options, image string) corev1.Container {
	return cachePhase(o, cacheSavePhase, image, awaitCache+cacheBestEffort,
		skopeoCopyArgs(o, "oci:"+cacheOutMount, "docker://"+o.CacheRef(), "--retry-times", "3", "--all"),
		corev1.VolumeMount{Name: cacheOutVolume, MountPath: cacheOutMount, ReadOnly: true}, outputReadOnly)
}

// cachePhase is the shape credentialed cache helpers share: a best-effort skopeo
// invocation holding the same output-repository credential the image push holds
// and nothing else. Optional mounts are for restore/save only (purge needs none).
func cachePhase(o Options, name, image, script string, args []string, mounts ...corev1.VolumeMount) corev1.Container {
	c := cachePhaseShape(name, image, shellPhase(name, script), mounts)
	// The timeout is a skopeo GLOBAL flag, so it precedes the subcommand.
	c.Args = append([]string{"--command-timeout", cacheCommandTimeout}, args...)
	mountRegistryCred(&c, "push-registry-cred", o.PushSecret)
	return c
}

// sourcePathChecks names the checkout paths the build will read, so the clone
// step can refuse a missing one in the tenant's own terms (w8/053) instead of
// BuildKit's "invalid local: resolve : lstat /source/…" (a missing Dockerfile
// in the lines Render's BuildKit logs for it, w8/404), and one that is a link
// out of the checkout (w21/m411) before any later step enters it. Each pair is the
// display path (repo-relative, as configured) and the bounded mount path the
// build actually uses; both travel as env, never spliced into the script.
func sourcePathChecks(o Options) []corev1.EnvVar {
	var env []corev1.EnvVar
	add := func(key, display, mounted string) {
		env = append(env, corev1.EnvVar{Name: key, Value: execution.KubernetesLiteral(display)}, corev1.EnvVar{Name: key + "_PATH", Value: execution.KubernetesLiteral(mounted)})
	}
	if rel := repoRelative(o.RootDir); rel != "" {
		add("BEX_ROOT_DIR", rel, boundedSourceDir(o.RootDir))
	}
	if rel := repoRelative(o.DockerContext); rel != "" {
		add("BEX_DOCKER_CONTEXT", rel, boundedSourceDir(o.DockerContext))
	}
	if o.Builder != BuilderNative && o.Builder != BuilderBuildpack {
		dockerfile := cmp.Or(o.DockerfilePath, "Dockerfile")
		add("BEX_DOCKERFILE", repoRelative(path.Join(o.RootDir, dockerfile)), boundedSourceDir(path.Join(o.RootDir, dockerfile)))
		// The name Render's BuildKit log gives a missing one: the path as
		// configured, so `./Dockerfile` reads `Dockerfile` (w8/404).
		env = append(env, corev1.EnvVar{Name: "BEX_DOCKERFILE_NAME", Value: execution.KubernetesLiteral(repoRelative(dockerfile))})
	}
	return env
}

// repoRelative is a configured path as the repository names it ("" for root).
func repoRelative(dir string) string {
	if clean := strings.TrimPrefix(path.Clean("/"+dir), "/"); clean != "." {
		return clean
	}
	return ""
}

// cloneGitLimit bounds each Git LFS download of the clone step: the checkout
// of the fetched commit and each submodule's update (execution.GitWithin,
// w41/m12). A refused credential or a stalled download ends there instead of
// at the Job's two-hour deadline. Twenty minutes downloads the build's whole
// 16 GB of disk at 14 MB/s, well under what one of GitHub's LFS downloads
// gives, so a large, steady download finishes.
const cloneGitLimit = 20 * time.Minute

// cloneSubmodules classifies a submodule fetch like the parent's and refuses
// a crafted path as tenant input. The time limit's line reads as transient.
var cloneSubmodules = execution.GitSubmoduleUpdate(cloneGitLimit,
	func(command string) string { return "bex_run " + command },
	func(message string) string {
		return `bex_fail ` + fmt.Sprint(ExitTenantError) + ` "` + message + `"`
	},
)

// cloneCheckout checks the fetched commit out with the fetch's options, so
// its Git LFS files download with the clone's credential, over HTTPS, as
// Render's clone downloads them (w41/m12), and git's progress meters reach
// the build log as Render's do (w41/025). An LFS failure retrying cannot
// change (over the quota, a missing object, access refused) is the tenant's
// and fails the Job at once; a network fault or the time limit is retried.
// Any other failure keeps git's own words, less its meters, and its status
// (w6/m771).
var cloneCheckout = execution.GitLFSCheckout(cloneGitLimit,
	`bex_fail `+fmt.Sprint(ExitTenantError)+` "$bex_lfs_said"`,
	`bex_fail `+fmt.Sprint(ExitTransient)+` "$bex_lfs_said"`,
	`bex_fail "$bex_checkout_rc" "$bex_said"`)

// cloneFail defines bex_fail, the clone step's refusal after its fetch: exit
// with $1, saying each further argument as a line on stderr and as the step's
// termination message. The kubelet otherwise falls back to the log's tail,
// which opens with Render's clone lines (w6/m771), and the deploy's failure
// reason would carry them. bex_run writes its own message. A line in Render's
// plain `==>` form reaches the message without its marker, as the native
// publish check's sentence does (w6/219). A refusal that stands in for a
// command bex does not run sets bex_ran to the exit that command would have
// read, and the message opens with it (phaseExitMarker, w6/412).
var cloneFail = `bex_fail() {
  bex_code=$1
  shift
  printf '%s\n' "$@" >&2
  [ -z "${bex_message:-}" ] || {
    [ -z "${bex_ran:-}" ] || printf '%s\n' "` + phaseExitMarker + `$bex_ran"
    for bex_line; do printf '%s\n' "${bex_line#"` + plainMarker + `"}"; done
  } 2>/dev/null > "$bex_message" || :
  exit "$bex_code"
}
`

// checkoutGit is the clone step's last word on the checkout's .git (w41/m11).
//
// A native build's command runs in a depth-1 checkout of the deployed commit,
// as Render's does: a static site's build log there prints `true` for `git
// rev-parse --is-shallow-repository` (feedback.render.com, "Build with full
// git history, unshallow clone"), so a command that stamps its commit with
// `git rev-parse HEAD`, a gemspec that lists `git ls-files`, setuptools-scm
// and Go's VCS stamping work unchanged. The source copy carries it into the
// image (nativeDockerignore), so the .git holds nothing of the build's own:
//
//   - origin names the repository without credentials, as Render's clone
//     line does ($BEX_CLONE_URL), since an App's URL may carry one, and
//     each submodule's section goes with the submodule's repository under
//     .git/modules, whose gitfile the submodule step removed already;
//   - the reflogs, which name the pod and so the workspace it runs for,
//     FETCH_HEAD, which names the URL as fetched, hooks and the LFS cache
//     go;
//   - the index is read again from HEAD with no file times, so two clones
//     of one commit give the same .git byte for byte, GitHub having sent
//     the same objects for one commit each time w41/m11 measured, and a
//     rebuild of a commit keeps the source copy's cached layer. The first
//     git status hashes the files once.
//
// A buildpack build's source image keeps the same .git (kpackSourceJob,
// w41/m14): kpack's own go-git checkout left one, which Paketo's git
// buildpack reads the commit from.
//
// Every other build removes .git as before: a Dockerfile build's context
// keeps what it held.
func checkoutGit(o Options) string {
	if o.Builder != BuilderNative && o.Builder != BuilderBuildpack {
		return "rm -rf .git\n"
	}
	return `git remote set-url origin "$` + cloneURLEnv + `"
git config --name-only --get-regexp '^submodule\.' 2>/dev/null | sed 's/\.[^.]*$//' | sort -u | while IFS= read -r bex_section; do
  git config --remove-section "$bex_section"
done
rm -rf .git/logs .git/hooks .git/modules .git/lfs .git/FETCH_HEAD .git/ORIG_HEAD .git/bex-modules
git read-tree HEAD
`
}

func buildCloneContainer(o Options, image string) corev1.Container {
	ref := o.Ref
	if ref == "" {
		ref = "HEAD"
	}
	env := []corev1.EnvVar{
		{Name: "REPO", Value: execution.KubernetesLiteral(o.Repo)},
		{Name: "REF", Value: execution.KubernetesLiteral(ref)},
		{Name: "GIT_TERMINAL_PROMPT", Value: "0"},
		// Render's clone lines name the repository without credentials and
		// the branch the service deploys (w6/m771); see cloneLines.
		{Name: cloneURLEnv, Value: execution.KubernetesLiteral(renderlog.CloneURL(o.Repo))},
		{Name: cloneBranchEnv, Value: execution.KubernetesLiteral(cmp.Or(o.Branch, appv1alpha1.DefaultBranch))},
	}
	if o.CloneNarrated {
		env = append(env, corev1.EnvVar{Name: cloneNarratedEnv, Value: "1"})
	}
	if o.ExpectedCommit != "" {
		env = append(env, corev1.EnvVar{Name: "EXPECTED_COMMIT", Value: execution.KubernetesLiteral(o.ExpectedCommit)})
	}
	env = append(env, corev1.EnvVar{Name: "BEX_SOURCE_ROOT", Value: execution.KubernetesLiteral(sourceMount)})
	env = append(env, sourcePathChecks(o)...)
	if o.CloneSecret != "" {
		env = append(env, corev1.EnvVar{
			Name: "GIT_AUTH_TOKEN",
			ValueFrom: &corev1.EnvVarSource{SecretKeyRef: &corev1.SecretKeySelector{
				LocalObjectReference: corev1.LocalObjectReference{Name: o.CloneSecret},
				Key:                  "token",
			}},
		}, corev1.EnvVar{
			// bex-api writes an empty token and access "lost" when the
			// workspace's GitHub installation no longer grants a repository
			// the service was connected through (w6/m771): the clone then
			// says so, as Render's does, and tries anonymously. Optional, so
			// a Secret without the key clones as before; the token's own
			// reference still fails the build on a missing Secret.
			Name: repoAccessEnv,
			ValueFrom: &corev1.EnvVarSource{SecretKeyRef: &corev1.SecretKeySelector{
				LocalObjectReference: corev1.LocalObjectReference{Name: o.CloneSecret},
				Key:                  appv1alpha1.CloneSecretAccessKey,
				Optional:             new(true),
			}},
		})
	}
	return corev1.Container{
		Name:    clonePhase,
		Image:   image,
		Command: []string{"sh", "-eu", "-c"},
		// The credential helper is execution.GitHubCredentialHelper — host-bound
		// to github.com; its SECURITY comment lives on the shared constant.
		// The fetches are the steps here that can fail on tenant input (a bad
		// repo URL, a ref that does not exist, a token that cannot read the
		// repo, an unreachable submodule), so they are the steps that classify.
		// bex_run leaves $REPO/$REF as environment lookups exactly as before —
		// they are never spliced into the script text.
		//
		// Submodules (w8/m89) come in before the source checks, since a root
		// directory may live inside one, and before checkoutGit settles .git.
		Args: []string{classifyPrelude + cloneFail + execution.GitWithin + `cd /source
git init -q .
git remote add origin "$REPO"
set -- ` + execution.GitHTTPSTransport + `
if [ -n "${GIT_AUTH_TOKEN:-}" ]; then set -- "$@" -c ` + execution.GitHubCredentialHelper + `; fi
` + cloneLines + `bex_run git "$@" fetch -q --depth 1 origin -- "$REF"
` + cloneCheckout + `commit="$(git rev-parse HEAD 2>&1)" || bex_fail $? "$commit"
` + checkedOutLine + `if [ -n "${EXPECTED_COMMIT:-}" ]; then
  [ "$commit" = "$EXPECTED_COMMIT" ] || bex_fail 1 "fetched commit does not match EXPECTED_COMMIT"
fi
` + cloneSubmodules + `bex_require() {
  [ "$1" "$2" ] && return 0
  bex_fail ` + fmt.Sprint(ExitTenantError) + ` "the $3 \"$4\" does not exist in the repository at \"$commit\""
}
bex_root="$(cd "$BEX_SOURCE_ROOT" && pwd -P)"
bex_contained() {
  case "$(cd "$1" && pwd -P)/" in
    "$bex_root"/*) ;;
    *) bex_fail ` + fmt.Sprint(ExitTenantError) + ` "the $2 \"$3\" is a link that leaves the repository" ;;
  esac
}
if [ -n "${BEX_ROOT_DIR:-}" ]; then
  [ -d "$BEX_ROOT_DIR_PATH" ] || ` + missingRootDirectory(o) + `
  bex_contained "$BEX_ROOT_DIR_PATH" "root directory" "$BEX_ROOT_DIR"
fi
if [ -n "${BEX_DOCKER_CONTEXT:-}" ]; then
  bex_require -d "$BEX_DOCKER_CONTEXT_PATH" "Docker build context" "$BEX_DOCKER_CONTEXT"
  bex_contained "$BEX_DOCKER_CONTEXT_PATH" "Docker build context" "$BEX_DOCKER_CONTEXT"
fi
if [ -n "${BEX_DOCKERFILE:-}" ]; then
  if [ ! -e "$BEX_DOCKERFILE_PATH" ]; then
    bex_ran=1
    bex_fail ` + fmt.Sprint(ExitTenantError) + ` "#1 [internal] load build definition from $BEX_DOCKERFILE_NAME" "#1 transferring dockerfile: 2B done" "#1 DONE 0.0s" \
      "error: failed to solve: failed to read dockerfile: open $BEX_DOCKERFILE_NAME: no such file or directory"
  fi
  bex_require -f "$BEX_DOCKERFILE_PATH" "Dockerfile" "$BEX_DOCKERFILE"
  bex_contained "$(dirname "$BEX_DOCKERFILE_PATH")" "Dockerfile" "$BEX_DOCKERFILE"
fi
` + checkoutGit(o) + `if [ -d ` + outputMount + ` ]; then printf '%s' "$commit" > ` + revisionFile + `; fi`}, // the guard serves script tests run without the mount
		Env: env,
		VolumeMounts: []corev1.VolumeMount{
			{Name: sourceVolume, MountPath: sourceMount},
			// Outside the build context, so the commit never lands in an image
			// layer; BuildKit reads it to stamp the image (w5/m148).
			{Name: "output", MountPath: outputMount},
		},
		SecurityContext: execution.RestrictedContainerSecurityContext(),
		Resources:       sourceStepResources(),
	}
}

// buildPodFailurePolicy encodes ADR060 D2: retry only what retrying can fix.
//
//   - DisruptionTarget => Ignore. A node drain, preemption or taint eviction is
//     the platform's doing, so it must not consume the tenant's attempt budget.
//     Ignore does not merely permit a retry, it refuses to count the attempt --
//     which is what makes build capacity reclaimable without failing deploys,
//     and what a future move to interruptible capacity depends on.
//   - ExitTenantError => FailJob. Deterministic tenant input; a second attempt
//     cannot succeed and would hold a 7 GiB node-exclusive slot to prove it.
//   - ExitWaited => FailJob (w8-routine/m1004). The attempt has waited out a
//     registry's rate limit, and the next could wait as long again.
//   - an OOM kill of the buildkit phase (exit 137) => FailJob (w33/m590). The
//     phase runs the tenant's Dockerfile or build command under the build's
//     8 GB limit, Render's Starter pipeline, and a build that ran out of it
//     runs out again: a retry only held the slot for two more doomed attempts
//     and ended the Job BackoffLimitExceeded, the platform's failure. The
//     kubelet never sets DisruptionTarget for an OOM kill, so the first rule
//     still takes a node-pressure eviction, whose SIGKILL also exits 137.
//     Every other phase's memory limit is bex's own, so its OOM kill stays
//     the platform's and counts against the backoff budget below. An OOM
//     kill once the image was built (the layer cache's export, w22/m1174)
//     comes when the push beside it has settled the build or failed on its
//     own, which EnsureBuild then attributes to the platform
//     (failedAfterTheImage): a retry would rebuild the image either way.
//   - a failed cache-save => FailJob (w33/m569), when the build has one. Its
//     script exits 0 on every failure it sees, so only the kernel fails it (an
//     OOM kill; a stop's SIGTERM, phaseStopTrap, comes only to a pod whose Job
//     is gone or failed, or to a disruption the first rule ignores), and a pod
//     fails only once the push beside it has exited too.
//     A push that succeeded already settled the build, whose release rolls out
//     from that image: a retry would rebuild it and push the release's tag
//     again. A push that failed fails the build here instead of retrying,
//     which EnsureBuild attributes to the platform (failedAfterTheImage).
//   - everything else counts against backoffLimit (2 attempts).
//
// The API server refuses a rule naming a container the pod does not have, so
// the cache-save rule rides only with the phase; every build pod has buildkit.
func buildPodFailurePolicy(cacheSave bool) *batchv1.PodFailurePolicy {
	policy := clonePodFailurePolicy()
	policy.Rules = append(policy.Rules, batchv1.PodFailurePolicyRule{
		Action: batchv1.PodFailurePolicyActionFailJob,
		OnExitCodes: &batchv1.PodFailurePolicyOnExitCodesRequirement{
			ContainerName: new(buildkitPhase),
			Operator:      batchv1.PodFailurePolicyOnExitCodesOpIn,
			Values:        []int32{exitKilled},
		},
	})
	if cacheSave {
		policy.Rules = append(policy.Rules, batchv1.PodFailurePolicyRule{
			Action: batchv1.PodFailurePolicyActionFailJob,
			OnExitCodes: &batchv1.PodFailurePolicyOnExitCodesRequirement{
				ContainerName: new(cacheSavePhase),
				Operator:      batchv1.PodFailurePolicyOnExitCodesOpNotIn,
				Values:        []int32{0},
			},
		})
	}
	return policy
}

// clonePodFailurePolicy is the part of buildPodFailurePolicy that holds for
// every pod the build clone runs in, a buildpack build's source Job's
// (kpackSourceJob) as well: a disruption is not an attempt, and a tenant
// refusal fails the Job at once.
func clonePodFailurePolicy() *batchv1.PodFailurePolicy {
	return &batchv1.PodFailurePolicy{
		Rules: []batchv1.PodFailurePolicyRule{
			{
				Action: batchv1.PodFailurePolicyActionIgnore,
				OnPodConditions: []batchv1.PodFailurePolicyOnPodConditionsPattern{
					{Type: corev1.DisruptionTarget, Status: corev1.ConditionTrue},
				},
			},
			{
				Action: batchv1.PodFailurePolicyActionFailJob,
				OnExitCodes: &batchv1.PodFailurePolicyOnExitCodesRequirement{
					Operator: batchv1.PodFailurePolicyOnExitCodesOpIn,
					Values:   []int32{ExitTenantError, ExitWaited},
				},
			},
		},
	}
}

// captureFailureTail sets terminationMessagePolicy on every build phase so a
// failing container's output is retrievable from the pod status, and tells
// each phase its share of the pod's message budget (BEX_MESSAGE_BYTES): a
// phase run through classifyPrelude writes that much of its output's tail, so
// the kubelet keeps it whole, where its 2 KiB log fallback would lose the end
// once the pod has more than six containers. Applied after the containers
// are assembled so it cannot be forgotten when a phase is added or reordered
// (signing moves the push container between slices, for example).
func captureFailureTail(spec *corev1.PodSpec) {
	share := min(terminationMessageBytes, podTerminationMessageBytes/max(1, len(spec.InitContainers)+len(spec.Containers)))
	budget := corev1.EnvVar{Name: "BEX_MESSAGE_BYTES", Value: strconv.Itoa(share)}
	for i := range spec.InitContainers {
		spec.InitContainers[i].TerminationMessagePolicy = corev1.TerminationMessageFallbackToLogsOnError
		spec.InitContainers[i].Env = append(spec.InitContainers[i].Env, budget)
	}
	for i := range spec.Containers {
		spec.Containers[i].TerminationMessagePolicy = corev1.TerminationMessageFallbackToLogsOnError
		spec.Containers[i].Env = append(spec.Containers[i].Env, budget)
	}
}

// A cancel, a newer build or the cap deletes a build Job while its pod runs
// (StopRevision, TrimOvershoot), and the kubelet then stops the phase that is
// running with SIGTERM: it starts no later phase. Every phase is a shell
// script, and Linux delivers a signal from outside a container to its PID 1
// only when that process handles it, so the shell went on as if nothing had
// happened until the SIGKILL at the end of the pod's grace period, 30 s by
// default. A build canceled a few seconds in kept restoring its cache, and
// logged `==> Downloading cache...` after `==> Deploy canceled` (w8/412); one
// canceled mid-build kept running the tenant's build steps, and one canceled
// during its push kept uploading.
//
// stopGraceSeconds is the pod's grace period: nothing in a build needs one,
// since every phase starts over in a new pod, and a cache-save cut short leaves
// the layout cache-restore checks blob by blob. The kubelet still waits its
// own floor of 2 s before the SIGKILL. 1 rather than 0, which would remove the
// pod object before its containers stop.
const stopGraceSeconds = 1

// phaseStopTrap makes a phase's shell handle SIGTERM by exiting, so the
// signal reaches it as PID 1. The shell takes the trap at once while it waits
// on a background job, and otherwise as soon as its current command returns,
// so it never starts another; the command in flight stops at the SIGKILL. When
// a container's PID 1 exits, the kernel kills everything else in it.
const phaseStopTrap = "trap 'exit 143' TERM\n"

// endPhasesOnStop opens every shell phase's script with phaseStopTrap. Applied
// once the pod is assembled, as captureFailureTail is, so no phase misses it.
func endPhasesOnStop(spec *corev1.PodSpec) {
	for _, phases := range [][]corev1.Container{spec.InitContainers, spec.Containers} {
		for i := range phases {
			c := &phases[i]
			if len(c.Command) == 0 || c.Command[0] != "sh" {
				continue // a binary of its own (cosign, the version resolver, cache-save) exits on SIGTERM
			}
			switch at := slices.Index(c.Command, "-c"); {
			case at < 0:
			case at+1 < len(c.Command):
				c.Command = slices.Clone(c.Command)
				c.Command[at+1] = phaseStopTrap + c.Command[at+1]
			case len(c.Args) > 0:
				c.Args = slices.Clone(c.Args)
				c.Args[0] = phaseStopTrap + c.Args[0]
			}
		}
	}
}

// JobName is the deterministic per-revision build Job name. bex-api addresses
// this exact Job (cancel, built-image lookup), so the derivation lives in the
// contract module both sides import.
func JobName(name, revision string) string {
	return appv1alpha1.BuildJobName(name, revision)
}

// ActiveBuildsByWorkspace is the one definition of "how many builds are in
// flight": unfinished Jobs plus non-terminal kpack Images, across the whole
// build namespace — the count the cluster-wide ceiling BEX_MAX_ACTIVE_BUILDS
// enforces (docs/ADR060 D6) — and the same builds per workspace label, which
// the per-workspace cap and the ceiling's fair order read.
func ActiveBuildsByWorkspace(ctx context.Context, cl client.Client, namespace string) (int, map[string]int, error) {
	sel := workspaceSelector("")
	jobs, err := listBuildJobs(ctx, cl, namespace, sel)
	if err != nil {
		return 0, nil, err
	}
	active, byWorkspace, err := activeKpackImages(ctx, cl, namespace, sel)
	if err != nil {
		return 0, nil, err
	}
	for i := range jobs {
		if !execution.JobFinished(&jobs[i]) {
			active++
			byWorkspace[jobs[i].Labels[execution.LabelWorkspace]]++
		}
	}
	return active, byWorkspace, nil
}

// ObservingAppBuild reports whether a build pass only observes a build this
// exact App (name + immutable UID) already started: an active (not Complete,
// not Failed) build Job or kpack Image, or the release's own Job or kpack
// Image, built for revision, once it finished. Once builds are observed
// non-blocking across many reconciles (ADR060 §D1), the build caps must gate
// only a NEW dispatch: never stall observation of a running build, and never
// hold a finished one for a slot it no longer needs (w5/108, w5/119 for kpack,
// whose Image is per revision too, matched as ensureBuildpack takes it over).
func ObservingAppBuild(ctx context.Context, cl client.Client, namespace, name, appUID, revision string) (bool, error) {
	return findAppBuild(ctx, cl, namespace, name, appUID, revision, true)
}

// ReleaseBuildStarted reports whether the release built for revision already
// has its own build Job or kpack Image, in any state. Unlike ObservingAppBuild
// it ignores the App's other builds: a gate that must stop a NEW build of this
// release (docs/ADR030 §13, out of build minutes) must not let one start just
// because an older revision's build is still running.
func ReleaseBuildStarted(ctx context.Context, cl client.Client, namespace, name, appUID, revision string) (bool, error) {
	return findAppBuild(ctx, cl, namespace, name, appUID, revision, false)
}

// findAppBuild is ObservingAppBuild, or with anyActive false
// ReleaseBuildStarted.
func findAppBuild(ctx context.Context, cl client.Client, namespace, name, appUID, revision string, anyActive bool) (bool, error) {
	sel := AppBuildSelector(name, appUID)
	jobs, err := listBuildJobs(ctx, cl, namespace, sel)
	if err != nil {
		return false, err
	}
	owner := execution.ArtifactIdentity{Name: name, UID: appUID}
	job := JobName(name, revision)
	for i := range jobs {
		if (anyActive && !execution.JobFinished(&jobs[i])) || (jobs[i].Name == job && owner.Owns(&jobs[i])) {
			return true, nil
		}
	}
	images, err := listKpackImages(ctx, cl, namespace, sel)
	if err != nil {
		return false, err
	}
	release := Options{Name: name, AppUID: appUID, Revision: revision}
	for i := range images {
		if (anyActive && !kpackImageTerminal(&images[i])) || checkKpackArtifact(&images[i], release, kpackImagePurpose) == nil {
			return true, nil
		}
	}
	return false, nil
}

// AppBuildSelector selects one App's build artifacts. appUID scopes it to the
// App's globally-unique UID (round-5 finding 5): the build namespace is shared,
// so a name-only selector would also match a same-named App's builds in ANOTHER
// workspace.
func AppBuildSelector(name, appUID string) client.MatchingLabels {
	sel := client.MatchingLabels{appv1alpha1.LabelBuild: name}
	if appUID != "" {
		sel[execution.LabelAppUID] = appUID
	}
	return sel
}

// AppBuildPodSelector selects exactly one App lifetime's native and Dockerfile
// build pods in its workspace (w8/m129): the App's name and globally-unique UID,
// the build component, and the owning workspace. All four are operator-authored
// on the pod template (buildLabels); a tenant can set none of them, so a network
// policy keyed on this set cannot be widened by tenant input. kpack's build pods
// are never selected: a buildpack build gets no build reach (w1/121).
func AppBuildPodSelector(name, appUID, workspace string) metav1.LabelSelector {
	return metav1.LabelSelector{
		MatchLabels: map[string]string{
			appv1alpha1.LabelBuild:   name,
			execution.LabelAppUID:    appUID,
			execution.LabelComponent: buildComponent,
			execution.LabelWorkspace: workspace,
		},
		MatchExpressions: []metav1.LabelSelectorRequirement{{
			Key: kpackBuildLabel, Operator: metav1.LabelSelectorOpDoesNotExist,
		}},
	}
}

// workspaceSelector selects the platform's build artifacts, narrowed to one
// workspace when workspace is non-empty and to the whole namespace when it is.
func workspaceSelector(workspace string) client.MatchingLabels {
	sel := client.MatchingLabels{execution.LabelComponent: buildComponent}
	if workspace != "" {
		sel[execution.LabelWorkspace] = workspace
	}
	return sel
}

// listBuildJobs returns the build Jobs in namespace matching sel.
func listBuildJobs(ctx context.Context, cl client.Client, namespace string, sel client.MatchingLabels) ([]batchv1.Job, error) {
	var jobs batchv1.JobList
	if err := cl.List(ctx, &jobs, client.InNamespace(namespace), sel); err != nil {
		return nil, fmt.Errorf("list build jobs in %s: %w", namespace, err)
	}
	return jobs.Items, nil
}
