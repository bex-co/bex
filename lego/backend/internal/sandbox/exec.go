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

package sandbox

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/sandboxdir"
	"github.com/bex-co/bex/lego/backend/internal/sandboxexec"
	"github.com/bex-co/bex/lego/backend/internal/serve"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// ExecConfig wires the sandbox-exec bridge (w3/m33, `render ea sandbox exec`).
// bex-api authorizes can_operate on the sandbox, mints a signed ticket binding
// the exact pod/namespace/command, and reverse-proxies the SSE stream from the
// isolated SSH gateway (which alone holds pods/exec, Option A). Zero value =>
// exec unconfigured, the verb 503s.
type ExecConfig struct {
	// Secret is the HMAC key shared ONLY with the gateway (BEX_SANDBOX_EXEC_SECRET).
	Secret []byte
	// GatewayURL is the gateway's internal sandbox-exec endpoint
	// (e.g. http://bex-ssh-gateway.bex-system.svc:8081/sandbox-exec).
	GatewayURL string
	// FileGatewayURL is the gateway's internal /sandbox-files endpoint. File
	// transfers use distinct tickets and never pass a caller-chosen command.
	FileGatewayURL string
	// Client is the HTTP client used to stream from the gateway:
	// sshgateway.NewUpstreamClient in production, which bounds dialing and the
	// gateway's answer but not the long-lived stream itself (the request
	// context bounds that).
	Client *http.Client
	// TTL bounds the minted ticket's lifetime (default 60s).
	TTL time.Duration
	// PublicURL is the externally reachable API origin (BEX_API_PUBLIC_URL) the
	// run connect-token `uri` is built on (w7/m147). Empty ⇒ the origin the
	// mint request arrived on.
	PublicURL string
	// Nonces makes run connect tokens single-use across bex-api replicas when
	// wired with the shared store (sshgateway.NonceGuard{Store}). nil ⇒ a
	// process-local guard is used, so a token still never redeems twice on one
	// pod (the cross-replica gap is the store-off deployment's, as for shells).
	Nonces     *sshgateway.NonceGuard
	noncesOnce sync.Once
	// Streams holds each command stream and file transfer through bex-api's
	// shutdown (w8-routine/446), up to the server's stream bound, as the
	// gateway holds its own across a release: a stream cut there is lost, as
	// the pinned CLI never reconnects an exec. nil holds none, and a deploy
	// cuts them once the server's in-flight budget has passed.
	Streams *serve.Streams
}

// holdStream counts a command stream or file transfer in until release
// (ExecConfig.Streams). The returned context ends with serve.ErrShutdown at
// the server's stream bound.
func (s *Service) holdStream(ctx context.Context) (context.Context, func()) {
	if s.Exec == nil {
		return ctx, func() {}
	}
	return s.Exec.Streams.Hold(ctx)
}

// serverShutdownEvent ends a command stream that was still open when
// bex-api's stream bound passed during its shutdown (w8-routine/446). The
// pinned CLI prints it as "sandbox exec stream error status 503: …". The
// gateway reads a command whose client left on to its end when it has room.
var serverShutdownEvent = sandboxexec.NewErrorEvent(http.StatusServiceUnavailable,
	"bex-api restarted and closed this stream at its one-hour limit; the command may still be running in the sandbox", "")

// ExecRequest is the caller's exec input: OwnerID binds the workspace (Render's
// query/body ownerId), SandboxID is the target, Command is the single command
// string the Render CLI sends (run by bash, execArgv).
// ExecKeyAction and FileKeyAction are what a bex API key's exec and file
// transfer tickets name (w9/125): the actions their mints need (the api
// package's apiActions), which the gateway then holds the stream to for
// as long as it runs.
const (
	ExecKeyAction = core.KeySandboxesExec
	FileKeyAction = core.KeySandboxesFiles
)

type ExecRequest struct {
	OwnerID   string
	SandboxID string
	Command   string
	// ExecutionID names the execution record a run connect token already
	// opened; empty means the exec opens its own. When it is set, OwnerID is
	// the token's resolved workspace (the record's key), not a caller's raw
	// ownerId.
	ExecutionID string
	// KeyAction is the API-key action a run connect token was minted under
	// (connectClaims.KeyAction): the redemption's identity is the token's, so
	// it cannot say the caller is a key. Empty for every other exec, which
	// takes the mark from its caller's identity (w9/125).
	KeyAction string
}

// execTarget is the sandbox an exec resolved to, its workspace, public id
// and OpenSandbox id, and the execution record the command reports to.
// registered says the wrapper records the command in the sandbox's command
// registry (commands.go), so a stream that ends without the command's exit
// leaves its record for reconcileCommands to close (w32/m381).
type execTarget struct {
	workspace, sandboxID string
	substrateID          string
	executionID          string
	registered           bool
}

// registersCommands says an exec in raw records its command in the
// sandbox's command registry, so a stop or a signal can reach it.
func (s *Service) registersCommands(raw osSandbox) bool {
	return idleTracked(raw) && s.Executions != nil
}

