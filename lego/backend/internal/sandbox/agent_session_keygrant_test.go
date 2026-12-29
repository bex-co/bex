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
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/agentsession"
	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/sandboxexec"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// w31/168: the generic sandbox exec and file-transfer verbs must not become
// the weaker side door into an agent session's credential-capable sandbox. A
// scoped key with only sandbox_execution (or only sandbox_files) reaches the
// session object's can_view_sensitive through its creator ceiling, so the
// session-bound targets additionally require agents.manage — the grant the
// dedicated session surfaces need.

type staticAPIKeyGrants map[string]core.KeyGrant

func (m staticAPIKeyGrants) APIKeyGrant(_ context.Context, clientID string) (core.KeyGrant, error) {
	g, ok := m[clientID]
	if !ok {
		return core.KeyGrant{}, errors.New("unknown key")
	}
	return g, nil
}

func execOnlyGrants() staticAPIKeyGrants {
	return staticAPIKeyGrants{"key-1": {Grants: []core.KeyGrantEntry{
		{Permission: "sandbox_execution", Level: core.KeyLevelExecute},
	}}}
}

func execAndAgentsGrants() staticAPIKeyGrants {
	return staticAPIKeyGrants{"key-1": {Grants: []core.KeyGrantEntry{
		{Permission: "sandbox_execution", Level: core.KeyLevelExecute},
		{Permission: "agents", Level: core.KeyLevelReadWrite},
	}}}
}

func filesAndAgentsGrants() staticAPIKeyGrants {
	return staticAPIKeyGrants{"key-1": {Grants: []core.KeyGrantEntry{
		{Permission: "sandbox_files", Level: core.KeyLevelExecute},
		{Permission: "agents", Level: core.KeyLevelReadWrite},
	}}}
}

func keyCtx(subject string) context.Context {
	return core.WithIdentity(context.Background(), core.Identity{Subject: subject, ClientID: subject, Method: core.MethodOAuth2})
}

func deniedForAgentsManage(t *testing.T, err error) {
	t.Helper()
	var coded *core.CodedError
	if !errors.As(err, &coded) || coded.Code != core.KeyPermissionDeniedCode {
		t.Fatalf("err = %v, want api_key_permission_denied", err)
	}
	required, _ := coded.Params["required"].([]string)
	if !slices.Contains(required, string(core.KeyAgentsManage)) {
		t.Fatalf("denial required = %v, want agents.manage", coded.Params["required"])
	}
}

// An exec into a session-bound sandbox under a Sandbox-execution-only key is
// refused before anything is signed, and never reaches the gateway.
func TestExecAgentSessionSandboxRefusesKeyWithoutAgentsManage(t *testing.T) {
	var reached atomic.Bool
	gw := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		reached.Store(true)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(gw.Close)
	svc := &Service{
		Base:   &core.Base{Namespace: "default", Workspace: fakeWorkspace{"key-1": "tea-a"}, Authz: adminChecker{}, KeyGrants: execOnlyGrants()},
		Client: agentSessionSandboxClient(t, "key-1"),
		Exec:   &ExecConfig{Secret: []byte("s"), GatewayURL: gw.URL, Client: gw.Client()},
	}
	rr := httptest.NewRecorder()
	err := svc.StreamExec(keyCtx("key-1"), ExecRequest{OwnerID: "tea-a", SandboxID: "os-agent", Command: "cat .env"}, rr, rr.Flush)
	deniedForAgentsManage(t, err)
	if reached.Load() {
		t.Fatal("refused exec reached the gateway")
	}
}

