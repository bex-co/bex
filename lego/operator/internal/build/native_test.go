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
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/klauspost/compress/zstd"
	corev1 "k8s.io/api/core/v1"
)

func nativeOptions() Options {
	return Options{
		Repo: "https://github.com/example/app", Ref: "main", Name: "web",
		Registry: "zot:5000", Revision: "gen-1", Namespace: "bex-system",
		Builder: BuilderNative, Runtime: "node",
		BuildCommand: "npm ci && npm run build",
		StartCommand: "node dist/server.js --flag='quoted'",
		BuildEnv: []corev1.EnvVar{
			{Name: "NODE_ENV", Value: "production"},
			{Name: "PORT", Value: "9999"},
		},
		RuntimeEnvSecret: "web-env",
	}
}

func TestNativeDockerfilePreservesRenderCommands(t *testing.T) {
	o := nativeOptions()
	dockerfile := nativeDockerfile(o)
	for _, want := range []string{
		"FROM node:24-bookworm@sha256:",
		"npm ci && npm run build",
		`CMD ["/bin/bash","-c","node dist/server.js --flag='quoted'"]`,
		"--mount=type=secret,id=render-env",
		": bex-native-env-rev=none",
	} {
		if !strings.Contains(dockerfile, want) {
			t.Errorf("Dockerfile missing %q:\n%s", want, dockerfile)
		}
	}
}

// Secret mount contents are not part of BuildKit's instruction cache key, so two
// Options that differ only in BuildEnv values previously produced identical
// Dockerfiles and could reuse a stale RUN. The opaque NativeEnvRevision is the
// durable cache input that makes A→B rebuild (w7/m87).
func TestNativeDockerfileEnvRevisionBustsCacheKey(t *testing.T) {
	a := nativeOptions()
	a.BuildEnv = []corev1.EnvVar{{Name: "MESSAGE", Value: "A"}}
	b := nativeOptions()
	b.BuildEnv = []corev1.EnvVar{{Name: "MESSAGE", Value: "B"}}
	if nativeDockerfile(a) != nativeDockerfile(b) {
		t.Fatal("literal BuildEnv values must not appear in the generated Dockerfile")
	}
	a.NativeEnvRevision = "1"
	b.NativeEnvRevision = "2"
	if nativeDockerfile(a) == nativeDockerfile(b) {
		t.Fatal("distinct env revisions must change the env-dependent RUN cache key")
	}
	if strings.Contains(nativeDockerfile(a), "MESSAGE") || strings.Contains(nativeDockerfile(a), "=A") {
		t.Fatal("secret/literal values must not leak into the generated Dockerfile")
	}
	same := nativeOptions()
	same.NativeEnvRevision = "1"
	if nativeDockerfile(a) != nativeDockerfile(same) {
		t.Fatal("unchanged revision must keep a stable Dockerfile")
	}
}

// Render runs the build command "with each deploy", so a redeploy of an
// unchanged commit and environment (Deploy latest commit, a deploy hook
// rebuilding a static site for new CMS content) must run it again rather than
// take the step from the layer cache (w32/046). The release's revision is the
// one input that tells two such releases apart; a retry of one release keeps
// its key.
func TestNativeDockerfileReleaseRevisionBustsCommandStep(t *testing.T) {
	for name, mod := range map[string]func(*Options){
		"web service":  func(*Options) {},
		"static site":  func(o *Options) { o.StaticSite, o.Runtime, o.StartCommand, o.StaticPublishPath = true, "", "", "dist" },
		"build source": func(o *Options) { o.BuildOnly, o.StartCommand = true, "" },
	} {
		release := func(rev string) Options {
			o := nativeOptions()
			mod(&o)
			o.Revision = rev
			o.NativeEnvRevision = "7"
			o.BuildEnv = []corev1.EnvVar{{Name: "MESSAGE", Value: "secret-literal"}}
			return o
		}
		first, second := release("gen-11"), release("gen-12")
		for _, o := range []Options{first, second} {
			if err := validateNativeOptions(o); err != nil {
				t.Fatalf("%s: %v", name, err)
			}
		}
		df1, df2 := nativeDockerfile(first), nativeDockerfile(second)
		if loaderOf(t, df1) == loaderOf(t, df2) {
			t.Errorf("%s: two releases of one commit and environment share the build command's cache key:\n%s", name, df1)
		}
		// Only the loader's release line differs: the toolchain and tool layers
		// before it still come from the layer cache.
		if !strings.Contains(loaderOf(t, df2), "\n: bex-native-release=gen-12\n") {
			t.Errorf("%s: the loader does not carry the release revision:\n%s", name, loaderOf(t, df2))
		}
		if strings.Replace(df1, ": bex-native-release=gen-11\n", ": bex-native-release=gen-12\n", 1) != df2 {
			t.Errorf("%s: the release revision reaches more than the loader's release line", name)
		}
		if df1 != nativeDockerfile(release("gen-11")) {
			t.Errorf("%s: a retry of the same release changes its Dockerfile", name)
		}
		if strings.Contains(df2, "MESSAGE") || strings.Contains(df2, "secret-literal") {
			t.Errorf("%s: a literal env value reached the Dockerfile:\n%s", name, df2)
		}
	}
	// Spliced into a heredoc, the revision is opaque metadata, never shell.
	bad := nativeOptions()
	bad.Revision = "gen-1\nBEX_LOAD_ENV"
	if err := validateNativeOptions(bad); err == nil {
		t.Fatal("a release revision that could end the loader's heredoc was accepted")
	}
}

// A login shell sources /etc/profile, which on Debian unconditionally rewrites
// PATH to the fixed system default — discarding the toolchain PATH the runtime
// images set via ENV (golang's /usr/local/go/bin, rust's /usr/local/cargo/bin).
// Go and Rust builds died with "command not found"; the interpreted runtimes
// only survived because their binaries sit in /usr/local/bin. Every runtime's
// RUN and CMD must therefore use a NON-login shell.
func TestNativeDockerfileKeepsToolchainPATH(t *testing.T) {
	const profileDefault = "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"
	for runtime := range nativeToolchains {
		o := nativeOptions()
		o.Runtime = runtime
		dockerfile := nativeDockerfile(o)
		if strings.Contains(dockerfile, `"-lc"`) {
			t.Errorf("%s: login shell resets PATH to %s, dropping the toolchain PATH:\n%s", runtime, profileDefault, dockerfile)
		}
		for _, want := range []string{
			`RUN --mount=type=secret,id=render-env,target=/run/secrets/render-env` + nativeXDGCacheMount + ` ["/bin/bash","-c",`,
			`CMD ["/bin/bash","-c",`,
		} {
			if !strings.Contains(dockerfile, want) {
				t.Errorf("%s: Dockerfile missing %q:\n%s", runtime, want, dockerfile)
			}
		}
	}
}

func TestNativeRuntimeImagesAreDigestPinned(t *testing.T) {
	for runtime, toolchain := range nativeToolchains {
		if _, ok := toolchain.find(toolchain.defaultLine); !ok {
			t.Errorf("native runtime %s default line %q is not one of its lines", runtime, toolchain.defaultLine)
		}
		for _, line := range toolchain.lines {
			parts := strings.Split(line.image, "@sha256:")
			if len(parts) != 2 || len(parts[1]) != 64 {
				t.Errorf("native runtime %s line %s image is not digest-pinned: %q", runtime, line.line, line.image)
			}
		}
	}
}

func TestNativeBuildJobPreparesDockerfileAndSecretEnv(t *testing.T) {
	o := nativeOptions()
	job := BuildJob(o, o.ImageRef())
	if len(job.Spec.Template.Spec.InitContainers) != 2 || job.Spec.Template.Spec.Containers[0].Name != buildkitPhase {
		t.Fatalf("phases = %v, want clone and the preparer ahead of buildkit", phaseNames(&job.Spec.Template.Spec))
	}
	prep := job.Spec.Template.Spec.InitContainers[1]
	if prep.Name != "prepare-native-build" {
		t.Fatalf("preparer name = %q", prep.Name)
	}
	if hasEnv(prep.Env, "PORT") {
		t.Fatal("operator-owned PORT must not enter the native build env bundle")
	}
	// A literal rides a private carrier, never its own name, so it cannot
	// change the preparer's shell (w8/m61).
	if hasEnv(prep.Env, "NODE_ENV") || !hasEnv(prep.Env, nativeLiteralEnvPrefix+"0") {
		t.Fatalf("literal service env must ride a private carrier: %v", prep.Env)
	}
	prepScript := prep.Args[0]
	if strings.Index(prepScript, "for path in /runtime-env/*") > strings.Index(prepScript, "for key in $BEX_NATIVE_LITERAL_KEYS") {
		t.Fatal("literal env must be appended after envFrom Secret so it wins like Kubernetes container env")
	}
	if !hasVolume(job.Spec.Template.Spec.Volumes, "runtime-env") {
		t.Fatal("OpenBao-backed runtime env Secret not mounted for native build")
	}
	buildkit := containerByName(job.Spec.Template.Spec.Containers, "buildkit")
	if !containsPair(buildkit.Args, "--secret", "id=render-env,src=/native/render-env") {
		t.Fatalf("buildkit args missing render env secret: %v", buildkit.Args)
	}
}

func TestValidateNativeOptions(t *testing.T) {
	o := nativeOptions()
	if err := validateNativeOptions(o); err != nil {
		t.Fatal(err)
	}
	o.Runtime = "java"
	if err := validateNativeOptions(o); err == nil {
		t.Fatal("unsupported runtime accepted")
	}
}

func hasEnv(env []corev1.EnvVar, name string) bool {
	for _, item := range env {
		if item.Name == name {
			return true
		}
	}
	return false
}

func hasVolume(volumes []corev1.Volume, name string) bool {
	for _, volume := range volumes {
		if volume.Name == name {
			return true
		}
	}
	return false
}

func containsPair(items []string, first, second string) bool {
	for i := 0; i+1 < len(items); i++ {
		if items[i] == first && items[i+1] == second {
			return true
		}
	}
	return false
}

func TestNativeStaticSiteBuild(t *testing.T) {
	o := nativeOptions()
	o.StaticSite = true
	o.Runtime = ""      // static blueprints declare no toolchain — node is the default
	o.StartCommand = "" // a static site's image is never run

	if err := validateNativeOptions(o); err != nil {
		t.Fatalf("static native options must validate without startCommand/runtime: %v", err)
	}
	dockerfile := nativeDockerfile(o)
	for _, want := range []string{
		"FROM node:24-bookworm",
		"npm ci && npm run build",
		"--mount=type=secret,id=render-env",
	} {
		if !strings.Contains(dockerfile, want) {
			t.Errorf("static Dockerfile missing %q:\n%s", want, dockerfile)
		}
	}
	for _, reject := range []string{"CMD", "ENV PORT"} {
		if strings.Contains(dockerfile, reject) {
			t.Errorf("static Dockerfile must not carry %q (extract-only image):\n%s", reject, dockerfile)
		}
	}

	// A non-static native build still requires its start command.
	o.StaticSite = false
	o.Runtime = "node"
	if err := validateNativeOptions(o); err == nil {
		t.Fatal("non-static native build without startCommand must be rejected")
	}
}

