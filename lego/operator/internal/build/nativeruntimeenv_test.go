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
	"regexp"
	"strings"
	"testing"
	"time"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// A primary Node serving image defaults NODE_ENV=production after its build
// RUN (w8/111) on every reviewed line; a static image, other primary runtimes
// (whose Node companion stays as it was) and the build itself get nothing.
func TestNativeNodeServingImageDefaultsProduction(t *testing.T) {
	const want = "ENV NODE_ENV=production\n"
	o := nativeOptions()
	for _, line := range nativeToolchains[nativeNodeRuntime].lines {
		df := resolvedDockerfile(t, o, map[string]string{"NODE_VERSION": line.line})
		at, run, cmd := strings.Index(df, "\n"+want), strings.Index(df, nativeBuildRun), strings.Index(df, "\nCMD ")
		if strings.Count(df, want) != 1 || at < run || at > cmd {
			t.Fatalf("node %s: NODE_ENV default is not once between the build RUN and CMD:\n%s", line.line, df)
		}
	}
	static := nativeOptions()
	static.StaticSite, static.Runtime, static.StartCommand = true, "", ""
	if df := nativeDockerfile(static); strings.Contains(df, "NODE_ENV=production") {
		t.Errorf("static image gained the Node default:\n%s", df)
	}
	// Python and Ruby gain their Node companion in the resolve phase; the
	// default must not ride along.
	for _, runtime := range []string{"python", "ruby"} {
		other := nativeOptions()
		other.Runtime = runtime
		df := resolvedDockerfile(t, other, nil)
		if !strings.Contains(df, "/usr/local/bin/node") || strings.Contains(df, "NODE_ENV=production") {
			t.Errorf("%s: want the Node companion and no Node default:\n%s", runtime, df)
		}
	}
}

