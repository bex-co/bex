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

package agentsessions

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"k8s.io/client-go/tools/remotecommand"

	"github.com/bex-co/bex/lego/backend/internal/agentsession"
	"github.com/bex-co/bex/lego/backend/internal/apps"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/sandbox"
	"github.com/bex-co/bex/lego/backend/internal/sandboxexec"
	files "github.com/bex-co/bex/lego/backend/internal/sandboxfiles"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway/gatewaytest"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway/sandboxfiles"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// w9-routine/174: a session's files and skills are copied into every sandbox
// a turn starts in, and one that boots from a kept disk (ADR047 D12) already
// holds the copy of the turn before. Here the dispatch goes through the real
// store and the real file gateway, whose scripts run on a directory that
// stands for the sandbox's disk.

// platformDir is the sandbox directory both fixed copy paths are in.
var platformDir = filepath.Dir(files.AgentAttachmentsPath)

// sandboxDisk stands for the disk of the session's current sandbox. A sandbox
// that starts fresh has an empty one, or what base puts there; one that boots
// from a kept disk has the disk as it was left.
type sandboxDisk struct {
	t    *testing.T
	root string
	base func(root string)
	gw   http.Handler
}

func newSandboxDisk(t *testing.T) *sandboxDisk {
	d := &sandboxDisk{t: t}
	secret := []byte("second-turn-test-secret")
	d.gw = (&sandboxfiles.Server{Secret: secret, Executor: d,
		Nonces: &sshgateway.NonceGuard{Store: &gatewaytest.FakeStore{}}}).Handler()
	return d
}

func (d *sandboxDisk) boot(spec sandbox.AgentSessionSandbox) {
	if agentsession.IsRetainedImage(spec.Image.ID) {
		return
	}
	root, err := filepath.EvalSymlinks(d.t.TempDir())
	if err != nil {
		d.t.Fatal(err)
	}
	d.root = root
	if err := os.MkdirAll(d.path(platformDir), 0o755); err != nil {
		d.t.Fatal(err)
	}
	if d.base != nil {
		d.base(root)
	}
}

func (d *sandboxDisk) path(sandboxPath string) string { return filepath.Join(d.root, sandboxPath) }

// Execute runs a gateway command on the disk: the sandbox's own paths among
// its arguments are the disk's.
func (d *sandboxDisk) Execute(ctx context.Context, _ apps.SSHInstanceTarget, command []string, _ bool, _ remotecommand.TerminalSizeQueue, stdin io.Reader, stdout, stderr io.Writer) (int, error) {
	command = slices.Clone(command)
	for i, arg := range command {
		if arg == platformDir {
			command[i] = d.path(arg)
		}
	}
	cmd := exec.CommandContext(ctx, command[0], command[1:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = stdin, stdout, stderr
	err := cmd.Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return exit.ExitCode(), nil
	}
	return 0, err
}

// UploadAgentSessionFiles is the platform's copy, through the gateway.
func (d *sandboxDisk) UploadAgentSessionFiles(_ context.Context, ws, session, sandboxID, path string, open func() io.ReadCloser) error {
	now := time.Now()
	token, err := files.Mint([]byte("second-turn-test-secret"), files.Claims{Subject: sandboxexec.SystemSubject, Workspace: ws,
		SandboxID: sandboxID, Namespace: store.SandboxNamespace(ws), AgentSessionID: session,
		Operation: files.OperationUpload, Path: path, IssuedAt: now.Unix(), ExpiresAt: now.Add(time.Minute).Unix()})
	if err != nil {
		return err
	}
	archive := open()
	defer archive.Close()
	r := httptest.NewRequest(http.MethodPut, "http://gateway"+files.GatewayPath, archive)
	r.Header.Set(files.TicketHeader, token)
	r.Header.Set("Content-Type", "application/x-tar")
	rec := httptest.NewRecorder()
	d.gw.ServeHTTP(rec, r)
	if rec.Code == http.StatusConflict {
		return sandbox.ErrAgentCopyRefused // as the real copier reads it
	}
	if rec.Code != http.StatusNoContent {
		return fmt.Errorf("the file gateway answered %d: %s", rec.Code, rec.Body)
	}
	return nil
}

// tree is every file under a sandbox path, by its path there.
func (d *sandboxDisk) tree(sandboxPath string) map[string]string {
	d.t.Helper()
	out := map[string]string{}
	root := d.path(sandboxPath)
	err := filepath.WalkDir(root, func(p string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		body, err := os.ReadFile(p)
		out[rel] = string(body)
		return err
	})
	if err != nil {
		d.t.Fatal(err)
	}
	return out
}

type filesEnv struct {
	*retainEnv
	disk *sandboxDisk
}

func newFilesEnv(t *testing.T) *filesEnv {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("the gateway's scripts need GNU coreutils (mv -T); runs on Linux CI")
	}
	e := &filesEnv{retainEnv: newRetainEnv(t), disk: newSandboxDisk(t)}
	e.c.IdleTTL, e.svc.SSHHost = time.Hour, "ssh.bex.co"
	e.lc.onCreate = e.disk.boot
	e.svc.Attachments = &fakeObjects{data: map[string][]byte{}}
	e.svc.AttachmentRows, e.svc.AttachmentCopier, e.svc.Skills = e.pg, e.disk, e.pg
	return e
}