// systemExecSubject is the ticket subject the trusted Completer's status read
// mints under (it has no caller identity). It is the shared sentinel defined by
// the ticket package; aliased here for the existing call sites' readability.
const systemExecSubject = sandboxexec.SystemSubject

// agentExecShell enters the session's checkout ($1, agentWorkdir) and then
// interprets the caller's command ($2) with `bash -c` (falling back to
// `/bin/sh -c`). Explicit cd keeps agent-session exec in /workspace even when
// the Pod's main container workingDir is forced to / (w3-routine/m833), and
// `2>/dev/null || :` ensures a removed /workspace falls back to / instead of
// failing. `exec` replaces the wrapper, so the exit code, signals and output
// are the command's own.
const agentExecShell = `cd -- "$1" 2>/dev/null || :
` + sandboxdir.PickShell + `exec "$shell" -c "$2"`

// agentWorkdir is where an agent-session sandbox's exec starts (the session's
// checkout, matching Devin, ADR047). A variable so tests on hosts without
// /workspace can point it at a temporary directory.
var agentWorkdir = sandboxdir.SessionWorkdir

// homeExecScript also starts the command in the sandbox's starting
// directory (render.com/docs/sandboxes-executing § Starting directory, read
// 2026-12-03: /root on the default image, a custom image's WORKDIR when the
// image holds it, otherwise /root). The sandbox's entrypoint recorded it at
// the first boot ($4, startDirRecord); a sandbox created before w3/m761 has
// no record and keeps $HOME, and where neither can be entered the command
// starts in /. pods/exec has no working-directory field, so the wrapper
// changes directory itself.
//
// Given a registry path ($1), it runs the command ($5) as its child instead of
// exec'ing it, through commandStart ($2), and records it there (commands.go),
// so bex can tell the command still runs after its stream ends (w32/m381).
// The child is a foreground one, so the command keeps SIGINT and SIGQUIT and
// the wrapper exits with its exit code. setsid gives the command a session
// and process group of its own, which a stop signals (commandStop). It also
// copies the command's output to the sandbox's log ($3, logCopy). Without a
// path, or where the registry cannot be made, it runs as execShell does.
//
// A pod created since w22/m790 runs the same steps in the exec helper
// instead (execDispatch); this is what every other pod runs.
const homeExecScript = sandboxdir.Resolve + `start_dir "$4"
cd -- "${start:-/}" 2>/dev/null || cd /
` + sandboxdir.PickShell + `reg=$1
if [ -z "$reg" ] || { [ ! -d "${reg%/*}" ] && ! mkdir -p "${reg%/*}" 2>/dev/null; }; then exec "$shell" -c "$5"; fi
` + logCopyStart + `if [ -n "$copy" ]; then
  $ss /bin/sh -c "$2" bex-exec "$reg" "$shell" -c "$5" >"$reg.o" 2>"$reg.e"
else
  $ss /bin/sh -c "$2" bex-exec "$reg" "$shell" -c "$5"
fi
rc=$?
` + commandEnd + `
` + logCopyEnd + `
exit "$rc"`

// execDispatch is the script an ordinary sandbox's exec runs. Where the pod
// has the exec helper ($1, execHelper), it hands the command to it under the
// contract $2: one static Go process that does what homeExecScript does
// without starting a process for each step, so a command costs the sandbox
// about a quarter of the CPU under gVisor (w22/m790, ADR104 D7). Everywhere
// else it runs homeExecScript ($3) on the arguments after it.
//
// The helper gets homeExecScript too. One that does not know the contract
// named here hands back to it before the command starts, so a pod keeps the
// helper it was created with while bex-api moves to a later contract, and
// every contract keeps those first two arguments (cmd/bex-exec).
const execDispatch = sandboxdir.DockerWait + `h=$1 c=$2 w=$3
shift 3
[ -x "$h" ] && exec "$h" "$c" "$w" "$@"
eval "$w"`

// The helper's argument layouts. Under v1, the arguments homeExecScript
// takes, after it. v2 takes the same, and its exit log also names the signal
// that ended the command (cmd/bex-exec): a sandbox run session runs under it
// to report a signal death (w22/m1208). Every other exec keeps v1, so a pod
// whose helper predates v2 runs them through the helper still; only its
// sessions fall back to the shell, whose exit log cannot tell a signal
// death from an exit with the same code.
const (
	execHelperContract    = "v1"
	sessionHelperContract = "v2"
)

// execHelper is where the execd-installer init container puts the helper in
// every sandbox pod (deploy/opensandbox). A variable so this package's tests
// can point it at a binary they build, or at none.
var execHelper = "/opt/opensandbox/bex-exec"

// startDirRecord is where the wrapper reads the sandbox's starting directory.
// A variable so this package's tests can point it at a file.
var startDirRecord = sandboxdir.Record

// logCopyTarget is where a command's output is copied for the sandbox's
// Logs tab and the logs API (w1/m757, ADR104 § Sandbox logs): the sandbox
// container's own stdout, which the container runtime writes to the pod's
// log, where the shipper reads it (log-shipper.yaml, render_sandbox_logs).
// A variable so this package's tests can point it at a file.
var logCopyTarget = "/proc/1/fd/1"