// Execute the generated shells: fragment assertions miss shell newline loss.
func TestNativeEnvironmentRoundTrip(t *testing.T) {
	for _, value := range []string{"", "a", "ab", "abc", "qa-build\n", "two\n\n", "embedded\nline", "literal $HOME quote'."} {
		for _, literal := range []bool{false, true} {
			t.Run(fmt.Sprintf("%x/literal=%t", value, literal), func(t *testing.T) {
				secretValue := value
				o := nativeOptions()
				o.BuildCommand = "printf '%s' \"$MESSAGE\""
				o.BuildEnv = nil
				if literal {
					secretValue = "overridden"
					o.BuildEnv = []corev1.EnvVar{{Name: "MESSAGE", Value: value}}
				}
				out, err := runNativeBuildShell(t, o, prepareNativeEnv(t, o, []corev1.EnvVar{{Name: "MESSAGE", Value: secretValue}}))
				if err != nil {
					t.Fatalf("decode: %v: %s", err, out)
				}
				if string(out) != value {
					t.Fatalf("got %q, want %q", out, value)
				}
			})
		}
	}
}

// TestNativeEnvironmentKeepsApplicationPATH is w8/m61: a PATH without the
// platform's tools, followed by another variable, stopped the build before its
// command ran. Both sources must hand the command that exact PATH and the
// later value; omitted and empty PATH are the neighbors.
func TestNativeEnvironmentKeepsApplicationPATH(t *testing.T) {
	const narrow = "/nonexistent-bex-m61"
	for _, tc := range []struct {
		name string
		path *string
	}{
		{"narrow", new(narrow)},
		{"empty", new("")},
		{"omitted", nil},
	} {
		for _, literal := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/literal=%t", tc.name, literal), func(t *testing.T) {
				o := nativeOptions()
				o.BuildCommand = `printf '%s|%s' "$PATH" "$QA_NOTE"`
				vars := []corev1.EnvVar{{Name: "QA_NOTE", Value: "note=ü\nline"}}
				if tc.path != nil {
					vars = append([]corev1.EnvVar{{Name: "PATH", Value: *tc.path}}, vars...)
				}
				var secrets []corev1.EnvVar
				o.BuildEnv = nil
				if literal {
					o.BuildEnv = vars
				} else {
					secrets = vars
				}
				out, err := runNativeBuildShell(t, o, prepareNativeEnv(t, o, secrets))
				if err != nil {
					t.Fatalf("build command never ran: %v: %q", err, out)
				}
				want := os.Getenv("PATH")
				if tc.path != nil {
					want = *tc.path
				}
				if got := string(out); got != want+"|note=ü\nline" {
					t.Fatalf("command saw %q, want PATH %q and the later value", got, want)
				}
			})
		}
	}
}

// prepareNativeEnv runs the generated preparer locally with secrets as its
// runtime-env Secret files and returns the env bundle it writes.
func prepareNativeEnv(t *testing.T, o Options, secrets []corev1.EnvVar) string {
	t.Helper()
	dir := t.TempDir()
	secret := filepath.Join(dir, "secret")
	if err := os.Mkdir(secret, 0700); err != nil {
		t.Fatal(err)
	}
	for _, v := range secrets {
		if err := os.WriteFile(filepath.Join(secret, v.Name), []byte(v.Value), 0600); err != nil {
			t.Fatal(err)
		}
	}
	prep := nativeBuildPreparer(o)
	script := strings.NewReplacer("/native", dir, "/runtime-env", secret).Replace(prep.Args[0])
	cmd := exec.Command("sh", "-eu", "-c", script)
	cmd.Env = os.Environ()
	resolved := expandedBuildValues(prep.Env)
	for _, env := range prep.Env {
		cmd.Env = append(cmd.Env, env.Name+"="+resolved[env.Name])
	}
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("prepare: %v: %s", err, out)
	}
	return filepath.Join(dir, "render-env")
}

// runNativeBuildShell plays the generated Dockerfile's env loader (its COPY
// heredoc) and RUN locally, with the secret mount pointed at bundle.
func runNativeBuildShell(t *testing.T, o Options, bundle string) ([]byte, error) {
	t.Helper()
	return nativeBuildShell(t, o, bundle).CombinedOutput()
}

// nativeBuildShell is runNativeBuildShell's command, not yet run. It runs in
// an empty directory of its own, the stand-in for the image's working
// directory, where the loader links the build's secret files. Each old, new
// pair in replace is rewritten in the loader, as /etc/secrets to the
// directory a test holds the files in. An ARG's default above the RUN is in
// its environment, as BuildKit puts it there.
func nativeBuildShell(t *testing.T, o Options, bundle string, replace ...string) *exec.Cmd {
	t.Helper()
	loader := filepath.Join(t.TempDir(), "load-env")
	var heredoc []string
	inHeredoc := false
	var args []string
	for line := range strings.SplitSeq(nativeDockerfile(o), "\n") {
		switch {
		case line == "COPY <<'"+nativeEnvLoaderEOF+"' "+nativeEnvLoaderPath:
			inHeredoc = true
		case inHeredoc && line == nativeEnvLoaderEOF:
			inHeredoc = false
			script := strings.NewReplacer(append([]string{nativeEnvSecretPath, bundle}, replace...)...).Replace(strings.Join(heredoc, "\n") + "\n")
			if err := os.WriteFile(loader, []byte(script), 0600); err != nil {
				t.Fatal(err)
			}
		case inHeredoc:
			heredoc = append(heredoc, line)
		case strings.HasPrefix(line, "ARG ") && strings.Contains(line, "="):
			args = append(args, strings.TrimPrefix(line, "ARG "))
		case strings.HasPrefix(line, "RUN --mount=type=secret,id=render-env,"): // the authored build, not bex's pnpm layer
			if heredoc == nil {
				t.Fatal("RUN precedes the env loader")
			}
			var argv []string
			if err := json.Unmarshal([]byte(line[strings.Index(line, "["):]), &argv); err != nil {
				t.Fatal(err)
			}
			argv[2] = strings.Replace(argv[2], nativeEnvLoaderPath, loader, 1)
			cmd := exec.Command(argv[0], argv[1:]...)
			cmd.Dir = t.TempDir()
			cmd.Env = append(append(os.Environ(), "LC_ALL=C", "LANG=C"), args...)
			return cmd
		}
	}
	t.Fatal("missing native RUN")
	return nil
}

// The w4/m163 regression: a native build command could not read a saved secret
// file at /etc/secrets/<name>. Each file must ride a transient, required
// BuildKit secret mount at that exact path, through the preparer's snapshot,
// with only NAMES in the Dockerfile and Job — never a COPY, ARG or ENV.
func TestNativeSecretFilesTransport(t *testing.T) {
	o := nativeOptions()
	o.NativeFilesSecrets, o.NativeFiles = []string{"bld-web-native-files"}, []string{".npmrc", "qa-r59.txt"}
	if err := validateNativeOptions(o); err != nil {
		t.Fatal(err)
	}
	dockerfile := nativeDockerfile(o)
	want := "RUN --mount=type=secret,id=render-env,target=/run/secrets/render-env" +
		" --mount=type=secret,id=bex-file-0,target=/etc/secrets/.npmrc,required=true" +
		" --mount=type=secret,id=bex-file-1,target=/etc/secrets/qa-r59.txt,required=true" + nativeXDGCacheMount + " ["
	if !strings.Contains(dockerfile, want) {
		t.Fatalf("Dockerfile missing file mounts %q:\n%s", want, dockerfile)
	}
	// The one ARG is Render's public RENDER_GIT_COMMIT (w5/m148), never a file.
	unexempt := strings.Replace(dockerfile, "ARG RENDER_GIT_COMMIT\n", "", 1)
	unexempt = strings.Replace(unexempt, "ARG UV_LINK_MODE=copy\n", "", 1) // w9/m493, never a file
	unexempt = strings.Replace(unexempt, nativeTarOptions, "", 1)          // w8-routine/m1001, never a file
	for _, reject := range []string{"COPY /native", "ARG ", "ENV QA", "/native/files"} {
		if strings.Contains(unexempt, reject) {
			t.Fatalf("file transport must not use %q:\n%s", reject, dockerfile)
		}
	}

	job := BuildJob(o, o.ImageRef())
	spec := job.Spec.Template.Spec
	var filesVolume *corev1.Volume
	for i := range spec.Volumes {
		if spec.Volumes[i].Name == "native-files" {
			filesVolume = &spec.Volumes[i]
		}
	}
	if filesVolume == nil || !slices.Equal(projectedSecretNames(*filesVolume), o.NativeFilesSecrets) {
		t.Fatalf("native-files volume = %+v, want Secrets %v projected", filesVolume, o.NativeFilesSecrets)
	}
	buildkit := containerByName(spec.Containers, "buildkit")
	for i, name := range o.NativeFiles {
		if !containsPair(buildkit.Args, "--secret", fmt.Sprintf("id=bex-file-%d,src=/native/files/%s", i, name)) {
			t.Fatalf("buildkit args missing %s transport: %v", name, buildkit.Args)
		}
	}
	// Only the preparer reads the Secret volume; BuildKit (which runs tenant RUN
	// steps) sees just the preparer's snapshot under /native.
	for _, mount := range buildkit.VolumeMounts {
		if mount.Name == "native-files" {
			t.Fatal("buildkit must not mount the files Secret directly")
		}
	}
	prep := containerByName(spec.InitContainers, "prepare-native-build")
	mounted := false
	for _, mount := range prep.VolumeMounts {
		mounted = mounted || (mount.Name == "native-files" && mount.ReadOnly && mount.MountPath == "/native-files")
	}
	if !mounted {
		t.Fatalf("preparer must mount the files Secret read-only: %+v", prep.VolumeMounts)
	}

	// No files: no volume, no mounts, no extra args — byte-identical to before.
	plain := nativeOptions()
	if strings.Contains(nativeDockerfile(plain), "/etc/secrets") || hasVolume(BuildJob(plain, plain.ImageRef()).Spec.Template.Spec.Volumes, "native-files") {
		t.Fatal("a build without secret files must not mount any")
	}
}

func TestValidateNativeSecretFiles(t *testing.T) {
	for _, tc := range []struct {
		name   string
		secret string
		files  []string
	}{
		{"traversal", "s", []string{"../x"}},
		{"slash", "s", []string{"a/b"}},
		{"space", "s", []string{"a b"}},
		{"comma breaks CSV", "s", []string{"a,b"}},
		{"equals breaks CSV", "s", []string{"a=b"}},
		{"quote", "s", []string{`a"b`}},
		{"glob", "s", []string{"a*"}},
		{"dot", "s", []string{"."}},
		{"secret volume reserved", "s", []string{"..data"}},
		{"empty", "s", []string{""}},
		{"unsorted", "s", []string{"b", "a"}},
		{"duplicate", "s", []string{"a", "a"}},
		{"files without Secret", "", []string{"a"}},
		{"Secret without files", "s", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o := nativeOptions()
			o.NativeFilesSecrets, o.NativeFiles = nil, tc.files
			if tc.secret != "" {
				o.NativeFilesSecrets = []string{tc.secret}
			}
			if err := validateNativeOptions(o); err == nil {
				t.Fatalf("accepted %q / %q", tc.secret, tc.files)
			}
		})
	}
}

