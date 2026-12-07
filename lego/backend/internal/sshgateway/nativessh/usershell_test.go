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

package nativessh

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/creack/pty"
	"golang.org/x/crypto/ssh"

	"github.com/bex-co/bex/lego/backend/internal/apps"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway/gatewaytest"
)

// servicePath is a native Python service's PATH: Render's virtualenv first.
const servicePath = "/opt/render/project/src/.venv/bin:/usr/local/bin:/usr/bin:/bin"

// fakeUserShell is an executable that prints the argv it was started with,
// one value per line, so a test sees exactly how the script ran it.
func fakeUserShell(t *testing.T, dir, name string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("#!/bin/sh\nprintf '%s\\n' \"$0\" \"$@\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

// userShellFiles writes a passwd and a /proc/self/status whose effective uid
// is 1000 (real uid 5, so the effective one must be the one read).
func userShellFiles(t *testing.T, dir, passwd string) (string, string) {
	t.Helper()
	passwdPath, statusPath := filepath.Join(dir, "passwd"), filepath.Join(dir, "status")
	if err := os.WriteFile(passwdPath, []byte(passwd), 0o644); err != nil {
		t.Fatal(err)
	}
	status := "Name:\tsh\nUmask:\t0022\nState:\tR (running)\nUid:\t5\t1000\t1000\t1000\nGid:\t1000\t1000\t1000\t1000\n"
	if err := os.WriteFile(statusPath, []byte(status), 0o644); err != nil {
		t.Fatal(err)
	}
	return passwdPath, statusPath
}

// runUserShell runs the script with /bin/sh, as the gateway's exec does.
func runUserShell(t *testing.T, passwd, status, stdin string, args ...string) string {
	t.Helper()
	cmd := exec.Command("/bin/sh", append([]string{"-c", userShellScript(passwd, status), "sh"}, args...)...)
	cmd.Env = []string{"PATH=" + servicePath + ":" + os.Getenv("PATH"), "HOME=" + t.TempDir()}
	cmd.Stdin = strings.NewReader(stdin)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("script %v: %v\n%s", args, err, out)
	}
	return string(out)
}

func TestUserShellRunsTheRunningUsersPasswdShell(t *testing.T) {
	for name, tc := range map[string]struct {
		// entry is the running user's passwd line; %s is the test's directory.
		entry string
		// fake names a fakeUserShell to create under the directory.
		fake string
		// want is the shell the command ran in: "fake" for the passwd shell,
		// "/bin/sh" for the fallback.
		want string
	}{
		"a passwd shell":                   {entry: "app:x:1000:1000::/home/app:%s/bin/bash", fake: "bin/bash", want: "fake"},
		"the effective uid, not the real":  {entry: "five:x:5:5::/:/bin/sh\napp:x:1000:1000::/home/app:%s/bin/zsh", fake: "bin/zsh", want: "fake"},
		"the exact uid":                    {entry: "a:x:10000:1::/:/bin/false\nb:x:100:1::/:/bin/false\napp:x:1000:1:x,y:/:%s/bin/ksh", fake: "bin/ksh", want: "fake"},
		"the first entry with the uid":     {entry: "app:x:1000:1::/:%s/bin/bash\nalias:x:1000:1::/:/bin/false", fake: "bin/bash", want: "fake"},
		"a nologin shell":                  {entry: "app:x:1000:1::/:%s/usr/sbin/nologin", fake: "usr/sbin/nologin", want: "/bin/sh"},
		"a false shell":                    {entry: "app:x:1000:1::/:%s/bin/false", fake: "bin/false", want: "/bin/sh"},
		"a missing shell":                  {entry: "app:x:1000:1::/:%s/bin/bash", want: "/bin/sh"},
		"a relative shell":                 {entry: "app:x:1000:1::/:bash", want: "/bin/sh"},
		"an empty shell field":             {entry: "app:x:1000:1::/:", want: "/bin/sh"},
		"no entry for the uid":             {entry: "root:x:0:0::/root:%s/bin/bash", fake: "bin/bash", want: "/bin/sh"},
		"a directory named like the shell": {entry: "app:x:1000:1::/:%s/bin", fake: "bin/bash", want: "/bin/sh"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			fake := ""
			if tc.fake != "" {
				fake = fakeUserShell(t, dir, tc.fake)
			}
			passwd, status := userShellFiles(t, dir, strings.ReplaceAll(tc.entry, "%s", dir)+"\n")
			got := runUserShell(t, passwd, status, "", "exec", `echo "$0"`)
			want := "/bin/sh\n"
			if tc.want == "fake" {
				// sshd's exec form: <shell> -c <command>, the command one argument.
				want = fake + "\n-c\necho \"$0\"\n"
			}
			if got != want {
				t.Fatalf("ran %q, want %q", got, want)
			}
		})
	}
}