// logCopy is the wrapper's copy of a command's output to the sandbox's log.
// The command's stdout and stderr each go through a FIFO to a tee, whose own
// output is the exec stream as before, byte for byte, and whose second
// output feeds an awk that writes each line to the log, marked as the
// command's (ASCII RS, 0x1E, then o for stdout or e for stderr) and cut into
// pieces of at most logLinePiece bytes. A write that size into a pipe is
// atomic, so lines of concurrent commands, and of a command's two streams,
// never interleave in the log. The shipper keeps only marked lines, so what
// OpenSandbox's own processes print to the container's streams stays out.
//
// mawk, Debian's awk, reads a pipe in blocks, so a line would wait for the
// next 4 KiB or the command's end; -W interactive makes it read a line at a
// time (other awks already do), and its stdout unbuffered, so each line is
// one printf of one string, which the C library writes at once: a printf of
// several arguments wrote them one by one, and two copiers' lines mixed.
//
// The four copiers ignore SIGPIPE: when the client goes, tee keeps feeding
// the log and drops only the exec stream. The command restores it before it
// starts, so the command keeps the default. The copiers stay in the
// wrapper's process group and the command is registered only once it leads a
// session of its own (setsid), so stopping a command (commandStop signals its
// group), however early, never cuts its copy short. The wrapper waits for
// them, so nothing outlives it to become a zombie of a PID 1 that never
// reaps. Where the log cannot be opened or a tool is missing (a slim image),
// the command runs uncopied.
//
// Each step here starts as few processes as the shell allows: the log is
// tested with a builtin, gawk/mawk is found without running awk (preferring
// gawk over mawk -W interactive, which truncates lines past 4096 bytes on a
// pipe in mawk 1.3.4), and setsid runs once, on the command (w22/m790).
const logCopyStart = `copy= ss=
command -v setsid >/dev/null 2>&1 && ss=setsid
if [ -n "$ss" ] && { true >>"$3"; } 2>/dev/null && command -v tee >/dev/null 2>&1 &&
  command -v awk >/dev/null 2>&1 && command -v mkfifo >/dev/null 2>&1 &&
  mkfifo -m 600 "$reg.o" "$reg.e" "$reg.lo" "$reg.le" 2>/dev/null; then
  copy=1
  aw=awk
  if command -v gawk >/dev/null 2>&1; then aw=gawk; elif command -v mawk >/dev/null 2>&1; then aw="mawk -W interactive"; fi
  trap '' PIPE
  for s in o e; do
    LC_ALL=C $aw -v m="$s" '{ n = length($0); i = 1; do { l = "\036" m substr($0, i, ` + logLinePiece + `) "\n"; printf "%s", l; fflush(); i += ` + logLinePiece + ` } while (i <= n) }' <"$reg.l$s" >>"$3" &
  done
  tee "$reg.lo" <"$reg.o" &
  tee "$reg.le" <"$reg.e" >&2 &
  trap - PIPE
fi
`

// logCopyEnd waits for the copiers, which end once every process holding
// the command's output has closed it, as the exec stream does.
const logCopyEnd = `if [ -n "$copy" ]; then
  wait
  rm -f "$reg.o" "$reg.e" "$reg.lo" "$reg.le" 2>/dev/null
fi`

// logLinePiece is the longest piece of a line the log copy writes at once:
// with the marker and the newline it stays under PIPE_BUF (4096), the size
// the kernel writes into a pipe atomically.
const logLinePiece = "4000"

// execArgv is the argv an ordinary sandbox's exec runs, registry its
// registry path or empty. The command stays one positional argument, never
// interpolated into the wrapper's source, and the last one.
func execArgv(command, registry string) []string {
	return helperArgv(execHelperContract, command, registry)
}

// sessionArgv is execArgv for a sandbox run session's command.
func sessionArgv(command, registry string) []string {
	return helperArgv(sessionHelperContract, command, registry)
}

func helperArgv(contract, command, registry string) []string {
	return []string{"/bin/sh", "-c", execDispatch, "bex-exec", execHelper, contract, homeExecScript, registry, commandStart, logCopyTarget, startDirRecord, command}
}

// agentExecArgv is an agent-session sandbox's: its command starts in the
// session's checkout (/workspace), as a Devin shell starts in its repository
// (ADR047), even with the Pod's workingDir forced to / (w3-routine/m833). Agent
// sandboxes never idle-suspend, so nothing is registered.
func agentExecArgv(command string) []string {
	return []string{"/bin/sh", "-c", agentExecShell, "bex-exec", agentWorkdir, command}
}

// errExecTargetRequired refuses an exec that names no sandbox or no command.
var errExecTargetRequired = fmt.Errorf("%w: sandbox id and command are required", core.ErrBadRequest)

func (s *Service) execEnabled() bool {
	return s.Exec != nil && len(s.Exec.Secret) > 0 && s.Exec.GatewayURL != ""
}