// The same key with agents read_write execs, and the ticket still names
// Sandbox execution — what the gateway holds the stream to.
func TestExecAgentSessionSandboxAllowsKeyWithAgentsManage(t *testing.T) {
	secret := []byte("exec-secret")
	gw := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		claims, err := sandboxexec.Verify(secret, r.Header.Get(sandboxexec.TicketHeader), time.Now())
		if err != nil {
			http.Error(w, "invalid ticket", http.StatusUnauthorized)
			return
		}
		if claims.AgentSessionID != "ags-one" || claims.KeyAction != string(core.KeySandboxesExec) {
			http.Error(w, "unexpected ticket", http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("event: exit\ndata: {\"exit_code\":0}\n\n"))
	}))
	t.Cleanup(gw.Close)
	svc := &Service{
		Base:   &core.Base{Namespace: "default", Workspace: fakeWorkspace{"key-1": "tea-a"}, Authz: adminChecker{}, KeyGrants: execAndAgentsGrants()},
		Client: agentSessionSandboxClient(t, "key-1"),
		Exec:   &ExecConfig{Secret: secret, GatewayURL: gw.URL, Client: gw.Client()},
	}
	if _, err := svc.ExecBuffered(keyCtx("key-1"), ExecRequest{OwnerID: "tea-a", SandboxID: "os-agent", Command: "id"}); err != nil {
		t.Fatalf("exec with agents.manage: %v", err)
	}
}

// A file transfer minted for a session-bound sandbox under a key without
// agents.manage is refused before anything is signed.
func TestFileAgentSessionSandboxRefusesKeyWithoutAgentsManage(t *testing.T) {
	f := newFileConnectFixture(t, "key-1", adminChecker{}, nil)
	f.svc.Base.Workspace.(fakeWorkspace)["key-1"] = "tea-a"
	f.svc.Base.KeyGrants = staticAPIKeyGrants{"key-1": {Grants: []core.KeyGrantEntry{
		{Permission: "sandbox_files", Level: core.KeyLevelExecute},
	}}}
	f.svc.Client = agentSessionSandboxClient(t, "key-1")
	for _, operation := range []string{"upload", "download"} {
		_, err := f.svc.ConnectFile(keyCtx("key-1"), FileConnectRequest{OwnerID: "tea-a", SandboxID: "os-agent", Operation: operation, Path: "/workspace/out.txt"}, f.api.URL)
		deniedForAgentsManage(t, err)
	}
	if f.calls.Load() != 0 {
		t.Fatal("refused file transfer reached the gateway")
	}
}

// The same key with agents read_write mints the transfer.
func TestFileAgentSessionSandboxAllowsKeyWithAgentsManage(t *testing.T) {
	f := newFileConnectFixture(t, "key-1", adminChecker{}, nil)
	f.svc.Base.Workspace.(fakeWorkspace)["key-1"] = "tea-a"
	f.svc.Base.KeyGrants = filesAndAgentsGrants()
	f.svc.Client = agentSessionSandboxClient(t, "key-1")
	if _, err := f.svc.ConnectFile(keyCtx("key-1"), FileConnectRequest{OwnerID: "tea-a", SandboxID: "os-agent", Operation: "download", Path: "/workspace/out.txt"}, f.api.URL); err != nil {
		t.Fatalf("file transfer with agents.manage: %v", err)
	}
}

// boundSession answers every id with one session.
type boundSession struct{ store.AgentSession }

func (s boundSession) GetAgentSession(context.Context, string) (store.AgentSession, error) {
	return s.AgentSession, nil
}

