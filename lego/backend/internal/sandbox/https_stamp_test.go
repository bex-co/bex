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
	"errors"
	"fmt"
	"net/http"
	"slices"
	"sync"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/agentsession"
	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w8-routine/m989: an allow-all group sandbox's Pod is stamped direct when
// its group has had no brokered credential as the Pod starts, so the
// credential broker's redirect leaves its TCP 443 alone, and brokered from the
// group's first one on, its later deletion included (w8-routine/492). A
// sandbox started before its group's very first credential gets it after a
// suspend and resume, as on Render.

// stampCredentials answers SandboxGroupBrokered from has; every other
// CredentialStore method is out of this test's reach.
type stampCredentials struct {
	CredentialStore
	mu    sync.Mutex
	has   map[string]bool
	err   error
	asked []string
}

func (c *stampCredentials) SandboxGroupBrokered(_ context.Context, ws, groupID string) (bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.asked = append(c.asked, ws+"/"+groupID)
	return c.has[groupID], c.err
}

func (c *stampCredentials) set(groupID string, has bool, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.has[groupID], c.err = has, err
}

type stampFixture struct {
	svc               *Service
	os                *fakeOpenSandbox
	creds             *stampCredentials
	ws                string
	defaultID, custom string
}

func newStampFixture(t *testing.T) *stampFixture {
	t.Helper()
	fake, client := newFakeOpenSandbox(t)
	ws := ids.New(ids.Workspace)
	defaultID, custom := ids.New(ids.SandboxGroup), ids.New(ids.SandboxGroup)
	defaultGroup := store.SandboxGroup{ID: defaultID, WorkspaceID: ws, Name: "default", IsDefault: true, ConcurrencyLimit: 100}
	groups := &fakeGroupStore{
		defaultGroup: defaultGroup,
		groups: map[string]store.SandboxGroup{
			defaultID: defaultGroup,
			custom:    {ID: custom, WorkspaceID: ws, Name: "custom", ConcurrencyLimit: 100},
		},
		members: map[string]store.SandboxGroupMember{},
	}
	creds := &stampCredentials{has: map[string]bool{}}
	svc := &Service{
		Base:            &core.Base{Namespace: "default", Workspace: fakeWorkspace{"usr-test": ws}},
		Client:          client,
		DefaultTemplate: "base",
		DefaultPlan:     Plan1C2G,
		Templates: map[string]Template{
			"base":  {Image: "bash:5.3", Entrypoint: []string{"/bin/sh", "-c", "exec sleep infinity"}},
			"agent": {Image: "agent:latest", Entrypoint: []string{"bex-agent-driver"}, SessionOnly: true},
		},
		Groups:        groups,
		Credentials:   creds,
		SandboxEgress: &fakeSandboxEgress{},
		SessionEgress: noopSessionEgress{},
	}
	return &stampFixture{svc: svc, os: fake, creds: creds, ws: ws, defaultID: defaultID, custom: custom}
}

func (f *stampFixture) ctx() context.Context {
	return core.WithWorkspace(core.WithIdentity(context.Background(), core.Identity{Subject: "usr-test"}), f.ws)
}

// create starts a sandbox and returns its public id and OpenSandbox box.
func (f *stampFixture) create(t *testing.T, req CreateRequest) (string, fakeBox) {
	t.Helper()
	req.OwnerID = f.ws
	box, err := f.svc.Create(f.ctx(), req)
	if err != nil {
		t.Fatalf("create %+v: %v", req, err)
	}
	return box.ID, f.os.box(f.os.idOf(box.ID))
}

// resume suspends the sandbox as OpenSandbox would and resumes it.
func (f *stampFixture) resume(t *testing.T, id string) error {
	t.Helper()
	f.os.set(f.os.idOf(id), func(b *fakeBox) { b.state = "Paused" })
	return f.svc.Resume(f.ctx(), id)
}

func stampAllowList() *NetworkPolicy {
	return &NetworkPolicy{Default: NetworkPolicyAllowList, Rules: []NetworkPolicyRule{{Domain: "api.example.com", Protocol: NetworkPolicyProtocolHTTPS}}}
}