// dialGateway authorizes the caller (can_create on the sandbox's workspace),
// mints a signed exec ticket, and opens the gateway's SSE stream. It returns the
// live response (the caller drains + closes Body) or a pre-stream error, so a
// failure (authz, ticket, gateway down) surfaces before any bytes are written.
//
// SECURITY (codex round-16 #7): the Command field is caller-selected executable
// content that reaches pods/exec, so this is create-like — matching Create and
// the m68 executable-selection class — not lifecycle. A demoted contributor
// who still owns a pre-existing sandbox must not keep choosing arbitrary shell
// after losing can_create. Agent-session sandboxes keep the stronger
// can_view_sensitive gate below.
//
// The returned release ends the command's hold on the sandbox's idle timer
// (holdActive); the caller runs it when the stream ends.
func (s *Service) dialGateway(ctx context.Context, req ExecRequest) (*http.Response, func(), execTarget, error) {
	var resp *http.Response
	release, target, err := s.openGateway(ctx, req, execArgv, func(ctx context.Context, ticket string) (func(), error) {
		r, err := s.postGateway(ctx, ticket)
		if err != nil {
			return nil, err
		}
		resp = r
		return func() { _ = r.Body.Close() }, nil
	})
	return resp, release, target, err
}

// openGateway is dialGateway's gate, ticket and checks around a dial of the
// gateway's own: the exec SSE stream's, or a run session's WebSocket. argv
// builds an ordinary sandbox's wrapper; dial opens the gateway with the
// ticket and returns how to close what it opened. It stays an unexported
// method, not a generic function returning the connection, so the audit
// verb its authorization records is still its exported caller's
// (core.callerVerb walks past unexported methods only).
func (s *Service) openGateway(ctx context.Context, req ExecRequest, argv func(command, registry string) []string, dial func(ctx context.Context, ticket string) (func(), error)) (func(), execTarget, error) {
	var refusal error
	if req.Command == "" {
		refusal = errExecTargetRequired
	}
	ws, raw, err := s.authorizeExecTarget(ctx, req.OwnerID, req.SandboxID, refusal)
	if err != nil {
		return nil, execTarget{}, err
	}
	// A connect token's record a stop already closed never starts (w3/m749).
	// The record is refreshed before it is read, so either this sees the stop
	// or the stop sees that the command is on its way (StopExecution).
	if req.ExecutionID != "" && s.Executions != nil {
		s.touchExecution(ctx, ws, req.ExecutionID)
	}
	if err := s.stoppedBeforeStart(ctx, ws, canonicalID(raw), req.ExecutionID); err != nil {
		return nil, execTarget{}, err
	}
	release := s.holdActive(ctx, ws, raw)
	// The ticket binds the SUBSTRATE id, not the caller's: the gateway derives
	// the pod name as `<id>-0`, and a caller may address the sandbox by its
	// public `sbx-` id (w9/m94).
	// The record's id is known before the command starts: the wrapper names
	// the command's registry entry after it.
	target := execTarget{workspace: ws, sandboxID: canonicalID(raw), substrateID: raw.ID, executionID: req.ExecutionID,
		registered: s.registersCommands(raw)}
	if target.executionID == "" {
		target.executionID = id.New(id.SandboxExecution)
	}
	command := agentExecArgv(req.Command)
	if idleTracked(raw) {
		registry := ""
		if target.registered {
			registry = commandRegistry + "/" + target.executionID
		}
		command = argv(req.Command, registry)
	}
	// A key's exec is held to its grant for as long as it runs (w9/125).
	keyAction := cmp.Or(req.KeyAction, core.KeyStreamAction(ctx, ExecKeyAction))
	ticket, err := s.execTicket(ctx, ws, raw.ID, raw.Metadata[metadataAgentSession], keyAction, command)
	if err != nil {
		release()
		return nil, execTarget{}, err
	}
	closeConn, err := dial(ctx, ticket)
	if err != nil {
		release()
		return nil, execTarget{}, err
	}
	// A stop that found no command for as long as it waits (entryWait)
	// closed the record while this dial was in flight: refuse the start before
	// the first byte streams, and leave the stop's record standing. The gateway
	// has the command by now and runs it to its end whoever reads it, so it is
	// ended here. Direct execs carry no execution id, so this re-check is a
	// no-op for them.
	if err := s.stoppedBeforeStart(ctx, ws, canonicalID(raw), req.ExecutionID); err != nil {
		closeConn()
		if target.registered {
			if _, stopErr := s.stopCommand(ctx, ws, raw.ID, req.ExecutionID, entryWait); stopErr != nil {
				log.Printf("sandbox: end the command of stopped execution %s: %v", req.ExecutionID, stopErr)
			}
		}
		release()
		return nil, execTarget{}, err
	}
	return release, target, nil
}

// openExecution returns the record an exec reports to: the one its connect
// token opened, or a new one for an exec that had no token.
func (s *Service) openExecution(ctx context.Context, req ExecRequest, target execTarget, operation string) string {
	executionID := target.executionID
	if req.ExecutionID != "" {
		return executionID
	}
	now := s.Now()
	s.recordExecution(ctx, store.SandboxExecution{
		ID: executionID, WorkspaceID: target.workspace, SandboxID: target.sandboxID,
		Type: ExecutionTypeRuns, Operation: operation, Command: req.Command,
		Subject: s.actingSubject(ctx), StartedAt: now, SeenAt: &now,
	})
	return executionID
}

