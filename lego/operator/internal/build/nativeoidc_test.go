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
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// oidcBuildOptions is a native service build whose decision mounts AWS and
// GCP, the one provider with a credential configuration beside its token.
func oidcBuildOptions() Options {
	o := nativeOptions()
	o.ManagedOIDCSecret = "bld-web-oidc"
	o.ManagedOIDC = appv1alpha1.ManagedOIDCProvidersNamed([]string{"aws", "gcp"})
	return o
}

func volumeNamed(spec corev1.PodSpec, name string) *corev1.Volume {
	for i := range spec.Volumes {
		if spec.Volumes[i].Name == name {
			return &spec.Volumes[i]
		}
	}
	return nil
}

// w2/m480, docs/ADR116-managed-oidc.md D12: a native build reads each
// provider's files where its instances do, through transient secret mounts
// on the authored RUN alone, with the file variables exported after the
// service's own values; only the preparer reads the token Secret.
func TestNativeBuildMountsManagedOIDCFilesForTheBuildCommandOnly(t *testing.T) {
	o := oidcBuildOptions()
	if err := validateNativeOptions(o); err != nil {
		t.Fatal(err)
	}
	df := nativeDockerfile(o)
	want := " --mount=type=secret,id=bex-oidc-aws.jwt,target=/var/lib/render/oidc/aws.jwt,required=true" +
		" --mount=type=secret,id=bex-oidc-gcp.jwt,target=/var/lib/render/oidc/gcp.jwt,required=true" +
		" --mount=type=secret,id=bex-oidc-gcp-credentials.json,target=/var/lib/render/oidc/gcp-credentials.json,required=true" + nativeXDGCacheMount + " ["
	if !strings.Contains(df, nativeEnvRunMount+want) {
		t.Fatalf("authored RUN missing the token mounts %q:\n%s", want, df)
	}
	if strings.Count(df, "bex-oidc-") != 3 {
		t.Fatalf("token mounts outside the authored RUN:\n%s", df)
	}
	// The variables come after the decode loop, so the service's own value
	// gives way, and inside the loader only, so the image keeps neither.
	_, keepPuppeteer := nativeHomeKeep(o)
	exports := "done < " + nativeEnvSecretPath + "\n" + keepPuppeteer +
		"export AWS_WEB_IDENTITY_TOKEN_FILE=/var/lib/render/oidc/aws.jwt\n" +
		"export GOOGLE_APPLICATION_CREDENTIALS=/var/lib/render/oidc/gcp-credentials.json\n" + nativeEnvLoaderEOF + "\n"
	if !strings.Contains(df, exports) {
		t.Fatalf("env loader missing the file variables after the service's values:\n%s", df)
	}
	for _, reject := range []string{"ENV AWS_", "ENV GOOGLE_", "ARG AWS_", "ARG GOOGLE_", "COPY /native/oidc", "/native/oidc"} {
		if strings.Contains(df, reject) {
			t.Fatalf("token transport must not use %q:\n%s", reject, df)
		}
	}

	spec := BuildJob(o, o.ImageRef()).Spec.Template.Spec
	vol := volumeNamed(spec, managedOIDCVolume)
	if vol == nil || vol.Secret == nil || vol.Secret.SecretName != "bld-web-oidc" || vol.Secret.Optional != nil {
		t.Fatalf("token volume = %+v, want the required Secret bld-web-oidc", vol)
	}
	keys := make([]string, 0, len(vol.Secret.Items))
	for _, item := range vol.Secret.Items {
		keys = append(keys, item.Key+"="+item.Path)
	}
	if want := []string{"aws.jwt=aws.jwt", "gcp.jwt=gcp.jwt", "gcp-credentials.json=gcp-credentials.json"}; !slices.Equal(keys, want) {
		t.Fatalf("token volume items = %v, want %v: the preparer waits for every file", keys, want)
	}
	buildkit := containerByName(spec.Containers, "buildkit")
	for _, f := range []string{"aws.jwt", "gcp.jwt", "gcp-credentials.json"} {
		if !containsPair(buildkit.Args, "--secret", "id=bex-oidc-"+f+",src=/native/oidc/"+f) {
			t.Fatalf("buildctl args missing the %s secret: %v", f, buildkit.Args)
		}
	}
	for _, c := range spec.InitContainers {
		mounts := slices.ContainsFunc(c.VolumeMounts, func(m corev1.VolumeMount) bool { return m.Name == managedOIDCVolume })
		if mounts != (c.Name == "prepare-native-build") {
			t.Fatalf("container %s mounts the token Secret = %v; only the preparer may", c.Name, mounts)
		}
		for _, e := range c.Env {
			if strings.Contains(e.Name, "WEB_IDENTITY") || e.Name == "GOOGLE_APPLICATION_CREDENTIALS" {
				t.Fatalf("container %s carries %s in its own environment", c.Name, e.Name)
			}
		}
	}
}