// Without its status or passwd file the script cannot know the user, and the
// command still runs, in /bin/sh.
func TestUserShellFallsBackWhenTheUserIsUnknown(t *testing.T) {
	dir := t.TempDir()
	fakeUserShell(t, dir, "bin/bash")
	passwd, status := userShellFiles(t, dir, "app:x:1000:1::/:"+dir+"/bin/bash\n")
	for name, files := range map[string][2]string{
		"no status file": {passwd, filepath.Join(dir, "absent")},
		"no passwd file": {filepath.Join(dir, "absent"), status},
	} {
		t.Run(name, func(t *testing.T) {
			if got := runUserShell(t, files[0], files[1], "", "exec", `echo "$0"`); got != "/bin/sh\n" {
				t.Fatalf("ran %q, want /bin/sh", got)
			}
		})
	}
}

// A shell other than bash on a terminal starts interactive without -l, as
// /bin/sh did, so no POSIX login profile resets the service's PATH; a shell
// without a terminal starts the same way.
func TestUserShellStartsAnotherShellPlainly(t *testing.T) {
	dir := t.TempDir()
	fake := fakeUserShell(t, dir, "bin/ash")
	passwd, status := userShellFiles(t, dir, "app:x:1000:1::/:"+fake+"\n")
	for _, mode := range []string{"login", "shell"} {
		if got := runUserShell(t, passwd, status, "", mode); got != fake+"\n" {
			t.Fatalf("%s started %q, want %s with no arguments", mode, got, fake)
		}
	}
}

func bashOrSkip(t *testing.T) string {
	t.Helper()
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash is not installed")
	}
	return bash
}