func (e *filesEnv) attach(t *testing.T, name, body string) string {
	t.Helper()
	a, err := e.svc.UploadAttachment(caller("alice"), UploadAttachmentRequest{
		OwnerID: e.ws, Name: name, Size: int64(len(body)), Body: strings.NewReader(body),
	})
	if err != nil {
		t.Fatal(err)
	}
	return a.ID
}

// skill saves a workspace skill, over the one of that name when there is one.
func (e *filesEnv) skill(t *testing.T, name, body string, enabled bool) {
	t.Helper()
	ctx := context.Background()
	row, err := e.pg.GetAgentSkillByName(ctx, e.ws, name)
	create := errors.Is(err, store.ErrNotFound)
	if create {
		row, err = store.AgentSkill{WorkspaceID: e.ws, ID: ids.New(ids.AgentSkill), Triggers: slices.Clone(defaultSkillTriggers), UpdatedBy: "alice"}, nil
	}
	if err != nil {
		t.Fatal(err)
	}
	in := AgentSkillInput{Description: str("How to " + name), Body: str(body), Enabled: ptr(enabled)}
	if create {
		in.Name = str(name)
	}
	if err := applySkillInput(&row, in, create); err != nil {
		t.Fatal(err)
	}
	if create {
		_, err = e.pg.CreateAgentSkill(ctx, row, skillLimits)
	} else {
		_, err = e.pg.UpdateAgentSkill(ctx, row, row.Version, skillLimits)
	}
	if err != nil {
		t.Fatal(err)
	}
}

// start is a session whose first turn runs with the attachments given.
func (e *filesEnv) start(t *testing.T, parent string, attachments ...string) {
	t.Helper()
	in := e.input(parent)
	in.AttachmentIDs = attachments
	view, err := e.svc.Create(caller("alice"), in)
	if err != nil {
		t.Fatal(err)
	}
	e.id = view.ID
	e.running(t)
}

func (e *filesEnv) message(t *testing.T, attachments ...string) {
	t.Helper()
	if _, err := e.svc.Steer(caller("alice"), SteerRequest{SessionID: e.id, Prompt: "again", AttachmentIDs: attachments}); err != nil {
		t.Fatal(err)
	}
	e.running(t)
}

func (e *filesEnv) running(t *testing.T) {
	t.Helper()
	if row := e.session(t); row.Phase != PhaseRunning {
		t.Fatalf("turn %d is %s (%s %q), want running", row.Turns, row.Phase, row.FailureReasonCode, row.FailureReason)
	}
}