// w41/m6, docs/ADR116-managed-oidc.md D13: a native build of a service with
// MONGODB_ATLAS_OIDC_AUDIENCE reads mongodb-atlas.jwt where its instances do,
// named by MONGODB_ATLAS_IDENTITY_TOKEN_FILE in the build command's loader
// alone, through the same transport as the other providers.
func TestNativeBuildMountsTheMongoDBAtlasToken(t *testing.T) {
	o := nativeOptions()
	o.ManagedOIDCSecret = "bld-web-oidc"
	o.ManagedOIDC = appv1alpha1.ManagedOIDCProvidersNamed([]string{"aws", "mongodb-atlas"})
	if err := validateNativeOptions(o); err != nil {
		t.Fatal(err)
	}
	df := nativeDockerfile(o)
	want := " --mount=type=secret,id=bex-oidc-aws.jwt,target=/var/lib/render/oidc/aws.jwt,required=true" +
		" --mount=type=secret,id=bex-oidc-mongodb-atlas.jwt,target=/var/lib/render/oidc/mongodb-atlas.jwt,required=true" + nativeXDGCacheMount + " ["
	if !strings.Contains(df, nativeEnvRunMount+want) {
		t.Fatalf("authored RUN missing the token mounts %q:\n%s", want, df)
	}
	exports := "export AWS_WEB_IDENTITY_TOKEN_FILE=/var/lib/render/oidc/aws.jwt\n" +
		"export MONGODB_ATLAS_IDENTITY_TOKEN_FILE=/var/lib/render/oidc/mongodb-atlas.jwt\n" + nativeEnvLoaderEOF + "\n"
	if !strings.Contains(df, exports) {
		t.Fatalf("env loader missing MONGODB_ATLAS_IDENTITY_TOKEN_FILE:\n%s", df)
	}
	if strings.Contains(df, "ENV MONGODB_ATLAS_") || strings.Contains(df, "ARG MONGODB_ATLAS_") {
		t.Fatalf("the Atlas file variable must stay in the loader:\n%s", df)
	}
	spec := BuildJob(o, o.ImageRef()).Spec.Template.Spec
	kit := containerByName(spec.Containers, "buildkit")
	if !containsPair(kit.Args, "--secret", "id=bex-oidc-mongodb-atlas.jwt,src=/native/oidc/mongodb-atlas.jwt") {
		t.Fatalf("buildctl args missing the Atlas secret: %v", kit.Args)
	}
	vol := volumeNamed(spec, managedOIDCVolume)
	if vol == nil || !slices.Contains(vol.Secret.Items, corev1.KeyToPath{Key: "mongodb-atlas.jwt", Path: "mongodb-atlas.jwt"}) {
		t.Fatalf("token volume = %+v, want mongodb-atlas.jwt listed so the preparer waits for it", vol)
	}
}

