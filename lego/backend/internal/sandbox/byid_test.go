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
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/sandboxfiles"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway/gatewaytest"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// byIDKeys is a tenant-key provider with the lookup-only seam. It records
// every mint so the test can prove routing never mints a key.
type byIDKeys struct {
	mu     sync.Mutex
	keys   map[string]string // workspace -> existing key
	minted []string
}

func (k *byIDKeys) WorkspaceKey(_ context.Context, ws string) (string, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.minted = append(k.minted, ws)
	if key, ok := k.keys[ws]; ok {
		return key, nil
	}
	return "key-" + ws, nil
}

func (k *byIDKeys) SandboxKeyLookup(_ context.Context, ws string) (string, bool, error) {
	key, ok := k.keys[ws]
	return key, ok, nil
}

// byIDFixture serves one OpenSandbox namespace per tenant key: key-tea-a holds
// os-a (tea-a), key-tea-b holds os-b (sbx-b) (tea-b), key-tea-x holds os-x
// (tea-x). Every sandbox is owned by id-a.
func byIDFixture(t *testing.T) (*Service, *byIDKeys, *[]string) {
	t.Helper()
	namespaces := map[string][]osSandbox{}
	for _, ws := range []string{"tea-a", "tea-b", "tea-x"} {
		suffix := ws[len(ws)-1:]
		row := osSandbox{
			ID: "os-" + suffix,
			Metadata: map[string]string{
				metadataOwner: "id-a", metadataWorkspace: ws, metadataRegime: metadataSandboxRegime,
				metadataNetworkPolicy: string(NetworkPolicyDenyAll), metadataPublicID: "sbx-" + suffix,
			},
		}
		row.Status.State = "Running"
		namespaces["key-"+ws] = []osSandbox{row}
	}
	var mu sync.Mutex
	var deletes []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rows := namespaces[r.Header.Get(tenantKeyHeader)]
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/sandboxes":
			_ = json.NewEncoder(w).Encode(rows)
			return
		case r.Method == http.MethodGet || r.Method == http.MethodDelete:
			for _, row := range rows {
				if r.URL.Path != "/sandboxes/"+row.ID {
					continue
				}
				if r.Method == http.MethodDelete {
					mu.Lock()
					deletes = append(deletes, row.ID)
					mu.Unlock()
					w.WriteHeader(http.StatusNoContent)
					return
				}
				_ = json.NewEncoder(w).Encode(row)
				return
			}
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(srv.Close)
	// tea-c has never created a sandbox, so it has no tenant key: the probe
	// passes it on the way to tea-b, and must not mint one there.
	members := coretest.Members{"id-a": {"tea-a", "tea-c", "tea-b"}, "id-x": {"tea-x"}}
	keys := &byIDKeys{keys: map[string]string{"tea-a": "key-tea-a", "tea-b": "key-tea-b", "tea-x": "key-tea-x"}}
	svc := &Service{
		Base: &core.Base{
			Namespace: "default",
			Workspace: members,
			Authz:     adminChecker{},
			MemberWorkspaceIDs: func(_ context.Context, id core.Identity) ([]string, error) {
				return members[id.Subject], nil
			},
		},
		Client: NewClient(srv.URL),
		Keys:   keys,
		Exec: &ExecConfig{
			Secret: []byte("byid-secret"), GatewayURL: "http://gateway.invalid/sandbox-exec",
			FileGatewayURL: "http://gateway.invalid/sandbox-files",
			Nonces:         &sshgateway.NonceGuard{Store: &gatewaytest.FakeStore{}},
		},
	}
	return svc, keys, &deletes
}

