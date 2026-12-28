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
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
)

// --- w8-routine/m984: what a native build spends before its command ---

// nativePrepareTranscript is BuildKit's plain progress up to a native
// build's command step, abridged from a first
// build of the pinned BuildKit on 2026-12-21: the frontend's pull, the common
// base's FROM and the runtime image's pull, each layer's download and
// unpacking, a COPY --link step that unpacked the base's largest layer, two
// toolchain RUN steps (the second's output never reaches the log) and a step
// served from the cache.
const nativePrepareTranscript = `#1 [internal] load build definition from Dockerfile
#1 DONE 0.1s
#3 docker-image://docker.io/docker/dockerfile:1.7@sha256:a57df69d
#3 sha256:6e230fe0 11.24MB / 11.24MB 0.4s done
#3 extracting sha256:6e230fe0 0.1s done
#3 DONE 0.5s
#4 [internal] load metadata for ghcr.io/bex-co/bex-cnb-run@sha256:a29b7452
#4 DONE 0.9s
#10 [stage-0  1/17] FROM ghcr.io/bex-co/bex-cnb-run@sha256:a29b7452
#10 resolve ghcr.io/bex-co/bex-cnb-run@sha256:a29b7452 0.1s done
#13 resolve docker.io/library/node:26-bookworm@sha256:893ea481 0.1s done
#13 sha256:40cea585 64.79MB / 64.79MB 2.4s done
#13 sha256:72955f94 3.32kB / 3.32kB done
#13 extracting sha256:40cea585 1.3s done
#13 DONE 8.8s
#10 sha256:3df1a358 387.43MB / 387.43MB 14.6s done
#10 DONE 15.9s
#16 [stage-0  2/17] COPY --link --from=node:26-bookworm@sha256:893ea481 /usr/local/ /usr/local/
#16 extracting sha256:3df1a358 4.6s done
#16 DONE 1.0s
#16 [stage-0  2/17] COPY --link --from=node:26-bookworm@sha256:893ea481 /usr/local/ /usr/local/
#16 DONE 5.7s
#17 [stage-0  3/17] RUN --network=none /sbin/ldconfig
#17 DONE 0.2s
#18 [stage-0  4/17] RUN /usr/local/bin/python -m venv /opt/bex/poetry
#18 1.204 Collecting poetry==2.1.3
#18 DONE 12.3s
#19 [stage-0  5/17] RUN mkdir -p /opt/render/.cache
#19 CACHED
`

// The parts nativePrepareTranscript reports: the downloads 0.4 + 2.4 + 14.6
// seconds, the unpacking 0.1 + 1.3 + 4.6, and the steps' own seconds besides
// the unpacking each carried, (5.7 - 4.6) + 0.2 + 12.3. The [internal]
// steps, the FROM, the image pulls and a cached step count for none.
const (
	preparedPull   = "17.40"
	preparedUnpack = "6.00"
	preparedSteps  = "13.60"
)

// nativeFromCommand is nativeTranscript(command, "") from the command's step.
func nativeFromCommand(t *testing.T, command string) string {
	t.Helper()
	full := nativeTranscript(command, "")
	i := strings.Index(full, "#23 [stage-0")
	if i < 0 {
		t.Fatalf("nativeTranscript changed shape:\n%s", full)
	}
	return full[i:]
}

var prepareReportLine = regexp.MustCompile(`(?m)^prepare ([a-z]+) ([0-9]+\.[0-9]{2})$`)

// preparedParts is the "prepare" lines of a termination message.
func preparedParts(message string) map[string]string {
	parts := map[string]string{}
	for _, m := range prepareReportLine.FindAllStringSubmatch(message, -1) {
		parts[m[1]] = m[2]
	}
	return parts
}