// A session that reviews a fork's pull request has read a stranger's code and
// can post in public (ADR047 D11), so nobody runs a command, opens a shell,
// moves a file or takes a snapshot in its sandbox, a workspace admin included.
// The same verbs work on every other session's.
func TestForkReviewSandboxOpensForNobody(t *testing.T) {
	alice := core.WithIdentity(context.Background(), core.Identity{Subject: "alice", Method: core.MethodSession})
	for name, tc := range map[string]struct {
		session store.AgentSession
		refused bool
	}{
		"a fork's review":                  {store.AgentSession{ReviewPR: 8, ReviewForkSHA: "89abcdef0123456789abcdef0123456789abcdef"}, true},
		"a review of the repository's own": {store.AgentSession{ReviewPR: 8}, false},
		"a session that reviews nothing":   {store.AgentSession{}, false},
	} {
		t.Run(name, func(t *testing.T) {
			var captured atomic.Bool
			f := newFileConnectFixture(t, "alice", adminChecker{}, nil)
			f.svc.Base.Workspace.(fakeWorkspace)["alice"] = "tea-a"
			f.svc.Client = runningAgentSessionSandboxClient(t, "alice", &captured)
			f.svc.Snapshots, f.svc.Images, f.svc.Groups = &Snapshots{Store: &stubSnapshotStore{}}, &Images{}, &fakeGroupStore{}
			f.svc.AgentSessions = boundSession{tc.session}
			for verb, call := range map[string]func() error{
				"exec, run and shell": func() error {
					_, _, err := f.svc.authorizeExecTarget(alice, "tea-a", "os-agent", nil)
					return err
				},
				"ssh": func() error {
					_, err := f.svc.ResolveSSH(alice, "tea-a", "os-agent", false)
					return err
				},
				"upload": func() error {
					_, err := f.svc.ConnectFile(alice, FileConnectRequest{OwnerID: "tea-a", SandboxID: "os-agent", Operation: "upload", Path: "/workspace/x"}, f.api.URL)
					return err
				},
				"snapshot": func() error {
					_, err := f.svc.CreateSnapshot(alice, "os-agent", CreateSnapshotRequest{Kind: store.SandboxSnapshotFilesystem})
					return err
				},
			} {
				if err := call(); hasCode(err, core.CodeAgentSessionNotAttachable) != tc.refused {
					t.Errorf("%s = %v, want refused: %v", verb, err, tc.refused)
				}
			}
		})
	}
}

// Snapshot capture of a session-bound sandbox copies its whole root
// filesystem into a cloneable image: a create from that snapshot starts a
// fresh pod with the session's files and none of its binding
// (inheritFromSnapshot carries plan and policy only), so capture is the same
// side door as exec and file transfer. A snapshots-only key is refused before
// anything is recorded or captured.

func snapshotsOnlyGrants() staticAPIKeyGrants {
	return staticAPIKeyGrants{"key-1": {Grants: []core.KeyGrantEntry{
		{Permission: "sandboxes", Level: core.KeyLevelReadWrite},
	}}}
}

func snapshotsAndAgentsGrants() staticAPIKeyGrants {
	return staticAPIKeyGrants{"key-1": {Grants: []core.KeyGrantEntry{
		{Permission: "sandboxes", Level: core.KeyLevelReadWrite},
		{Permission: "agents", Level: core.KeyLevelReadWrite},
	}}}
}

// errSnapshotStoreReached marks a test reaching the snapshot store write: the
// session gate passed and the verb is past every check this run added.
var errSnapshotStoreReached = errors.New("snapshot store reached")

// stubSnapshotStore refuses the store write the capture needs; every other
// method is unreached filler.
type stubSnapshotStore struct{ created atomic.Int32 }

func (s *stubSnapshotStore) CreateSandboxSnapshot(context.Context, store.NewSandboxSnapshot, store.SandboxSnapshotLimits, time.Time) (store.SandboxSnapshot, error) {
	s.created.Add(1)
	return store.SandboxSnapshot{}, errSnapshotStoreReached
}

func (s *stubSnapshotStore) SandboxSnapshot(context.Context, string, string, string, time.Time) (store.SandboxSnapshot, error) {
	return store.SandboxSnapshot{}, errSnapshotStoreReached
}

func (s *stubSnapshotStore) SandboxSnapshotWorkspace(context.Context, string) (string, error) {
	return "", errSnapshotStoreReached
}

func (s *stubSnapshotStore) SandboxSnapshots(context.Context, string, string, string, []string, time.Time) ([]store.SandboxSnapshot, error) {
	return nil, errSnapshotStoreReached
}

func (s *stubSnapshotStore) NewestAvailableSandboxSnapshot(context.Context, string, string, string, time.Time) (store.SandboxSnapshot, error) {
	return store.SandboxSnapshot{}, errSnapshotStoreReached
}

func (s *stubSnapshotStore) SandboxSnapshotSourceBuild(context.Context, string, string) (string, error) {
	return "", errSnapshotStoreReached
}

func (s *stubSnapshotStore) SandboxBuildSnapshots(context.Context, string, string, time.Time) ([]store.SandboxBuildSnapshot, error) {
	return nil, errSnapshotStoreReached
}