func TestCreateStampsWhetherAnAllowAllGroupSandboxReachesTheBroker(t *testing.T) {
	f := newStampFixture(t)
	f.creds.set(f.custom, true, nil)

	if _, box := f.create(t, CreateRequest{}); box.metadata[metadataHTTPS] != appv1alpha1.SandboxHTTPSDirect {
		t.Errorf("default group with no credential: %s = %q, want direct", metadataHTTPS, box.metadata[metadataHTTPS])
	}
	// The store counts a disabled or deleted credential too (SandboxGroupBrokered).
	if _, box := f.create(t, CreateRequest{SandboxGroupID: f.custom}); box.metadata[metadataHTTPS] != appv1alpha1.SandboxHTTPSBrokered {
		t.Errorf("group with a credential: %s = %q, want brokered", metadataHTTPS, box.metadata[metadataHTTPS])
	}
	if want := []string{f.ws + "/" + f.defaultID, f.ws + "/" + f.custom}; !slices.Equal(f.creds.asked, want) {
		t.Errorf("credential reads = %v, want %v", f.creds.asked, want)
	}

	for name, req := range map[string]CreateRequest{
		"allow-list": {SandboxGroupID: f.custom, NetworkPolicy: stampAllowList()},
		"deny-all":   {SandboxGroupID: f.custom, NetworkPolicy: &NetworkPolicy{Default: NetworkPolicyDenyAll}},
	} {
		if _, box := f.create(t, req); box.metadata[metadataHTTPS] != "" {
			t.Errorf("%s: %s = %q, want none: only allow-all's 443 depends on its group's credentials", name, metadataHTTPS, box.metadata[metadataHTTPS])
		}
	}

	sessionID := ids.New(ids.AgentSession)
	if _, err := NewAgentSessionLifecycle(f.svc).CreateAgentSessionSandbox(f.ctx(), AgentSessionSandbox{
		WorkspaceID: f.ws, Template: "agent", SessionID: sessionID, Repository: "bex-co/bex", Branch: "bex-agent/test",
		ModelEndpoint: "api.anthropic.com", ModelAPIKey: agentsession.ModelKeyPlaceholder(sessionID),
	}); err != nil {
		t.Fatalf("create agent session sandbox: %v", err)
	}
	f.os.mu.Lock()
	for id, box := range f.os.boxes {
		if box.metadata[metadataAgentSession] == sessionID && box.metadata[metadataHTTPS] != "" {
			t.Errorf("agent session sandbox %s carries %s=%q", id, metadataHTTPS, box.metadata[metadataHTTPS])
		}
	}
	f.os.mu.Unlock()

	// No group store: the sandbox is in no group, which the redirect never selects.
	f.svc.Groups = nil
	if _, box := f.create(t, CreateRequest{}); box.metadata[metadataHTTPS] != "" || box.metadata[metadataSandboxGroup] != "" {
		t.Errorf("sandbox outside a group: metadata %v, want neither a group nor %s", box.metadata, metadataHTTPS)
	}
}

func TestCreateRefusedWhenTheGroupsCredentialsCannotBeRead(t *testing.T) {
	f := newStampFixture(t)
	f.creds.set(f.defaultID, false, errors.New("postgres is down"))
	if _, err := f.svc.Create(f.ctx(), CreateRequest{OwnerID: f.ws}); err == nil {
		t.Fatal("create succeeded although the group's credentials could not be read")
	}
	if calls := f.os.lifecycleCalls(); len(calls) != 0 {
		t.Fatalf("OpenSandbox was asked %v; a guessed stamp would cost a credentialed group's sandbox its injection", calls)
	}
}

func TestResumeRestampsFromTheGroupsCredentials(t *testing.T) {
	f := newStampFixture(t)
	id, box := f.create(t, CreateRequest{SandboxGroupID: f.custom})
	if box.metadata[metadataHTTPS] != appv1alpha1.SandboxHTTPSDirect {
		t.Fatalf("created %s = %q, want direct", metadataHTTPS, box.metadata[metadataHTTPS])
	}
	osID := f.os.idOf(id)

	// The group's first credential reaches the sandbox at its next start, the
	// stamp written before OpenSandbox is asked to resume.
	f.creds.set(f.custom, true, nil)
	if err := f.resume(t, id); err != nil {
		t.Fatalf("resume: %v", err)
	}
	if got := f.os.box(osID).metadata[metadataHTTPS]; got != appv1alpha1.SandboxHTTPSBrokered {
		t.Fatalf("after the first credential, resume stamped %s = %q, want brokered", metadataHTTPS, got)
	}
	writes := f.os.writeOrder()
	if patch, resume := slices.Index(writes, "patch "+osID), slices.Index(writes, "resume "+osID); patch < 0 || resume < patch {
		t.Fatalf("writes %v: the stamp must precede the resume, which starts the Pod from it", writes)
	}
}