// A native build's buildkit phase reports, for the operator alone, where the
// stretch before its command went: the downloads, the unpacking and the
// toolchain steps BuildKit counted, its own seconds to the command's step, and
// the snapshotter the wrapper named. The log is the one the build showed
// before. With no cache line to print the version lines after, the silence
// the phase can see is the whole stretch.
func TestNativeBuildReportsWhatCameBeforeItsCommand(t *testing.T) {
	withEachAwk(t, func(t *testing.T) {
		t.Setenv("BEX_SNAPSHOTTER", "overlayfs")
		o := nativeLogOptions("npm install")
		before := monotonicNow(t)
		log, message, exit := runBuildkit(t, o, nativePrepareTranscript+nativeFromCommand(t, "npm install"), 0)
		elapsed := monotonicNow(t) - before
		if want := rendersShellLine("Running build command 'npm install'...") + "\n" + nativeCommandOutput + rendersRuntimeLine("Uploading build...") + "\n"; exit != 0 || log != want {
			t.Fatalf("exit %d, log:\n%q\nwant:\n%q", exit, log, want)
		}
		parts := preparedParts(message)
		if parts[PreparePull] != preparedPull || parts[PrepareUnpack] != preparedUnpack || parts[PrepareSteps] != preparedSteps {
			t.Errorf("termination message:\n%s\nwant pull %s, unpack %s, steps %s", message, preparedPull, preparedUnpack, preparedSteps)
		}
		total, err := strconv.ParseFloat(parts[PrepareTotal], 64)
		if err != nil || total > elapsed+0.01 || parts[PrepareSilent] != parts[PrepareTotal] {
			t.Errorf("total %q, silent %q: want the phase's own seconds (it ran %.2fs) for both", parts[PrepareTotal], parts[PrepareSilent], elapsed)
		}
		if !strings.HasSuffix(message, "\nsnapshotter overlayfs\n") {
			t.Errorf("termination message names no snapshotter:\n%s", message)
		}

		sig := signalsFrom(completedJob(o, batchv1.JobComplete), []corev1.Pod{buildkitPod(0, message)})
		if len(sig.Prepare) != 1 {
			t.Fatalf("Signals.Prepare = %v, want one report", sig.Prepare)
		}
		report := sig.Prepare[0]
		got := make([]string, 0, len(report.Parts))
		for _, p := range report.Parts {
			got = append(got, p.Part)
		}
		if report.Job != JobName(o.Name, o.Revision) || report.Snapshotter != "overlayfs" || !slices.Equal(got, PrepareParts) {
			t.Errorf("report = %+v, want job %s, overlayfs and every part", report, JobName(o.Name, o.Revision))
		}
	})
}

// On a cached build the version lines follow the cache's line, which the
// wrapper prints after the seed's solve, so the silence runs from them, not
// from the phase's start: the stand-in buildctl holds the cache's line back,
// then the command's step. Timed from the version lines the silence is about
// 1.2 s, from the phase's start the whole 2.4 s: the test tells the two apart
// halfway, since a stalled wrapper reads either line a moment late (0.96 s of
// 2.41 s on a starved CPU, w6/m1172/t005).
func TestNativeBuildReportsTheSilenceFromItsVersionLines(t *testing.T) {
	streamingAwk(t)
	fifo := filepath.Join(t.TempDir(), "transcript")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	command := nativeFromCommand(t, "npm install")
	go func() {
		f, err := os.OpenFile(fifo, os.O_WRONLY, 0)
		if err != nil {
			return
		}
		defer func() { _ = f.Close() }()
		time.Sleep(1200 * time.Millisecond)
		_, _ = f.WriteString(nativeNarrationLine + "\n")
		time.Sleep(1200 * time.Millisecond)
		_, _ = f.WriteString(nativePrepareTranscript + command)
	}()
	_, message, exit := runBuildkitFrom(t, nativeLogOptions("npm install"), fifo, 0, t.TempDir())
	parts := preparedParts(message)
	total, terr := strconv.ParseFloat(parts[PrepareTotal], 64)
	silent, serr := strconv.ParseFloat(parts[PrepareSilent], 64)
	if exit != 0 || terr != nil || serr != nil {
		t.Fatalf("exit %d, termination message:\n%s", exit, message)
	}
	if silent < 0.6 || silent > total-0.6 {
		t.Errorf("silent %.2fs of %.2fs, want the 1.2 s from the version lines alone", silent, total)
	}
}