// Execute the preparer and the generated RUN: a build command reads each file's
// exact bytes — empty, trailing newlines, NUL — and a declared file missing from
// the Secret fails the preparer before tenant code runs.
func TestNativeSecretFilesRoundTrip(t *testing.T) {
	files := map[string]string{
		".npmrc":     "",
		"cert.pem":   "-----BEGIN-----\nline\n\n",
		"qa-r59.txt": "qa-r59-build-file-marker",
		"zero.bin":   "a\x00b",
	}
	dir := t.TempDir()
	secret := filepath.Join(dir, "secret")
	if err := os.Mkdir(secret, 0700); err != nil {
		t.Fatal(err)
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(secret, name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	o := nativeOptions()
	o.BuildEnv = nil
	o.NativeFilesSecrets = []string{"bld-web-native-files"}
	o.NativeFiles = []string{".npmrc", "cert.pem", "qa-r59.txt", "zero.bin"}
	runPreparer := func() ([]byte, error) {
		prep := nativeBuildPreparer(o)
		script := strings.NewReplacer("/native-files", secret, "/native", dir, "/runtime-env", filepath.Join(dir, "absent")).Replace(prep.Args[0])
		cmd := exec.Command("sh", "-eu", "-c", script)
		cmd.Env = os.Environ()
		for _, env := range prep.Env {
			cmd.Env = append(cmd.Env, env.Name+"="+env.Value)
		}
		return cmd.CombinedOutput()
	}
	if out, err := runPreparer(); err != nil {
		t.Fatalf("prepare: %v: %s", err, out)
	}
	for name, content := range files {
		// BuildKit mounts /native/files/<name> at /etc/secrets/<name>; the shell
		// stands in for that mount by reading the snapshot path directly.
		o.BuildCommand = fmt.Sprintf("cat %s/files/%s", dir, name)
		out, err := runNativeBuildShell(t, o, filepath.Join(dir, "render-env"))
		if err != nil {
			t.Fatalf("%s: %v: %s", name, err, out)
		}
		if string(out) != content {
			t.Fatalf("%s = %q, want %q", name, out, content)
		}
	}

	if err := os.Remove(filepath.Join(secret, "qa-r59.txt")); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(dir, "files")); err != nil {
		t.Fatal(err)
	}
	if out, err := runPreparer(); err == nil {
		t.Fatalf("a declared file missing from the Secret must fail the preparer: %s", out)
	}
}

// TestNativeSecretFilesPinnedBuildKit runs the generated Dockerfile through the
// pinned production BuildKit image with the exact Job buildctl args, then
// inspects the exported filesystem. It proves what generated-text assertions
// cannot: the static build command reads the marker, no secret file is left in
// the image, and — with a warm cache — changed bytes reuse the stale RUN unless
// the revision moves, which is why the operator folds file bytes into it.
// Opt-in: needs a privileged Docker daemon and pulls the node toolchain.
func TestNativeSecretFilesPinnedBuildKit(t *testing.T) {
	if os.Getenv("BEX_BUILDKIT_INTEGRATION") == "" {
		t.Skip("set BEX_BUILDKIT_INTEGRATION=1 to run against the pinned BuildKit image")
	}
	cacheVolume := fmt.Sprintf("bex-native-files-it-%d", os.Getpid())
	t.Cleanup(func() { _ = exec.Command("docker", "volume", "rm", "-f", cacheVolume).Run() })

	build := func(marker, revision string) string {
		t.Helper()
		dir := t.TempDir()
		for _, sub := range []string{"src", "secret", "native", "out"} {
			if err := os.Mkdir(filepath.Join(dir, sub), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(filepath.Join(dir, "src", "README"), []byte("fixture\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		for name, content := range map[string]string{"qa-r59.txt": marker, "empty.txt": ""} {
			if err := os.WriteFile(filepath.Join(dir, "secret", name), []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		o := nativeOptions()
		o.StaticSite, o.Runtime, o.StartCommand, o.BuildEnv = true, "", "", nil
		// One file read from the root directory (w4/m738), one from /etc/secrets.
		o.BuildCommand = "cp qa-r59.txt index.html && cp /etc/secrets/empty.txt empty.out"
		o.NativeEnvRevision = revision
		o.NativeFilesSecrets, o.NativeFiles = []string{"bld-web-native-files"}, []string{"empty.txt", "qa-r59.txt"}
		if err := validateNativeOptions(o); err != nil {
			t.Fatal(err)
		}
		prep := nativeBuildPreparer(o)
		script := strings.NewReplacer("/native-files", filepath.Join(dir, "secret"), "/native", filepath.Join(dir, "native"),
			"/runtime-env", filepath.Join(dir, "absent")).Replace(prep.Args[0])
		cmd := exec.Command("sh", "-eu", "-c", script)
		cmd.Env = os.Environ()
		for _, env := range prep.Env {
			cmd.Env = append(cmd.Env, env.Name+"="+env.Value)
		}
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("prepare: %v: %s", err, out)
		}
		out := runJobBuildctl(t, o, filepath.Join(dir, "src"), filepath.Join(dir, "native"), filepath.Join(dir, "out"),
			"-v", cacheVolume+":/var/lib/buildkit")
		if strings.Contains(string(out), marker) {
			t.Fatalf("build log carries the file contents:\n%s", out)
		}
		config, layers := ociLayers(t, filepath.Join(dir, "out", "image.tar"))
		if strings.Contains(string(config), marker) {
			t.Fatalf("image config carries the file contents: %s", config)
		}
		// The command's RUN, then the step that takes the files' names out of
		// the site's root directory again.
		layer, unlinked := layers[len(layers)-2], layers[len(layers)-1]
		for _, name := range o.NativeFiles {
			if content, ok := layer["opt/render/project/src/"+name]; !ok || len(content) != 0 {
				t.Fatalf("the RUN layer's %s = %q present=%v, want the link (a name, no bytes)", name, content, ok)
			}
			if _, ok := unlinked["opt/render/project/src/.wh."+name]; !ok {
				t.Fatalf("the image still has %s in its root: last layer %v", name, slices.Sorted(maps.Keys(unlinked)))
			}
		}
		for i, l := range layers {
			for name, content := range l {
				if name != "opt/render/project/src/index.html" && bytes.Contains(content, []byte(marker)) {
					t.Fatalf("layer %d carries the file contents at %s", i, name)
				}
			}
		}
		for name := range layer {
			if strings.HasPrefix(name, "etc/secrets/") || strings.HasPrefix(name, "run/secrets/") {
				t.Fatalf("secret mount committed into the RUN layer: %s", name)
			}
		}
		if empty, ok := layer["opt/render/project/src/empty.out"]; !ok || len(empty) != 0 {
			t.Fatalf("empty file = %q present=%v", empty, ok)
		}
		got := string(layer["opt/render/project/src/index.html"])
		t.Logf("marker=%q revision=%s RUN-layer=%v index.html=%q", marker, revision, slices.Sorted(maps.Keys(layer)), got)
		return got
	}

	if got := build("qa-r59-build-file-marker", "1"); got != "qa-r59-build-file-marker" {
		t.Fatalf("first build read %q", got)
	}
	// Same revision, changed bytes: BuildKit's cache key ignores secret
	// contents, so the warm RUN is reused — the hazard the revision exists for.
	if got := build("qa-r59-changed", "1"); got != "qa-r59-build-file-marker" {
		t.Fatalf("unchanged revision unexpectedly re-ran: %q", got)
	}
	if got := build("qa-r59-changed", "2"); got != "qa-r59-changed" {
		t.Fatalf("bumped revision reused the stale RUN: %q", got)
	}
}

// lastOCILayer reads an OCI image archive and returns its config blob and the
// entries (path → regular-file bytes) of its final layer — the native RUN's.
func lastOCILayer(t *testing.T, archive string) ([]byte, map[string][]byte) {
	t.Helper()
	config, layers := ociLayers(t, archive)
	return config, layers[len(layers)-1]
}

// ociLayers reads an OCI image archive and returns its config blob and every
// layer's entries in order (path → regular-file bytes; a link or a whiteout
// has none).
func ociLayers(t *testing.T, archive string) ([]byte, []map[string][]byte) {
	t.Helper()
	files := archiveFiles(t, archive)
	type descriptor struct {
		Digest string `json:"digest"`
	}
	var manifest struct {
		Config descriptor
		Layers []descriptor
	}
	if err := json.Unmarshal(archiveManifest(t, files), &manifest); err != nil || len(manifest.Layers) == 0 {
		t.Fatalf("manifest: %v", err)
	}
	layers := make([]map[string][]byte, len(manifest.Layers))
	for i, d := range manifest.Layers {
		body := openOCIBlob(t, archiveBlob(t, files, d.Digest))
		layers[i] = map[string][]byte{}
		lr := tar.NewReader(body)
		for {
			hdr, err := lr.Next()
			if err == io.EOF {
				break
			}
			if err != nil {
				t.Fatal(err)
			}
			if layers[i][strings.TrimPrefix(hdr.Name, "./")], err = io.ReadAll(lr); err != nil {
				t.Fatal(err)
			}
		}
		_ = body.Close()
	}
	return archiveBlob(t, files, manifest.Config.Digest), layers
}

// openOCIBlob handles both inherited gzip layers and the zstd layers our
// exporter generates, plus uncompressed metadata and layers.
func openOCIBlob(t *testing.T, raw []byte) io.ReadCloser {
	t.Helper()
	r := bytes.NewReader(raw)
	switch {
	case bytes.HasPrefix(raw, []byte{0x1f, 0x8b}):
		gz, err := gzip.NewReader(r)
		if err != nil {
			t.Fatal(err)
		}
		return gz
	case bytes.HasPrefix(raw, []byte{0x28, 0xb5, 0x2f, 0xfd}):
		z, err := zstd.NewReader(r)
		if err != nil {
			t.Fatal(err)
		}
		return z.IOReadCloser()
	default:
		return io.NopCloser(r)
	}
}

func TestNativeEnvironmentRejectsInvalidBase64(t *testing.T) {
	bundle := filepath.Join(t.TempDir(), "render-env")
	if err := os.WriteFile(bundle, []byte("MESSAGE=c2VjcmV0!\n"), 0600); err != nil {
		t.Fatal(err)
	}
	o := nativeOptions()
	o.BuildCommand = "printf BUILD_RAN"
	out, err := runNativeBuildShell(t, o, bundle)
	if err == nil || len(out) != 0 {
		t.Fatalf("invalid bundle must fail silently before build: err=%v, output=%q", err, out)
	}
}

// w8/356: BuildKit printed a RUN's stderr and stdout as two batches, so the
// build log showed a burst of stderr lines before the stdout written between
// them, and glued a newline-less stdout tail to a later stderr line. The env
// loader the RUN sources first sends stderr to stdout, so the command writes
// one stream in its own order. Its exit status, set -e and its own
// redirections are unchanged.
func TestNativeBuildCommandWritesOneStreamInOrder(t *testing.T) {
	for _, tc := range []struct {
		name, command, stdout string
		exit                  int
	}{
		{"interleaved burst", `for i in 1 2 3; do echo out-$i; echo err-$i >&2; done; printf partial; echo err-final >&2; exit 4`,
			"out-1\nerr-1\nout-2\nerr-2\nout-3\nerr-3\npartialerr-final\n", 4},
		{"set -e", "set -e; echo before; false; echo after", "before\n", 1},
		{"own capture of stderr", `x=$( { echo e >&2; echo o; } 2>&1 >/dev/null ); echo "captured:$x"`, "captured:e\n", 0},
		{"shell's own error", "bex-w8-356-missing; echo after", ": bex-w8-356-missing: command not found\nafter\n", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o := nativeOptions()
			o.BuildEnv, o.BuildCommand = nil, tc.command
			cmd := nativeBuildShell(t, o, prepareNativeEnv(t, o, nil))
			var stdout, stderr strings.Builder
			cmd.Stdout, cmd.Stderr = &stdout, &stderr
			if err := cmd.Run(); cmd.ProcessState == nil {
				t.Fatal(err)
			}
			if got := stdout.String(); !strings.HasSuffix(got, tc.stdout) || stderr.Len() != 0 || cmd.ProcessState.ExitCode() != tc.exit {
				t.Errorf("stdout %q (want it to end %q), stderr %q (want none), exit %d (want %d)",
					got, tc.stdout, stderr.String(), cmd.ProcessState.ExitCode(), tc.exit)
			}
		})
	}

	// Every native build sources the same loader first, and nothing but its
	// no-op revision lines runs before stderr joins stdout.
	cases := map[string]Options{"static": publishCheckOptions("dist")}
	for runtime := range nativeToolchains {
		o := nativeOptions()
		o.Runtime = runtime
		cases[runtime] = o
	}
	for name, o := range cases {
		df := nativeDockerfile(o)
		head, _, ok := strings.Cut(loaderOf(t, df), nativeOneStream)
		for line := range strings.Lines(head) {
			ok = ok && strings.HasPrefix(line, ": ")
		}
		if run, _ := buildRunLine(t, df); !ok || !strings.Contains(run, " "+strings.TrimSuffix(shellJSON(nativeEnvLoaderPrefix), `"]`)) {
			t.Errorf("%s: stderr does not join stdout before the build command:\n%s", name, df)
		}
	}
}

// w8/052: BuildKit names a failed RUN by its process string, which the failure
// summary quotes. The RUN must carry only the tenant's command behind one
// source line; the env loader lives in a COPY heredoc before it.
func TestNativeDockerfileRunNamesOnlyTheBuildCommand(t *testing.T) {
	o := nativeOptions()
	o.NativeEnvRevision = "1"
	var run string
	for line := range strings.SplitSeq(nativeDockerfile(o), "\n") {
		if strings.HasPrefix(line, "RUN ") {
			run = line
		}
	}
	want := `["/bin/bash","-c",". /opt/bex/load-env\nnpm ci && npm run build"]`
	if !strings.HasSuffix(run, want) {
		t.Fatalf("RUN = %s, want it to end %s", run, want)
	}
	for _, internal := range []string{"bex-native-env-rev", "while IFS", "base64 -d", "/run/secrets/render-env ["} {
		if strings.Contains(run[strings.Index(run, "["):], internal) {
			t.Errorf("RUN process string carries %q: %s", internal, run)
		}
	}
}

func TestNativeCommandFailureNamesTheCommand(t *testing.T) {
	// Captured from a real BuildKit build of the generated shape.
	tail := `#12 [stage-0 5/5] RUN --mount=type=secret,id=render-env,target=/run/secrets/render-env ["/bin/bash","-c",". /opt/bex/load-env\necho qa7-marker; exit 3"]
0.101 qa7-marker
------
ERROR: failed to build: failed to solve: process "/bin/bash -c . /opt/bex/load-env\necho qa7-marker; exit 3" did not complete successfully: exit code: 3`
	got, _ := nativeCommandFailure(tail)
	if !strings.HasSuffix(got, "ERROR: failed to build: build command 'echo qa7-marker; exit 3' exited with code 3") ||
		!strings.Contains(got, "0.101 qa7-marker") ||
		!strings.HasPrefix(got, "#12 [stage-0 5/5] RUN build command 'echo qa7-marker; exit 3'\n") {
		t.Fatalf("rewritten tail =\n%s", got)
	}
	for _, internal := range []string{"bex-native-env-rev", "/run/secrets/render-env", "base64 -d", "while IFS= read", "load-env"} {
		if strings.Contains(got, internal) {
			t.Errorf("rewritten tail still carries %q:\n%s", internal, got)
		}
	}
	// With secret-file mounts, and BuildKit's "> [step] RUN …:" error header.
	header := `> [stage-0 5/5] RUN --mount=type=secret,id=render-env,target=/run/secrets/render-env --mount=type=secret,id=bex-file-0,target=/etc/secrets/.npmrc,required=true ["/bin/bash","-c",". /opt/bex/load-env\nnpm ci"]:`
	if got, _ := nativeCommandFailure(header); got != "> [stage-0 5/5] RUN build command 'npm ci':" {
		t.Errorf("error header = %q", got)
	}

	// w5/077: captured from the pinned BuildKit (dockerfile:1.7) on a command
	// with quotes, a backslash and a newline. The header is the frontend's own
	// unquoting of the exec form, not JSON, so it names the command as printed;
	// the verdict, Go %q, names it exactly. Neither keeps bex's internals.
	captured := `#12 [stage-0 5/5] RUN --mount=type=secret,id=render-env,target=/run/secrets/render-env ["/bin/bash","-c",". /opt/bex/load-env\necho "done" && echo 'a\b' $HOME $BEX_UNSET_X\nexit 3"]
#12 ERROR: process "/bin/bash -c . /opt/bex/load-env\necho \"done\" && echo 'a\\b' $HOME $BEX_UNSET_X\nexit 3" did not complete successfully: exit code: 3
 > [stage-0 5/5] RUN --mount=type=secret,id=render-env,target=/run/secrets/render-env ["/bin/bash","-c",". /opt/bex/load-env\necho "done" && echo 'a\b' $HOME $BEX_UNSET_X\nexit 3"]:
error: failed to solve: process "/bin/bash -c . /opt/bex/load-env\necho \"done\" && echo 'a\\b' $HOME $BEX_UNSET_X\nexit 3" did not complete successfully: exit code: 3`
	const printed = `echo "done" && echo 'a\b' $HOME $BEX_UNSET_X\nexit 3`
	const exact = "echo \"done\" && echo 'a\\b' $HOME $BEX_UNSET_X\nexit 3"
	want := "#12 [stage-0 5/5] RUN build command '" + printed + "'\n" +
		"#12 ERROR: build command '" + exact + "' exited with code 3\n" +
		" > [stage-0 5/5] RUN build command '" + printed + "':\n" +
		"error: build command '" + exact + "' exited with code 3"
	if got, _ := nativeCommandFailure(captured); got != want {
		t.Errorf("captured failure\n got %q\nwant %q", got, want)
	}

	// A Dockerfile build's own RUN, and anything unparseable, are untouched.
	for _, keep := range []string{
		`ERROR: failed to solve: process "/bin/sh -c make" did not complete successfully: exit code: 2`,
		`process "/bin/bash -c npm test" did not complete successfully: exit code: 1`,
		"plain output",
	} {
		if got, _ := nativeCommandFailure(keep); got != keep {
			t.Errorf("nativeCommandFailure(%q) = %q, want unchanged", keep, got)
		}
	}
}

// TestNativeImageStartsWithEmptyPATH is w8/m61 t007's runtime boundary: the
// node toolchain's inherited docker-entrypoint.sh is resolved on the user's
// PATH, so PATH= stopped the container before the authored absolute start
// command. It builds the generated Dockerfile and runs it with an empty PATH.
// Opt-in: needs Docker and pulls the pinned node toolchain.
func TestNativeImageStartsWithEmptyPATH(t *testing.T) {
	if os.Getenv("BEX_BUILDKIT_INTEGRATION") == "" {
		t.Skip("set BEX_BUILDKIT_INTEGRATION=1 to build and run the generated image")
	}
	dir := t.TempDir()
	o := nativeOptions()
	o.Runtime = "node"
	o.BuildCommand = "/usr/local/bin/node -e 1"
	o.StartCommand = `/usr/local/bin/node -e 'console.log("started PATH=[" + process.env.PATH + "]")'`
	if err := os.WriteFile(filepath.Join(dir, "Dockerfile"), []byte(nativeDockerfile(o)), 0o600); err != nil {
		t.Fatal(err)
	}
	bundle := filepath.Join(dir, "render-env")
	if err := os.WriteFile(bundle, []byte("PATH=\n"), 0o600); err != nil { // an empty PATH, base64 of ""
		t.Fatal(err)
	}
	tag := fmt.Sprintf("bex-native-empty-path-it:%d", os.Getpid())
	t.Cleanup(func() { _ = exec.Command("docker", "image", "rm", "-f", tag).Run() })
	build := exec.Command("docker", "build", "-q", "-t", tag, "--secret", "id=render-env,src="+bundle, dir)
	build.Env = append(os.Environ(), "DOCKER_BUILDKIT=1")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	out, err := exec.Command("docker", "run", "--rm", "-e", "PATH=", tag).CombinedOutput()
	if err != nil || !strings.Contains(string(out), "started PATH=[]") {
		t.Fatalf("run with PATH= = %v\n%s; want the authored command to start with PATH still empty", err, out)
	}
}

// The generated service image clears the toolchain ENTRYPOINT before its
// absolute CMD (w8/m61); a static build has no CMD and keeps neither.
func TestNativeDockerfileClearsTheToolchainEntrypoint(t *testing.T) {
	df := nativeDockerfile(nativeOptions())
	entry, cmd := strings.Index(df, "\nENTRYPOINT []\n"), strings.Index(df, "\nCMD ")
	if entry < 0 || cmd < 0 || entry > cmd {
		t.Fatalf("service Dockerfile must clear ENTRYPOINT before CMD:\n%s", df)
	}
	static := nativeOptions()
	static.StaticSite = true
	if df := nativeDockerfile(static); strings.Contains(df, "ENTRYPOINT") || strings.Contains(df, "\nCMD ") {
		t.Fatalf("static Dockerfile gained a launch contract:\n%s", df)
	}
}

// w8/m73: every Node build — web/private/worker/cron share this generator, a
// static site defaults to Node — installs the pinned pnpm between FROM and the
// source, so the authored build and the started service both have it; no
// other runtime gains a Node package manager.
func TestNativeDockerfileSuppliesPnpmToNodeOnly(t *testing.T) {
	add := "ADD --link --checksum=" + nativePnpm.checksum + " https://registry.npmjs.org/pnpm/-/pnpm-" + nativePnpm.version + ".tgz "
	static := nativeOptions()
	static.StaticSite, static.Runtime, static.StartCommand = true, "", ""
	for name, o := range map[string]Options{"service": nativeOptions(), "static": static} {
		df := nativeDockerfile(o)
		from, pnpm, src := strings.Index(df, "\nFROM "), strings.Index(df, "\n"+add), strings.Index(df, "\nCOPY . .\n")
		if from < 0 || pnpm < from || src < pnpm || !strings.Contains(df, "/usr/local/bin/pnpm && ln -sf ") {
			t.Errorf("%s: pnpm must be installed after FROM and before the source:\n%s", name, df)
		}
	}
	for runtime := range nativeToolchains {
		if runtime == nativeNodeRuntime {
			continue
		}
		o := nativeOptions()
		o.Runtime = runtime
		if df := nativeDockerfile(o); strings.Contains(df, "pnpm") {
			t.Errorf("%s gained pnpm:\n%s", runtime, df)
		}
	}
}

// Primary Node gets Yarn 1 from the named reviewed source (w4/320): Node 26's
// official image ships none, and the source is not "whatever the default line
// is", so a 26 default could not silently drop it. The layer sits after FROM,
// before the source and authored build, for services and static builds alike,
// and does not depend on the env revision.
func TestNativeDockerfileSuppliesYarnToNode(t *testing.T) {
	source, ok := nativeToolchains[nativeNodeRuntime].find(nativeYarnSourceLine)
	if !ok || source.image == "" {
		t.Fatalf("Yarn source line %q is not a reviewed Node line", nativeYarnSourceLine)
	}
	copyYarn := "COPY --link --from=" + source.image + " " + nativeYarnDir + " " + nativeYarnDir + "\n"
	static := nativeOptions()
	static.StaticSite, static.Runtime, static.StartCommand = true, "", ""
	revised := nativeOptions()
	revised.NativeEnvRevision = "changed"
	for name, o := range map[string]Options{"service": nativeOptions(), "static": static, "revised": revised} {
		df := nativeDockerfile(o)
		from, yarn, src := strings.Index(df, "\nFROM "), strings.Index(df, "\n"+copyYarn), strings.Index(df, "\nCOPY . .\n")
		if from < 0 || yarn < from || src < yarn || !strings.Contains(df, "/bin/yarnpkg /usr/local/bin/yarnpkg\n") {
			t.Errorf("%s: Yarn must come from %s after FROM and before the source:\n%s", name, source.image, df)
		}
	}
}

// The pnpm pin is a generated-Dockerfile cache input: unchanged it is stable
// (and independent of the env revision, so the pnpm layers stay warm across
// env edits); a changed version or checksum changes the Dockerfile, so BuildKit
// cannot reuse a layer holding the previous pnpm.
func TestNativePnpmPinKeysTheCache(t *testing.T) {
	pnpmLines := func(df string) []string {
		var out []string
		for line := range strings.SplitSeq(df, "\n") {
			if strings.Contains(line, "pnpm") {
				out = append(out, line)
			}
		}
		return out
	}
	a, b := nativeOptions(), nativeOptions()
	a.NativeEnvRevision, b.NativeEnvRevision = "1", "2"
	if !slices.Equal(pnpmLines(nativeDockerfile(a)), pnpmLines(nativeDockerfile(b))) || len(pnpmLines(nativeDockerfile(a))) != 2 {
		t.Fatalf("pnpm layers must not depend on the env revision:\n%v\n%v", pnpmLines(nativeDockerfile(a)), pnpmLines(nativeDockerfile(b)))
	}
	before := nativeDockerfile(a)
	if before != nativeDockerfile(a) {
		t.Fatal("unchanged inputs must keep a stable Dockerfile")
	}
	saved := nativePnpm
	t.Cleanup(func() { nativePnpm = saved })
	for _, change := range []func(){
		func() { nativePnpm.version = saved.version + "-changed" },
		func() { nativePnpm.checksum = "sha256:" + strings.Repeat("0", 64) },
	} {
		nativePnpm = saved
		change()
		if after := nativeDockerfile(a); after == before {
			t.Errorf("a changed pnpm pin %+v reused the Dockerfile", nativePnpm)
		}
	}
}

// TestNativeImageRunsAnOptedInBun is w8/m71's execution gate: for sweep306's
// BUN_VERSION=1.3.4, the resolved Dockerfile builds on a node and a python
// base (no node on PATH), the authored build runs bun and records the
// requested version from the env bundle, and the started image runs bun again:
// Bun 1.3.4 itself, the exact release Render installs (w8/315), and 1.1.38,
// which no reviewed line carries (w8/372). Each reviewed line's patch builds
// on that line's pinned image with no swap, so a line whose version field
// disagrees with its image fails here (w3/m635). Opt-in: needs Docker and
// pulls the pinned toolchain and Bun images.
func TestNativeImageRunsAnOptedInBun(t *testing.T) {
	if os.Getenv("BEX_BUILDKIT_INTEGRATION") == "" {
		t.Skip("set BEX_BUILDKIT_INTEGRATION=1 to build and run the generated image")
	}
	type bunCase struct{ runtime, bun string }
	cases := append(make([]bunCase, 0, 3+len(nativeBun.lines)), bunCase{"node", "1.3.4"}, bunCase{"python", "1.3.4"}, bunCase{"node", "1.1.38"})
	for _, l := range nativeBun.lines {
		cases = append(cases, bunCase{"node", l.version})
	}
	for _, c := range cases {
		runtime := c.runtime
		t.Run(runtime+"/"+c.bun, func(t *testing.T) {
			o := nativeOptions()
			o.Runtime = runtime
			o.BuildCommand = `bun -e 'require("node:fs").writeFileSync("built.txt", Bun.version + " requested=" + process.env.BUN_VERSION)' && bunx --version`
			o.StartCommand = `bun -e 'console.log("bun runtime=" + Bun.version + " built=" + require("node:fs").readFileSync("built.txt", "utf8"))'`
			useCommonBasePlatform(t)
			bundle, dockerfile, src := writeResolveFixture(t, o, map[string]string{"BUN_VERSION": c.bun}, nil)
			if _, err := resolveNativeBuild(runtime, bundle, dockerfile, src); err != nil {
				t.Fatal(err)
			}
			must(t, os.Rename(dockerfile, filepath.Join(src, "Dockerfile")))
			tag := fmt.Sprintf("bex-native-bun-it-%s-%s:%d", runtime, c.bun, os.Getpid())
			t.Cleanup(func() { _ = exec.Command("docker", "image", "rm", "-f", tag).Run() })
			build := exec.Command("docker", "build", "-q", "-t", tag, "--secret", "id=render-env,src="+bundle, src)
			build.Env = append(os.Environ(), "DOCKER_BUILDKIT=1")
			if out, err := build.CombinedOutput(); err != nil {
				t.Fatalf("build: %v\n%s", err, out)
			}
			out, err := exec.Command("docker", "run", "--rm", tag).CombinedOutput()
			want := "bun runtime=" + c.bun + " built=" + c.bun + " requested=" + c.bun
			if err != nil || !strings.Contains(string(out), want) {
				t.Fatalf("run = %v\n%s; want %q", err, out, want)
			}
		})
	}
}

// TestNativeImageRunsPoetry is w8/m72's execution gate: for sweep307's
// PYTHON_VERSION=3.12 + POETRY_VERSION=2.1.3, the authored build runs poetry
// and the started image runs it again, both reporting the resolved release on
// the selected Python, while the application's own interpreter cannot import
// Poetry (the tool lives in its own virtualenv). With no POETRY_VERSION the
// default release is supplied. Opt-in: needs Docker and network for PyPI.
func TestNativeImageRunsPoetry(t *testing.T) {
	if os.Getenv("BEX_BUILDKIT_INTEGRATION") == "" {
		t.Skip("set BEX_BUILDKIT_INTEGRATION=1 to build and run the generated image")
	}
	for _, tc := range []struct{ name, request, want string }{
		{"override", "2.1.3", "2.1.3"},
		{"default", "", defaultPoetryVersion},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o := nativeOptions()
			o.Runtime = "python"
			probe := `python -c 'import importlib.util,platform; print("app-python=" + platform.python_version() + " app-imports-poetry=" + str(importlib.util.find_spec("poetry") is not None))'`
			o.BuildCommand = `poetry --version > built.txt && ` + probe + ` >> built.txt`
			o.StartCommand = `echo "runtime $(poetry --version)"; ` + probe + `; echo "built $(cat built.txt | tr '\n' ' ')"`
			env := map[string]string{"PYTHON_VERSION": "3.12"}
			if tc.request != "" {
				env["POETRY_VERSION"] = tc.request
			}
			useCommonBasePlatform(t)
			bundle, dockerfile, src := writeResolveFixture(t, o, env, nil)
			if _, err := resolveNativeBuild("python", bundle, dockerfile, src); err != nil {
				t.Fatal(err)
			}
			must(t, os.Rename(dockerfile, filepath.Join(src, "Dockerfile")))
			tag := fmt.Sprintf("bex-native-poetry-it-%s:%d", tc.name, os.Getpid())
			t.Cleanup(func() { _ = exec.Command("docker", "image", "rm", "-f", tag).Run() })
			build := exec.Command("docker", "build", "-q", "-t", tag, "--secret", "id=render-env,src="+bundle, src)
			build.Env = append(os.Environ(), "DOCKER_BUILDKIT=1")
			if out, err := build.CombinedOutput(); err != nil {
				t.Fatalf("build: %v\n%s", err, out)
			}
			out, err := exec.Command("docker", "run", "--rm", tag).CombinedOutput()
			py312, _ := nativeToolchains["python"].find("3.12")
			for _, want := range []string{
				"runtime Poetry (version " + tc.want + ")",
				"app-python=" + py312.version + " app-imports-poetry=False",
				"built Poetry (version " + tc.want + ") app-python=" + py312.version + " app-imports-poetry=False",
			} {
				if err != nil || !strings.Contains(string(out), want) {
					t.Fatalf("run = %v\n%s; want %q", err, out, want)
				}
			}
		})
	}
}

// TestNativeImageRunsPnpm is w8/m73's execution gate: sweep315's native Node
// services ran `pnpm --version` and died 127 at build and runtime. For every
// reviewed Node line the resolved Dockerfile must build with a real pnpm — its
// version plus a dependency-free `pnpm run` script — while the primary version
// choice, npm and Yarn keep working, and the started service must find the
// same pnpm on the standard and a narrow PATH. A static site (Node is its
// implicit toolchain) gets it for the build and keeps the output where the
// publish Job extracts it. Opt-in: needs Docker, pulls the pinned node
// toolchains and the pinned pnpm tarball.
func TestNativeImageRunsPnpm(t *testing.T) {
	if os.Getenv("BEX_BUILDKIT_INTEGRATION") == "" {
		t.Skip("set BEX_BUILDKIT_INTEGRATION=1 to build and run the generated image")
	}
	pkg := map[string]string{"package.json": `{"name":"bex-pnpm-fixture","version":"1.0.0","private":true,` +
		`"scripts":{"marker":"node -e \"console.log('pnpm-script-ran')\""}}`}
	const build = `pnpm --version > pnpm.txt && pnpm run --silent marker > marker.txt && npm --version > npm.txt && node --version > node.txt` +
		` && yarn --version > yarn.txt && yarn --silent run marker > yarn-marker.txt`
	const report = `echo "pnpm=$(pnpm --version) built=$(cat pnpm.txt) script=$(cat marker.txt) node=$(cat node.txt) npm=$(cat npm.txt)` +
		` yarn-built=$(cat yarn.txt) yarn-script=$(cat yarn-marker.txt) yarn=$(yarn --version) yarnpkg=$(yarnpkg --version)"`
	dockerBuild := func(t *testing.T, o Options, line string) string {
		t.Helper()
		return buildResolvedImage(t, o, map[string]string{"NODE_VERSION": line}, pkg, fmt.Sprintf("bex-native-pnpm-it-%s-%t:%d", line, o.StaticSite, os.Getpid()))
	}
	for _, l := range nativeToolchains[nativeNodeRuntime].lines {
		t.Run("node"+l.line, func(t *testing.T) {
			o := nativeOptions()
			o.BuildCommand, o.StartCommand = build, report
			tag := dockerBuild(t, o, l.line)
			want := "pnpm=" + nativePnpm.version + " built=" + nativePnpm.version + " script=pnpm-script-ran node=v" + l.version + " npm="
			for _, path := range []string{"", "/usr/local/bin:/usr/bin:/bin"} {
				args := []string{"run", "--rm", tag}
				if path != "" {
					args = []string{"run", "--rm", "-e", "PATH=" + path, tag}
				}
				out, err := exec.Command("docker", args...).CombinedOutput()
				if err != nil || !strings.Contains(string(out), want) {
					t.Fatalf("run PATH=%q = %v\n%s; want %q", path, err, out, want)
				}
				// Yarn 1 runs at build and runtime on every line, Node 26
				// included, whose official image ships none (w4/320).
				if !strings.Contains(string(out), " yarn-built=1.22.22 yarn-script=pnpm-script-ran yarn=1.22.22 yarnpkg=1.22.22") {
					t.Fatalf("yarn missing or wrong:\n%s", out)
				}
				t.Logf("PATH=%q: %s", path, out)
			}
		})
	}
	t.Run("static", func(t *testing.T) {
		o := nativeOptions()
		o.StaticSite, o.Runtime, o.StartCommand = true, "", ""
		o.BuildCommand = build + " && mkdir -p public && cp pnpm.txt marker.txt yarn.txt public/"
		out, err := exec.Command("docker", "run", "--rm", "--entrypoint", "/bin/cat", dockerBuild(t, o, "26"),
			"/opt/render/project/src/public/pnpm.txt", "/opt/render/project/src/public/marker.txt", "/opt/render/project/src/public/yarn.txt").CombinedOutput()
		if want := nativePnpm.version + "\npnpm-script-ran\n1.22.22\n"; err != nil || string(out) != want {
			t.Fatalf("static publish dir = %v %q, want %q", err, out, want)
		}
	})
}

// TestNativeImageRunsJSToolsBesidePrimaries is the JS companion's execution
// gate: Ruby/Python (w8/m77) and Go/Rust/Elixir (w4/m213) services died on
// `node: command not found`. On every Ruby, Go, Rust and Elixir line and on
// Python 3.12 the authored build runs node, npm, Yarn and pnpm (each running a
// package.json script) beside the primary toolchain's own tools, and the
// started service finds them all again. Elixir 1.18/1.19 are Debian trixie,
// the rest bookworm, so this is what proves the copied Node binary runs on
// each base. Opt-in: needs Docker, pulls the pinned toolchain images and pnpm
// tarball.
func TestNativeImageRunsJSToolsBesidePrimaries(t *testing.T) {
	if os.Getenv("BEX_BUILDKIT_INTEGRATION") == "" {
		t.Skip("set BEX_BUILDKIT_INTEGRATION=1 to build and run the generated image")
	}
	pkg := `{"name":"bex-js-companion","version":"1.0.0","private":true,"scripts":{"marker":"node -e \"process.stdout.write('script-ran')\""}}`
	js := `node=$(node --version) npm=$(npm --version) yarn=$(yarn --version) pnpm=$(pnpm --version)` +
		` npm-run=$(npm run --silent marker) yarn-run=$(yarn --silent run marker) pnpm-run=$(pnpm run --silent marker)`
	node24, _ := nativeToolchains["node"].find("24")
	wantJS := "node=v" + node24.version + " npm=" // npm's own version varies with the Node line's bundle
	wantRuns := "yarn=1.22.22 pnpm=" + nativePnpm.version + " npm-run=script-ran yarn-run=script-ran pnpm-run=script-ran"
	type tc struct {
		name, runtime, primary, wantPrimary string
		env, files                          map[string]string
	}
	cases := make([]tc, 0, len(nativeToolchains["ruby"].lines)+1+len(nativeToolchains["go"].lines)+1+len(nativeToolchains["elixir"].lines))
	for _, l := range nativeToolchains["ruby"].lines {
		cases = append(cases, tc{"ruby-" + l.line, "ruby", `ruby=$(ruby -e 'print RUBY_VERSION') bundler=$(bundle --version | cut -d' ' -f3) gem=$(gem --version)`, "ruby=" + l.version + " bundler=",
			nil, map[string]string{".ruby-version": l.version + "\n"}})
	}
	py312, _ := nativeToolchains["python"].find("3.12")
	cases = append(cases, tc{"python-3.12", "python", `python=$(python -c 'import platform; print(platform.python_version())') pip=$(pip --version | cut -d' ' -f2) $(poetry --version)`, "python=" + py312.version + " pip=",
		map[string]string{"PYTHON_VERSION": "3.12"}, nil})
	for _, l := range nativeToolchains["go"].lines {
		cases = append(cases, tc{"go-" + l.line, "go", `go=$(go version | cut -d' ' -f3)`, "go=go" + l.line + ".", nil, nil})
	}
	cases = append(cases, tc{"rust-1", "rust", `rustc=$(rustc --version | cut -d' ' -f2) cargo=$(cargo --version | cut -d' ' -f2)`, "rustc=1.", nil, nil})
	for _, l := range nativeToolchains["elixir"].lines {
		cases = append(cases, tc{"elixir-" + l.line, "elixir",
			`elixir=$(elixir -e 'IO.write System.version()') otp=$(erl -noshell -eval 'io:put_chars(erlang:system_info(otp_release)), halt().')`,
			"elixir=" + l.version + " otp=" + l.otp, map[string]string{"ELIXIR_VERSION": l.version}, nil})
	}
	// An exact Erlang/OTP (w8/197) builds on the official erlang image with
	// hexpm's Elixir: the same tools must run there, on the requested release.
	// hexpm has no image of the last two pairs, and Elixir 1.18.6 no build for
	// OTP 28 (w8-routine/630).
	for _, pair := range [][2]string{{"1.19.5", "28.3"}, {"1.20.5", "28.4"}, {"1.18.6", "28.3"}} {
		cases = append(cases, tc{"elixir-" + pair[0] + "-otp-" + pair[1], "elixir",
			`elixir=$(elixir -e 'IO.write System.version()') otp=$(cat "$(erl -noshell -eval 'io:put_chars(code:root_dir()), halt().')/releases/28/OTP_VERSION") mix=$(mix --version | tail -1 | cut -d' ' -f2) rebar3=$(rebar3 version | cut -d' ' -f2)`,
			"elixir=" + pair[0] + " otp=" + pair[1] + ".", map[string]string{"ELIXIR_VERSION": pair[0], "ERLANG_VERSION": pair[1]}, nil})
	}
	// An Elixir no line carries builds on the newest OTP major it supports,
	// and a line's Elixir on another major than the line's (w8/373).
	elixirCompiled := `elixir=$(elixir -e 'IO.write System.version()') otp=$(erl -noshell -eval 'io:put_chars(erlang:system_info(otp_release)), halt().') $(elixir --version | tail -1)`
	cases = append(cases,
		tc{"elixir-1.16.3", "elixir", elixirCompiled, "elixir=1.16.3 otp=26 Elixir 1.16.3 (compiled with Erlang/OTP 26)", map[string]string{"ELIXIR_VERSION": "1.16.3"}, nil},
		tc{"elixir-1.12", "elixir", elixirCompiled, "elixir=1.12.3 otp=24 Elixir 1.12.3 (compiled with Erlang/OTP 24)", map[string]string{"ELIXIR_VERSION": "1.12"}, nil},
		tc{"elixir-1.18.4-otp-27.3", "elixir",
			`elixir=$(elixir -e 'IO.write System.version()') otp=$(cat "$(erl -noshell -eval 'io:put_chars(code:root_dir()), halt().')/releases/27/OTP_VERSION")`,
			"elixir=1.18.4 otp=27.3.", map[string]string{"ELIXIR_VERSION": "1.18.4", "ERLANG_VERSION": "27.3"}, nil})
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			o := nativeOptions()
			o.Runtime = c.runtime
			o.BuildCommand = `echo "` + c.primary + ` ` + js + `" > built.txt`
			o.StartCommand = `echo "runtime ` + c.primary + ` ` + js + `"; echo "built $(cat built.txt)"`
			files := map[string]string{"package.json": pkg}
			maps.Copy(files, c.files)
			useCommonBasePlatform(t)
			bundle, dockerfile, src := writeResolveFixture(t, o, c.env, files)
			if _, err := resolveNativeBuild(c.runtime, bundle, dockerfile, src); err != nil {
				t.Fatal(err)
			}
			must(t, os.Rename(dockerfile, filepath.Join(src, "Dockerfile")))
			tag := fmt.Sprintf("bex-native-js-it-%s:%d", c.name, os.Getpid())
			t.Cleanup(func() { _ = exec.Command("docker", "image", "rm", "-f", tag).Run() })
			build := exec.Command("docker", "build", "-q", "-t", tag, "--secret", "id=render-env,src="+bundle, src)
			build.Env = append(os.Environ(), "DOCKER_BUILDKIT=1")
			if out, err := build.CombinedOutput(); err != nil {
				t.Fatalf("build: %v\n%s", err, out)
			}
			out, err := exec.Command("docker", "run", "--rm", tag).CombinedOutput()
			for _, prefix := range []string{"runtime ", "built "} {
				line := ""
				for l := range strings.SplitSeq(string(out), "\n") {
					if strings.HasPrefix(l, prefix) {
						line = l
					}
				}
				for _, want := range []string{c.wantPrimary, wantJS, wantRuns} {
					if err != nil || !strings.Contains(line, want) {
						t.Fatalf("%sline = %q (run err %v)\n%s\nwant %q", prefix, line, err, out, want)
					}
				}
				if c.runtime == "python" && !strings.Contains(line, "Poetry (version "+defaultPoetryVersion+")") {
					t.Fatalf("%sline lost Poetry: %q", prefix, line)
				}
			}
		})
	}
}