// TestByIDVerbsReachNonDefaultWorkspaceSandbox (w4/m172): a member of
// [tea-a (default), tea-b] reaches a tea-b sandbox by id with no ownerId on
// every by-id verb, and the routing read never mints a tenant key.
func TestByIDVerbsReachNonDefaultWorkspaceSandbox(t *testing.T) {
	svc, keys, deletes := byIDFixture(t)
	ctx := identityCtx("id-a")

	for _, id := range []string{"os-b", "sbx-b"} {
		got, err := svc.Get(ctx, id)
		if err != nil || got.Workspace != "tea-b" || got.ID != "sbx-b" {
			t.Fatalf("Get(%s) = %+v, %v; want the tea-b sandbox", id, got, err)
		}
	}
	run, err := svc.ConnectRun(ctx, ConnectRequest{SandboxID: "sbx-b", Command: "true", Operation: ConnectOperationStream}, "https://api.example")
	if err != nil || run.Token == "" {
		t.Fatalf("ConnectRun = %+v, %v; want a token minted for the tea-b sandbox", run, err)
	}
	file, err := svc.ConnectFile(ctx, FileConnectRequest{SandboxID: "sbx-b", Operation: sandboxfiles.OperationDownload, Path: "/tmp/out.txt"}, "https://api.example")
	if err != nil || file.Token == "" {
		t.Fatalf("ConnectFile = %+v, %v; want a token minted for the tea-b sandbox", file, err)
	}
	var claims fileConnectClaims
	if err := fileConnectCodec.Open(svc.Exec.Secret, file.Token, &claims); err != nil || claims.Workspace != "tea-b" {
		t.Fatalf("file token claims = %+v, %v; want workspace tea-b", claims, err)
	}
	if err := svc.Terminate(ctx, "sbx-b"); err != nil {
		t.Fatalf("Terminate: %v", err)
	}
	if !slices.Equal(*deletes, []string{"os-b"}) {
		t.Fatalf("deletes = %v, want [os-b]", *deletes)
	}
	// The verb's own scoped path resolves the EXISTING tea-b key; routing never
	// minted one for tea-c, the member workspace it probed that has none.
	if slices.Contains(keys.minted, "tea-c") {
		t.Fatalf("minted a key for tea-c while routing: %v", keys.minted)
	}
}

// TestByIDVerbsForeignAndMissingIDsAreIdenticalNotFound: a sandbox in a
// workspace the caller does not belong to answers exactly the not-found a
// nonexistent id does, on reads, lifecycle, and token mints alike.
func TestByIDVerbsForeignAndMissingIDsAreIdenticalNotFound(t *testing.T) {
	svc, _, deletes := byIDFixture(t)
	ctx := identityCtx("id-a")

	type verb func(id string) error
	verbs := map[string]verb{
		"Get":       func(id string) error { _, err := svc.Get(ctx, id); return err },
		"Suspend":   func(id string) error { return svc.Suspend(ctx, id) },
		"Terminate": func(id string) error { return svc.Terminate(ctx, id) },
		"ConnectRun": func(id string) error {
			_, err := svc.ConnectRun(ctx, ConnectRequest{SandboxID: id, Command: "true", Operation: ConnectOperationStream}, "https://api.example")
			return err
		},
		"ConnectFile": func(id string) error {
			_, err := svc.ConnectFile(ctx, FileConnectRequest{SandboxID: id, Operation: sandboxfiles.OperationDownload, Path: "/tmp/out.txt"}, "https://api.example")
			return err
		},
	}
	for name, call := range verbs {
		for _, pair := range [][2]string{{"os-x", "os-missing"}, {"sbx-x", "sbx-missing"}} {
			foreign, missing := call(pair[0]), call(pair[1])
			if !errors.Is(foreign, core.ErrNotFound) || !errors.Is(missing, core.ErrNotFound) {
				t.Fatalf("%s: foreign=%v missing=%v; want not-found for both", name, foreign, missing)
			}
			var fc, mc *core.CodedError
			if !errors.As(foreign, &fc) || !errors.As(missing, &mc) || fc.Code != mc.Code || fc.Code != "SANDBOX_NOT_FOUND" {
				t.Fatalf("%s: foreign=%#v missing=%#v; want identical SANDBOX_NOT_FOUND", name, foreign, missing)
			}
		}
	}
	if len(*deletes) != 0 {
		t.Fatalf("foreign terminate issued deletes %v", *deletes)
	}
}

