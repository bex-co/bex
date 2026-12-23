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
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/types/registrylogin"
)

const (
	eastECR      = "123456789012.dkr.ecr.us-east-1.amazonaws.com"
	westECR      = "210987654321.dkr.ecr.eu-west-1.amazonaws.com"
	lookalikeECR = eastECR + ".example.com"
)

// The helper answers for its registry's hosts and has nothing for any other,
// in the words docker's configuration reads as "none stored".
func TestCredentialHelperAnswersForItsRegistrysHostsAlone(t *testing.T) {
	data, err := PullLoginData(registrylogin.Login{Registry: registrylogin.AWSECR, Username: "AWS", Password: `fixture"token`})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	must(t, os.WriteFile(filepath.Join(dir, pullLoginKey), data[pullLoginKey], 0o600))
	ask := func(registry, command, host string) (string, error) {
		script := strings.ReplaceAll(credentialHelper(registry), dockerConfigMount, dir)
		cmd := exec.Command("sh", "-c", script, "docker-credential-bex", command)
		cmd.Stdin = strings.NewReader(host)
		out, err := cmd.Output()
		return strings.TrimSuffix(string(out), "\n"), err
	}
	google := []string{"us-docker.pkg.dev", "europe-west1-docker.pkg.dev", "gcr.io", "eu.gcr.io"}
	ecr := []string{eastECR, westECR, strings.ToUpper(eastECR), "123456789012.dkr-ecr.us-east-1.on.aws"}
	neither := []string{"", lookalikeECR, "https://" + eastECR, eastECR + "/v2", eastECR + ":443", eastECR + "\n" + "ghcr.io", "ghcr.io\n" + eastECR,
		"dkr.ecr.example.com", "123456789012-dkr-ecr.us-east-1.elb.amazonaws.com", "x-docker.pkg.dev.example.com", "example-gcr.io",
		"https://index.docker.io/v1/", "ghcr.io", "public.ecr.aws"}
	for registry, own := range map[string][]string{registrylogin.AWSECR: ecr, registrylogin.GoogleArtifact: google} {
		for _, host := range slices.Concat(ecr, google, neither) {
			got, err := ask(registry, "get", host)
			if slices.Contains(own, host) {
				var answer struct{ Username, Secret string }
				if err != nil || json.Unmarshal([]byte(got), &answer) != nil || answer.Username != "AWS" || answer.Secret != `fixture"token` {
					t.Errorf("%s helper for %q = %q, %v; want the login", registry, host, got, err)
				}
				continue
			}
			var exit *exec.ExitError
			if !errors.As(err, &exit) || got != "credentials not found in native keychain" {
				t.Errorf("%s helper for %q = %q, %v; want none stored", registry, host, got, err)
			}
		}
	}
	for _, command := range []string{"list", "store", "erase", ""} {
		if got, err := ask(registrylogin.AWSECR, command, eastECR); err == nil || got != "" {
			t.Errorf("helper %q = %q, %v; want a refusal", command, got, err)
		}
	}
}

// Only a credential without a host changes the Job, and only BuildKit's own
// phase: a helper by name, and no login in the Job.
func TestPullRegistryAddsTheHelperAndNothingElse(t *testing.T) {
	o := opts()
	o.PullSecret, o.PushSecret, o.RegistryConfig = "private-base", "app-output", true
	hosted := BuildJob(o, o.ImageRef()).Spec.Template.Spec
	o.PullRegistry = registrylogin.AWSECR
	hostless := BuildJob(o, o.ImageRef()).Spec.Template.Spec

	setup := credentialHelperSetup(registrylogin.AWSECR)
	bk := containerByName(hostless.Containers, "buildkit")
	at := slices.IndexFunc(slices.Concat(bk.Command, bk.Args), func(a string) bool { return strings.Contains(a, setup) })
	if at < 0 {
		t.Fatalf("BuildKit's phase does not install the helper:\n%q %q", bk.Command, bk.Args)
	}
	for _, field := range [][]string{bk.Command, bk.Args} {
		for i := range field {
			field[i] = strings.Replace(field[i], setup, "", 1)
		}
	}
	before, _ := json.Marshal(hosted)
	after, _ := json.Marshal(hostless)
	if !bytes.Equal(before, after) {
		t.Errorf("the Job differs by more than the helper:\n%s\n%s", before, after)
	}
	if strings.Contains(string(before), "docker-credential") {
		t.Error("a credential with a host brings the helper")
	}
}