// authorizeExecTarget is the exec gate shared by the direct exec verbs and the
// run connect-token mint (ConnectRun): it resolves the workspace, authorizes
// can_create and fresh can_view_sensitive, resolves the owned sandbox, and
// applies the agent-session rule below. It returns the resolved workspace and
// the live sandbox object; it opens no stream and mints nothing, but it does
// record the interaction and resume a sandbox that was suspended for inactivity
// (ensureRunning), so the run token is minted, and the command runs, against a
// running sandbox.
//
// refusal is the caller's input judged by the verb (nil accepts it): a direct
// exec and every redeem must name a command, and the run connect mint, which
// may not (Render's round-7 mint, w3/065), must name an operation bex serves.
// It is returned after authorization, so an unauthorized caller is refused
// (and audited) before any input is judged, and before the sandbox is read,
// so a refused request never resumes a suspended sandbox (w22/053).
func (s *Service) authorizeExecTarget(ctx context.Context, ownerID, sandboxID string, refusal error) (string, osSandbox, error) {
	ctx, ws, key, raw, err := s.execGate(ctx, ownerID, sandboxID, refusal)
	if err != nil {
		return "", osSandbox{}, err
	}
	raw, err = s.ensureRunning(ctx, key, ws, raw)
	if err != nil {
		return "", osSandbox{}, err
	}
	return ws, raw, nil
}

// execGate is authorizeExecTarget without the wake: every check it makes,
// through the ended sandbox's refusal, on the context scoped to the
// sandbox's workspace. It returns that context, the workspace, its tenant
// key and the live sandbox, which it neither resumes nor touches.
func (s *Service) execGate(ctx context.Context, ownerID, sandboxID string, refusal error) (context.Context, string, string, osSandbox, error) {
	ctx, err := s.scopeSandbox(ctx, ownerID, sandboxID)
	if err != nil {
		return ctx, "", "", osSandbox{}, err
	}
	if err := s.Authorize(ctx, core.RelCanCreate); err != nil {
		return ctx, "", "", osSandbox{}, err
	}
	if err := s.AuthorizeFresh(ctx, core.RelCanViewSensitive); err != nil {
		return ctx, "", "", osSandbox{}, err
	}
	if refusal != nil {
		return ctx, "", "", osSandbox{}, refusal
	}
	if !s.execEnabled() || !s.enabled() {
		return ctx, "", "", osSandbox{}, core.ErrSandboxesUnavailable
	}
	if sandboxID == "" {
		return ctx, "", "", osSandbox{}, errExecTargetRequired
	}
	ws, ok := s.Tenant(ctx)
	if !ok {
		return ctx, "", "", osSandbox{}, fmt.Errorf("%w: no workspace resolved for exec", core.ErrForbidden)
	}
	key, err := s.workspaceKey(ctx)
	if err != nil {
		return ctx, "", "", osSandbox{}, err
	}
	raw, err := s.awaitListed(ctx, key, ws, sandboxID)
	if err != nil {
		return ctx, "", "", osSandbox{}, err
	}
	// An agent-session sandbox is a credential-capable pod (the Git-write and
	// model proxies live behind it), and model.fga deliberately gates a real
	// shell into it on the session object's can_view_sensitive — can_operate is
	// documented as too weak (a contributor holds it). The generic exec verb
	// must not become the weaker side door, so a sandbox carrying the session
	// binding additionally requires that stronger relation, fresh (this gates a
	// privilege exercise, the round-5 finding-4 class). The dedicated surfaces
	// (ags-… SSH, agent attach) already enforce exactly this (round-13 #1).
	if sessionID := raw.Metadata[metadataAgentSession]; sessionID != "" {
		// w31/168: the session's sandbox is credential-capable, and the key
		// reaches the relation above through its creator ceiling, so a bex
		// API key additionally needs agents.manage — the grant the dedicated
		// session surfaces need — or the generic exec becomes their side door.
		if err := s.requireAgentSessionAccess(ctx, sessionID); err != nil {
			return ctx, "", "", osSandbox{}, err
		}
	}
	if endedLive(raw) {
		return ctx, "", "", osSandbox{}, sandboxEndedError(s.sandboxView(raw))
	}
	return ctx, ws, key, raw, nil
}

// mintAndDial signs an exec ticket binding the exact pod/namespace/command and
// opens the gateway SSE stream. It performs NO authorization or ownership check
// — every caller (dialGateway for the public verb, ReadSessionStatus for the
// trusted Completer) must gate the exact sandbox before calling it.
func (s *Service) mintAndDial(ctx context.Context, ws, sandboxID, agentSessionID, keyAction string, command []string) (*http.Response, error) {
	ticket, err := s.execTicket(ctx, ws, sandboxID, agentSessionID, keyAction, command)
	if err != nil {
		return nil, err
	}
	return s.postGateway(ctx, ticket)
}