// TestByIDExplicitOwnerKeepsScopedBehavior: a named workspace (ownerId) is
// honored as before — the sandbox is looked up only there, so a mismatched one
// is not-found and a correct one resolves.
func TestByIDExplicitOwnerKeepsScopedBehavior(t *testing.T) {
	svc, _, _ := byIDFixture(t)
	inA := core.WithWorkspace(identityCtx("id-a"), "tea-a")
	if _, err := svc.Get(inA, "sbx-b"); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("Get with mismatched ownerId = %v, want not-found", err)
	}
	if err := svc.Suspend(inA, "os-b"); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("Suspend with mismatched ownerId = %v, want not-found", err)
	}
	if _, err := svc.ConnectRun(identityCtx("id-a"), ConnectRequest{OwnerID: "tea-a", SandboxID: "sbx-b", Command: "true", Operation: ConnectOperationStream}, "https://api.example"); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("ConnectRun with mismatched ownerId = %v, want not-found", err)
	}
	if _, err := svc.ConnectFile(identityCtx("id-a"), FileConnectRequest{OwnerID: "tea-a", SandboxID: "sbx-b", Operation: sandboxfiles.OperationDownload, Path: "/tmp/out.txt"}, "https://api.example"); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("ConnectFile with mismatched ownerId = %v, want not-found", err)
	}
	if got, err := svc.Get(core.WithWorkspace(identityCtx("id-a"), "tea-b"), "sbx-b"); err != nil || got.Workspace != "tea-b" {
		t.Fatalf("Get with matching ownerId = %+v, %v", got, err)
	}
}

// settleBeforeRouting finishes a held create, once, after no member namespace
// held the sandbox and just before the routing reads its record. It logs what
// each read of a record found.
type settleBeforeRouting struct {
	RecordStore
	settle  func()
	settled bool
	reads   []string
}

func (r *settleBeforeRouting) RecordedSandboxWorkspaces(ctx context.Context, id string, workspaces []string) ([]string, error) {
	if !r.settled {
		r.settled = true
		r.settle()
	}
	found, err := r.RecordStore.RecordedSandboxWorkspaces(ctx, id, workspaces)
	r.reads = append(r.reads, fmt.Sprintf("holders among %v: %v, %v", workspaces, found, err))
	return found, err
}

func (r *settleBeforeRouting) GetSandboxRecord(ctx context.Context, ws, id string) (store.SandboxRecord, error) {
	record, err := r.RecordStore.GetSandboxRecord(ctx, ws, id)
	r.reads = append(r.reads, fmt.Sprintf("record in %s: %v", ws, err))
	return record, err
}

func (r *settleBeforeRouting) EndedSandbox(ctx context.Context, ws, id string, now time.Time) (store.SandboxRecord, error) {
	record, err := r.RecordStore.EndedSandbox(ctx, ws, id, now)
	r.reads = append(r.reads, fmt.Sprintf("ended record in %s: %v", ws, err))
	return record, err
}

// byIDVerbs are the by-id verbs of a sandbox that runs with port 8080 exposed.
var byIDVerbs = slices.Concat(windowVerbs, []windowVerb{
	{"read", http.MethodGet, "", "", http.StatusOK, ""},
	{"list ports", http.MethodGet, "/ports", "", http.StatusOK, ""},
	{"read a port", http.MethodGet, "/ports/8080", "", http.StatusOK, ""},
	{"expose a port", http.MethodPut, "/ports/3000", "", http.StatusOK, ""},
	{"hide a port", http.MethodDelete, "/ports/8080", "", http.StatusNoContent, ""},
})

// newRoutedFixture is the window fixture with id-a's sandbox, port 8080
// exposed, in a workspace that is not id-a's default, and id-x a member of two
// other workspaces.
func newRoutedFixture(t *testing.T) (*creatingFixture, Sandbox, *settleBeforeRouting) {
	t.Helper()
	f, sb, _ := newWindowFixture(t)
	exposed := newExposedSet()
	exposed.ports[portKey(sb.ID, 8080)] = f.ws
	f.svc.ExposedPorts, f.svc.PortsDomain, f.svc.PortRevokeWait = exposed, portsTestDomain, time.Millisecond
	members := coretest.Members{"id-a": {"tea-default", f.ws}, "id-x": {"tea-x", "tea-y"}}
	f.svc.Base.Workspace = members
	f.svc.Base.MemberWorkspaceIDs = func(_ context.Context, id core.Identity) ([]string, error) {
		return members[id.Subject], nil
	}
	window := &settleBeforeRouting{RecordStore: f.st, settle: f.run}
	f.svc.Records = window
	return f, sb, window
}

