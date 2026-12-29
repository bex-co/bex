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

package main

import (
	"bytes"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"k8s.io/apimachinery/pkg/api/resource"

	"github.com/bex-co/bex/lego/backend/internal/api"
	"github.com/bex-co/bex/lego/backend/internal/apps"
	"github.com/bex-co/bex/lego/backend/internal/sandbox"
	"github.com/bex-co/bex/lego/backend/internal/sandboxdir"
	"github.com/bex-co/bex/lego/backend/internal/sandboxtest"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// bex-api without its database exits non-zero and names BEX_CP_DB_URI
// before it starts anything (w22/m1227): main runs in a child process of this
// test binary, with an otherwise complete environment and a free address to
// listen on, and nothing ever answers there.
func TestMainRefusesToStartWithoutItsDatabase(t *testing.T) {
	if os.Getenv("BEX_API_TEST_RUN_MAIN") == "1" {
		os.Args = []string{"api"}
		main()
		return
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	cmd := exec.Command(os.Args[0], "-test.run=^TestMainRefusesToStartWithoutItsDatabase$")
	cmd.Env = []string{"BEX_API_TEST_RUN_MAIN=1", "BEX_API_ADDR=" + addr, "HOME=" + t.TempDir()}
	for k, v := range baseEnv() {
		if k != "BEX_CP_DB_URI" {
			cmd.Env = append(cmd.Env, k+"="+v)
		}
	}
	out, err := cmd.CombinedOutput()
	if exit := (*exec.ExitError)(nil); !errors.As(err, &exit) || exit.ExitCode() == 0 {
		t.Fatalf("bex-api without BEX_CP_DB_URI: %v, want a non-zero exit; output:\n%s", err, out)
	}
	if !strings.Contains(string(out), "BEX_CP_DB_URI is unset") {
		t.Errorf("the refusal does not name BEX_CP_DB_URI:\n%s", out)
	}
	if strings.Contains(string(out), "listening") {
		t.Errorf("bex-api started a listener before refusing:\n%s", out)
	}
	if conn, err := net.DialTimeout("tcp", addr, time.Second); err == nil {
		_ = conn.Close()
		t.Errorf("something answers on %s", addr)
	}
}

// BEX_OAUTH_RESOURCE and BEX_DASHBOARD_URL reach the agent setup documents
// (w4/m632), so a self-hosted install's /agents.md names its own MCP server
// and sends a human to its own dashboard for an API key.
func TestAgentSetupUsesTheConfiguredURLs(t *testing.T) {
	srv := &api.Server{}
	configureServerAuthOptions(srv, &Config{OAuthResource: "https://api.example.test/mcp", DashboardURL: "https://console.example.test"})
	if srv.OAuthResource != "https://api.example.test/mcp" || srv.DashboardURL != "https://console.example.test" {
		t.Fatalf("server OAuthResource %q, DashboardURL %q: the configured URLs did not reach it", srv.OAuthResource, srv.DashboardURL)
	}
}

// Every sandbox template's writable layer must fit the sandbox namespace's
// LimitRange ceiling, or the pod is refused at admission; the base template
// carries Render's 40 GB (w22/008).
func TestSandboxTemplatesFitTheSandboxLimitRange(t *testing.T) {
	ceiling := resource.MustParse(store.SandboxEphemeralMax)
	templates := sandboxTemplateRegistry("alpine:3", "agent:test")
	if got := templates["base"].EphemeralStorage; got != "40Gi" {
		t.Fatalf("base template ephemeral storage = %q, want 40Gi", got)
	}
	for name, tmpl := range templates {
		if tmpl.EphemeralStorage == "" {
			t.Errorf("template %q has no ephemeral-storage limit: a sandbox could fill the node's disk", name)
			continue
		}
		if q := resource.MustParse(tmpl.EphemeralStorage); q.Cmp(ceiling) > 0 {
			t.Errorf("template %q asks for %s, above the sandbox LimitRange ceiling %s", name, q.String(), ceiling.String())
		}
	}
}

func TestSandboxTemplateRegistryIncludesPluggableAgentDriver(t *testing.T) {
	templates := sandboxTemplateRegistry("alpine:3", "agent:test")
	agent, ok := templates["agent"]
	if !ok {
		t.Fatal("agent template is not registered")
	}
	if agent.Image != "agent:test" || len(agent.Entrypoint) != 1 || agent.Entrypoint[0] != "bex-agent-driver" {
		t.Fatalf("agent template = %+v", agent)
	}
	if agent.CPU != "2" || agent.Memory != "4Gi" {
		t.Fatalf("agent resource limits = %s/%s, want 2/4Gi", agent.CPU, agent.Memory)
	}
	large, ok := templates["agent-4c-8g"]
	if !ok {
		t.Fatal("agent-4c-8g template is not registered")
	}
	if large.Image != agent.Image || !slices.Equal(large.Entrypoint, agent.Entrypoint) {
		t.Fatalf("agent-4c-8g template = %+v, want the agent template's image and driver", large)
	}
	if large.CPU != "4" || large.Memory != "8Gi" {
		t.Fatalf("agent-4c-8g resource limits = %s/%s, want 4/8Gi", large.CPU, large.Memory)
	}
	// Above the namespace's 10Gi default, within the sandbox LimitRange's 40Gi max.
	for name, tmpl := range map[string]sandbox.Template{"agent": agent, "agent-4c-8g": large} {
		if tmpl.EphemeralStorage != "30Gi" {
			t.Errorf("%s ephemeral storage = %q, want 30Gi", name, tmpl.EphemeralStorage)
		}
	}
	// w7/063: only a session's sandbox runs the agent driver; the public
	// create refuses these templates, and the base one stays public.
	for name, tmpl := range templates {
		if want := name != "base"; tmpl.SessionOnly != want {
			t.Errorf("%s SessionOnly = %v, want %v", name, tmpl.SessionOnly, want)
		}
	}
	// w10/017: these are the templates agentConfig.template (bex agent run
	// --template) accepts, smallest first, in the words an out-of-memory
	// failure and a refused create use. The agentsessions fakeLifecycle
	// answers the same list.
	var named []string
	for _, tmpl := range sandbox.NewAgentSessionLifecycle(&sandbox.Service{Templates: templates}).AgentTemplates() {
		named = append(named, tmpl.Name+" ("+tmpl.Size()+")")
	}
	if want := []string{sandbox.DefaultAgentTemplate + " (2 CPU, 4 GB)", "agent-4c-8g (4 CPU, 8 GB)"}; !slices.Equal(named, want) {
		t.Fatalf("agent templates = %q, want %q", named, want)
	}
	base := templates["base"]
	if base.Image != "alpine:3" {
		t.Fatalf("base template image = %q", base.Image)
	}
	// w32/m348: the base entrypoint links /bin/bash, then keeps the sandbox
	// running: with `sleep infinity` where the image has sleep, and otherwise
	// with what Render's six utilities give (w3-routine/m765). OpenSandbox's
	// bootstrap runs a multi-word entrypoint as argv, so it must be one sh -c
	// script that parses.
	if !slices.Equal(base.Entrypoint, []string{"/bin/sh", "-c", baseEntrypoint}) || !strings.HasSuffix(baseEntrypoint, "\n"+sandbox.KeepRunning) ||
		!strings.HasPrefix(sandbox.KeepRunning, "if command -v sleep >/dev/null 2>&1; then exec sleep infinity; fi\n") {
		t.Fatalf("base template entrypoint = %q", base.Entrypoint)
	}
	if out, err := exec.Command("/bin/sh", "-n", "-c", baseEntrypoint).CombinedOutput(); err != nil {
		t.Fatalf("base entrypoint does not parse: %v: %s", err, out)
	}
	// w3/m761: the template sets no HOME, so it is the image's (/root for root,
	// as on Render), and the entrypoint's first act is to decide and record
	// the starting directory. It still creates /root, /home/render (where
	// commands started from w32/019 until then) and a caller's own HOME.
	if len(base.Env) != 0 {
		t.Fatalf("base template env = %v, want none: HOME is the image's", base.Env)
	}
	decision := sandboxdir.Decide + "decide_start_dir " + sandboxdir.Record + " \"${1:-}\"\n"
	if !strings.HasPrefix(baseEntrypoint, decision) || !strings.Contains(baseEntrypoint, "\n"+`mkdir -p -- /root /home/render "${HOME:-/root}"`+"\n") {
		t.Fatalf("base entrypoint = %q; want the starting-directory decision first, then /root, /home/render and $HOME created", baseEntrypoint)
	}
	// An agent session's sandbox starts in its checkout (ADR047): its
	// templates run the driver alone, with no decision and no record.
	for _, name := range []string{"agent", "agent-4c-8g"} {
		if tmpl := templates[name]; !slices.Equal(tmpl.Entrypoint, []string{"bex-agent-driver"}) || len(tmpl.Env) != 0 {
			t.Errorf("%s template entrypoint = %q, env = %v; want the driver alone", name, tmpl.Entrypoint, tmpl.Env)
		}
	}
	// w8/247: a sandbox created with no plan runs the base template labelled
	// with the default plan, so the base template is that plan's size:
	// Render's 1c-2g, not the deprecated starter's 500m / 512Mi.
	cpu, memory, _ := sandbox.PlanLimits(sandbox.DefaultPlan)
	if sandbox.DefaultPlan != sandbox.Plan1C2G || base.CPU != cpu || base.Memory != memory || cpu != "1" || memory != "2Gi" {
		t.Fatalf("base template = %s/%s under default plan %q, want 1/2Gi under 1c-2g", base.CPU, base.Memory, sandbox.DefaultPlan)
	}
}

// baseEntrypointUnder is the base template's entrypoint with its absolute
// paths moved under root.
func baseEntrypointUnder(root string) string {
	return strings.NewReplacer(
		"/etc/bex", filepath.Join(root, "etc", "bex"),
		"/usr/local/bin/bash", filepath.Join(root, "usr", "local", "bin", "bash"),
		"/bin/bash", filepath.Join(root, "bin", "bash"),
		"/root", filepath.Join(root, "root"),
		"/home/render", filepath.Join(root, "home", "render"),
		"/tmp", filepath.Join(root, "tmp"),
	).Replace(baseEntrypoint)
}

// runBaseEntrypoint runs the base template's entrypoint under this host's
// /bin/sh from dir, with its absolute paths moved under root and its final
// sleep replaced by an exit, as a sandbox's first or later boot.
func runBaseEntrypoint(t *testing.T, root, dir string, env ...string) {
	t.Helper()
	runBaseEntrypointArgs(t, root, dir, env)
}

func runBaseEntrypointArgs(t *testing.T, root, dir string, env []string, args ...string) {
	t.Helper()
	script := strings.Replace(baseEntrypointUnder(root), "exec sleep infinity", "exit 0", 1)
	cmd := exec.Command("/bin/sh", append([]string{"-c", script}, args...)...)
	cmd.Dir = dir
	cmd.Env = append(env, "PATH="+os.Getenv("PATH"))
	if out, err := sandboxtest.Output(t, cmd, 20*time.Second); err != nil {
		t.Fatalf("base entrypoint failed: %v: %s", err, out)
	}
}

// w3/m761: at a sandbox's first boot the entrypoint records where its
// commands start, before it creates anything, and a later boot (a resume, a
// restored snapshot) keeps that record.
func TestBaseEntrypointRecordsTheStartingDirectoryOnce(t *testing.T) {
	if _, err := os.Stat("/bin/sh"); err != nil {
		t.Skip("no /bin/sh on this host")
	}
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	record := filepath.Join(root, "etc", "bex", "start-directory")
	recorded := func() string {
		t.Helper()
		got, err := os.ReadFile(record)
		if err != nil {
			t.Fatal(err)
		}
		return string(got)
	}
	// An imported image whose WORKDIR it holds, created with the caller's own
	// HOME: the pod starts in "/" and passes WORKDIR as $1; WORKDIR is
	// recorded, and HOME only gets its directory.
	workdir, callerHome := filepath.Join(root, "app"), filepath.Join(root, "home", "caller")
	if err := os.MkdirAll(filepath.Join(workdir, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	runBaseEntrypointArgs(t, root, "/", []string{"HOME=" + callerHome}, "_", workdir)
	if got := recorded(); got != workdir+"\n" {
		t.Fatalf("record = %q, want the image's WORKDIR %q", got, workdir)
	}
	for _, dir := range []string{filepath.Join(root, "root"), filepath.Join(root, "home", "render"), callerHome} {
		if info, err := os.Stat(dir); err != nil || !info.IsDir() {
			t.Errorf("%s was not created: %v", dir, err)
		}
	}
	// A later boot (resume or snapshot restore) keeps the record even if the
	// directory was emptied or removed or no args are passed.
	if err := os.RemoveAll(workdir); err != nil {
		t.Fatal(err)
	}
	runBaseEntrypointArgs(t, root, "/", []string{"HOME=" + callerHome}, "_", workdir)
	runBaseEntrypoint(t, root, "/")
	if got := recorded(); got != workdir+"\n" {
		t.Fatalf("record after later boots = %q, want it kept as %q", got, workdir)
	}

	// w3-routine/m833: an imported image whose WORKDIR names a regular file
	// starts cleanly from "/" and records /root.
	root, err = filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	record = filepath.Join(root, "etc", "bex", "start-directory")
	fileWorkdir := filepath.Join(root, "not-a-dir")
	if err := os.WriteFile(fileWorkdir, []byte("file"), 0o644); err != nil {
		t.Fatal(err)
	}
	runBaseEntrypointArgs(t, root, "/", nil, "_", fileWorkdir)
	if got, want := recorded(), filepath.Join(root, "root")+"\n"; got != want {
		t.Fatalf("record for file WORKDIR = %q, want %q", got, want)
	}

	// The default image defines no WORKDIR, so the runtime starts the
	// entrypoint in /: /root, which the entrypoint creates where the image has
	// none. The root filesystem here has only /usr/local/bin/bash, which gets
	// its /bin/bash link (w32/m348).
	root, err = filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	record = filepath.Join(root, "etc", "bex", "start-directory")
	local := filepath.Join(root, "usr", "local", "bin")
	for _, dir := range []string{local, filepath.Join(root, "bin")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(local, "bash"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	runBaseEntrypoint(t, root, "/")
	if got, want := recorded(), filepath.Join(root, "root")+"\n"; got != want {
		t.Fatalf("record = %q, want %q for an image with no WORKDIR", got, want)
	}
	if info, err := os.Stat(filepath.Join(root, "root")); err != nil || !info.IsDir() {
		t.Fatalf("/root was not created: %v", err)
	}
	if target, err := os.Readlink(filepath.Join(root, "bin", "bash")); err != nil || target != filepath.Join(local, "bash") {
		t.Fatalf("/bin/bash link = %q, %v", target, err)
	}

	// w3-routine/m828: an imported image with WORKDIR / passes "_" "/" as
	// positional arguments to sh -c so / is recorded; an explicit empty $1
	// still records /root.
	root, err = filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	record = filepath.Join(root, "etc", "bex", "start-directory")
	runBaseEntrypointArgs(t, root, "/", nil, "_", "/")
	if got := recorded(); got != "/\n" {
		t.Fatalf("record for WORKDIR / = %q, want /\\n", got)
	}
	// A later boot (resume) without args keeps /.
	runBaseEntrypoint(t, root, "/")
	if got := recorded(); got != "/\n" {
		t.Fatalf("record after resume = %q, want /\\n", got)
	}

	root, err = filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	record = filepath.Join(root, "etc", "bex", "start-directory")
	runBaseEntrypointArgs(t, root, "/", nil, "_", "")
	if got, want := recorded(), filepath.Join(root, "root")+"\n"; got != want {
		t.Fatalf("record for empty $1 = %q, want %q", got, want)
	}
}

// w4/m819, w4/m1209: gVisor's tmpfs on an empty or missing /tmp was 1777.
// Without it the entrypoint makes such a /tmp, and one that holds only the
// template's mount, writable by all, and leaves any other /tmp as the image or
// the sandbox's own commands left it.
func TestBaseEntrypointMakesAMissingOrEmptyTmpWritableByAll(t *testing.T) {
	if _, err := os.Stat("/bin/sh"); err != nil {
		t.Skip("no /bin/sh on this host")
	}
	const writableByAll = 0o777 | os.ModeSticky
	for _, tc := range []struct {
		name    string
		missing bool
		entries []string
		want    os.FileMode
	}{
		{name: "missing", missing: true, want: writableByAll},
		{name: "empty", want: writableByAll},
		{name: "holding only the mount", entries: []string{tmpKeep}, want: writableByAll},
		{name: "holding a file", entries: []string{"a.txt"}, want: 0o755},
		{name: "holding the mount and a file", entries: []string{tmpKeep, "a.txt"}, want: 0o755},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root, err := filepath.EvalSymlinks(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			tmp := filepath.Join(root, "tmp")
			if !tc.missing {
				if err := os.Mkdir(tmp, 0o755); err != nil {
					t.Fatal(err)
				}
				for _, name := range tc.entries {
					if err := os.Mkdir(filepath.Join(tmp, name), 0o755); err != nil {
						t.Fatal(err)
					}
				}
				if err := os.Chmod(tmp, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			runBaseEntrypoint(t, root, "/")
			info, err := os.Stat(tmp)
			if err != nil {
				t.Fatal(err)
			}
			if got := info.Mode() & (os.ModePerm | os.ModeSticky); got != tc.want {
				t.Fatalf("/tmp mode = %v, want %v", got, tc.want)
			}
		})
	}
}

// The entrypoint names the mount the hosted BatchSandbox template puts under
// /tmp (scripts/gitops-validate.sh guards the mount's shape).
func TestTmpKeepIsTheTemplatesMount(t *testing.T) {
	template, err := os.ReadFile("../../../../deploy/opensandbox/batchsandbox-template.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(template), "mountPath: /tmp/"+tmpKeep+"\n") {
		t.Fatalf("deploy/opensandbox/batchsandbox-template.yaml mounts nothing at /tmp/%s", tmpKeep)
	}
}

// w3-routine/m765: an image that has sleep still ends its entrypoint in `sleep
// infinity`, as every image did before, whatever else it lacks: the
// entrypoint becomes that sleep, and nothing it ran was missing.
func TestBaseEntrypointEndsInSleepWhereTheImageHasOne(t *testing.T) {
	if _, err := os.Stat("/bin/sh"); err != nil {
		t.Skip("no /bin/sh on this host")
	}
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	path, ran := sandboxtest.MinimalPath(t), filepath.Join(root, "sleep-ran")
	sandboxtest.AddProgram(t, path, "sleep", `echo "$$ $*" >'`+ran+`'`)
	cmd := exec.Command("/bin/sh", "-c", baseEntrypointUnder(root))
	cmd.Dir, cmd.Env = "/", []string{"PATH=" + path}
	out, err := sandboxtest.Output(t, cmd, 20*time.Second)
	if err != nil || len(out) != 0 {
		t.Fatalf("entrypoint = %v, output %q; want it to end quietly in the image's sleep", err, out)
	}
	if got, want := readFile(t, ran), strconv.Itoa(cmd.Process.Pid)+" infinity\n"; got != want {
		t.Fatalf("sleep ran as %q, want %q: the entrypoint's own process, with infinity", got, want)
	}
	if got, want := readFile(t, filepath.Join(root, "etc", "bex", "start-directory")), filepath.Join(root, "root")+"\n"; got != want {
		t.Fatalf("record = %q, want %q", got, want)
	}
}

// w3-routine/m765: Render requires six utilities of an image and sleep is not one of
// them. With only those the entrypoint still records the starting directory
// and creates its directories, then waits without using a CPU, and ends as
// soon as it is told to: OpenSandbox's bootstrap forwards the Pod's SIGTERM
// to it and waits for it.
func TestBaseEntrypointKeepsRunningWithOnlyRendersUtilities(t *testing.T) {
	if _, err := os.Stat("/proc/self/fd/0"); err != nil {
		t.Skip("no /proc on this host; runs on Linux CI")
	}
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	cmd := exec.Command("/bin/sh", "-c", baseEntrypointUnder(root))
	cmd.Dir, cmd.Env = "/", []string{"PATH=" + sandboxtest.MinimalPath(t)}
	cmd.Stdout, cmd.Stderr = &out, &out
	// A group of its own, so the test can tell that nothing of it is left.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	ended := make(chan error, 1)
	go func() { ended <- cmd.Wait() }()
	t.Cleanup(func() { _ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) })

	// The wait is a cat that is the entrypoint's child: once it is there the
	// entrypoint has done everything else.
	var cat string
	for deadline := time.Now().Add(10 * time.Second); cat == "" && time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		cat = childNamed(cmd.Process.Pid, "cat")
	}
	if cat == "" {
		t.Fatalf("the entrypoint started no cat to wait on; output %q", out.String())
	}
	if got, want := readFile(t, filepath.Join(root, "etc", "bex", "start-directory")), filepath.Join(root, "root")+"\n"; got != want {
		t.Fatalf("record = %q, want %q", got, want)
	}
	for _, dir := range []string{"root", filepath.Join("home", "render")} {
		if info, err := os.Stat(filepath.Join(root, dir)); err != nil || !info.IsDir() {
			t.Errorf("/%s was not created: %v", dir, err)
		}
	}
	select {
	case err := <-ended:
		t.Fatalf("the entrypoint ended by itself (%v), which ends the sandbox; output %q", err, out.String())
	case <-time.After(time.Second):
	}
	// Asleep on its read, having used no CPU beyond its own start.
	if state, ticks := procStateAndTicks(t, cat); state != "S" || ticks > 2 {
		t.Fatalf("the waiting cat is in state %s after %d ticks of CPU; want it asleep, having used none", state, ticks)
	}

	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	select {
	case <-ended:
	case <-time.After(5 * time.Second):
		t.Fatal("the entrypoint was still running 5 s after SIGTERM: a terminate would wait out the Pod's grace period")
	}
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		// The cat goes with it. Until its new parent reaps it, it is a zombie.
		stat, err := os.ReadFile("/proc/" + cat + "/stat")
		if err != nil || strings.Contains(string(stat), ") Z ") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the cat outlived the entrypoint")
		}
	}
	if strings.Contains(out.String(), "not found") || out.Len() != 0 {
		t.Fatalf("the entrypoint printed %q; want nothing, with every program it runs among Render's six", out.String())
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(got)
}

// childNamed is the PID of parent's child process whose command is name, from
// /proc, or "" when it has none.
func childNamed(parent int, name string) string {
	stats, _ := filepath.Glob("/proc/[0-9]*/stat")
	for _, path := range stats {
		stat, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		// pid (comm) state ppid ...
		if after, ok := strings.CutPrefix(string(stat[bytes.IndexByte(stat, ' ')+1:]), "("+name+") "); ok {
			if f := strings.Fields(after); len(f) > 1 && f[1] == strconv.Itoa(parent) {
				return filepath.Base(filepath.Dir(path))
			}
		}
	}
	return ""
}

// procStateAndTicks is a process's state and the CPU time it has used, user
// and system, in clock ticks.
func procStateAndTicks(t *testing.T, pid string) (string, int) {
	t.Helper()
	stat := readFile(t, "/proc/"+pid+"/stat")
	f := strings.Fields(stat[strings.LastIndex(stat, ") ")+2:])
	if len(f) < 13 {
		t.Fatalf("/proc/%s/stat = %q", pid, stat)
	}
	user, _ := strconv.Atoi(f[11])
	system, _ := strconv.Atoi(f[12])
	return f[0], user + system
}

// requireCPAuth is the w1/m53 fail-closed gate on the internal control-plane
// API (:8091): an empty BEX_CP_TOKEN must abort startup unless the explicit
// local-dev override is set.
func TestRequireCPAuth(t *testing.T) {
	cases := []struct {
		name     string
		token    string
		insecure string
		wantErr  bool
	}{
		{"token set", "s3kret", "", false},
		{"token set, insecure ignored", "s3kret", "1", false},
		{"empty token fails closed", "", "", true},
		{"empty token, insecure!=1 still fails", "", "0", true},
		{"empty token, insecure!=1 word still fails", "", "yes", true},
		{"empty token, insecure=1 override", "", "1", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := requireCPAuth(tc.token, tc.insecure)
			if (err != nil) != tc.wantErr {
				t.Fatalf("requireCPAuth(%q,%q) err=%v, wantErr=%v", tc.token, tc.insecure, err, tc.wantErr)
			}
		})
	}
}

func TestParseMigrateContainerPolicyArgs(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want migrateContainerPolicyArgs
		ok   bool
	}{
		{[]string{"srv-a"}, migrateContainerPolicyArgs{serviceID: "srv-a"}, true},
		{[]string{"srv-a", "--apply"}, migrateContainerPolicyArgs{serviceID: "srv-a", apply: true}, true},
		{[]string{"--apply", "srv-a"}, migrateContainerPolicyArgs{serviceID: "srv-a", apply: true}, true},
		// w32/m462: every native runtime service at once.
		{[]string{"--all-native"}, migrateContainerPolicyArgs{scope: apps.MigrationScopeNative}, true},
		{[]string{"--apply", "--all-native"}, migrateContainerPolicyArgs{scope: apps.MigrationScopeNative, apply: true}, true},
		// w32/040: every service but a static site at once.
		{[]string{"--all"}, migrateContainerPolicyArgs{scope: apps.MigrationScopeAll}, true},
		{[]string{"--all", "--apply"}, migrateContainerPolicyArgs{scope: apps.MigrationScopeAll, apply: true}, true},
		{nil, migrateContainerPolicyArgs{}, false},
		{[]string{"--apply"}, migrateContainerPolicyArgs{}, false},
		{[]string{"srv-a", "srv-b"}, migrateContainerPolicyArgs{}, false},
		{[]string{"srv-a", "--force"}, migrateContainerPolicyArgs{}, false},
		// One service or all of them, never both.
		{[]string{"srv-a", "--all-native"}, migrateContainerPolicyArgs{}, false},
		{[]string{"--all-native", "srv-a"}, migrateContainerPolicyArgs{}, false},
		{[]string{"srv-a", "--all"}, migrateContainerPolicyArgs{}, false},
		{[]string{"--all", "srv-a"}, migrateContainerPolicyArgs{}, false},
		// One bulk scope, once.
		{[]string{"--all", "--all-native"}, migrateContainerPolicyArgs{}, false},
		{[]string{"--all-native", "--all"}, migrateContainerPolicyArgs{}, false},
		{[]string{"--all", "--all"}, migrateContainerPolicyArgs{}, false},
	} {
		got, err := parseMigrateContainerPolicyArgs(tc.args)
		if (err == nil) != tc.ok || got != tc.want {
			t.Errorf("%v: %+v err=%v", tc.args, got, err)
		}
	}
}

// The server must never close an idle keep-alive connection before the edge
// stops reusing it; otherwise a request written onto it races the close
// (w3/044). Zero would silently fall back to ReadTimeout.
func TestNewHTTPServerIdleTimeoutOutlivesEdgePool(t *testing.T) {
	srv := newHTTPServer(":0", http.NotFoundHandler())
	if srv.IdleTimeout <= edgeUpstreamIdleTimeout {
		t.Fatalf("IdleTimeout = %v, want > edge upstream idle timeout %v", srv.IdleTimeout, edgeUpstreamIdleTimeout)
	}
	if srv.IdleTimeout <= srv.ReadTimeout {
		t.Fatalf("IdleTimeout = %v must exceed ReadTimeout %v (the implicit fallback that caused w3/044)", srv.IdleTimeout, srv.ReadTimeout)
	}
}

// A body that never arrives fails its read at ReadTimeout, and the handler's
// answer must still be writable then. With the two equal, the answer was lost
// and the edge held the request until the client's flow closed, an hour later
// (w3/176).
func TestNewHTTPServerAnswersABodyThatNeverArrives(t *testing.T) {
	srv := newHTTPServer(":0", http.NotFoundHandler())
	if srv.ReadTimeout != api.HTTPReadTimeout || srv.WriteTimeout != api.HTTPWriteTimeout {
		t.Fatalf("ReadTimeout %v, WriteTimeout %v; want api.HTTPReadTimeout %v and api.HTTPWriteTimeout %v",
			srv.ReadTimeout, srv.WriteTimeout, api.HTTPReadTimeout, api.HTTPWriteTimeout)
	}
	if margin := srv.WriteTimeout - srv.ReadTimeout; margin < time.Second {
		t.Fatalf("ReadTimeout %v leaves %v under WriteTimeout %v to answer a body that never arrived", srv.ReadTimeout, margin, srv.WriteTimeout)
	}
}

// A request's line and headers are bounded, well above the few KB bex's clients
// send.
func TestNewHTTPServerBoundsRequestHeaders(t *testing.T) {
	ts := httptest.NewUnstartedServer(nil)
	ts.Config = newHTTPServer("", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	ts.Start()
	t.Cleanup(ts.Close)
	for size, want := range map[int]int{32 << 10: http.StatusNoContent, 100 << 10: http.StatusRequestHeaderFieldsTooLarge} {
		r, _ := http.NewRequest(http.MethodGet, ts.URL, nil)
		r.Header.Set("X-Padding", strings.Repeat("a", size))
		resp, err := ts.Client().Do(r)
		if err != nil {
			t.Fatalf("%d bytes of headers: %v", size, err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != want {
			t.Errorf("%d bytes of headers = %d, want %d", size, resp.StatusCode, want)
		}
	}
}