// runJobBuildctl runs o's exact Job buildctl args, OCI archive output
// included, through the pinned BuildKit image against the src checkout and
// the native preparer directory, writing to out; extra are further docker run
// arguments (a cache volume). It returns BuildKit's log.
func runJobBuildctl(t *testing.T, o Options, src, native, out string, extra ...string) []byte {
	t.Helper()
	args := containerByName(BuildJob(o, o.ImageRef()).Spec.Template.Spec.Containers, "buildkit").Args
	for i := range args {
		if strings.HasPrefix(args[i], "context=") {
			args[i] = "context=/src"
		}
	}
	run := append([]string{"run", "--rm", "--privileged", "--entrypoint", "buildctl-daemonless.sh",
		"-v", src + ":/src:ro", "-v", native + ":/native:ro", "-v", out + ":" + outputMount}, extra...)
	log, err := exec.Command("docker", append(append(run, defaultBuildkitImage), args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("buildkit: %v\n%s", err, log)
	}
	return log
}

// buildResolvedImage runs the resolve phase over o's generated Dockerfile with
// env and the source files src, then builds it with BuildKit as tag, removed
// when the test ends.
func buildResolvedImage(t *testing.T, o Options, env, src map[string]string, tag string) string {
	t.Helper()
	if out, err := dockerBuildResolved(t, o, env, src, tag); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	return tag
}

// commonBasePlatform is the platform docker must be told to build and run an
// image on nativeCommonBase with, or "" when this daemon's own will do. The
// base is published for linux/amd64 alone, which production runs, so an arm64
// daemon (a Mac's, or an arm64 Linux host's) has to emulate it.
var commonBasePlatform = sync.OnceValues(func() (string, error) {
	arch, err := exec.Command("docker", "version", "-f", "{{.Server.Arch}}").Output()
	if err != nil {
		return "", fmt.Errorf("docker version: %w", err)
	}
	builder, err := exec.Command("docker", "buildx", "inspect").Output()
	if err != nil {
		return "", fmt.Errorf("docker buildx inspect: %w", err)
	}
	return platformForCommonBase(strings.TrimSpace(string(arch)), string(builder))
})

// platformForCommonBase is commonBasePlatform for a daemon of architecture
// arch whose builder `docker buildx inspect` describes.
func platformForCommonBase(arch, builder string) (string, error) {
	const platform = "linux/amd64"
	if "linux/"+arch == platform {
		return "", nil
	}
	if !strings.Contains(builder, platform) {
		return "", fmt.Errorf("the native base image is published for %s only, which this %s Docker cannot emulate yet; "+
			"add it with: docker run --privileged --rm tonistiigi/binfmt --install amd64", platform, arch)
	}
	return platform, nil
}

// useCommonBasePlatform has the rest of t build and run images on
// nativeCommonBase, on any host. A DOCKER_DEFAULT_PLATFORM already set wins.
func useCommonBasePlatform(t *testing.T) {
	t.Helper()
	const variable = "DOCKER_DEFAULT_PLATFORM"
	if os.Getenv(variable) != "" {
		return
	}
	platform, err := commonBasePlatform()
	if err != nil {
		t.Fatal(err)
	}
	if platform != "" {
		t.Setenv(variable, platform)
	}
}

func TestPlatformForCommonBase(t *testing.T) {
	const mac = "Platforms:        linux/arm64, linux/amd64, linux/amd64/v2, linux/386"
	for name, c := range map[string]struct{ arch, builder, want, fails string }{
		"an amd64 host needs none":            {arch: "amd64", builder: "Platforms: linux/amd64, linux/386"},
		"an arm64 host emulates":              {arch: "arm64", builder: mac, want: "linux/amd64"},
		"an arm64 host without the emulation": {arch: "arm64", builder: "Platforms: linux/arm64, linux/arm/v7", fails: "binfmt --install amd64"},
	} {
		got, err := platformForCommonBase(c.arch, c.builder)
		if got != c.want || (err != nil) != (c.fails != "") || err != nil && !strings.Contains(err.Error(), c.fails) {
			t.Errorf("%s: %q, %v; want %q, an error with %q", name, got, err, c.want, c.fails)
		}
	}
}

// dockerBuildResolved is buildResolvedImage for a build that may fail: it
// returns BuildKit's plain step log and the build's error.
func dockerBuildResolved(t *testing.T, o Options, env, src map[string]string, tag string) ([]byte, error) {
	t.Helper()
	useCommonBasePlatform(t)
	bundle, dockerfile, dir := writeResolveFixture(t, o, env, src)
	if _, err := resolveNativeBuildOf(o, bundle, dockerfile, dir); err != nil {
		t.Fatal(err)
	}
	must(t, os.Rename(dockerfile, filepath.Join(dir, "Dockerfile")))
	t.Cleanup(func() { _ = exec.Command("docker", "image", "rm", "-f", tag).Run() })
	cmd := exec.Command("docker", "build", "--progress=plain", "-t", tag, "--secret", "id=render-env,src="+bundle, dir)
	cmd.Env = append(os.Environ(), "DOCKER_BUILDKIT=1")
	return cmd.CombinedOutput()
}

// TestNativeGoBuildsCurrentAndOldModules is w5/m144's execution gate: the Go
// line tracks Go's latest stable release, as Render builds with, so a module
// declaring that release builds — the official image's GOTOOLCHAIN=local
// refused it on the old 1.24 line — and so does an older one, per Go's
// compatibility promise. Opt-in: needs Docker.
func TestNativeGoBuildsCurrentAndOldModules(t *testing.T) {
	if os.Getenv("BEX_BUILDKIT_INTEGRATION") == "" {
		t.Skip("set BEX_BUILDKIT_INTEGRATION=1 to build and run the generated image")
	}
	mainGo := "package main\n\nimport (\n\t\"fmt\"\n\t\"net/http\"\n\t\"os\"\n\t\"runtime\"\n)\n\nfunc main() {\n\thttp.HandleFunc(\"/\", func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, runtime.Version()) })\n\t_ = http.ListenAndServe(\":\"+os.Getenv(\"PORT\"), nil)\n}\n"
	for i, goLine := range []string{nativeToolchains["go"].defaultLine, "1.21"} {
		t.Run("go "+goLine, func(t *testing.T) {
			o := nativeOptions()
			o.Runtime, o.BuildEnv = "go", nil
			o.BuildCommand = "go build -o app ."
			o.StartCommand = "./app"
			tag := buildResolvedImage(t, o, nil, map[string]string{
				"go.mod":  "module example.com/m144\n\ngo " + goLine + "\n",
				"main.go": mainGo,
			}, fmt.Sprintf("bex-native-go-it-%d:%d", i, os.Getpid()))
			body, _ := runServing(t, tag, fmt.Sprintf("bex-native-go-it-%d-%d", i, os.Getpid()), "http://127.0.0.1:10000/")
			if !strings.HasPrefix(body, "go"+nativeToolchains["go"].defaultLine+".") {
				t.Fatalf("served %q, want a go%s.x runtime", body, nativeToolchains["go"].defaultLine)
			}
		})
	}
}

// w2/m254 t016: a build source carrier's native build needs no start command
// (each linked service supplies its own) and bakes no CMD, while keeping the
// runtime's environment; a service build still requires and bakes one.
func TestBuildOnlyNativeBuildNeedsNoStartCommand(t *testing.T) {
	o := nativeOptions()
	o.StartCommand = ""
	if err := validateNativeOptions(o); err == nil {
		t.Fatal("a service's native build without a start command was accepted")
	}
	o.BuildOnly = true
	if err := validateNativeOptions(o); err != nil {
		t.Fatalf("a build source's native build: %v", err)
	}
	dockerfile := nativeDockerfile(o)
	if strings.Contains(dockerfile, "\nCMD ") || !strings.Contains(dockerfile, "ENV PORT=10000") {
		t.Fatalf("build-only Dockerfile must keep the runtime env and bake no CMD:\n%s", dockerfile)
	}
	o.BuildOnly, o.StartCommand = false, "npm start"
	if dockerfile := nativeDockerfile(o); !strings.Contains(dockerfile, "\nCMD ") {
		t.Fatalf("a service's Dockerfile lost its CMD:\n%s", dockerfile)
	}
	// An empty build command runs none, on a build source as on a service
	// (w6/m782).
	o.BuildOnly, o.BuildCommand = true, ""
	if err := validateNativeOptions(o); err != nil {
		t.Fatalf("a build source's native build without a build command: %v", err)
	}
}

// nativeLinkStep returns the generated Dockerfile's secret-file link step, or
// "" when there is none.
func nativeLinkStep(dockerfile string) string {
	return nativeRootFileStep(dockerfile, "ln -sfn ")
}

// nativeUnlinkStep returns a static site's step that takes the secret files'
// names out of its root directory, or "" when there is none.
func nativeUnlinkStep(dockerfile string) string {
	return nativeRootFileStep(dockerfile, "rm -f ")
}

// nativeRootFileStep is the Dockerfile's step over the secret files in the
// working directory whose action holds verb.
func nativeRootFileStep(dockerfile, verb string) string {
	for line := range strings.SplitSeq(dockerfile, "\n") {
		if strings.HasPrefix(line, "RUN set -e; for name in ") && strings.Contains(line, verb) {
			return line
		}
	}
	return ""
}

// w8/m154: Render has a native service's secret files in the service root as
// well as /etc/secrets ("For non-Docker services, the file is also available
// in your service's root directory"); bex had them at /etc/secrets only. Every
// native runtime's image links each file from its working directory, by name
// only. The build command already has the links (w4/m738,
// TestNativeBuildCommandFindsSecretFilesInTheRoot); this step after it puts
// back any the command removed.
func TestNativeSecretFilesLinkedInServiceRoot(t *testing.T) {
	const want = `RUN set -e; for name in .env cfg.json; do [ -d "./$name" ] && [ ! -L "./$name" ] || ln -sfn "/etc/secrets/$name" "./$name"; done`
	for _, runtime := range []string{"node", "python", "ruby", "go", "rust", "elixir"} {
		o := nativeOptions()
		o.Runtime = runtime
		o.NativeFilesSecrets, o.NativeFiles = []string{"bld-web-native-files"}, []string{".env", "cfg.json"}
		if err := validateNativeOptions(o); err != nil {
			t.Fatalf("%s: %v", runtime, err)
		}
		dockerfile := nativeDockerfile(o)
		if got := nativeLinkStep(dockerfile); got != want {
			t.Fatalf("%s link step = %q, want %q", runtime, got, want)
		}
		// After the build command, which may have removed a link; before the
		// runtime settings.
		build := strings.Index(dockerfile, "RUN --mount=type=secret,id=render-env")
		link := strings.Index(dockerfile, want)
		port := strings.Index(dockerfile, "ENV PORT=10000")
		if build < 0 || build >= link || link >= port {
			t.Fatalf("%s: link step is not between the build command and the runtime settings:\n%s", runtime, dockerfile)
		}
		// Names only: the image never carries a secret file's contents.
		for _, reject := range []string{"COPY /etc/secrets", "COPY --from=bex-file", "cp /etc/secrets"} {
			if strings.Contains(dockerfile, reject) {
				t.Fatalf("%s: the image must link, not copy, secret files (%q):\n%s", runtime, reject, dockerfile)
			}
		}
	}

	// A cron job or worker built without a baked start command gets them too.
	buildOnly := nativeOptions()
	buildOnly.BuildOnly, buildOnly.StartCommand = true, ""
	buildOnly.NativeFilesSecrets, buildOnly.NativeFiles = []string{"bld-web-native-files"}, []string{".env", "cfg.json"}
	if got := nativeLinkStep(nativeDockerfile(buildOnly)); got != want {
		t.Fatalf("build-only link step = %q, want %q", got, want)
	}

	// No secret files: no step, the Dockerfile is what it was.
	if got := nativeLinkStep(nativeDockerfile(nativeOptions())); got != "" {
		t.Fatalf("a service without secret files got the step %q", got)
	}
	// A static site's image never runs, so it has no service root to link in.
	static := nativeOptions()
	static.StaticSite, static.StartCommand = true, ""
	static.NativeFilesSecrets, static.NativeFiles = []string{"bld-web-native-files"}, []string{".env"}
	if got := nativeLinkStep(nativeDockerfile(static)); got != "" {
		t.Fatalf("a static site got the step %q", got)
	}
	// And a service's image keeps its links: only a static site unlinks.
	if got := nativeUnlinkStep(nativeDockerfile(buildOnly)); got != "" {
		t.Fatalf("a service got the static site's unlink step %q", got)
	}
}

// Execute the generated step in a service root: a missing path and an existing
// repository file both become the link (the secret file wins), a directory of
// that name is left alone, and names that start with a dot or a dash work.
func TestNativeSecretFileLinkStepRuns(t *testing.T) {
	o := nativeOptions()
	o.NativeFilesSecrets, o.NativeFiles = []string{"bld-web-native-files"}, []string{"-dash.txt", ".env", "confdir", "existing.txt", "new.json", "relinked"}
	if err := validateNativeOptions(o); err != nil {
		t.Fatal(err)
	}
	step := nativeLinkStep(nativeDockerfile(o))
	script, ok := strings.CutPrefix(step, "RUN ")
	if !ok {
		t.Fatalf("no link step in the Dockerfile")
	}
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "existing.txt"), []byte("repo copy"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "confdir"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "confdir", "keep.txt"), []byte("in dir"), 0o644); err != nil {
		t.Fatal(err)
	}
	// A link left by an earlier layer, pointing at a directory: replaced, not
	// descended into.
	if err := os.Symlink(filepath.Join(root, "confdir"), filepath.Join(root, "relinked")); err != nil {
		t.Fatal(err)
	}
	for range 2 { // running it again changes nothing
		cmd := exec.Command("/bin/sh", "-c", script)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("link step failed: %v\n%s", err, out)
		}
	}
	// A link that cannot be made fails the step, also when a later name works.
	readOnly := filepath.Join(t.TempDir(), "ro")
	if err := os.Mkdir(readOnly, 0o555); err != nil {
		t.Fatal(err)
	}
	if os.Geteuid() != 0 { // root writes through the mode bits
		cmd := exec.Command("/bin/sh", "-c", script)
		cmd.Dir = readOnly
		if out, err := cmd.CombinedOutput(); err == nil {
			t.Fatalf("the step succeeded in a directory it cannot write:\n%s", out)
		}
	}
	for _, name := range []string{"-dash.txt", ".env", "existing.txt", "new.json", "relinked"} {
		target, err := os.Readlink(filepath.Join(root, name))
		if err != nil || target != "/etc/secrets/"+name {
			t.Errorf("%s -> %q (err %v), want a link to /etc/secrets/%s", name, target, err, name)
		}
	}
	info, err := os.Lstat(filepath.Join(root, "confdir"))
	if err != nil || !info.IsDir() {
		t.Fatalf("confdir = %v (err %v), want the repository's directory left alone", info, err)
	}
	if kept, err := os.ReadFile(filepath.Join(root, "confdir", "keep.txt")); err != nil || string(kept) != "in dir" {
		t.Fatalf("confdir/keep.txt = %q (err %v), want it untouched", kept, err)
	}
	if _, err := os.Lstat(filepath.Join(root, "confdir", "confdir")); err == nil {
		t.Fatal("the step created a link inside the directory")
	}
}