// The wrapper asks the daemon for its snapshotter once, ahead of a native
// build's every solve, and leaves the worker's label for the report, out of
// the transcript; a Dockerfile build's wrapper asks nothing.
func TestTheWrapperNamesTheSnapshotterOfANativeBuildOnly(t *testing.T) {
	for name, o := range map[string]Options{"native": xdgOpts(), "dockerfile": dockerfileCacheOpts()} {
		t.Run(name, func(t *testing.T) {
			r := newWrapperRig(t, "FROM "+wrapperBase+"\n")
			r.opts = o
			out, err := r.run(wrapperBuildArgs, "FAKE_SNAPSHOTTER=overlayfs")
			if err != nil {
				t.Fatalf("wrapper: %v\n%s", err, out)
			}
			queries, all := r.snapshotterQueries(), r.allCalls()
			recorded, _ := os.ReadFile(r.snapshotterFile())
			if strings.Contains(out, "snapshotter") {
				t.Errorf("the snapshotter reached the transcript:\n%s", out)
			}
			if o.Builder != BuilderNative {
				if len(queries) != 0 || recorded != nil {
					t.Errorf("a Dockerfile build asked %q and recorded %q", queries, recorded)
				}
				return
			}
			if len(queries) != 1 || all[0] != queries[0] || string(recorded) != "snapshotter overlayfs\n" {
				t.Errorf("calls %q, recorded %q; want one question first and the worker's label", all, recorded)
			}
		})
	}
	// A daemon that says nothing of it, or names something else, leaves no
	// name.
	for _, label := range []string{"", "Over Lay"} {
		r := newWrapperRig(t, "FROM "+wrapperBase+"\n")
		out, err := r.run(wrapperBuildArgs, "FAKE_SNAPSHOTTER="+label)
		if recorded, _ := os.ReadFile(r.snapshotterFile()); err != nil || len(recorded) != 0 {
			t.Errorf("snapshotter %q: err=%v, recorded %q\n%s", label, err, recorded, out)
		}
	}
}

// The operator keeps the parts of the closed set, once each, and a closed
// set of snapshotters; a phase that failed, or reported no part, gives no
// report.
func TestPrepareSignalsReadOnlyTheClosedSet(t *testing.T) {
	message := strings.Join([]string{
		"export image 4.1",
		"prepare total 61.20",
		"prepare total 3",
		"prepare unpack 40.00",
		"prepare pull NaN",
		"prepare steps -1",
		"prepare queue 9",
		"snapshotter native",
	}, "\n")
	want := []ExportPart{{PrepareTotal, 61.2}, {PrepareUnpack, 40}}
	report := prepareSignals(new(buildkitPod(0, message)), "web-abc")
	if report == nil || report.Job != "web-abc" || report.Snapshotter != "native" || !slices.Equal(report.Parts, want) {
		t.Errorf("prepareSignals = %+v, want job web-abc, native, %v", report, want)
	}
	for snapshotter, label := range map[string]string{"snapshotter zfs": SnapshotterOther, "": SnapshotterUnknown} {
		if report := prepareSignals(new(buildkitPod(0, "prepare total 1.00\n"+snapshotter)), "j"); report == nil || report.Snapshotter != label {
			t.Errorf("%q: report %+v, want snapshotter %s", snapshotter, report, label)
		}
	}
	for line, ready := range map[string]bool{"ready yes": true, "ready no": false, "ready": false, "": false} {
		if report := prepareSignals(new(buildkitPod(0, "prepare total 1.00\nsnapshotter overlayfs\n"+line)), "j"); report == nil || report.Ready != ready || report.Snapshotter != "overlayfs" {
			t.Errorf("%q: report %+v, want ready %t on overlayfs", line, report, ready)
		}
	}
	if report := prepareSignals(new(buildkitPod(1, "prepare total 1.00\n")), "j"); report != nil {
		t.Errorf("a failed phase's report: %+v", report)
	}
	if report := prepareSignals(new(buildkitPod(0, "export image 4.1\nsnapshotter overlayfs\n")), "j"); report != nil {
		t.Errorf("a phase with no part: %+v", report)
	}
}