// buildFromFakeRegistries runs o's BuildKit phase, its own script and all, on
// the pinned image over a one-file checkout. testdata/fake-registries answers
// for hosts over plain HTTP, in a container with no other network. It returns
// the log, the image's archive and, by host, each distinct Authorization
// header sent there.
func buildFromFakeRegistries(t *testing.T, o Options, secret map[string][]byte, dockerfile string, hosts ...string) (log []byte, archive string, logins map[string][]string) {
	t.Helper()
	if os.Getenv("BEX_BUILDKIT_INTEGRATION") == "" {
		t.Skip("set BEX_BUILDKIT_INTEGRATION=1 to run against the pinned BuildKit image")
	}
	dir := t.TempDir()
	src, out, config, proxy := filepath.Join(dir, "src"), filepath.Join(dir, "out"), filepath.Join(dir, "config"), filepath.Join(dir, "fake-registries")
	must(t, os.MkdirAll(out, 0o777))
	writeFile(t, filepath.Join(src, "Dockerfile"), dockerfile)
	arch, err := exec.Command("docker", "version", "--format", "{{.Server.Arch}}").Output()
	must(t, err)
	compile := exec.Command("go", "build", "-o", proxy, "testdata/fake-registries/main.go")
	compile.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS=linux", "GOARCH="+strings.TrimSpace(string(arch)))
	if out, err := compile.CombinedOutput(); err != nil {
		t.Fatalf("compile the fake registries: %v\n%s", err, out)
	}
	secret = maps.Clone(secret)
	for _, host := range hosts {
		secret["buildkitd.toml"] = fmt.Appendf(secret["buildkitd.toml"], "[registry.%q]\n  http = true\n", host)
	}
	for name, content := range secret {
		writeFile(t, filepath.Join(config, name), string(content))
	}

	o.PullSecret, o.RegistryConfig = "private-base", true
	bk := containerByName(BuildJob(o, o.ImageRef()).Spec.Template.Spec.Containers, "buildkit")
	run := []string{"run", "--rm", "--privileged", "--network", "none", "-e", "HTTP_PROXY=http://127.0.0.1:3128",
		"-v", src + ":" + sourceMount + ":ro", "-v", out + ":" + outputMount, "-v", config + ":" + dockerConfigMount + ":ro", "-v", proxy + ":/fake-registries:ro"}
	env := make([]string, 0, 2*len(bk.Env))
	for _, e := range bk.Env {
		env = append(env, "-e", e.Name+"="+e.Value)
	}
	run = append(slices.Concat(run, env), "--entrypoint", "sh", defaultBuildkitImage, "-c",
		`/fake-registries `+outputMount+`/requests .example.com & for _ in $(seq 100); do nc -z 127.0.0.1 3128 && break; sleep 0.1; done; exec "$@"`, "sh")
	log, err = exec.Command("docker", slices.Concat(run, bk.Command, bk.Args)...).CombinedOutput()
	if err != nil {
		t.Fatalf("buildkit: %v\n%s", err, log)
	}
	requests, err := os.ReadFile(filepath.Join(out, "requests"))
	must(t, err)
	logins = map[string][]string{}
	for line := range strings.Lines(string(requests)) {
		host, auth, _ := strings.Cut(strings.TrimSuffix(line, "\n"), " ")
		if !slices.Contains(logins[host], auth) {
			logins[host] = append(logins[host], auth)
		}
	}
	return log, filepath.Join(out, "image.tar"), logins
}

// w27/m1136, on the pinned BuildKit: one ECR login reaches the private bases
// an ARG, a later stage and COPY --from name, in two accounts and regions,
// never the host that only looks like one, and is in neither the log nor the
// image. Opt-in: needs a privileged Docker daemon that can mount the test's
// temporary directory.
func TestDockerfileBuildSignsInToItsPrivateBases(t *testing.T) {
	const token = "fixture-token-m1136"
	secret, err := PullLoginData(registrylogin.Login{Registry: registrylogin.AWSECR, Username: "AWS", Password: token})
	must(t, err)
	o := opts()
	o.PullRegistry = registrylogin.AWSECR
	log, archive, logins := buildFromFakeRegistries(t, o, secret, `ARG ACCOUNT=123456789012
ARG BASE=${ACCOUNT}.dkr.ecr.us-east-1.amazonaws.com/base:1
FROM ${BASE} AS first
FROM `+lookalikeECR+`/base:1 AS lookalike
FROM ${BASE}
COPY --from=first /base.txt /first.txt
COPY --from=lookalike /base.txt /lookalike.txt
COPY --from=`+westECR+`/base:1 /base.txt /west.txt
`, eastECR, westECR, lookalikeECR)

	encoded := base64.StdEncoding.EncodeToString([]byte("AWS:" + token))
	want := map[string][]string{eastECR: {"", "Basic " + encoded}, westECR: {"", "Basic " + encoded}, lookalikeECR: {""}}
	if !maps.EqualFunc(logins, want, slices.Equal) {
		t.Errorf("Authorization headers by host = %q, want %q", logins, want)
	}
	config, layers := ociLayers(t, archive)
	image := map[string][]byte{"the build log": log, "the image's configuration": config}
	for _, layer := range layers {
		maps.Copy(image, layer)
	}
	for name, content := range image {
		if bytes.Contains(content, []byte(token)) || bytes.Contains(content, []byte(encoded)) {
			t.Errorf("the login is in %s", name)
		}
	}
	for name, host := range map[string]string{"base.txt": eastECR, "first.txt": eastECR, "west.txt": westECR, "lookalike.txt": lookalikeECR} {
		if string(image[name]) != host {
			t.Errorf("/%s = %q, want %q", name, image[name], host)
		}
	}
}

// BuildKit asks docker's configuration for Docker Hub under the key `docker
// login` writes, never under docker.io, which is why bex-api's pull Secret
// carries both (registrycreds.dockerConfigJSON).
func TestDockerfileBuildSignsInToAPrivateDockerHubBase(t *testing.T) {
	login := base64.StdEncoding.EncodeToString([]byte("u:fixture-token"))
	config := map[string][]byte{"config.json": []byte(`{"auths":{"docker.io":{"auth":"` + login + `"},"https://index.docker.io/v1/":{"auth":"` + login + `"}}}`)}
	_, _, logins := buildFromFakeRegistries(t, opts(), config, "FROM acme/base:1\n", "docker.io", "registry-1.docker.io")
	if want := map[string][]string{"registry-1.docker.io": {"", "Basic " + login}}; !maps.EqualFunc(logins, want, slices.Equal) {
		t.Errorf("Authorization headers by host = %q, want %q", logins, want)
	}
}