func (s *stubSnapshotStore) SetSandboxSnapshotRuntimeID(context.Context, string, string) (bool, error) {
	return false, errSnapshotStoreReached
}

func (s *stubSnapshotStore) TakeSandboxSnapshotCaptureAttempt(context.Context, string, int) (int, error) {
	return 0, errSnapshotStoreReached
}

func (s *stubSnapshotStore) ClaimCreatingSandboxSnapshots(context.Context, time.Time, time.Duration, int) ([]store.SandboxSnapshot, error) {
	return nil, errSnapshotStoreReached
}

func (s *stubSnapshotStore) ReleaseSandboxSnapshotClaim(context.Context, string) error {
	return errSnapshotStoreReached
}

func (s *stubSnapshotStore) MarkSandboxSnapshotAvailable(context.Context, string, string, int64, time.Time) (bool, error) {
	return false, errSnapshotStoreReached
}

func (s *stubSnapshotStore) FailSandboxSnapshot(context.Context, string, string) (bool, error) {
	return false, errSnapshotStoreReached
}

func (s *stubSnapshotStore) ClearSandboxSnapshotRuntimeID(context.Context, string) error {
	return errSnapshotStoreReached
}

func (s *stubSnapshotStore) UseSandboxSnapshot(context.Context, string, time.Time) error {
	return errSnapshotStoreReached
}

func (s *stubSnapshotStore) DeleteSandboxSnapshot(context.Context, string, string, string, time.Time) (store.SandboxSnapshot, store.SandboxSnapshotDeletion, error) {
	return store.SandboxSnapshot{}, 0, errSnapshotStoreReached
}

func (s *stubSnapshotStore) EndGroupSandboxSnapshots(context.Context, string, string, string, time.Time) ([]store.SandboxSnapshot, error) {
	return nil, errSnapshotStoreReached
}

func (s *stubSnapshotStore) ReapableSandboxSnapshots(context.Context, time.Time, int) ([]store.SandboxSnapshot, error) {
	return nil, errSnapshotStoreReached
}

func (s *stubSnapshotStore) MarkSandboxSnapshotReaped(context.Context, string, time.Time) error {
	return errSnapshotStoreReached
}

func (s *stubSnapshotStore) StaleCreatingSandboxSnapshots(context.Context, time.Time, string) ([]store.SandboxSnapshot, error) {
	return nil, errSnapshotStoreReached
}

func (s *stubSnapshotStore) StartSandboxStorage(context.Context, string, string, string, string, time.Time) error {
	return errSnapshotStoreReached
}

func (s *stubSnapshotStore) SetSandboxStorageBytes(context.Context, string, string, time.Time, int64) error {
	return errSnapshotStoreReached
}

func (s *stubSnapshotStore) EndSandboxStorage(context.Context, string, string, time.Time) error {
	return errSnapshotStoreReached
}

// runningAgentSessionSandboxClient serves the session-bound sandbox as
// running (snapshotable) and trips captured on the capture POST the fix must
// never let through.
func runningAgentSessionSandboxClient(t *testing.T, owner string, captured *atomic.Bool) *Client {
	t.Helper()
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			captured.Store(true)
			http.Error(w, "capture must never start", http.StatusInternalServerError)
			return
		}
		if r.Method != http.MethodGet || r.URL.Path != "/sandboxes/os-agent" {
			http.NotFound(w, r)
			return
		}
		raw := osSandbox{
			ID: "os-agent",
			Metadata: map[string]string{
				metadataOwner:             owner,
				metadataWorkspace:         "tea-a",
				metadataRegime:            metadataSandboxRegime,
				metadataNetworkPolicy:     string(NetworkPolicyDenyAll),
				agentsession.LabelSession: "ags-one",
			},
		}
		raw.Status.State = string(StatusRunning)
		_ = json.NewEncoder(w).Encode(raw)
	}))
	t.Cleanup(upstream.Close)
	return NewClient(upstream.URL)
}