// execTicket signs the exec ticket binding the exact pod/namespace/command.
// keyAction is the ticket's KeyAction: what a bex API key's exec is held to,
// "" for a person's and for bex-api's own commands, which a key's later
// narrowing must not stop (ADR118 § Accepted, by design).
func (s *Service) execTicket(ctx context.Context, ws, sandboxID, agentSessionID, keyAction string, command []string) (string, error) {
	// A caller-facing exec (dialGateway) always carries an identity; the trusted
	// Completer's status read runs in a system loop with none. The gateway rejects
	// an empty-subject ticket as malformed (sandboxexec.Verify), so fall back to a
	// stable system subject — otherwise every completer status read 401s and the
	// session strands in `running` forever (w3/m43 live E2E).
	subject := systemExecSubject
	if idn, ok := core.IdentityFrom(ctx); ok && idn.Subject != "" {
		subject = idn.Subject
	}
	ttl := s.Exec.TTL
	if ttl <= 0 {
		ttl = 60 * time.Second
	}
	now := s.Now()
	// The sandbox runs in the caller's own `<ws>-sandbox` namespace (workspace ==
	// namespace, m31/ADR043); deriving it from the RESOLVED workspace is what
	// scopes exec to the caller's own sandboxes — a foreign sandbox id resolves
	// to a pod that does not exist in this namespace.
	return sandboxexec.Mint(s.Exec.Secret, sandboxexec.Claims{
		Subject:   subject,
		SandboxID: sandboxID,
		Namespace: ws + "-sandbox",
		Command:   command,
		Workspace: ws,
		// Signed into the claims (not re-derived at the gateway) so redemption and
		// live-stream revalidation can re-require the session's stronger relation
		// even though the gateway holds no OpenSandbox client (round-13 #1/#3).
		AgentSessionID: agentSessionID,
		KeyAction:      keyAction,
		IssuedAt:       now.Unix(),
		ExpiresAt:      now.Add(ttl).Unix(),
	})
}

// postGateway opens the gateway's exec SSE stream with ticket.
func (s *Service) postGateway(ctx context.Context, ticket string) (*http.Response, error) {
	greq, err := http.NewRequestWithContext(ctx, http.MethodPost, s.Exec.GatewayURL, nil)
	if err != nil {
		return nil, err
	}
	greq.Header.Set(sandboxexec.TicketHeader, ticket)
	client := s.Exec.Client
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(greq)
	if err != nil {
		// A caller whose context ended did not meet a silent gateway: its
		// error answers, unlogged as an upstream failure by the caller.
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, ctxErr
		}
		// A configured gateway that does not answer is out of reach, not
		// unconfigured. The cause is not logged here: every caller logs the
		// error it is handed.
		return nil, unreachable("the exec gateway did not answer")
	}
	if resp.StatusCode != http.StatusOK {
		_ = resp.Body.Close()
		return nil, gatewayRefusal(resp.StatusCode)
	}
	return resp, nil
}

// gatewayRefusal is the error of a gateway that refused an exec with status.
func gatewayRefusal(status int) error {
	switch status {
	case http.StatusUnauthorized, http.StatusForbidden:
		return core.ErrForbidden
	case http.StatusTooManyRequests:
		return errStreamLimit
	}
	return unreachable(fmt.Sprintf("the exec gateway answered %d", status))
}

// StreamExec authorizes, opens the gateway stream, and copies its SSE response
// (stdout/stderr chunks + a terminal exit event) into w. It writes the SSE headers
// once the gateway accepts, so a pre-stream failure returns an error the adapter
// renders as a normal HTTP status instead of a half-open event stream — the
// Render CLI's single-POST-reads-SSE contract (docs/render-artifacts/ea-sandbox.md).
// The one exception is a wait for a resume (w32/m299): the stream opens and
// sends keep-alives, since a reader's idle timeout (the Render SDK's 45 s)
// would expire before a cold resume finishes, and a failure after that is an
// SSE error event.
func (s *Service) StreamExec(ctx context.Context, req ExecRequest, w http.ResponseWriter, flush func()) error {
	ctx, unhold := s.holdStream(ctx)
	defer unhold()
	stream := &execStream{w: w, flush: flush}
	ctx = withResumeHeartbeat(ctx, stream.beat)
	resp, release, target, err := s.dialGateway(ctx, req)
	if err != nil {
		// A token's record ends here: its command never ran.
		s.stopExecution(ctx, req.OwnerID, req.ExecutionID, nil)
		if stream.started {
			stream.fail(err)
			return nil
		}
		return err
	}
	defer release()
	defer func() { _ = resp.Body.Close() }()
	executionID := s.openExecution(ctx, req, target, ConnectOperationStream)
	var exit exitSniffer
	// Synchronous, so a listing right after the stream ends sees it stopped;
	// the write is one bounded keyed UPDATE. A stream that ended without the
	// command's exit may only have lost its client, and the command runs on
	// (render.com/docs/sandboxes-executing: "Disconnecting your client does not
	// stop an executing command"): its record stays open until
	// reconcileCommands reads the command's own end (w32/m381).
	defer func() {
		if exit.exitCode != nil || !target.registered {
			s.stopExecution(ctx, target.workspace, executionID, exit.exitCode)
		}
	}()
	defer s.keepExecutionAlive(ctx, target.workspace, executionID)()
	stream.start()
	// The gateway accepted: the command now runs as long as it needs, bounded
	// by the gateway session and the sandbox, as on Render. allowLongResume's
	// write deadline only had to outlast a resume; left in place it cut every
	// exec at 210 s, printing or not (w8/m151). The log tail lifts it the same
	// way.
	_ = http.NewResponseController(w).SetWriteDeadline(time.Time{})
	// Either end failing — client disconnect, or upstream ending on context
	// cancel/timeout — closes the stream with nothing left to report, so the
	// copy's error is deliberately discarded.
	_, _ = io.Copy(flushingWriter{w: w, flush: flush}, io.TeeReader(resp.Body, sniffWriter{&exit}))
	if exit.exitCode == nil && errors.Is(context.Cause(ctx), serve.ErrShutdown) {
		stream.event(serverShutdownEvent)
	}
	return nil
}