func TestResumeLeavesOtherPoliciesUnstampedAndRefusesAnUnreadableGroup(t *testing.T) {
	f := newStampFixture(t)
	listed, _ := f.create(t, CreateRequest{SandboxGroupID: f.custom, NetworkPolicy: stampAllowList()})
	f.creds.set(f.custom, true, nil)
	if err := f.resume(t, listed); err != nil {
		t.Fatalf("resume allow-list: %v", err)
	}
	if got := f.os.box(f.os.idOf(listed)).metadata[metadataHTTPS]; got != "" {
		t.Fatalf("allow-list resume stamped %s = %q, want none", metadataHTTPS, got)
	}

	open, _ := f.create(t, CreateRequest{SandboxGroupID: f.custom})
	f.creds.set(f.custom, false, errors.New("postgres is down"))
	if err := f.resume(t, open); err == nil {
		t.Fatal("resume succeeded although the group's credentials could not be read")
	}
	if slices.Contains(f.os.lifecycleCalls(), "resume "+f.os.idOf(open)) {
		t.Fatal("OpenSandbox was asked to resume with no stamp")
	}
}

// Against the control-plane Postgres, through REST: a create, a snapshot
// restore and a resume each read the group's credentials as their Pod starts,
// a disabled credential counting as one. A group stays brokered once its only
// credential is deleted, so a credential created later reaches the sandboxes
// started in between without a suspend, as Render's FAQ asks a suspend only
// of a sandbox older than the group's "very first" credential (w8-routine/492).
func TestHTTPSStampFollowsTheGroupsCredentialsAcrossRestoreAndResumePG(t *testing.T) {
	f := newSnapshotFixture(t)
	f.svc.Credentials = f.st
	ctx := context.Background()
	stamp := func(sb Sandbox) string { return f.os.box(f.os.idOf(sb.ID)).metadata[metadataHTTPS] }

	source := f.sandbox(t, `"networkPolicy":{"type":"allow-all"}`)
	if got := stamp(source); got != appv1alpha1.SandboxHTTPSDirect {
		t.Fatalf("create in a group with no credential: %s = %q, want direct", metadataHTTPS, got)
	}
	snap, _ := f.available(t, source.ID, `{"kind":"filesystem","name":"https-stamp"}`)

	cfg := store.SandboxCredentialConfig{Domain: "api.example.com", Enabled: false, Injection: store.SandboxCredentialInjection{Type: "header", Name: "Authorization"}}
	if _, _, err := f.st.CreateSandboxGroupCredential(ctx, f.ws, f.group.ID, "off", func(_ context.Context, salt []byte) (store.SandboxCredentialPreparedWrite, error) {
		return store.SandboxCredentialPreparedWrite{
			Config: cfg, UpdatedBy: "id-a", SecretBytes: len("sec"),
			Fingerprint: store.SandboxCredentialFingerprint(salt, cfg, "sec"),
			SecretRef:   store.SandboxCredentialSecretRef(salt, "sec"),
		}, nil
	}); err != nil {
		t.Fatal(err)
	}
	if got := stamp(f.sandbox(t, fmt.Sprintf(`"snapshotId":%q`, snap.ID))); got != appv1alpha1.SandboxHTTPSBrokered {
		t.Fatalf("restore once the group has a disabled credential: %s = %q, want brokered", metadataHTTPS, got)
	}
	f.suspend(t, source)
	if code, body := f.do(t, http.MethodPost, "/v1/sandboxes/"+source.ID+"/resume?ownerId="+f.ws, ""); code != http.StatusNoContent {
		t.Fatalf("resume = %d %s", code, body)
	}
	if got := stamp(source); got != appv1alpha1.SandboxHTTPSBrokered {
		t.Fatalf("resume after the group's first credential: %s = %q, want brokered", metadataHTTPS, got)
	}

	if _, deleted, err := f.st.DeleteSandboxGroupCredential(ctx, f.ws, f.group.ID, "off", nil); err != nil || !deleted {
		t.Fatalf("delete = %v, %v", deleted, err)
	}
	if got := stamp(f.sandbox(t, `"networkPolicy":{"type":"allow-all"}`)); got != appv1alpha1.SandboxHTTPSBrokered {
		t.Fatalf("create after the group's only credential was deleted: %s = %q, want brokered", metadataHTTPS, got)
	}
	if got := stamp(f.sandbox(t, fmt.Sprintf(`"snapshotId":%q`, snap.ID))); got != appv1alpha1.SandboxHTTPSBrokered {
		t.Fatalf("restore after the group's only credential was deleted: %s = %q, want brokered", metadataHTTPS, got)
	}
}