func snapshotTestService(grants staticAPIKeyGrants, client *Client, snapshotsSt SnapshotStore) *Service {
	return &Service{
		Base:      &core.Base{Namespace: "default", Workspace: fakeWorkspace{"key-1": "tea-a"}, Authz: adminChecker{}, KeyGrants: grants},
		Client:    client,
		Snapshots: &Snapshots{Store: snapshotsSt},
		Images:    &Images{},
		Groups:    &fakeGroupStore{},
		// A create that names no template takes the default, as in production.
		Templates:       map[string]Template{"base": {Image: "alpine:3"}},
		DefaultTemplate: "base",
	}
}

// A snapshots-only key capturing a session-bound sandbox is refused for
// agents.manage before anything is recorded or captured.
func TestSnapshotAgentSessionSandboxRefusesKeyWithoutAgentsManage(t *testing.T) {
	var captured atomic.Bool
	snapshotsSt := &stubSnapshotStore{}
	svc := snapshotTestService(snapshotsOnlyGrants(), runningAgentSessionSandboxClient(t, "key-1", &captured), snapshotsSt)
	_, err := svc.CreateSnapshot(keyCtx("key-1"), "os-agent", CreateSnapshotRequest{Kind: store.SandboxSnapshotFilesystem})
	deniedForAgentsManage(t, err)
	if snapshotsSt.created.Load() != 0 {
		t.Fatal("refused snapshot reached the snapshot store")
	}
	if captured.Load() {
		t.Fatal("refused snapshot reached the substrate capture")
	}
}

// availableSnapshotStore serves one snapshot row by id, by name when available,
// or in the group list (for noAvailableSnapshot); every other method stays the
// stub's refusal.
type availableSnapshotStore struct {
	*stubSnapshotStore
	snap store.SandboxSnapshot
}

func (s *availableSnapshotStore) SandboxSnapshot(context.Context, string, string, string, time.Time) (store.SandboxSnapshot, error) {
	return s.snap, nil
}

func (s *availableSnapshotStore) NewestAvailableSandboxSnapshot(context.Context, string, string, string, time.Time) (store.SandboxSnapshot, error) {
	if s.snap.Status != store.SandboxSnapshotAvailable {
		return store.SandboxSnapshot{}, store.ErrNotFound
	}
	return s.snap, nil
}

func (s *availableSnapshotStore) SandboxSnapshots(context.Context, string, string, string, []string, time.Time) ([]store.SandboxSnapshot, error) {
	return []store.SandboxSnapshot{s.snap}, nil
}

func sessionSnapshot() store.SandboxSnapshot {
	digest := "sha256:abc"
	name := "session-snap"
	return store.SandboxSnapshot{
		ID: ids.New(ids.SandboxSnapshot), WorkspaceID: "tea-a", SandboxGroupID: "grp-1",
		SourceSandboxID: "sbx-agent", Name: &name, Status: store.SandboxSnapshotAvailable,
		ImageDigest: &digest, SourceAgentSessionID: "ags-one",
	}
}