// execStream is StreamExec's response before the gateway's bytes flow.
type execStream struct {
	w        http.ResponseWriter
	flush    func()
	started  bool
	lastSent time.Time
}

func (e *execStream) start() {
	if e.started {
		return
	}
	e.started = true
	e.w.Header().Set("Content-Type", "text/event-stream")
	e.w.Header().Set("Cache-Control", "no-cache")
	e.w.WriteHeader(http.StatusOK)
	e.sent()
}

func (e *execStream) sent() {
	if e.flush != nil {
		e.flush()
	}
	e.lastSent = time.Now()
}

// beat runs on each poll of a resume wait.
func (e *execStream) beat() {
	if !e.started {
		e.start()
		return
	}
	if time.Since(e.lastSent) >= sandboxexec.KeepAliveInterval {
		_, _ = io.WriteString(e.w, ": keep-alive\n\n")
		e.sent()
	}
}

// fail reports err as the gateway's `error` event.
func (e *execStream) fail(err error) {
	e.event(sandboxexec.NewErrorEvent(core.ErrorReply(err)))
}

// event writes ev as an `error` event.
func (e *execStream) event(ev sandboxexec.ErrorEvent) {
	data, _ := json.Marshal(ev)
	_, _ = fmt.Fprintf(e.w, "event: error\ndata: %s\n\n", data)
	e.sent()
}

// sniffWriter feeds an exitSniffer from an io.TeeReader.
type sniffWriter struct{ x *exitSniffer }

func (w sniffWriter) Write(p []byte) (int, error) {
	w.x.observe(p)
	return len(p), nil
}

// flushingWriter flushes the transport after every chunk, so an SSE consumer
// sees each event as it arrives rather than at the transport's buffering
// boundary.
type flushingWriter struct {
	w     io.Writer
	flush func()
}

func (f flushingWriter) Write(p []byte) (int, error) {
	n, err := f.w.Write(p)
	if err == nil && f.flush != nil {
		f.flush()
	}
	return n, err
}

// ExecResult is the buffered outcome of a sandbox exec (MCP surface): the full
// stdout/stderr and the exit code. Agents drive exec over MCP without the CLI's
// SSE handshake (ADR014 D3), so they get the collected output, not a stream.
type ExecResult struct {
	Stdout   string `json:"stdout"`
	Stderr   string `json:"stderr"`
	ExitCode int    `json:"exitCode"`
	// Truncated is set when the command's combined output exceeded
	// maxExecOutputBytes and the buffered result was cut off at the cap.
	Truncated bool `json:"truncated,omitempty"`
}

// maxExecOutputBytes caps the combined stdout+stderr a single buffered exec
// accumulates in the shared API process (w1/m65 F8). Each SSE line is already
// bounded (bufferExec's scanner cap), but the number of lines is not, so an
// authorized tenant command could otherwise grow an unbounded in-memory string
// and exhaust the API pod. At the cap bufferExec stops reading and lets the
// caller close the upstream stream; ExecResult.Truncated flags the cutoff. 2
// MiB mirrors bex-api's BEX_MAX_BODY_BYTES default. Prefer StreamExec for large
// output — the streaming path never buffers.
const maxExecOutputBytes = 2 << 20

// ExecBuffered runs one command and collects its output — the same authorize +
// ticket + gateway path as StreamExec, but it consumes the SSE and returns the
// assembled result rather than streaming. Used by MCP `sandbox_exec`.
func (s *Service) ExecBuffered(ctx context.Context, req ExecRequest) (ExecResult, error) {
	ctx, unhold := s.holdStream(ctx)
	defer unhold()
	resp, release, target, err := s.dialGateway(ctx, req)
	if err != nil {
		return ExecResult{}, err
	}
	defer release()
	defer func() { _ = resp.Body.Close() }()
	executionID := s.openExecution(ctx, req, target, ExecutionOperationSync)
	stopHeartbeat := s.keepExecutionAlive(ctx, target.workspace, executionID)
	res, err := bufferExec(resp)
	stopHeartbeat()
	var exitCode *int
	if err == nil && !res.Truncated {
		exitCode = &res.ExitCode
	}
	// Past its output limit the command runs on, as after a disconnect.
	if exitCode != nil || !target.registered {
		s.stopExecution(ctx, target.workspace, executionID, exitCode)
	}
	return res, err
}