func TestDockerfileBuildExposesManagedOIDCThroughExplicitSecretMounts(t *testing.T) {
	for _, builder := range []string{BuilderDockerfile, BuilderAuto} {
		o := oidcBuildOptions()
		o.Builder = builder
		o.ManagedOIDC = appv1alpha1.ManagedOIDCProviders
		spec := BuildJob(o, o.ImageRef()).Spec.Template.Spec
		if vol := volumeNamed(spec, managedOIDCVolume); vol == nil || vol.Secret.SecretName != o.ManagedOIDCSecret || len(vol.Secret.Items) != 6 {
			t.Fatalf("%s build: invalid credential volume", builder)
		}
		for _, c := range spec.InitContainers {
			mounts := slices.ContainsFunc(c.VolumeMounts, func(m corev1.VolumeMount) bool { return m.Name == managedOIDCVolume })
			if mounts != (c.Name == "buildkit") {
				t.Fatalf("%s: container %s mounts the credential Secret = %v", builder, c.Name, mounts)
			}
		}
		kit := containerByName(spec.Containers, "buildkit")
		if !strings.Contains(kit.Command[3], snapshotBuildOIDC(dockerOIDCDir)) {
			t.Errorf("%s: BuildKit command does not prepare its credential snapshot", builder)
		}
		// render.com/docs/docker-secrets' six IDs, mongodb-atlas.jwt (w41/m6) included.
		for _, name := range []string{"aws.jwt", "gcp.jwt", "gcp-credentials.json", "anthropic.jwt", "openai.jwt", "mongodb-atlas.jwt"} {
			if !containsPair(kit.Args, "--secret", "id="+name+",src="+dockerOIDCDir+"/"+name) {
				t.Errorf("%s: missing BuildKit secret %s", builder, name)
			}
		}
		for _, fileEnv := range []string{"AWS_WEB_IDENTITY_TOKEN_FILE", "MONGODB_ATLAS_IDENTITY_TOKEN_FILE"} {
			if strings.Contains(mustJSON(t, kit), fileEnv) {
				t.Errorf("%s: injected the SDK file variable %s", builder, fileEnv)
			}
		}
	}
}

func initRunning(name string, start time.Duration) podOpt {
	return func(p *corev1.Pod) {
		p.Status.InitContainerStatuses = append(p.Status.InitContainerStatuses, corev1.ContainerStatus{
			Name: name, State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{StartedAt: at(start)}},
		})
	}
}

// w41/021, docs/ADR116-managed-oidc.md D12: an attempt spends the build's
// tokens once the container that snapshots them has started and the attempt
// has failed: native builds' preparer, Dockerfile builds' BuildKit phase. An
// attempt that failed before it, or one still running, spent nothing, and a
// Job that will start no other attempt counts none.
func TestABuildAttemptSpendsItsManagedOIDCTokensOnceItReadThemAndFailed(t *testing.T) {
	native := oidcBuildOptions()
	native.AppUID = "uid-web"
	docker := native
	docker.Builder = BuilderDockerfile
	readerOf := map[string]string{BuilderNative: "prepare-native-build", BuilderDockerfile: buildkitPhase}
	for _, o := range []Options{native, docker} {
		// BuildKit runs beside the push, as a container, when the build
		// signs nothing (buildkitBesidePush); the preparer is an init
		// container.
		reader, readerStatus, readerRunning := readerOf[o.Builder], initTerminated, initRunning
		if o.Builder == BuilderDockerfile {
			readerStatus, readerRunning = mainTerminated, mainRunning
		}
		running := readerRunning(reader, 0)
		job := verdictJob(o)
		for name, tc := range map[string]struct {
			pod  []podOpt
			want bool
		}{
			"read and failed":          {[]podOpt{readerStatus(reader, 1, "Error", 0, 10*time.Second), podPhase(corev1.PodFailed)}, true},
			"reading when it failed":   {[]podOpt{running, podPhase(corev1.PodFailed)}, true},
			"failed in its clone":      {[]podOpt{initTerminated(clonePhase, ExitTransient, "Error", 0, 10*time.Second), podPhase(corev1.PodFailed)}, false},
			"read and still running":   {[]podOpt{readerStatus(reader, 0, "Completed", 0, 10*time.Second), podPhase(corev1.PodRunning)}, false},
			"failed before any status": {[]podOpt{podPhase(corev1.PodFailed)}, false},
		} {
			if got := SpentManagedOIDC(verdictPod(job, tc.pod...)); got != tc.want {
				t.Errorf("%s build, %s: spent = %t, want %t", o.Builder, name, got, tc.want)
			}
		}

		spent := verdictPod(job, readerStatus(reader, 1, "Error", 0, 10*time.Second), podPhase(corev1.PodFailed))
		spentAgain := spent.DeepCopy()
		spentAgain.Name = "b"
		retry := verdictPod(job, running, podPhase(corev1.PodPending))
		retry.Name = "c"
		if obs := observe(t, o, job, spent, spentAgain, retry); obs.Phase != PhaseBuilding || obs.SpentManagedOIDCAttempts != 2 {
			t.Errorf("%s build: observation %+v, want building with 2 spent attempts", o.Builder, obs)
		}
		ending := verdictJob(o)
		ending.Status.Conditions = []batchv1.JobCondition{{Type: batchv1.JobFailureTarget, Status: corev1.ConditionTrue}}
		if got := spentManagedOIDCAttempts(ending, []corev1.Pod{*spent}); got != 0 {
			t.Errorf("%s build: a Job that starts no other attempt counts %d spent, want 0", o.Builder, got)
		}
	}
	plain := verdictJob(nativeOptions())
	if SpentManagedOIDC(verdictPod(plain, initTerminated("prepare-native-build", 1, "Error", 0, 10*time.Second), podPhase(corev1.PodFailed))) {
		t.Error("a build that mounts no tokens spent some")
	}
}