// A shell request without a terminal (`ssh -T` with a script on stdin) runs
// bash on stdin without a login, so the profile leaves the service's PATH.
func TestUserShellWithoutTerminalKeepsTheServicePath(t *testing.T) {
	bash := bashOrSkip(t)
	dir := t.TempDir()
	passwd, status := userShellFiles(t, dir, "app:x:1000:1::/:"+bash+"\n")
	got := runUserShell(t, passwd, status, `printf 'zero=%s\n' "$0"; shopt -q login_shell || echo login=no; printf 'path=%s\n' "$PATH"`+"\n", "shell")
	want := "zero=" + bash + "\nlogin=no\npath=" + servicePath + ":" + os.Getenv("PATH") + "\n"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

// A shell on a terminal is bash as sshd starts it, `-bash`, a login shell that
// reads the profiles, and its first prompt puts the service's PATH back in
// front of what the profiles left (Debian's /etc/profile overwrites PATH,
// macOS's path_helper reorders it), keeping what they added and leaving none
// of the script's variables behind.
func TestUserShellLoginBashKeepsTheServicePath(t *testing.T) {
	bash := bashOrSkip(t)
	for name, own := range map[string]string{
		"no PROMPT_COMMAND":          "",
		"the image's PROMPT_COMMAND": `printf 'own=%s\n' ran`,
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			home := filepath.Join(dir, "home")
			if err := os.MkdirAll(home, 0o755); err != nil {
				t.Fatal(err)
			}
			// A profile that adds a directory, as ~/.profile adds ~/.local/bin.
			if err := os.WriteFile(filepath.Join(home, ".bash_profile"), []byte("PATH=$PATH:/profile/bin\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			passwd, status := userShellFiles(t, dir, "app:x:1000:1::"+home+":"+bash+"\n")
			cmd := exec.Command("/bin/sh", "-c", userShellScript(passwd, status), "sh", "login")
			cmd.Env = []string{"PATH=" + servicePath + ":" + os.Getenv("PATH"), "HOME=" + home, "TERM=dumb"}
			if own != "" {
				cmd.Env = append(cmd.Env, "PROMPT_COMMAND="+own)
			}
			terminal, err := pty.Start(cmd)
			if err != nil {
				t.Fatal(err)
			}
			defer terminal.Close()
			// BEX_""SSH keeps the typed line itself from matching.
			input := `printf 'zero=%s\n' "$0"; shopt -q login_shell && echo login=yes; printf 'path=%s\n' "$PATH"; ` +
				`printf 'pc=%s\n' "${PROMPT_COMMAND-unset}"; case "$(set; export -p)" in *BEX_""SSH*|*__""bex_*) echo vars=left;; *) echo vars=none;; esac; exit` + "\n"
			if _, err := io.WriteString(terminal, input); err != nil {
				t.Fatal(err)
			}
			var out bytes.Buffer
			copied := make(chan struct{})
			go func() {
				_, _ = io.Copy(&out, terminal) // ends with EIO once bash exits
				close(copied)
			}()
			select {
			case <-copied:
			case <-time.After(20 * time.Second):
				_ = cmd.Process.Kill()
				<-copied
				t.Fatalf("bash did not exit; output %q", out.String())
			}
			_ = cmd.Wait()
			lines := map[string]string{}
			for _, line := range strings.Split(strings.ReplaceAll(out.String(), "\r", ""), "\n") {
				if key, value, ok := strings.Cut(line, "="); ok && slices.Contains([]string{"zero", "login", "path", "pc", "vars", "own"}, key) {
					lines[key] = value
				}
			}
			if lines["zero"] != "-bash" || lines["login"] != "yes" || lines["vars"] != "none" {
				t.Fatalf("$0, login, variables = %q %q %q, want -bash yes none; output %q", lines["zero"], lines["login"], lines["vars"], out.String())
			}
			if path := lines["path"]; !strings.HasPrefix(path, servicePath+":") || !strings.Contains(path, ":/profile/bin") {
				t.Fatalf("PATH = %q, want the service's %q first and the profile's /profile/bin kept", path, servicePath)
			}
			if own == "" && lines["pc"] != "unset" {
				t.Fatalf("PROMPT_COMMAND = %q, want it removed", lines["pc"])
			}
			if own != "" && (lines["own"] != "ran" || lines["pc"] != own) {
				t.Fatalf("the image's PROMPT_COMMAND ran %q and is %q, want it run and left as %q", lines["own"], lines["pc"], own)
			}
		})
	}
}

// The gateway runs a service's requests through the script and leaves an
// agent-session sandbox's commands as they were.
func TestGatewayRunsServiceRequestsInTheUsersShell(t *testing.T) {
	for name, tc := range map[string]struct {
		target  apps.SSHInstanceTarget
		user    string
		pty     bool
		command string
		want    []string
	}{
		"service shell on a terminal": {user: "srv-abcdeabcdeabcdeabcde", pty: true, want: userShellCommand("login")},
		"service shell without one":   {user: "srv-abcdeabcdeabcdeabcde", want: userShellCommand("shell")},
		"service exec":                {user: "srv-abcdeabcdeabcdeabcde", command: "source .venv/bin/activate && python -V", want: userShellCommand("exec", "source .venv/bin/activate && python -V")},
		"sandbox shell":               {target: sandboxTarget(), user: "ags-abcdeabcdeabcdeabcde", pty: true, want: []string{"/bin/sh", "-c", agentSandboxShellScript}},
		"sandbox exec":                {target: sandboxTarget(), user: "ags-abcdeabcdeabcdeabcde", command: "uname -a", want: []string{"/bin/sh", "-c", agentSandboxExecScript, "sh", "uname -a"}},
	} {
		t.Run(name, func(t *testing.T) {
			clientSigner := signer(t)
			executor := &gatewaytest.FakeExecutor{Started: make(chan struct{}, 1)}
			addr, stop := startGateway(t, &gatewaytest.FakeStore{}, &gatewaytest.FakeResolver{Target: tc.target}, executor, clientSigner)
			defer stop()
			client, err := dialGateway(addr, tc.user, clientSigner)
			if err != nil {
				t.Fatal(err)
			}
			defer client.Close()
			session, err := client.NewSession()
			if err != nil {
				t.Fatal(err)
			}
			defer session.Close()
			if tc.pty {
				if err := session.RequestPty("xterm-256color", 24, 80, ssh.TerminalModes{}); err != nil {
					t.Fatal(err)
				}
			}
			if tc.command != "" {
				err = session.Start(tc.command)
			} else {
				err = session.Shell()
			}
			if err != nil {
				t.Fatal(err)
			}
			select {
			case <-executor.Started:
			case <-time.After(5 * time.Second):
				t.Fatal("the request never reached the executor")
			}
			if !slices.Equal(executor.Command, tc.want) {
				t.Fatalf("argv = %q, want %q", executor.Command, tc.want)
			}
		})
	}
}