// bufferExec drains one gateway SSE exec response into a collected result,
// cut off at maxExecOutputBytes. It is shared by the public MCP verb and
// bex-api's own small reads, such as the session status. Callers must still
// reject Truncated when completeness is part of their contract.
func bufferExec(resp *http.Response) (ExecResult, error) {
	// Builders, not string +=: the budget admits up to 2 MiB across
	// many small SSE chunks, and appending to a string reallocates and copies
	// everything accumulated so far on each one.
	var stdout, stderr strings.Builder
	out, err := streamExecWithLimit(resp, maxExecOutputBytes, func(stream, data string) {
		if stream == "stderr" {
			stderr.WriteString(data)
		} else {
			stdout.WriteString(data)
		}
	})
	out.Stdout, out.Stderr = stdout.String(), stderr.String()
	return out, err
}

// streamExecWithLimit reads the gateway's exec SSE stream and hands each
// output event's data to output as it arrives, holding none of it: the
// trusted agent-transcript harvest streams the driver's 16 MiB log through
// it line by line instead of buffering the whole log (w4/677). The returned
// result carries only ExitCode and Truncated.
func streamExecWithLimit(resp *http.Response, maxOutputBytes int, output func(stream, data string)) (ExecResult, error) {
	var out ExecResult
	exitSeen := false
	total := 0 // combined stdout+stderr bytes passed on so far
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
	event := ""
	for sc.Scan() {
		line := sc.Bytes()
		switch {
		case bytes.HasPrefix(line, sseEventPrefix):
			event = string(line[len(sseEventPrefix):])
		case bytes.HasPrefix(line, sseDataPrefix):
			payload := line[len(sseDataPrefix):]
			switch event {
			case "output":
				var ev struct {
					Stream string `json:"stream"`
					Data   string `json:"data"`
				}
				if json.Unmarshal(payload, &ev) == nil {
					// Enforce a cumulative output budget: pass on only what fits, then
					// stop reading so the caller closes the upstream stream (F8). An
					// unbounded number of in-budget lines can no longer exhaust the pod.
					// remaining is always > 0 here: the loop returns the moment total
					// reaches the cap, so it never re-enters at or past it.
					data := ev.Data
					if remaining := maxOutputBytes - total; len(data) > remaining {
						data = data[:remaining]
						out.Truncated = true
					}
					total += len(data)
					output(ev.Stream, data)
					if out.Truncated {
						return out, nil
					}
				}
			case "exit":
				if code := decodeExitCode(payload); code != nil {
					out.ExitCode, exitSeen = *code, true
				}
			case "error":
				// Same transition: the pinned CLI's {status, message} beside the
				// internal {error, code}. `code` (or a 404 status) names the
				// terminated target either way.
				var ev sandboxexec.ErrorEvent
				if json.Unmarshal(payload, &ev) == nil {
					if err := execEventError(ev); err != nil {
						return out, err
					}
				}
			}
		}
	}
	// A caller whose context ended (disconnect, shutdown) did not meet a
	// broken upstream: the stream's ending answers the context's error, as
	// the log tail checks before emitting its refusal frame. A response
	// with no request (a test fake) has no context to consult.
	requestCtxErr := func() error {
		if resp.Request == nil {
			return nil
		}
		return resp.Request.Context().Err()
	}
	if err := sc.Err(); err != nil {
		if ctxErr := requestCtxErr(); ctxErr != nil {
			return out, ctxErr
		}
		return out, core.HideCause(unreachable("the exec stream broke"), err)
	}
	if !exitSeen {
		if ctxErr := requestCtxErr(); ctxErr != nil {
			return out, ctxErr
		}
		return out, unreachable("the exec stream ended without an exit status")
	}
	return out, nil
}

// execEventError maps the gateway's `error` event onto bex-api's error
// classes: a terminated target is gone (NotFound, with how its container
// ended when the gateway saw it), revoked access is forbidden, a command
// the session cap stopped timed out, and anything else — a target that is
// not ready, an exec that could not start — is out of reach for now, never
// "sandbox runtime not configured". nil for an event without a message.
func execEventError(ev sandboxexec.ErrorEvent) error {
	msg := ev.Message
	if msg == "" {
		msg = ev.Error
	}
	switch {
	case msg == "":
		return nil
	case ev.Code == sandboxexec.ErrorCodeTargetTerminated || ev.Status == http.StatusNotFound:
		return &TerminatedError{Termination: Termination{Reason: ev.TerminatedReason, ExitCode: ev.TerminatedExitCode}}
	case ev.Code == sandboxexec.ErrorCodeTargetUnavailable:
		return unreachable("its pod is not ready; its node may be NotReady or unreachable")
	case ev.Code == sandboxexec.ErrorCodeExecTimedOut:
		return execTimedOut(msg)
	case ev.Status == http.StatusForbidden:
		return fmt.Errorf("%w: %s", core.ErrForbidden, msg)
	}
	return unreachable(msg)
}