func TestBuildSourceAndBuildpackIgnoreManagedOIDC(t *testing.T) {
	plain := nativeOptions()
	plainJob := BuildJob(plain, plain.ImageRef())
	withOIDC := oidcBuildOptions()
	withOIDC.ManagedOIDCSecret, withOIDC.ManagedOIDC = "", nil
	if got := BuildJob(withOIDC, withOIDC.ImageRef()); !equalJSON(t, got, plainJob) {
		t.Fatal("a native build without a decision changed its Job")
	}
	for _, builder := range []string{BuilderNative, BuilderDockerfile} {
		o := oidcBuildOptions()
		o.Builder = builder
		o.BuildOnly = true
		job := BuildJob(o, o.ImageRef())
		blob := mustJSON(t, job)
		for _, reject := range []string{managedOIDCVolume, "bld-web-oidc", "bex-oidc-", "/var/lib/render/oidc", "WEB_IDENTITY_TOKEN_FILE", managedOIDCFilesEnv} {
			if strings.Contains(blob, reject) {
				t.Fatalf("%s build Job carries %q", builder, reject)
			}
		}
		bare := o
		bare.ManagedOIDCSecret, bare.ManagedOIDC = "", nil
		if !equalJSON(t, job, BuildJob(bare, bare.ImageRef())) {
			t.Fatalf("%s build Job changed by a Managed OIDC decision", builder)
		}
	}
	kp := oidcBuildOptions()
	kp.Builder = BuilderBuildpack
	if blob := mustJSON(t, KpackImage(kp, testSourceDigest)); strings.Contains(blob, "oidc") || strings.Contains(blob, "WEB_IDENTITY") {
		t.Fatalf("buildpack Image carries Managed OIDC: %s", blob)
	}
}

func TestNativeManagedOIDCValidation(t *testing.T) {
	for name, mutate := range map[string]func(*Options){
		"a Secret without providers": func(o *Options) { o.ManagedOIDC = nil },
		"providers without a Secret": func(o *Options) { o.ManagedOIDCSecret = "" },
		"a variable the loader cannot export": func(o *Options) {
			o.ManagedOIDC = []appv1alpha1.ManagedOIDCProvider{{Name: "x", FileEnv: "X;rm -rf /", File: "x-token"}}
		},
		"a file name the mount cannot carry": func(o *Options) {
			o.ManagedOIDC = []appv1alpha1.ManagedOIDCProvider{{Name: "x", FileEnv: "X_FILE", File: "../x"}}
		},
	} {
		o := oidcBuildOptions()
		mutate(&o)
		if err := validateNativeOptions(o); err == nil {
			t.Errorf("%s: validated", name)
		}
	}
}