// w4/m738: Render's Secret Files card has the files "during builds and at
// runtime from your app's root, or from /etc/secrets/<filename>" (a static
// site's "during builds"), but a native build command found them at
// /etc/secrets only, so an `npm install` reading a secret .npmrc or a Vite
// build reading a secret .env failed. The env loader now links each file into
// the working directory under the runtime step's rules before anything reads
// the tree, and before the service's variables are exported, so a PATH of
// theirs cannot stop it.
func TestNativeBuildCommandFindsSecretFilesInTheRoot(t *testing.T) {
	names := []string{"-dash.txt", ".npmrc", "confdir", "existing.env"}
	for _, static := range []bool{false, true} {
		o := nativeOptions()
		if static {
			// A site published from its root directory: no install step.
			o.StaticSite, o.Runtime, o.StartCommand, o.StaticPublishPath = true, "", "", "."
		}
		o.BuildEnv = []corev1.EnvVar{{Name: "PATH", Value: "/nonexistent"}}
		bundle := prepareNativeEnv(t, o, nil)
		o.NativeFilesSecrets, o.NativeFiles = []string{"bld-web-native-files"}, names
		if err := validateNativeOptions(o); err != nil {
			t.Fatal(err)
		}
		dockerfile := nativeDockerfile(o)
		link := strings.Index(dockerfile, "for name in -dash.txt .npmrc confdir existing.env; do")
		decode := strings.Index(dockerfile, `decoder="$(command -v base64)"`)
		if link < 0 || link > decode || !strings.Contains(dockerfile, nativeBuildFileLinks(o)) {
			t.Fatalf("static=%v: the loader does not link the files before it exports the environment:\n%s", static, dockerfile)
		}
		secrets := t.TempDir()
		for _, name := range names {
			must(t, os.WriteFile(filepath.Join(secrets, name), []byte("secret "+name+"\n"), 0o600))
		}
		o.BuildCommand = "/bin/cat ./.npmrc ./existing.env ./-dash.txt confdir/keep.txt"
		cmd := nativeBuildShell(t, o, bundle, nativeSecretFilesDir, secrets)
		root := cmd.Dir
		must(t, os.WriteFile(filepath.Join(root, "existing.env"), []byte("repo copy\n"), 0o644))
		must(t, os.Mkdir(filepath.Join(root, "confdir"), 0o755))
		must(t, os.WriteFile(filepath.Join(root, "confdir", "keep.txt"), []byte("in dir\n"), 0o644))
		out, err := cmd.CombinedOutput()
		// The secret file wins over the repository's existing.env; the
		// repository's confdir directory is left alone.
		if want := "secret .npmrc\nsecret existing.env\nsecret -dash.txt\nin dir\n"; err != nil || string(out) != want {
			t.Fatalf("static=%v: build command read %q (err %v), want %q", static, out, err, want)
		}
		// Names only: each is a link the image keeps, never a copy.
		for _, name := range []string{"-dash.txt", ".npmrc", "existing.env"} {
			if target, err := os.Readlink(filepath.Join(root, name)); err != nil || target != filepath.Join(secrets, name) {
				t.Errorf("static=%v: %s -> %q (err %v), want a link to the secret file", static, name, target, err)
			}
		}
		if info, err := os.Lstat(filepath.Join(root, "confdir")); err != nil || !info.IsDir() {
			t.Fatalf("static=%v: confdir = %v (err %v), want the repository's directory", static, info, err)
		}
		if _, err := os.Lstat(filepath.Join(root, "confdir", "confdir")); err == nil {
			t.Fatalf("static=%v: the loader made a link inside the repository's directory", static)
		}
	}

	// A link that cannot be made fails the build before the command runs.
	if os.Geteuid() != 0 { // root writes through the mode bits
		o := nativeOptions()
		o.BuildEnv = nil
		bundle := prepareNativeEnv(t, o, nil)
		o.NativeFilesSecrets, o.NativeFiles = []string{"bld-web-native-files"}, []string{".npmrc"}
		o.BuildCommand = "echo BUILD_RAN"
		cmd := nativeBuildShell(t, o, bundle)
		must(t, os.Chmod(cmd.Dir, 0o555))
		t.Cleanup(func() { _ = os.Chmod(cmd.Dir, 0o755) })
		if out, err := cmd.CombinedOutput(); err == nil || strings.Contains(string(out), "BUILD_RAN") {
			t.Fatalf("the build ran in a directory the link could not be made in: err=%v\n%s", err, out)
		}
	}

	// No secret files: the loader is what it was.
	if strings.Contains(nativeDockerfile(nativeOptions()), "for name in") {
		t.Fatal("a build without secret files got the link line")
	}
}