// TestNativeNodeImageRuntimeEnvironment is w8/111's execution gate: the
// generated Node image builds with NODE_ENV unset and starts in production by
// default, while a value the service configures — staging, or explicitly
// empty, as a literal or from an env file the way a linked Secret arrives —
// reaches the process exactly. Opt-in: needs Docker.
func TestNativeNodeImageRuntimeEnvironment(t *testing.T) {
	if os.Getenv("BEX_BUILDKIT_INTEGRATION") == "" {
		t.Skip("set BEX_BUILDKIT_INTEGRATION=1 to build and run the generated image")
	}
	o := nativeOptions()
	report := `node -e 'console.log(JSON.stringify({present: "NODE_ENV" in process.env, value: process.env.NODE_ENV ?? null}))'`
	o.BuildCommand = report + ` > build.json`
	o.StartCommand = `echo "build $(cat build.json) runtime $(` + report + `)"`
	o.BuildEnv = nil
	tag := buildResolvedImage(t, o, nil, nil, fmt.Sprintf("bex-native-node-env-it:%d", os.Getpid()))
	envFile := filepath.Join(t.TempDir(), "secret.env")
	must(t, os.WriteFile(envFile, []byte("NODE_ENV=\n"), 0o600))
	for _, tc := range []struct {
		name    string
		args    []string
		runtime string
	}{
		{"default", nil, `{"present":true,"value":"production"}`},
		{"configured literal", []string{"-e", "NODE_ENV=staging"}, `{"present":true,"value":"staging"}`},
		{"explicit empty literal", []string{"-e", "NODE_ENV="}, `{"present":true,"value":""}`},
		{"empty from a Secret env file", []string{"--env-file", envFile}, `{"present":true,"value":""}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args := append(append([]string{"run", "--rm", "--network", "none"}, tc.args...), tag)
			out, err := exec.Command("docker", args...).CombinedOutput()
			want := `build {"present":false,"value":null} runtime ` + tc.runtime
			if err != nil || !strings.Contains(string(out), want) {
				t.Fatalf("run = %v\n%s; want %q", err, out, want)
			}
		})
	}
}

// nativeBuildRun marks the generated build RUN in a Dockerfile.
const nativeBuildRun = "\nRUN --mount=type=secret,id=render-env"

// Elixir builds and runs with MIX_ENV=prod (w8/112), Python with Render's
// Gunicorn flags (w8/113, their bind w32/m424) and forwarding trust (w8/116),
// and Ruby with RAILS_ENV=production (w8/114), Render's Bundler settings
// (w8/117) and the rest of Render's Ruby defaults (w5/162, w32/m424): each
// default precedes the build RUN once on
// every reviewed line and for an explicit static build of that runtime, and
// no other runtime gets it.
func TestNativeBuildDefaultsPrecedeTheBuild(t *testing.T) {
	for _, tc := range []struct{ runtime, versionEnv, versionFile, want, name string }{
		{nativeNodeRuntime, "NODE_VERSION", "", "ENV PATH=/opt/render/project/src/node_modules/.bin:$PATH\n", "node_modules/.bin"},
		{"elixir", "ELIXIR_VERSION", "", "ENV MIX_ENV=prod\n", "MIX_ENV"},
		{nativePythonRuntime, "PYTHON_VERSION", "", `ENV GUNICORN_CMD_ARGS="--preload --access-logfile - --bind=0.0.0.0:10000"` + "\n", "GUNICORN_CMD_ARGS"},
		{nativePythonRuntime, "PYTHON_VERSION", "", `ENV FORWARDED_ALLOW_IPS="*"` + "\n", "FORWARDED_ALLOW_IPS"},
		{nativeRubyRuntime, "", ".ruby-version", "ENV RAILS_ENV=production RAILS_SERVE_STATIC_FILES=true RAILS_LOG_TO_STDOUT=true\n", "RAILS_SERVE_STATIC_FILES"},
		{nativeRubyRuntime, "", ".ruby-version", "ENV MALLOC_ARENA_MAX=2 PIDFILE=/tmp/puma-server.pid\n", "MALLOC_ARENA_MAX"},
		{nativeRubyRuntime, "", ".ruby-version", "ENV PASSENGER_ENGINE=builtin PASSENGER_ENVIRONMENT=production\n", "PASSENGER_ENGINE"},
		{nativeRubyRuntime, "", ".ruby-version", `ENV PASSENGER_PORT="10000"` + "\n", "PASSENGER_PORT"},
		{nativeRubyRuntime, "", ".ruby-version", "ENV GEM_PATH=/opt/render/project/.gems GEM_HOME=/usr/local/lib/ruby/gems/${RUBY_VERSION%.*}.0\n", "GEM_PATH"},
		{nativeRubyRuntime, "", ".ruby-version",
			"ENV BUNDLE_DEPLOYMENT=true BUNDLE_PATH=/opt/render/project/.gems BUNDLE_BIN=/opt/render/project/.gems/bin" +
				" BUNDLE_APP_CONFIG=/opt/render/project/.gems\n", "BUNDLE_DEPLOYMENT"},
		{nativeRubyRuntime, "", ".ruby-version", "ENV PATH=/opt/render/project/.gems/bin:$PATH\n", "/opt/render/project/.gems"},
	} {
		precedesBuild := func(df string) bool {
			at := strings.Index(df, "\n"+tc.want)
			return strings.Count(df, tc.want) == 1 && at >= 0 && at < strings.Index(df, nativeBuildRun)
		}
		o := nativeOptions()
		o.Runtime = tc.runtime
		for _, line := range nativeToolchains[tc.runtime].lines {
			env, files := map[string]string{tc.versionEnv: line.line}, map[string]string(nil)
			if tc.versionFile != "" {
				env, files = nil, map[string]string{tc.versionFile: line.version + "\n"}
			}
			df := resolvedDockerfileFrom(t, o, env, files)
			if !strings.Contains(df, "\nFROM "+expectedNativeBase(line.image)+"\n") || !precedesBuild(df) {
				t.Fatalf("%s %s: %s default is not once before the build RUN on that line:\n%s", tc.runtime, line.line, tc.name, df)
			}
		}
		static := o
		static.StaticSite, static.StartCommand = true, ""
		if df := nativeDockerfile(static); !precedesBuild(df) {
			t.Errorf("explicit %s static build lacks the build default:\n%s", tc.runtime, df)
		}
		for runtime := range nativeToolchains {
			if runtime == tc.runtime {
				continue
			}
			other := nativeOptions()
			other.Runtime = runtime
			if df := nativeDockerfile(other); strings.Contains(df, tc.name) {
				t.Errorf("%s gained %s:\n%s", runtime, tc.name, df)
			}
		}
	}
}

// w32/m424: GEM_HOME is the selected Ruby's Gem.default_dir, which the
// Dockerfile frontend derives from the image's RUBY_VERSION. On the common
// base that variable is replayed from the selected Ruby image, so on every
// reviewed line it is set, as a full x.y.z, before GEM_HOME, and trimming its
// patch names the line's own gem directory.
func TestNativeRubyGemHomeIsTheSelectedRubysDefaultDir(t *testing.T) {
	o := nativeOptions()
	o.Runtime = nativeRubyRuntime
	replayed := regexp.MustCompile(`\nENV RUBY_VERSION="(\d+\.\d+\.\d+)"\n`)
	for _, line := range nativeToolchains[nativeRubyRuntime].lines {
		df := resolvedDockerfileFrom(t, o, nil, map[string]string{".ruby-version": line.version + "\n"})
		home := strings.Index(df, " GEM_HOME="+nativeRubyGemHome+"\n")
		m := replayed.FindStringSubmatchIndex(df)
		if home < 0 || m == nil || m[0] > home {
			t.Fatalf("ruby %s: RUBY_VERSION is not replayed before GEM_HOME:\n%s", line.line, df)
		}
		version := df[m[2]:m[3]]
		got := strings.Replace(nativeRubyGemHome, "${RUBY_VERSION%.*}", version[:strings.LastIndex(version, ".")], 1)
		if want := "/usr/local/lib/ruby/gems/" + line.line + ".0"; got != want {
			t.Errorf("ruby %s: GEM_HOME expands to %s, want %s", line.line, got, want)
		}
	}
}

// TestNativeElixirImageMixEnvironment is w8/112's execution gate, on Mix
// itself: the generated Elixir image builds with Mix.env() prod and starts
// with it by default, while the service's own value wins in each phase —
// dev or an explicit empty value through the build's env bundle, and a
// configured literal or env-file value at runtime. Opt-in: needs Docker.
func TestNativeElixirImageMixEnvironment(t *testing.T) {
	if os.Getenv("BEX_BUILDKIT_INTEGRATION") == "" {
		t.Skip("set BEX_BUILDKIT_INTEGRATION=1 to build and run the generated image")
	}
	probe := `(cd /tmp && mix run --no-mix-exs -e 'IO.puts(inspect({System.get_env("MIX_ENV"), Mix.env()}))')`
	envFile := filepath.Join(t.TempDir(), "secret.env")
	must(t, os.WriteFile(envFile, []byte("MIX_ENV=\n"), 0o600))
	for i, tc := range []struct {
		name     string
		buildEnv map[string]string
		build    string
		runs     map[string][]string // runtime result → docker run args
	}{
		{name: "defaults", build: `{"prod", :prod}`, runs: map[string][]string{
			`runtime {"prod", :prod}`: nil,
			`runtime {"dev", :dev}`:   {"-e", "MIX_ENV=dev"},
			`runtime {"", `:           {"--env-file", envFile},
		}},
		{name: "service dev at build", buildEnv: map[string]string{"MIX_ENV": "dev"}, build: `{"dev", :dev}`},
		{name: "service empty at build", buildEnv: map[string]string{"MIX_ENV": ""}, build: `{"", `},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o := nativeOptions()
			o.Runtime, o.BuildEnv = "elixir", nil
			o.NativeEnvRevision = fmt.Sprintf("mix-%d-%d", i, os.Getpid())
			o.BuildCommand = probe + ` > build.txt`
			o.StartCommand = `echo "build $(cat build.txt) runtime $( ` + probe + `)"`
			tag := buildResolvedImage(t, o, tc.buildEnv, nil, fmt.Sprintf("bex-native-mix-env-it-%d:%d", i, os.Getpid()))
			runs := tc.runs
			if runs == nil {
				runs = map[string][]string{"": nil}
			}
			for want, args := range runs {
				out, err := exec.Command("docker", append(append([]string{"run", "--rm", "--network", "none"}, args...), tag)...).CombinedOutput()
				if err != nil || !strings.Contains(string(out), "build "+tc.build) || !strings.Contains(string(out), want) {
					t.Fatalf("run %v = %v\n%s; want build %q and %q", args, err, out, tc.build, want)
				}
			}
		})
	}
}

// renderGunicornFlags is Render's GUNICORN_CMD_ARGS, the Python image's
// default (w8/113, w32/m424).
const renderGunicornFlags = "--preload --access-logfile - --bind=0.0.0.0:10000"

// pythonGunicornImage builds Render's Flask shape as a plain WSGI app — pip
// install, then a bare `gunicorn app:app` — answering with the Gunicorn flags
// the build and the runtime saw and the URL scheme the request arrived with.
func pythonGunicornImage(t *testing.T) string {
	t.Helper()
	o := nativeOptions()
	o.Runtime, o.BuildEnv = nativePythonRuntime, nil
	o.BuildCommand = `pip install --no-cache-dir --disable-pip-version-check -q gunicorn==23.0.0 && printf '%s' "$GUNICORN_CMD_ARGS" > build.txt`
	o.StartCommand = "gunicorn app:app"
	app := `import os

def app(environ, start_response):
    start_response("200 OK", [("Content-Type", "text/plain")])
    built = open("build.txt").read()
    return [("build=%s runtime=%s scheme=%s" % (built, os.environ.get("GUNICORN_CMD_ARGS"), environ["wsgi.url_scheme"])).encode()]
`
	return buildResolvedImage(t, o, map[string]string{"PYTHON_VERSION": "3.12"}, map[string]string{"app.py": app},
		fmt.Sprintf("bex-native-gunicorn-it:%d", os.Getpid()))
}

// TestNativePythonImageGunicornAccessLog is w8/113's execution gate: the
// generated Python image writes an access line for each request to the
// service's stdout at the platform's port, with the flags present at build
// too, while an explicitly empty value restores Gunicorn's own default (no
// access log). Opt-in: needs Docker and network for PyPI.
func TestNativePythonImageGunicornAccessLog(t *testing.T) {
	if os.Getenv("BEX_BUILDKIT_INTEGRATION") == "" {
		t.Skip("set BEX_BUILDKIT_INTEGRATION=1 to build and run the generated image")
	}
	tag := pythonGunicornImage(t)
	for i, tc := range []struct {
		name, env, body string
		accessLine      bool
	}{
		{"default", "", "build=" + renderGunicornFlags + " runtime=" + renderGunicornFlags + " scheme=http", true},
		{"explicit empty", "GUNICORN_CMD_ARGS=", "build=" + renderGunicornFlags + " runtime= scheme=http", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args := []string{"--network", "none"}
			if tc.env != "" {
				args = append(args, "-e", tc.env)
			}
			body, readLogs := runServing(t, tag, fmt.Sprintf("bex-native-gunicorn-it-%d-%d", i, os.Getpid()),
				"http://127.0.0.1:10000/?probe=m8113", args...)
			if body != tc.body {
				t.Fatalf("body = %q, want %q", body, tc.body)
			}
			// The line follows the response; give it a few seconds to arrive
			// (or, when it must not, to have arrived).
			var logs string
			for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(250 * time.Millisecond) {
				if logs = readLogs(); strings.Contains(logs, `"GET /?probe=m8113 HTTP/1.1" 200`) {
					break
				}
			}
			if got := strings.Contains(logs, `"GET /?probe=m8113 HTTP/1.1" 200`); got != tc.accessLine {
				t.Fatalf("access line present = %v, want %v:\n%s", got, tc.accessLine, logs)
			}
		})
	}
}

// TestNativePythonImageTrustsTheIngressScheme is w8/116's execution gate: a
// request arriving from a non-loopback peer — the ingress hop, here the
// container's own address — with X-Forwarded-Proto: https reaches the app as
// https by default, as Render's FORWARDED_ALLOW_IPS=* has it, so generated
// URLs and redirects stay on HTTPS. A configured empty value, or an explicit
// Gunicorn --forwarded-allow-ips, still wins. Opt-in: needs Docker and
// network for PyPI.
func TestNativePythonImageTrustsTheIngressScheme(t *testing.T) {
	if os.Getenv("BEX_BUILDKIT_INTEGRATION") == "" {
		t.Skip("set BEX_BUILDKIT_INTEGRATION=1 to build and run the generated image")
	}
	tag := pythonGunicornImage(t)
	for i, tc := range []struct{ name, env, scheme string }{
		{"default", "", "https"},
		{"configured empty", "FORWARDED_ALLOW_IPS=", "http"},
		{"explicit Gunicorn setting", "GUNICORN_CMD_ARGS=--forwarded-allow-ips=127.0.0.1", "http"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			name := fmt.Sprintf("bex-native-gunicorn-scheme-it-%d-%d", i, os.Getpid())
			// Not --network none: the request must come from a non-loopback peer.
			var args []string
			if tc.env != "" {
				args = append(args, "-e", tc.env)
			}
			runServing(t, tag, name, "http://127.0.0.1:10000/", args...)
			out, err := exec.Command("docker", "exec", name, "curl", "-sf", "-H", "X-Forwarded-Proto: https",
				"http://"+containerIP(t, name)+":10000/").Output()
			if err != nil || !strings.HasSuffix(string(out), " scheme="+tc.scheme) {
				t.Fatalf("forwarded request = %q (%v), want scheme=%s", out, err, tc.scheme)
			}
		})
	}
}

// TestNativePythonImageGunicornBindsRendersPort is w32/m424's execution gate
// on a real Gunicorn: an app whose gunicorn.conf.py binds 0.0.0.0:8000,
// started with a bare `gunicorn app:app`, listens on Render's 10000 under the
// image default, because Gunicorn reads GUNICORN_CMD_ARGS after its config
// file, and on the serving port the operator gives a web service's pod. An
// explicitly empty value lets the config file's bind stand, and a -b on the
// start command still wins over the default. Opt-in: needs Docker and
// network for PyPI.
func TestNativePythonImageGunicornBindsRendersPort(t *testing.T) {
	if os.Getenv("BEX_BUILDKIT_INTEGRATION") == "" {
		t.Skip("set BEX_BUILDKIT_INTEGRATION=1 to build and run the generated image")
	}
	o := nativeOptions()
	o.Runtime, o.BuildEnv = nativePythonRuntime, nil
	o.BuildCommand = "pip install --no-cache-dir --disable-pip-version-check -q gunicorn==23.0.0"
	o.StartCommand = "gunicorn app:app"
	src := map[string]string{
		"gunicorn.conf.py": "bind = \"0.0.0.0:8000\"\n",
		"app.py": `def app(environ, start_response):
    start_response("200 OK", [("Content-Type", "text/plain")])
    return [environ["SERVER_PORT"].encode()]
`,
	}
	tag := buildResolvedImage(t, o, map[string]string{"PYTHON_VERSION": "3.12"}, src, fmt.Sprintf("bex-native-gunicorn-bind-it:%d", os.Getpid()))
	_, operatorValue := NativeServingPortEnv(nativePythonRuntime, 9000)
	for i, tc := range []struct {
		name     string
		env, cmd []string // docker run flags; a start command replacing the image's
		listen   string
	}{
		{"default", nil, nil, "10000"},
		{"the operator's serving-port value", []string{"-e", "GUNICORN_CMD_ARGS=" + operatorValue}, nil, "9000"},
		{"explicit empty", []string{"-e", "GUNICORN_CMD_ARGS="}, nil, "8000"},
		{"start command bind", nil, NativeStartArgv("gunicorn -b 0.0.0.0:7000 app:app"), "7000"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			name := fmt.Sprintf("bex-native-gunicorn-bind-it-%d-%d", i, os.Getpid())
			args := append(append(append([]string{"--network", "none"}, tc.env...), tag), tc.cmd...)
			body, readLogs := runServingCommand(t, name, "http://127.0.0.1:"+tc.listen+"/", args...)
			if body != tc.listen {
				t.Fatalf("served %q on %s, want %q:\n%s", body, tc.listen, tc.listen, readLogs())
			}
			for _, other := range []string{"10000", "9000", "8000", "7000"} {
				if other == tc.listen {
					continue
				}
				// curl exits 7 when the connection is refused: nothing listens there.
				err := exec.Command("docker", "exec", name, "curl", "-s", "-o", "/dev/null", "http://127.0.0.1:"+other+"/").Run()
				var exit *exec.ExitError
				if !errors.As(err, &exit) || exit.ExitCode() != 7 {
					t.Fatalf("port %s answered too (%v), want only %s:\n%s", other, err, tc.listen, readLogs())
				}
			}
		})
	}
}

// TestNativeRubyImagePassengerPort is w32/m424's execution gate on a real
// Passenger Standalone (builtin engine, Render's PASSENGER_ENGINE): an app
// started with `bundle exec passenger start` and no port configuration
// listens on Render's 10000, not Passenger's own 3000, and a PASSENGER_PORT
// the service or the operator sets wins. runServing runs it under render-v1,
// the security context a native service's pod gets (w32/m462); the strict
// case shows why. Opt-in: needs Docker and network for RubyGems and
// Passenger's agent.
func TestNativeRubyImagePassengerPort(t *testing.T) {
	if os.Getenv("BEX_BUILDKIT_INTEGRATION") == "" {
		t.Skip("set BEX_BUILDKIT_INTEGRATION=1 to build and run the generated image")
	}
	o := nativeOptions()
	o.Runtime, o.BuildEnv = nativeRubyRuntime, nil
	// Locked at build time only because this fixture commits no Gemfile.lock.
	o.BuildCommand = "BUNDLE_DEPLOYMENT=false bundle lock >/dev/null && bundle install --quiet && " +
		"bundle exec passenger-config install-standalone-runtime --auto >/dev/null"
	o.StartCommand = "bundle exec passenger start"
	src := map[string]string{
		"Gemfile":   "source \"https://rubygems.org\"\ngem \"passenger\", \"6.1.0\"\ngem \"rack\", \"3.1.8\"\n",
		"config.ru": "run ->(env) { [200, {}, [ENV[\"PASSENGER_PORT\"].to_s]] }\n",
	}
	tag := buildResolvedImage(t, o, nil, src, fmt.Sprintf("bex-native-passenger-it:%d", os.Getpid()))
	for i, tc := range []struct {
		name, port string
		args       []string
	}{
		{"default", "10000", nil},
		{"its own PASSENGER_PORT", "9000", []string{"-e", "PASSENGER_PORT=9000"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			name := fmt.Sprintf("bex-native-passenger-it-%d-%d", i, os.Getpid())
			body, readLogs := runServing(t, tag, name, "http://127.0.0.1:"+tc.port+"/", append([]string{"--network", "none"}, tc.args...)...)
			if body != tc.port {
				t.Fatalf("served %q, want PASSENGER_PORT %s:\n%s", body, tc.port, readLogs())
			}
			// curl exits 7 when the connection is refused: nothing listens there.
			err := exec.Command("docker", "exec", name, "curl", "-s", "-o", "/dev/null", "http://127.0.0.1:3000/").Run()
			var exit *exec.ExitError
			if !errors.As(err, &exit) || exit.ExitCode() != 7 {
				t.Fatalf("Passenger's own 3000 answered too (%v):\n%s", err, readLogs())
			}
		})
	}
	// Why native services need render-v1: under the strict policy (no
	// capability at all) Passenger's watchdog, running as root, cannot
	// lower its privilege to root's own (initgroups needs SETGID), and the
	// server exits. A Passenger that stops needing it fails this case.
	t.Run("strict policy", func(t *testing.T) {
		name := fmt.Sprintf("bex-native-passenger-it-strict-%d", os.Getpid())
		args := append([]string{"run", "-d", "--name", name, "--network", "none"}, podSecurityRunArgs(t, appv1alpha1.ContainerPolicyStrictV1)...)
		if out, err := exec.Command("docker", append(args, tag)...).CombinedOutput(); err != nil {
			t.Fatalf("run: %v\n%s", err, out)
		}
		t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", name).Run() })
		ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
		defer cancel()
		out, err := exec.CommandContext(ctx, "docker", "wait", name).Output()
		logs, _ := exec.Command("docker", "logs", name).CombinedOutput()
		if code := strings.TrimSpace(string(out)); err != nil || code == "0" {
			t.Fatalf("strict Passenger exited %q (%v), want a failure:\n%s", code, err, logs)
		}
		if want := "Daemon 'PassengerAgent watchdog' failed to start"; !strings.Contains(string(logs), want) {
			t.Fatalf("strict Passenger failed for another reason, want %q:\n%s", want, logs)
		}
	})
}

// podSecurityRunArgs are `docker run` flags reproducing the container
// security context the operator gives a pod under policy (appSecCtx): every
// capability dropped but the policy's own, read from the table the operator
// projects, no new privileges, and the policy's seccomp profile: bex's
// Localhost profile for render-v1, Docker's default (RuntimeDefault's
// equivalent) otherwise.
func podSecurityRunArgs(t *testing.T, policy string) []string {
	t.Helper()
	args := []string{"--cap-drop", "ALL", "--security-opt", "no-new-privileges"}
	for _, capability := range appv1alpha1.ContainerPolicyCapabilities(policy) {
		args = append(args, "--cap-add", capability)
	}
	if profile := appv1alpha1.ContainerPolicySeccompProfile(policy); profile != "" {
		path, err := filepath.Abs(filepath.Join("../../../../deploy/gitops/base/seccomp", filepath.Base(profile)))
		if err != nil {
			t.Fatal(err)
		}
		args = append(args, "--security-opt", "seccomp="+path)
	}
	return args
}

// TestNativeRubyImageGemPath is w32/m424's execution gate for GEM_PATH on
// the oldest, default and newest Ruby lines: the build and the started
// service read Render's GEM_PATH, Ruby's own gems (minitest, rake and the
// image's rake executable) still load outside the bundle, a gem the build
// installs with `gem install` is loadable at runtime, and the service's own
// GEM_PATH wins. Opt-in: needs Docker and network for RubyGems.
func TestNativeRubyImageGemPath(t *testing.T) {
	if os.Getenv("BEX_BUILDKIT_INTEGRATION") == "" {
		t.Skip("set BEX_BUILDKIT_INTEGRATION=1 to build and run the generated image")
	}
	report := `ruby -e 'require "minitest"; require "rake"; require "rack"; print ENV["GEM_PATH"], " home=", Gem.dir == Gem.default_dir'` +
		` && printf ' %s' "$(/usr/local/bin/rake --version | cut -d, -f1)"`
	ruby := nativeToolchains[nativeRubyRuntime]
	for _, line := range []string{ruby.lines[0].line, ruby.defaultLine, ruby.lines[len(ruby.lines)-1].line} {
		t.Run(line, func(t *testing.T) {
			o := nativeOptions()
			o.Runtime, o.BuildEnv = nativeRubyRuntime, nil
			o.BuildCommand = "gem install --no-document rack -v 3.1.8 >/dev/null && (" + report + ") > build.txt"
			o.StartCommand = `echo "build $(cat build.txt) runtime $(` + report + `)"`
			tag := buildResolvedImage(t, o, nil, map[string]string{".ruby-version": line + "\n"},
				fmt.Sprintf("bex-native-ruby-gempath-it-%s:%d", strings.ReplaceAll(line, ".", "-"), os.Getpid()))
			for _, tc := range []struct {
				name, want string
				args       []string
			}{
				{"default", "runtime /opt/render/project/.gems home=true rake", nil},
				{"its own GEM_PATH", "runtime /opt/render/project/.gems:/srv/gems home=true rake", []string{"-e", "GEM_PATH=/opt/render/project/.gems:/srv/gems"}},
			} {
				out, err := exec.Command("docker", append(append([]string{"run", "--rm", "--network", "none"}, tc.args...), tag)...).CombinedOutput()
				if want := "build /opt/render/project/.gems home=true rake " + tc.want; err != nil || !strings.Contains(string(out), want) {
					t.Fatalf("%s: run = %v\n%s; want %q", tc.name, err, out, want)
				}
			}
		})
	}
}

// TestNativeRubyImageRailsEnvironment is w8/114's execution gate on a real
// Rails 8 app started the ordinary way (`bin/rails server`, no binding flag):
// the generated Ruby image builds and boots in production by default, so
// Rails binds every interface on PORT and answers on the container's own
// address, not only loopback. A configured development or empty value wins
// at runtime, where Rails falls back to development on localhost.
// Opt-in: needs Docker and network for RubyGems.
func TestNativeRubyImageRailsEnvironment(t *testing.T) {
	if os.Getenv("BEX_BUILDKIT_INTEGRATION") == "" {
		t.Skip("set BEX_BUILDKIT_INTEGRATION=1 to build and run the generated image")
	}
	app := map[string]string{
		"Gemfile":        "source \"https://rubygems.org\"\ngem \"railties\", \"8.0.4\"\ngem \"actionpack\", \"8.0.4\"\ngem \"puma\", \"7.1.0\"\n",
		"config.ru":      "require_relative \"config/environment\"\nrun Rails.application\n",
		"config/boot.rb": "ENV[\"BUNDLE_GEMFILE\"] ||= File.expand_path(\"../Gemfile\", __dir__)\nrequire \"bundler/setup\"\n",
		"config/application.rb": `require_relative "boot"
require "rails"
require "action_controller/railtie"
module QA114
  class Application < Rails::Application
    config.load_defaults 8.0
    config.eager_load = false
    config.secret_key_base = "qa114" * 13
    config.hosts.clear
    config.logger = ActiveSupport::Logger.new($stdout)
  end
end
`,
		"config/environment.rb": "require_relative \"application\"\nRails.application.initialize!\n",
		"config/routes.rb":      "Rails.application.routes.draw do\n  root to: proc { [200, {}, [\"built=#{File.read(\"build.txt\")} running=#{Rails.env} static=#{ENV[\"RAILS_SERVE_STATIC_FILES\"]} stdout=#{ENV[\"RAILS_LOG_TO_STDOUT\"]} arena=#{ENV[\"MALLOC_ARENA_MAX\"]} pid=#{ENV[\"PIDFILE\"]}\"]] }\nend\n",
		"bin/rails":             "#!/usr/bin/env ruby\nAPP_PATH = File.expand_path(\"../config/application\", __dir__)\nrequire_relative \"../config/boot\"\nrequire \"rails/commands\"\n",
	}
	o := nativeOptions()
	o.Runtime, o.BuildEnv = nativeRubyRuntime, nil
	// Locked at build time only because this fixture commits no
	// Gemfile.lock; deployment mode (w8/117) installs from it.
	// rake --version guards Ruby's bundled gems staying reachable outside the
	// Gemfile (a GEM_PATH default would hide them, w5/162).
	o.BuildCommand = `rake --version >/dev/null && BUNDLE_DEPLOYMENT=false bundle lock >/dev/null && bundle install --quiet && ` +
		`ruby -e 'print ENV.fetch("RAILS_ENV", "unset")' > build.txt`
	o.StartCommand = "bundle exec ruby bin/rails server"
	tag := buildResolvedImage(t, o, nil, app, fmt.Sprintf("bex-native-rails-env-it:%d", os.Getpid()))
	// Render's other Ruby defaults reach the app; a service value (here an
	// explicit empty one) still wins over the image's (w5/162).
	const defaults = " static=true stdout=true arena=2 pid=/tmp/puma-server.pid"
	for i, tc := range []struct {
		name, env, running string
		public             bool // reachable on the container's own address
		rest               string
	}{
		{"default", "", "production", true, defaults},
		{"configured development", "RAILS_ENV=development", "development", false, defaults},
		{"explicit empty", "RAILS_ENV=", "development", false, defaults},
		{"service clears static serving", "RAILS_SERVE_STATIC_FILES=", "production", true, " static= stdout=true arena=2 pid=/tmp/puma-server.pid"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			name := fmt.Sprintf("bex-native-rails-env-it-%d-%d", i, os.Getpid())
			// Not --network none: the check needs the container's own,
			// non-loopback address.
			var args []string
			if tc.env != "" {
				args = append(args, "-e", tc.env)
			}
			body, readLogs := runServing(t, tag, name, "http://127.0.0.1:10000/", args...)
			if want := "built=production running=" + tc.running + tc.rest; body != want {
				t.Fatalf("body = %q, want %q", body, want)
			}
			// curl exits 7 when the connection is refused: nothing listens there.
			err := exec.Command("docker", "exec", name, "curl", "-s", "-o", "/dev/null",
				"http://"+containerIP(t, name)+":10000/").Run()
			var exit *exec.ExitError
			if refused := errors.As(err, &exit) && exit.ExitCode() == 7; tc.public && err != nil || !tc.public && !refused {
				t.Fatalf("on the container address: %v, want public=%v:\n%s", err, tc.public, readLogs())
			}
		})
	}
}

// runServing starts tag as container name with the docker run flags given,
// waits up to a minute for url to answer from inside it, and returns the
// body and a reader of the container's log.
func runServing(t *testing.T, tag, name, url string, args ...string) (string, func() string) {
	t.Helper()
	return runServingCommand(t, name, url, append(args, tag)...)
}

// runServingCommand is runServing for a full `docker run` argument list:
// flags, the image, and the command that replaces its CMD, if any. The
// container runs under render-v1, the security context the operator gives a
// native service's pod (w32/m462), not Docker's default capabilities, which
// hid that Passenger could not start under the strict policy.
func runServingCommand(t *testing.T, name, url string, args ...string) (string, func() string) {
	t.Helper()
	run := append([]string{"run", "-d", "--name", name}, podSecurityRunArgs(t, appv1alpha1.ContainerPolicyRenderV1)...)
	if out, err := exec.Command("docker", append(run, args...)...).CombinedOutput(); err != nil {
		t.Fatalf("run: %v\n%s", err, out)
	}
	t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", name).Run() })
	logs := func() string { out, _ := exec.Command("docker", "logs", name).CombinedOutput(); return string(out) }
	for deadline := time.Now().Add(time.Minute); ; time.Sleep(time.Second) {
		if out, err := exec.Command("docker", "exec", name, "curl", "-sf", url).Output(); err == nil {
			return string(out), logs
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s never served %s:\n%s", name, url, logs())
		}
	}
}

// containerIP is a running container's address on its Docker network.
func containerIP(t *testing.T, name string) string {
	t.Helper()
	out, err := exec.Command("docker", "inspect", "-f", "{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}", name).Output()
	ip := strings.TrimSpace(string(out))
	if err != nil || ip == "" {
		t.Fatalf("container address: %v %q", err, out)
	}
	return ip
}

// TestNativeRubyImageBundlerDeployment is w8/117's execution gate on real
// Bundler: by default a lock that matches its Gemfile installs outside the
// source tree and serves the exact locked gem — through `bundle exec` and as
// a bare executable — without being rewritten, while a stale lock, or none,
// fails the build instead of being re-resolved. A service's own Bundler
// settings still win: BUNDLE_DEPLOYMENT=false or BUNDLE_FROZEN=false accept
// a stale lock, and a BUNDLE_PATH of its own is where gems go (binstubs
// still reach them). Opt-in: needs Docker and network for RubyGems.
func TestNativeRubyImageBundlerDeployment(t *testing.T) {
	if os.Getenv("BEX_BUILDKIT_INTEGRATION") == "" {
		t.Skip("set BEX_BUILDKIT_INTEGRATION=1 to build and run the generated image")
	}
	lock := func(rake string) string {
		return "GEM\n  remote: https://rubygems.org/\n  specs:\n    rake (" + rake + ")\n\nPLATFORMS\n  ruby\n\n" +
			"DEPENDENCIES\n  rake (= " + rake + ")\n\nBUNDLED WITH\n   2.6.9\n"
	}
	// Ruby 3.4's own rake is 13.2.1: a bare `rake` reporting 13.3.1 is the
	// bundle's binstub, not the image's gem.
	report := `bundle exec ruby -e 'require "rake"; print Rake::VERSION'`
	observe := report + `; printf ' bare %s' "$(rake --version | awk '{print $NF}')"` +
		`; [ -d vendor ] && printf ' vendor'; [ -d ` + nativeRubyGems + `/ruby ] && printf ' gems'; true`
	for i, tc := range []struct {
		name, lock, fails, want string
		buildEnv                map[string]string
		runEnv                  []string // a service's value reaches both phases
	}{
		{name: "matched lock", lock: lock("13.3.1"), want: "13.3.1 bare 13.3.1 gems lock unchanged"},
		{name: "stale lock", lock: lock("13.2.1"), fails: "frozen"},
		{name: "no lock", fails: "requires a lockfile"},
		{name: "stale lock with deployment off", lock: lock("13.2.1"), want: "13.3.1 bare 13.3.1 gems lock rewritten",
			buildEnv: map[string]string{"BUNDLE_DEPLOYMENT": "false"}, runEnv: []string{"-e", "BUNDLE_DEPLOYMENT=false"}},
		{name: "stale lock with frozen off", lock: lock("13.2.1"), want: "13.3.1 bare 13.3.1 gems lock rewritten",
			buildEnv: map[string]string{"BUNDLE_FROZEN": "false"}, runEnv: []string{"-e", "BUNDLE_FROZEN=false"}},
		{name: "own BUNDLE_PATH", lock: lock("13.3.1"), want: "13.3.1 bare 13.3.1 vendor lock unchanged",
			buildEnv: map[string]string{"BUNDLE_PATH": "vendor/bundle"}, runEnv: []string{"-e", "BUNDLE_PATH=vendor/bundle"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o := nativeOptions()
			o.Runtime, o.BuildEnv = nativeRubyRuntime, nil
			o.NativeEnvRevision = fmt.Sprintf("bundler-%d-%d", i, os.Getpid())
			o.BuildCommand = `cp Gemfile.lock committed.lock 2>/dev/null || true; bundle install && ` + report + ` > build.txt`
			o.StartCommand = `cmp -s Gemfile.lock committed.lock && same=unchanged || same=rewritten; ` +
				`echo "build $(cat build.txt) runtime $(` + observe + `) lock $same"`
			src := map[string]string{"Gemfile": "source \"https://rubygems.org\"\ngem \"rake\", \"13.3.1\"\n", ".ruby-version": "3.4\n"}
			if tc.lock != "" {
				src["Gemfile.lock"] = tc.lock
			}
			tag := fmt.Sprintf("bex-native-bundler-it-%d:%d", i, os.Getpid())
			out, err := dockerBuildResolved(t, o, tc.buildEnv, src, tag)
			if tc.fails != "" {
				if err == nil || !strings.Contains(string(out), tc.fails) {
					t.Fatalf("build = %v, want a failure mentioning %q:\n%s", err, tc.fails, out)
				}
				return
			}
			if err != nil {
				t.Fatalf("build: %v\n%s", err, out)
			}
			run, err := exec.Command("docker", append(append([]string{"run", "--rm", "--network", "none"}, tc.runEnv...), tag)...).CombinedOutput()
			if want := "build 13.3.1 runtime " + tc.want; err != nil || !strings.Contains(string(run), want) {
				t.Fatalf("run = %v\n%s; want %q", err, run, want)
			}
		})
	}
}

// w8/256: the rest of Render's documented per-runtime defaults. Each is set
// once, before the build RUN, on its own runtime only. Python's CI=true is
// build-time only on Render, so it is an ARG: the build RUN sees it and the
// image does not keep it.
func TestNativeRuntimeDefaultsFromRendersTable(t *testing.T) {
	for _, tc := range []struct {
		runtime string
		want    []string // whole Dockerfile lines
		names   []string // must not appear for any other runtime
	}{
		{nativePythonRuntime, []string{"ENV PIPENV_YES=true", "ARG CI=true"}, []string{"PIPENV_YES", "ARG CI="}},
		// w8/272: the operator gives an Elixir service's pods a hostname with
		// a domain, which a long node name needs.
		{"elixir", []string{"ENV MIX_ENV=prod", "ENV RELEASE_DISTRIBUTION=name"}, []string{"RELEASE_DISTRIBUTION"}},
		// w8/274: Render's virtualenv, made before the source and active from
		// then on.
		{nativePythonRuntime, []string{
			"RUN python3 -m venv /opt/render/project/src/.venv",
			"ENV VIRTUAL_ENV=/opt/render/project/src/.venv VENV_ROOT=/opt/render/project/src/.venv",
			"ENV PATH=/opt/render/project/src/.venv/bin:$PATH",
		}, []string{"VENV_ROOT", "VIRTUAL_ENV", ".venv"}},
		{"go", []string{
			"ENV GO111MODULE=on GOPATH=/opt/render/project/go",
			"ENV PATH=/opt/render/project/go/bin:$PATH",
		}, []string{"GO111MODULE", "GOPATH"}},
		{"rust", []string{
			`RUN mkdir -p /opt/render/project && ln -s "$CARGO_HOME" /opt/render/project/.cargo && ln -s "$RUSTUP_HOME" /opt/render/project/.rustup`,
			"ENV CARGO_HOME=/opt/render/project/.cargo RUSTUP_HOME=/opt/render/project/.rustup ROCKET_ENV=prod",
		}, []string{"CARGO_HOME", "RUSTUP_HOME", "ROCKET_ENV"}},
	} {
		o := nativeOptions()
		o.Runtime = tc.runtime
		df := nativeDockerfile(o)
		build := strings.Index(df, nativeBuildRun)
		last := -1
		for _, line := range tc.want {
			at := strings.Index(df, "\n"+line+"\n")
			if strings.Count(df, line+"\n") != 1 || at < 0 || at > build || at < last {
				t.Errorf("%s: %q is not once, in order, before the build RUN:\n%s", tc.runtime, line, df)
			}
			last = at
		}
		for runtime := range nativeToolchains {
			if runtime == tc.runtime {
				continue
			}
			other := nativeOptions()
			other.Runtime = runtime
			for _, name := range tc.names {
				if strings.Contains(nativeDockerfile(other), name) {
					t.Errorf("%s gained %s", runtime, name)
				}
			}
		}
	}
	// The links are made while the toolchain image's own homes are still in
	// the environment: the ENV that renames them comes after.
	rust := nativeOptions()
	rust.Runtime = "rust"
	if df := nativeDockerfile(rust); strings.Index(df, `ln -s "$CARGO_HOME"`) > strings.Index(df, "ENV CARGO_HOME=") {
		t.Errorf("CARGO_HOME is renamed before it is linked:\n%s", df)
	}
	// NODE_MODULES_CACHE, the Render default bex leaves out, stays out until
	// its follow-up, and ROCKET_PORT is the operator's to set on the pod,
	// never an image default (w8/273).
	for runtime := range nativeToolchains {
		o := nativeOptions()
		o.Runtime = runtime
		df := nativeDockerfile(o)
		for _, name := range []string{"ROCKET_PORT", "NODE_MODULES_CACHE"} {
			if strings.Contains(df, name) {
				t.Errorf("%s sets %s, which is not safe to default yet", runtime, name)
			}
		}
	}
}

// w6/187: Render puts /opt/render/project/src/node_modules/.bin on PATH for
// native Node services (build and start, even with a root directory) and
// static sites, so bare package binaries (`blitz`, `gatsby`) resolve without a
// package-manager wrapper. Default static sites resolve to nativeNodeRuntime
// and inherit the same line; the line stays before the build RUN and is never
// overwritten afterwards, so build, pre-deploy and start all see it.
func TestNativeNodePathIncludesLocalBin(t *testing.T) {
	const want = "ENV PATH=/opt/render/project/src/node_modules/.bin:$PATH\n"
	cases := map[string]Options{
		"node":         nativeOptions(),
		"node-rootdir": func() Options { o := nativeOptions(); o.RootDir = "apps/web"; return o }(),
		"static":       func() Options { o := nativeOptions(); o.StaticSite, o.Runtime, o.StartCommand = true, "", ""; return o }(),
	}
	for name, o := range cases {
		t.Run(name, func(t *testing.T) {
			df := nativeDockerfile(o)
			at := strings.Index(df, "\n"+want)
			build := strings.Index(df, nativeBuildRun)
			if strings.Count(df, want) != 1 || at < 0 || at > build {
				t.Fatalf("%s: want %q once before build RUN:\n%s", name, want, df)
			}
			if strings.Contains(df[build:], "ENV PATH=") {
				t.Fatalf("%s: PATH is overwritten after the build RUN:\n%s", name, df)
			}
		})
	}
}

// TestNativeNodeImageRunsLocalBinByName is w6/187's execution regression gate:
// a Node service whose build, pre-deploy and start commands invoke a package's
// binary in node_modules/.bin by bare name (as Render's deploy-blitz and
// deploy-gatsby guides do) builds and runs cleanly, a default static site
// resolves its local binary the same way, and an explicit service PATH still
// overrides the image default. Opt-in: needs Docker.
func TestNativeNodeImageRunsLocalBinByName(t *testing.T) {
	if os.Getenv("BEX_BUILDKIT_INTEGRATION") == "" {
		t.Skip("set BEX_BUILDKIT_INTEGRATION=1 to build and run the generated image")
	}
	t.Run("node service build pre-deploy and start", func(t *testing.T) {
		o := nativeOptions()
		o.BuildEnv = nil
		o.BuildCommand = `mkdir -p node_modules/.bin && printf '#!/bin/sh\necho "local-bin:$1"\n' > node_modules/.bin/blitz-fixture && chmod +x node_modules/.bin/blitz-fixture && blitz-fixture build > built.txt`
		o.StartCommand = `printf 'built=%s start=%s\n' "$(cat built.txt)" "$(blitz-fixture start)"`
		tag := buildResolvedImage(t, o, nil, nil, fmt.Sprintf("bex-native-node-bin-it:%d", os.Getpid()))
		out, err := exec.Command("docker", "run", "--rm", "--network", "none", tag).CombinedOutput()
		if want := "built=local-bin:build start=local-bin:start"; err != nil || !strings.Contains(string(out), want) {
			t.Fatalf("start run = %v\n%s; want %q", err, out, want)
		}
		preDeploy, err := exec.Command("docker", "run", "--rm", "--network", "none", tag, "/bin/bash", "-c", "blitz-fixture predeploy").CombinedOutput()
		if want := "local-bin:predeploy"; err != nil || !strings.Contains(string(preDeploy), want) {
			t.Fatalf("pre-deploy run = %v\n%s; want %q", err, preDeploy, want)
		}
		override, err := exec.Command("docker", "run", "--rm", "--network", "none", "-e", "PATH=/usr/local/bin:/usr/bin:/bin", tag, "/bin/bash", "-c", "command -v blitz-fixture || echo overridden").CombinedOutput()
		if err != nil || !strings.Contains(string(override), "overridden") {
			t.Fatalf("explicit PATH override = %v\n%s; want service PATH to win", err, override)
		}
	})
	t.Run("static site build", func(t *testing.T) {
		o := nativeOptions()
		o.StaticSite, o.Runtime, o.StartCommand, o.BuildEnv = true, "", "", nil
		o.BuildCommand = `mkdir -p node_modules/.bin public && printf '#!/bin/sh\necho "static-built"\n' > node_modules/.bin/gatsby-fixture && chmod +x node_modules/.bin/gatsby-fixture && gatsby-fixture > public/index.html`
		tag := buildResolvedImage(t, o, nil, nil, fmt.Sprintf("bex-native-static-bin-it:%d", os.Getpid()))
		out, err := exec.Command("docker", "run", "--rm", "--network", "none", "--entrypoint", "/bin/cat", tag, "/opt/render/project/src/public/index.html").CombinedOutput()
		if err != nil || string(out) != "static-built\n" {
			t.Fatalf("static publish file = %v %q; want %q", err, out, "static-built\n")
		}
	})
}