// The preparer snapshots each file from the Secret into the build's scratch
// directory byte for byte, which is what buildctl hands BuildKit; a file the
// Secret lacks fails it.
func TestNativePreparerSnapshotsTheManagedOIDCFiles(t *testing.T) {
	o := oidcBuildOptions()
	dir := t.TempDir()
	secret := filepath.Join(dir, "oidc-secret")
	must(t, os.Mkdir(secret, 0o755))
	want := map[string]string{"aws.jwt": "eyJ.aws.sig", "gcp.jwt": "eyJ.gcp.sig", "gcp-credentials.json": `{"type":"external_account"}`}
	for name, content := range want {
		must(t, os.WriteFile(filepath.Join(secret, name), []byte(content), 0o644))
	}
	run := func() ([]byte, error) {
		prep := nativeBuildPreparer(o)
		script := strings.NewReplacer(managedOIDCPrepareMount, secret, "/native-files", filepath.Join(dir, "absent"),
			"/native", filepath.Join(dir, "native"), "/runtime-env", filepath.Join(dir, "absent")).Replace(prep.Args[0])
		must(t, os.RemoveAll(filepath.Join(dir, "native")))
		must(t, os.Mkdir(filepath.Join(dir, "native"), 0o755))
		cmd := exec.Command("sh", "-eu", "-c", script)
		cmd.Env = os.Environ()
		for name, value := range expandedBuildValues(prep.Env) {
			cmd.Env = append(cmd.Env, name+"="+value)
		}
		return cmd.CombinedOutput()
	}
	if out, err := run(); err != nil {
		t.Fatalf("prepare: %v: %s", err, out)
	}
	for name, content := range want {
		got, err := os.ReadFile(filepath.Join(dir, "native", "oidc", name))
		if err != nil || string(got) != content {
			t.Fatalf("%s snapshot = %q, %v; want %q", name, got, err, content)
		}
	}
	must(t, os.Remove(filepath.Join(secret, "gcp.jwt")))
	if out, err := run(); err == nil {
		t.Fatalf("a file missing from the Secret must fail the preparer: %s", out)
	}
}