// Restoring a snapshot captured from a session-bound sandbox starts a pod
// carrying the session's files and none of its binding, so the restore is
// the same side door as the capture: a snapshots-only key is refused for
// agents.manage before the substrate (or snapshot status) is touched, and a
// caller refused fresh session can_view_sensitive is refused even though the
// workspace relation passes. Holds for both snapshotId and snapshotName, and
// for creating snapshots before 409 snapshot_not_available.
func TestRestoreAgentSessionSnapshotRefusesWithoutSessionAccess(t *testing.T) {
	creating := sessionSnapshot()
	creating.Status = store.SandboxSnapshotCreating
	creating.ImageDigest = nil

	for _, tc := range []struct {
		name string
		snap store.SandboxSnapshot
		req  CreateRequest
	}{
		{name: "available by id", snap: sessionSnapshot()},
		{name: "available by name", snap: sessionSnapshot(), req: CreateRequest{SnapshotName: "session-snap"}},
		{name: "creating by id", snap: creating},
		{name: "creating by name", snap: creating, req: CreateRequest{SnapshotName: "session-snap"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := tc.req
			if req.SnapshotID == "" && req.SnapshotName == "" {
				req.SnapshotID = tc.snap.ID
			}
			var posted atomic.Bool
			svc := snapshotTestService(snapshotsOnlyGrants(), runningAgentSessionSandboxClient(t, "key-1", &posted),
				&availableSnapshotStore{stubSnapshotStore: &stubSnapshotStore{}, snap: tc.snap})
			// The snapshot sits in the workspace's default group, so that
			// group exists for the unnamed lookup to resolve into.
			svc.Groups = &fakeGroupStore{defaultGroup: store.SandboxGroup{ID: ids.New(ids.SandboxGroup), WorkspaceID: "tea-a", Name: "Default", IsDefault: true}}
			_, err := svc.Create(keyCtx("key-1"), req)
			deniedForAgentsManage(t, err)
			if posted.Load() {
				t.Fatal("refused restore reached the substrate")
			}

			human := &Service{
				Base:      &core.Base{Namespace: "default", Workspace: fakeWorkspace{"alice": "tea-a"}, Authz: sessionOnlySensitiveDenyChecker{}},
				Client:    runningAgentSessionSandboxClient(t, "alice", &posted),
				Snapshots: &Snapshots{Store: &availableSnapshotStore{stubSnapshotStore: &stubSnapshotStore{}, snap: tc.snap}},
				Images:    &Images{},
				Groups:    &fakeGroupStore{defaultGroup: store.SandboxGroup{ID: ids.New(ids.SandboxGroup), WorkspaceID: "tea-a", Name: "Default", IsDefault: true}},

				Templates:       map[string]Template{"base": {Image: "alpine:3"}},
				DefaultTemplate: "base",
			}
			humanCtx := core.WithIdentity(context.Background(), core.Identity{Subject: "alice", Method: core.MethodSession})
			_, err = human.Create(humanCtx, req)
			if !errors.Is(err, core.ErrForbidden) {
				t.Fatalf("restore without fresh session can_view_sensitive = %v, want ErrForbidden", err)
			}
			if posted.Load() {
				t.Fatal("refused restore reached the substrate")
			}
		})
	}
}

// The same key with agents read_write passes the restore's session gate:
// past it, the create fails only on this fixture's unconfigured registry.
func TestRestoreAgentSessionSnapshotAllowsKeyWithAgentsManage(t *testing.T) {
	snap := sessionSnapshot()
	for _, req := range []CreateRequest{{SnapshotID: snap.ID}, {SnapshotName: "session-snap"}} {
		var posted atomic.Bool
		svc := snapshotTestService(snapshotsAndAgentsGrants(), runningAgentSessionSandboxClient(t, "key-1", &posted),
			&availableSnapshotStore{stubSnapshotStore: &stubSnapshotStore{}, snap: snap})
		_, err := svc.Create(keyCtx("key-1"), req)
		var coded *core.CodedError
		if errors.As(err, &coded) && coded.Code == core.KeyPermissionDeniedCode {
			t.Fatalf("restore %+v with agents.manage = %v, want past the session gate", req, err)
		}
		if errors.Is(err, core.ErrForbidden) {
			t.Fatalf("restore %+v with agents.manage = %v, want past the session gate", req, err)
		}
	}
}

// The same key with agents read_write passes the session gate: the verb
// reaches the store write (the stub's refusal, not a grant denial).
func TestSnapshotAgentSessionSandboxAllowsKeyWithAgentsManage(t *testing.T) {
	var captured atomic.Bool
	snapshotsSt := &stubSnapshotStore{}
	svc := snapshotTestService(snapshotsAndAgentsGrants(), runningAgentSessionSandboxClient(t, "key-1", &captured), snapshotsSt)
	_, err := svc.CreateSnapshot(keyCtx("key-1"), "os-agent", CreateSnapshotRequest{Kind: store.SandboxSnapshotFilesystem})
	if !errors.Is(err, errSnapshotStoreReached) {
		t.Fatalf("snapshot with agents.manage = %v, want the store write past the session gate", err)
	}
	if captured.Load() {
		t.Fatal("allowed snapshot captured before its store write")
	}
}