// want checks that the sandbox holds exactly the files given for each of the
// two copies, nil for a copy this turn does not make, and that each copy the
// driver waits for is this dispatch's.
func (e *filesEnv) want(t *testing.T, attached, skills map[string]string) {
	t.Helper()
	dirs := 0
	for _, c := range []struct {
		path, env string
		want      map[string]string
	}{{files.AgentAttachmentsPath, "BEX_AGENT_ATTACHMENTS", attached}, {files.AgentSkillsPath, "BEX_AGENT_SKILLS", skills}} {
		raw := e.lc.driverEnv[c.env]
		if c.want == nil {
			if raw != "" {
				t.Errorf("%s = %s, want none: this turn has nothing to copy", c.env, raw)
			}
			continue
		}
		dirs++
		var manifest struct{ Marker string }
		if err := json.Unmarshal([]byte(raw), &manifest); err != nil || !strings.HasPrefix(manifest.Marker, ".bex-delivered-") {
			t.Fatalf("%s = %q (%v), want a marker", c.env, raw, err)
		}
		want := maps.Clone(c.want)
		want[manifest.Marker] = ""
		if got := e.disk.tree(c.path); !maps.Equal(got, want) {
			t.Errorf("%s holds %q, want exactly %q", c.path, got, want)
		}
	}
	entries, err := os.ReadDir(e.disk.path(platformDir))
	if err != nil || len(entries) != dirs {
		t.Errorf("%s holds %v (%v), want only this turn's %d copies", platformDir, entries, err, dirs)
	}
}

// skillFile is the SKILL.md a workspace skill is delivered as.
func skillFile(name, body string) string {
	return "---\nname: " + name + "\ndescription: How to " + name + "\n---\n" + body
}