// w4/m738: a static site's image is the publish Job's extract source, and a
// site published from its root directory must not serve a secret file. After
// the build, a step takes each file's name out of the root directory again:
// the link, and a copy the build command made through it. A directory of that
// name stays, as at link time.
func TestStaticSiteBuildLeavesNoSecretFileInItsRoot(t *testing.T) {
	o := nativeOptions()
	o.StaticSite, o.Runtime, o.StartCommand, o.StaticPublishPath = true, "", "", "."
	o.NativeFilesSecrets, o.NativeFiles = []string{"bld-web-native-files"}, []string{"-dash.txt", ".env", ".npmrc", "absent", "confdir"}
	if err := validateNativeOptions(o); err != nil {
		t.Fatal(err)
	}
	dockerfile := nativeDockerfile(o)
	step := nativeUnlinkStep(dockerfile)
	if want := `RUN set -e; for name in -dash.txt .env .npmrc absent confdir; do [ -d "./$name" ] && [ ! -L "./$name" ] || rm -f "./$name"; done`; step != want {
		t.Fatalf("unlink step = %q, want %q", step, want)
	}
	// The build stage's last step, after the build command and right before
	// the carrier stages the publish directory (nativeStaticCarrier).
	carrier, _ := nativeStaticCarrier(o)
	if !strings.Contains(dockerfile, "RUN --mount=type=secret,id=render-env") || !strings.HasSuffix(dockerfile, "\n"+step+"\n"+carrier) {
		t.Fatalf("the unlink step does not end the static build after its command:\n%s", dockerfile)
	}
	script, _ := strings.CutPrefix(step, "RUN ")
	root := t.TempDir()
	for _, name := range []string{"-dash.txt", ".env"} {
		must(t, os.Symlink(filepath.Join(nativeSecretFilesDir, name), filepath.Join(root, name)))
	}
	must(t, os.WriteFile(filepath.Join(root, ".npmrc"), []byte("copied secret"), 0o600)) // the build's own copy
	must(t, os.Mkdir(filepath.Join(root, "confdir"), 0o755))
	must(t, os.WriteFile(filepath.Join(root, "index.html"), []byte("site"), 0o644))
	for range 2 { // running it again changes nothing
		cmd := exec.Command("/bin/sh", "-c", script)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("unlink step failed: %v\n%s", err, out)
		}
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	left := make([]string, 0, len(entries))
	for _, entry := range entries {
		left = append(left, entry.Name())
	}
	if want := []string{"confdir", "index.html"}; !slices.Equal(left, want) {
		t.Fatalf("root after the step = %v, want %v", left, want)
	}

	// No secret files, no step; a service keeps its links (the step is a
	// static site's alone).
	plain := nativeOptions()
	plain.StaticSite, plain.Runtime, plain.StartCommand = true, "", ""
	if got := nativeUnlinkStep(nativeDockerfile(plain)); got != "" {
		t.Fatalf("a static site without secret files got %q", got)
	}
}
