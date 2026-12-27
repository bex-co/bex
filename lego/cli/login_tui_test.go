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

package main_test

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/creack/pty"
)

// TestInteractiveCommandLogsInBeforeItsTUI: a logged-out `bex services list`
// on a terminal narrower than the login prompt printed it inside the
// full-screen TUI, which cut each line at the terminal width ("Opening your
// bro") and dropped the end of the verification URL's user_code, under the
// Render Dashboard's name. The login now prints as `bex login` prints it,
// before the TUI starts, and the TUI does not ask again.
func TestInteractiveCommandLogsInBeforeItsTUI(t *testing.T) {
	const (
		code = "xuPjK7QM"
		// Longer than the 56-column terminal, as oauth.bex.co's is.
		verifyURL = "https://dashboard.example.test/oauth2/device/verify?user_code=" + code
	)
	var grants atomic.Int32
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/device-grant":
			grants.Add(1)
			_, _ = w.Write([]byte(`{"device_code":"device","user_code":"` + code + `","verification_uri":"https://dashboard.example.test/oauth2/device/verify","verification_uri_complete":"` + verifyURL + `","expires_in":30,"interval":1}`))
		case "/v1/device-token":
			_, _ = w.Write([]byte(`{"access_token":"access","token_type":"Bearer","expires_in":3600,"refresh_token":"refresh"}`))
		case "/v1/users":
			_, _ = w.Write([]byte(`{"email":"qa@example.test","name":"QA"}`))
		case "/v1/owners":
			_, _ = w.Write([]byte(`[{"owner":{"id":"tea-bex","name":"Bex","email":"qa@example.test","type":"team"}}]`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(api.Close)
	openerDir := t.TempDir()
	for _, opener := range []string{"open", "xdg-open"} {
		if err := os.WriteFile(filepath.Join(openerDir, opener), []byte("#!/bin/sh\nexit 0\n"), 0o700); err != nil {
			t.Fatal(err)
		}
	}

	command := exec.Command(buildBex(), "services", "list")
	// tmux-256color spares Bubble Tea's background-color probe its timeout on
	// an unattended terminal (psql_trust_test.go).
	command.Env = append(updateTestEnv(t.TempDir()),
		"BEX_HOST="+api.URL+"/v1/", "BEX_NO_UPDATE_NOTIFIER=1", "TERM=tmux-256color",
		"PATH="+openerDir+":"+os.Getenv("PATH"))
	ptmx, err := pty.StartWithSize(command, &pty.Winsize{Rows: 24, Cols: 56})
	if err != nil {
		t.Fatalf("start bex on a terminal: %v", err)
	}
	t.Cleanup(func() { _ = ptmx.Close() })
	var (
		mu  sync.Mutex
		out bytes.Buffer
	)
	snapshot := func() string {
		mu.Lock()
		defer mu.Unlock()
		return out.String()
	}
	go func() {
		buf := make([]byte, 4096)
		for {
			n, err := ptmx.Read(buf)
			mu.Lock()
			out.Write(buf[:n])
			mu.Unlock()
			if err != nil {
				return
			}
		}
	}()
	exited := make(chan struct{})
	go func() {
		_ = command.Wait()
		close(exited)
	}()

	// The TUI takes the alternate screen once the login is done; the workspace
	// list it then draws comes from /v1/owners.
	const altScreen = "\x1b[?1049h"
	deadline := time.Now().Add(20 * time.Second)
	for !strings.Contains(snapshot(), altScreen) || !strings.Contains(snapshot(), "Bex") {
		if time.Now().After(deadline) {
			_ = command.Process.Kill()
			t.Fatalf("the TUI did not start after the login:\n%q", snapshot())
		}
		time.Sleep(50 * time.Millisecond)
	}
	time.Sleep(300 * time.Millisecond)
	_, _ = ptmx.Write([]byte{3}) // Ctrl-C quits the TUI
	select {
	case <-exited:
	case <-time.After(10 * time.Second):
		_ = command.Process.Kill()
		t.Fatalf("bex did not quit on Ctrl-C:\n%q", snapshot())
	}

	output := snapshot()
	login := output[:strings.Index(output, altScreen)]
	for _, want := range []string{
		"Complete login in the Bex dashboard with code: " + code,
		verifyURL,
		"Login successful!",
	} {
		if !strings.Contains(login, want) {
			t.Errorf("the login before the TUI lacks %q:\n%q", want, login)
		}
	}
	if strings.Contains(login, "Render Dashboard") {
		t.Errorf("the login names the Render Dashboard:\n%q", login)
	}
	// Upstream's LoginView holds its prompt, still without a URL, until its own
	// check answers, and a busy machine draws that frame. A prompt with the code
	// is a login the TUI asks for.
	if tui := output[len(login):]; strings.Contains(tui, code) {
		t.Errorf("the TUI shows a login of its own:\n%q", tui)
	}
	if n := grants.Load(); n != 1 {
		t.Errorf("bex asked for %d device grants, want 1: the TUI asked for a second login:\n%q", n, output)
	}
}