// Every way a second turn starts gives its sandbox this turn's files and
// skills and nothing of the turn before: the disk that turn left, kept at a
// stop, at the idle close or as the message replaces a sandbox that is still
// up, a fresh sandbox, and a disk an editor worked on in between; and so on a
// child session and on one that booted from an environment snapshot.
func TestASecondTurnGetsItsFilesAndSkillsHoweverItStarts(t *testing.T) {
	undelivered := gitStatus(undeliveredGit)
	for name, tc := range map[string]struct {
		base    func(root string) // what the first sandbox's image holds
		child   bool
		between func(*testing.T, *filesEnv) // the first turn's end
		fresh   bool                        // the second sandbox starts clean
	}{
		"on a sandbox still running": {between: func(t *testing.T, e *filesEnv) { e.finished(t, undelivered) }},
		"from a disk kept at the idle close": {between: func(t *testing.T, e *filesEnv) {
			e.finished(t, undelivered)
			e.idleOut(t)
			e.live(t)
		}},
		"from a stopped turn's disk": {between: func(t *testing.T, e *filesEnv) { e.stopped(t) }},
		"from a failed turn's disk":  {between: func(t *testing.T, e *filesEnv) { e.finished(t, failedStatus(&undeliveredGit)) }},
		"after a resume": {between: func(t *testing.T, e *filesEnv) {
			e.finished(t, undelivered)
			e.idleOut(t)
			before := e.disk.tree(files.AgentAttachmentsPath)
			e.resumeReady(t)
			if got := e.disk.tree(files.AgentAttachmentsPath); !maps.Equal(got, before) {
				t.Fatalf("the editor sees %q, want the files as the turn left them: %q", got, before)
			}
			e.rs.setCheckout(store.TurnCheckout{Dirty: true})
			e.idleOut(t)
			e.live(t)
		}},
		"on a child session": {child: true, between: func(t *testing.T, e *filesEnv) { e.finished(t, undelivered) }},
		"on a session from an environment snapshot": {base: func(root string) {
			// A setup step may have left anything at the platform's paths.
			_ = os.MkdirAll(filepath.Join(root, files.AgentSkillsPath, "deploy"), 0o755)
			_ = os.WriteFile(filepath.Join(root, files.AgentAttachmentsPath), []byte("a setup step's"), 0o600)
		}, between: func(t *testing.T, e *filesEnv) { e.finished(t, undelivered) }},
		"in a fresh sandbox": {fresh: true, between: func(t *testing.T, e *filesEnv) { e.finished(t, gitStatus(statusGit{})) }},
	} {
		t.Run(name, func(t *testing.T) {
			e := newFilesEnv(t)
			e.disk.base = tc.base
			parent := ""
			if tc.child {
				parent = e.id
			}
			e.skill(t, "deploy", "Run make deploy.", true)
			e.skill(t, "release", "Tag it.", true)
			note := e.attach(t, "note.txt", "the note")
			e.start(t, parent, note)
			first := map[string]string{"1/" + note + "-note.txt": "the note"}
			e.want(t, first, map[string]string{"deploy/SKILL.md": skillFile("deploy", "Run make deploy."), "release/SKILL.md": skillFile("release", "Tag it.")})

			// The agent edits the attached file and adds one beside it.
			attachments := e.disk.path(files.AgentAttachmentsPath)
			for path, body := range map[string]string{"1/" + note + "-note.txt": "THE NOTE", "1/mine.txt": "the agent's"} {
				if err := os.WriteFile(filepath.Join(attachments, path), []byte(body), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			tc.between(t, e)
			// Meanwhile one skill changes and the other is turned off.
			e.skill(t, "deploy", "Run make ship.", true)
			e.skill(t, "release", "Tag it.", false)

			root := e.disk.root
			shot := e.attach(t, "shot.txt", "a second file")
			e.message(t, shot)
			if (e.disk.root != root) != tc.fresh {
				t.Fatalf("the second sandbox booted %+v, want fresh %t", e.lc.image, tc.fresh)
			}
			e.want(t, map[string]string{"1/" + note + "-note.txt": "the note", "2/" + shot + "-shot.txt": "a second file"},
				map[string]string{"deploy/SKILL.md": skillFile("deploy", "Run make ship.")})
		})
	}
}

// With its last skill gone a turn copies none and names none; the driver
// removes what the disk still holds (skills.ts).
func TestASecondTurnWithoutSkillsMakesNoCopy(t *testing.T) {
	e := newFilesEnv(t)
	e.skill(t, "deploy", "Run make deploy.", true)
	e.start(t, "")
	e.finished(t, gitStatus(undeliveredGit))
	e.skill(t, "deploy", "Run make deploy.", false)
	e.disk.gw = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Error("a turn with no file and no skill reached the file gateway")
		w.WriteHeader(http.StatusTeapot)
	})
	e.message(t)
	if raw := e.lc.driverEnv["BEX_AGENT_SKILLS"] + e.lc.driverEnv["BEX_AGENT_ATTACHMENTS"]; raw != "" {
		t.Fatalf("manifests = %s, want none", raw)
	}
}

// A copy the sandbox's disk refuses fails its turn, says what is in the way,
// and leaves the kept disk for the next message.
func TestACopyTheDiskRefusesFailsTheTurnAndKeepsTheDisk(t *testing.T) {
	e := newFilesEnv(t)
	e.start(t, "", e.attach(t, "note.txt", "the note"))
	e.finished(t, gitStatus(undeliveredGit))
	e.idleOut(t)
	kept := e.live(t)
	gateway := e.disk.gw
	e.disk.gw = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusConflict) })
	if _, err := e.svc.Steer(caller("alice"), SteerRequest{SessionID: e.id, Prompt: "again"}); err != nil {
		t.Fatal(err)
	}
	row := e.session(t)
	if row.Phase != PhaseFailed || row.FailureReasonCode != "ATTACHMENT_COPY_FAILED" || !strings.Contains(row.FailureReason, "something in /attachments there cannot be replaced") {
		t.Fatalf("turn 2 = %s %s %q, want the refused copy named", row.Phase, row.FailureReasonCode, row.FailureReason)
	}
	if img := e.live(t); img.ID != kept.ID || img.State != store.RetainedImageKept {
		t.Fatalf("the kept disk = %+v, want %s still kept", img, kept.ID)
	}
	e.disk.gw = gateway
	e.message(t)
}