// TestByIDVerbsRouteAcrossCreateSettlement (w6/483): a by-id verb that names
// no workspace finds a sandbox of the caller's second workspace when its create
// settles between the live lookups and the record read of the routing,
// answering as it does once the create has settled.
func TestByIDVerbsRouteAcrossCreateSettlement(t *testing.T) {
	for _, v := range byIDVerbs {
		t.Run(v.name, func(t *testing.T) {
			for _, settled := range []bool{true, false} {
				f, sb, window := newRoutedFixture(t)
				if settled {
					window.settled = true
					f.run()
				}
				code, body := v.call(identityCtx("id-a"), f, sb.ID)
				if code != v.want || errCode(body) != v.code {
					t.Errorf("settled before it %t: %d %s, want %d %s", settled, code, body, v.want, v.code)
				}
				if v.name == "read" && !strings.Contains(body, `"status":"running"`) {
					t.Errorf("settled before it %t: read %s, want it running", settled, body)
				}
				if !window.settled {
					t.Error("the create never settled between the live lookups and the record read")
				}
			}
		})
	}
}

// TestByIDVerbRoutesToAWorkspaceWithNoTenantKey: a workspace that lost its
// tenant key (w6/493) still holds its sandboxes' records, so a by-id verb that
// names no workspace reaches one, and mints the key there, as a call that
// names the workspace does.
func TestByIDVerbRoutesToAWorkspaceWithNoTenantKey(t *testing.T) {
	f, sb, window := newRoutedFixture(t)
	window.settled = true
	f.run()
	keys := &byIDKeys{}
	f.svc.Keys = keys
	got, err := f.svc.Get(identityCtx("id-a"), sb.ID)
	if err != nil || got.ID != sb.ID || got.Status != StatusRunning {
		t.Errorf("read = %+v, %v, want the running sandbox", got, err)
	}
	if !slices.Equal(keys.minted, []string{f.ws}) {
		t.Errorf("minted keys for %v, want only the sandbox's own workspace %s", keys.minted, f.ws)
	}
}

// TestByIDRoutingNeverReadsAnotherWorkspacesRecord: while a sandbox is
// created, as its create settles and once it runs, its id answers a member of
// two other workspaces as an id that exists nowhere does, from the same
// lookups with the same results.
func TestByIDRoutingNeverReadsAnotherWorkspacesRecord(t *testing.T) {
	nowhere := ids.New(ids.Sandbox)
	for _, v := range byIDVerbs {
		t.Run(v.name, func(t *testing.T) {
			f, sb, window := newRoutedFixture(t)
			lists := func() int {
				f.os.mu.Lock()
				defer f.os.mu.Unlock()
				return f.os.listCalls
			}
			// answer is what the verb answers for id, and the lookups it made.
			answer := func(id string) (string, []string) {
				before := lists()
				window.reads = nil
				code, body := v.call(identityCtx("id-x"), f, id)
				return fmt.Sprintf("%d %s", code, strings.ReplaceAll(body, id, nowhere)),
					append(window.reads, fmt.Sprintf("%d OpenSandbox lists", lists()-before))
			}
			window.settled = true // held until the window below
			want, wantLookups := answer(nowhere)
			if !strings.HasPrefix(want, "404 ") || !strings.Contains(want, "sandbox not found") || len(wantLookups) < 2 {
				t.Fatalf("an id that exists nowhere = %s from %q, want a 404 after a record read", want, wantLookups)
			}
			same := func(when string) {
				t.Helper()
				if got, lookups := answer(sb.ID); got != want || !slices.Equal(lookups, wantLookups) {
					t.Errorf("%s = %s from %q, want %s from %q", when, got, lookups, want, wantLookups)
				}
			}
			same("while it is created")
			window.settled = false
			// The settlement makes lookups of its own.
			if got, _ := answer(sb.ID); got != want || !window.settled {
				t.Errorf("as its create settles = %s, settled %t, want %s", got, window.settled, want)
			}
			same("once it runs")
			if code, got, body := f.getSandbox(t, "id-a", sb.ID); code != http.StatusOK || got.Status != StatusRunning {
				t.Errorf("its owner reads it %d %s after the refusals, want it running", code, body)
			}
		})
	}
}