// TestNativeManagedOIDCPinnedBuildKit is w2/m480 t003's execution gate. It
// runs the preparer and the exact Job buildctl arguments through the pinned
// BuildKit image, then reads the exported image: the authored build command
// reads each token at its runtime path, by its variable, and verifies its
// bytes. The Dockerfile reads the documented IDs through explicit mounts.
// Neither build's image and log carry the token. Opt-in: needs a privileged
// Docker daemon and pulls the node toolchain.
func TestNativeManagedOIDCPinnedBuildKit(t *testing.T) {
	if os.Getenv("BEX_BUILDKIT_INTEGRATION") == "" {
		t.Skip("set BEX_BUILDKIT_INTEGRATION=1 to run against the pinned BuildKit image")
	}
	awsToken := "eyJhbGciOiJFUzI1NiJ9.bex-m480-aws-build-token-marker.c2ln"
	gcpToken := "eyJhbGciOiJFUzI1NiJ9.bex-m480-gcp-build-token-marker.c2ln"
	gcpConfig := `{"type":"external_account","credential_source":{"file":"/var/lib/render/oidc/gcp.jwt","format":{"type":"text"}}}`
	sum := func(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }

	dir := t.TempDir()
	for _, sub := range []string{"src", "oidc-secret", "runtime-env", "native", "out"} {
		must(t, os.Mkdir(filepath.Join(dir, sub), 0o755))
	}
	must(t, os.WriteFile(filepath.Join(dir, "src", "README"), []byte("fixture\n"), 0o644))
	for name, content := range map[string]string{"aws.jwt": awsToken, "gcp.jwt": gcpToken, "gcp-credentials.json": gcpConfig} {
		must(t, os.WriteFile(filepath.Join(dir, "oidc-secret", name), []byte(content), 0o644))
	}
	// The service set the platform's variable itself: Render says not to,
	// and the platform's path wins.
	for name, content := range map[string]string{"AWS_ROLE_ARN": "arn:aws:iam::123456789012:role/build", "AWS_WEB_IDENTITY_TOKEN_FILE": "/tmp/mine"} {
		must(t, os.WriteFile(filepath.Join(dir, "runtime-env", name), []byte(content), 0o644))
	}

	o := oidcBuildOptions()
	o.BuildEnv = nil
	o.StartCommand = "cat oidc-verified.txt"
	o.BuildCommand = strings.Join([]string{
		`test "$AWS_WEB_IDENTITY_TOKEN_FILE" = /var/lib/render/oidc/aws.jwt`,
		`test "$GOOGLE_APPLICATION_CREDENTIALS" = /var/lib/render/oidc/gcp-credentials.json`,
		`printf '%s  %s\n' ` + sum(awsToken) + ` "$AWS_WEB_IDENTITY_TOKEN_FILE" | sha256sum -c`,
		`printf '%s  %s\n' ` + sum(gcpToken) + ` /var/lib/render/oidc/gcp.jwt | sha256sum -c`,
		`printf '%s  %s\n' ` + sum(gcpConfig) + ` "$GOOGLE_APPLICATION_CREDENTIALS" | sha256sum -c`,
		`test ! -w "$AWS_WEB_IDENTITY_TOKEN_FILE" || [ "$(id -u)" = 0 ]`,
		`echo "verified for $AWS_ROLE_ARN" > oidc-verified.txt`,
	}, " && ")
	if err := validateNativeOptions(o); err != nil {
		t.Fatal(err)
	}
	prep := nativeBuildPreparer(o)
	script := strings.NewReplacer(managedOIDCPrepareMount, filepath.Join(dir, "oidc-secret"), "/native-files", filepath.Join(dir, "absent"),
		"/native", filepath.Join(dir, "native"), "/runtime-env", filepath.Join(dir, "runtime-env")).Replace(prep.Args[0])
	cmd := exec.Command("sh", "-eu", "-c", script)
	cmd.Env = os.Environ()
	for name, value := range expandedBuildValues(prep.Env) {
		cmd.Env = append(cmd.Env, name+"="+value)
	}
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("prepare: %v: %s", err, out)
	}
	log := runJobBuildctl(t, o, filepath.Join(dir, "src"), filepath.Join(dir, "native"), filepath.Join(dir, "out"))
	for _, token := range []string{awsToken, gcpToken} {
		if strings.Contains(string(log), token) {
			t.Fatalf("build log carries a token:\n%s", log)
		}
	}
	config, layer := lastOCILayer(t, filepath.Join(dir, "out", "image.tar"))
	if got := string(layer["opt/render/project/src/oidc-verified.txt"]); got != "verified for arn:aws:iam::123456789012:role/build\n" {
		t.Fatalf("the build command's verdict = %q; want it to have read and verified every token", got)
	}
	for name := range layer {
		if strings.HasPrefix(name, "var/lib/render/oidc/") {
			t.Fatalf("a token mount was committed into the RUN layer: %s", name)
		}
	}
	if blob := ociBlobContaining(t, filepath.Join(dir, "out", "image.tar"), awsToken, gcpToken, "bex-m480-"); blob != "" {
		t.Fatalf("native image blob %s carries credential material", blob)
	}
	// The variables are the build's alone: the image's environment, which
	// every container started from it inherits, names no token file.
	var image struct{ Config struct{ Env []string } }
	if err := json.Unmarshal(config, &image); err != nil {
		t.Fatal(err)
	}
	for _, e := range image.Config.Env {
		if strings.HasPrefix(e, "AWS_") || strings.HasPrefix(e, "GOOGLE_APPLICATION_CREDENTIALS=") {
			t.Fatalf("image environment keeps %s", e)
		}
	}

	// The Dockerfile gets its own scratch, separate from the source context.
	docker := o
	docker.Builder = BuilderDockerfile
	docker.RuntimeEnvSecret = ""
	docker.ManagedOIDC = appv1alpha1.ManagedOIDCProviders
	ddir := t.TempDir()
	for _, sub := range []string{"src", "native", "out", "inputs/oidc"} {
		must(t, os.MkdirAll(filepath.Join(ddir, sub), 0o755))
	}
	files := map[string]string{
		"aws.jwt": awsToken, "gcp.jwt": gcpToken, "gcp-credentials.json": gcpConfig,
		"anthropic.jwt": "bex-m881-anthropic-test-marker", "openai.jwt": "bex-m881-openai-test-marker",
		"mongodb-atlas.jwt": "bex-w41-m6-mongodb-atlas-test-marker",
	}
	checks := make([]string, 0, len(files))
	for _, name := range []string{"aws.jwt", "gcp.jwt", "gcp-credentials.json", "anthropic.jwt", "openai.jwt", "mongodb-atlas.jwt"} {
		must(t, os.WriteFile(filepath.Join(dir, "oidc-secret", name), []byte(files[name]), 0o600))
		checks = append(checks, `printf '%s  %s\n' `+sum(files[name])+` /var/lib/render/oidc/`+name+` | sha256sum -c`)
	}
	snapshot := strings.NewReplacer(managedOIDCPrepareMount, filepath.Join(dir, "oidc-secret"),
		dockerOIDCDir, filepath.Join(ddir, "inputs", "oidc")).Replace(dockerBuildInputsScript(docker, nil))
	copyFiles := exec.Command("sh", "-eu", "-c", snapshot)
	copyFiles.Env = append(os.Environ(), managedOIDCFilesEnv+"="+strings.Join(managedOIDCFiles(docker), "\n"))
	if out, err := copyFiles.CombinedOutput(); err != nil {
		t.Fatalf("snapshot Dockerfile build credentials: %v: %s", err, out)
	}
	dockerfile := "FROM " + nativeToolchains["node"].defaultImage() + "\n" +
		`COPY . /fixture` + "\n" +
		`RUN test -z "${AWS_WEB_IDENTITY_TOKEN_FILE:-}${GOOGLE_APPLICATION_CREDENTIALS:-}${ANTHROPIC_IDENTITY_TOKEN_FILE:-}${OPENAI_IDENTITY_TOKEN_FILE:-}${MONGODB_ATLAS_IDENTITY_TOKEN_FILE:-}" && test ! -e /var/lib/render/oidc && test "$(ls -A /fixture)" = Dockerfile` + "\n" +
		`RUN --mount=type=secret,id=aws.jwt,dst=/var/lib/render/oidc/aws.jwt,required=true ` +
		`--mount=type=secret,id=gcp.jwt,dst=/var/lib/render/oidc/gcp.jwt,required=true ` +
		`--mount=type=secret,id=gcp-credentials.json,dst=/var/lib/render/oidc/gcp-credentials.json,required=true ` +
		`--mount=type=secret,id=anthropic.jwt,dst=/var/lib/render/oidc/anthropic.jwt,required=true ` +
		`--mount=type=secret,id=openai.jwt,dst=/var/lib/render/oidc/openai.jwt,required=true ` +
		`--mount=type=secret,id=mongodb-atlas.jwt,dst=/var/lib/render/oidc/mongodb-atlas.jwt,required=true ` +
		strings.Join(checks, " && ") + ` && echo verified > /oidc-verified` + "\n"
	must(t, os.WriteFile(filepath.Join(ddir, "src", "Dockerfile"), []byte(dockerfile), 0o644))
	dlog := runJobBuildctl(t, docker, filepath.Join(ddir, "src"), filepath.Join(ddir, "native"), filepath.Join(ddir, "out"),
		"-v", filepath.Join(ddir, "src")+":"+sourceMount+":ro",
		"-v", filepath.Join(ddir, "inputs")+":"+dockerBuildInputsMount+":ro")

	archive := filepath.Join(ddir, "out", "image.tar")
	if _, layer := lastOCILayer(t, archive); string(layer["oidc-verified"]) != "verified\n" {
		t.Fatal("the Dockerfile build did not verify its required secret mounts")
	}
	markers := make([]string, 0, len(files))
	for name, marker := range files {
		if bytes.Contains(dlog, []byte(marker)) {
			t.Errorf("Docker build log contains the payload for %s", name)
		}
		markers = append(markers, marker)
	}
	if blob := ociBlobContaining(t, archive, markers...); blob != "" {
		t.Fatalf("Docker image blob %s carries credential material", blob)
	}
}

// ociBlobContaining is the first blob of the OCI archive (its config, a
// manifest, or any layer, decompressed) whose bytes contain a marker; "" when
// none does.
func ociBlobContaining(t *testing.T, archive string, markers ...string) string {
	t.Helper()
	f, err := os.Open(archive)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	tr := tar.NewReader(f)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			return ""
		}
		if err != nil {
			t.Fatal(err)
		}
		if hdr.Typeflag != tar.TypeReg {
			continue
		}
		raw, err := io.ReadAll(tr)
		if err != nil {
			t.Fatal(err)
		}
		body := openOCIBlob(t, raw)
		plain, err := io.ReadAll(body)
		_ = body.Close()
		if err != nil {
			t.Fatal(err)
		}
		for _, marker := range markers {
			if bytes.Contains(plain, []byte(marker)) {
				return hdr.Name
			}
		}
	}
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func equalJSON(t *testing.T, a, b any) bool {
	t.Helper()
	return mustJSON(t, a) == mustJSON(t, b)
}
