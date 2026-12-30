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
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/agentsession"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/sandboxfiles"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway/gatewaytest"
)

// redeemFixture is a running sandbox and the four ways a credential minted for
// it is redeemed: the connect tokens' routes, and the web shell ticket's
// resolve as the gateway asks it, over bex-api's signed verb.
type redeemFixture struct {
	*idleFixture
	sbx      string
	grants   *gatewaytest.KeyGrants
	execs    *fakeExecutions
	api      *httptest.Server
	resolver *sshgateway.SandboxResolver
}

// newRedeemFixture runs one sandbox of caller's, a member or the key key-1,
// whose grant covers every path.
func newRedeemFixture(t *testing.T, caller string) *redeemFixture {
	t.Helper()
	f, sbx := newSSHFixture(t, "Running", "900")
	f.os.set("os-1", func(b *fakeBox) { b.metadata[metadataOwner] = caller })
	r := &redeemFixture{idleFixture: withShell(f), sbx: sbx, grants: &gatewaytest.KeyGrants{}, execs: &fakeExecutions{}}
	f.svc.Workspace.(fakeWorkspace)["key-1"] = "tea-a"
	f.svc.KeyGrants, f.svc.Executions = r.grants, r.execs
	r.grants.Set("key-1", "sandbox_execution:execute")

	f.svc.KeyCreators = coretest.KeyCreators{"key-1": "id-a"}
	mux := http.NewServeMux()
	mux.Handle(ConnectStreamPattern, f.svc.ConnectStreamHandler())
	mux.Handle(ConnectSessionPattern, f.svc.ConnectSessionHandler())
	mux.Handle(ConnectFileDownloadPattern, f.svc.ConnectFileHandler())
	mux.Handle(agentsession.InternalSandboxSSHPath, &agentsession.SandboxSSHHandler{
		Secret: []byte("verb-secret"), TicketSecret: testShellSecret, Resolve: f.svc.ResolveSSH, Hold: f.svc.HoldSSH,
		Keys: &gatewaytest.FakeStore{}, Grants: r.grants, Nonce: &gatewaytest.FakeStore{},
	})
	r.api = httptest.NewServer(mux)
	t.Cleanup(r.api.Close)
	r.resolver = &sshgateway.SandboxResolver{Asker: &agentsession.SandboxSSHClient{
		ResolveURL: r.api.URL + agentsession.InternalSandboxSSHPath, Secret: []byte("verb-secret"),
	}}
	return r
}

// mint mints path's credential as caller, naming no command, and returns its
// redeem: "" when it was accepted, else the refusal.
func (r *redeemFixture) mint(t *testing.T, caller, path string) (redeem func() string) {
	t.Helper()
	ctx := identityCtx(caller)
	if caller == "key-1" {
		ctx = keyIdentityCtx(caller)
	}
	var minted ConnectResponse
	var err error
	switch path {
	case "web shell":
		view, err := r.svc.CreateShellSession(ctx, r.sbx)
		if err != nil {
			t.Fatal(err)
		}
		return func() string {
			_, err := r.resolver.ResolveSSHSession(sshgateway.WithSandboxWake(sshgateway.WithSandboxCaller(context.Background(),
				sshgateway.SandboxCaller{SandboxSSHCaller: agentsession.SandboxSSHCaller{Subject: caller, Ticket: view.Ticket}})), r.sbx)
			var refusal *sshgateway.SandboxRefusal
			switch {
			case errors.As(err, &refusal):
				return refusal.Reason
			case err != nil:
				return err.Error()
			}
			return ""
		}
	case "file transfer":
		minted, err = r.svc.ConnectFile(ctx, FileConnectRequest{OwnerID: "tea-a", SandboxID: r.sbx, Operation: sandboxfiles.OperationDownload, Path: "/root/x"}, r.api.URL)
	default:
		minted, err = r.svc.ConnectRun(ctx, ConnectRequest{OwnerID: "tea-a", SandboxID: r.sbx, Operation: path}, r.api.URL)
	}
	if err != nil {
		t.Fatal(err)
	}
	if path == ConnectOperationSession {
		return func() string {
			conn, status, body := dial(t, minted.URI, minted.Token)
			if conn != nil {
				_ = conn.Close()
				return ""
			}
			return redeemRefusal(t, status, strings.NewReader(body))
		}
	}
	return func() string {
		var body io.Reader
		if path == ConnectOperationStream {
			body = strings.NewReader(`{"command":"true"}`)
		}
		req, err := http.NewRequest(minted.Method, minted.URI, body)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+minted.Token)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode < 300 {
			_, _ = io.Copy(io.Discard, resp.Body)
			return ""
		}
		return redeemRefusal(t, resp.StatusCode, resp.Body)
	}
}

func redeemRefusal(t *testing.T, status int, body io.Reader) string {
	t.Helper()
	var answer struct{ Code string }
	if err := json.NewDecoder(body).Decode(&answer); err != nil {
		t.Fatalf("a %d answer: %v", status, err)
	}
	return fmt.Sprintf("%d %s", status, answer.Code)
}

// Every redeem asks the minting key's grant before it touches the sandbox. A
// key whose grant no longer covers the credential, or cannot be read, is
// refused with the sandbox still suspended, no command run or recorded, and
// the credential's record ended. A grant that still covers it, and a person's
// credential, which asks no grant, resume the sandbox.
func TestARedeemAsksTheKeysGrantBeforeItResumesTheSandbox(t *testing.T) {
	denied := "403 " + core.KeyPermissionDeniedCode
	for path, narrowed := range map[string]string{
		ConnectOperationStream: denied, ConnectOperationSession: denied, "file transfer": denied,
		"web shell": sshgateway.SandboxRefusalForbidden,
	} {
		for name, tc := range map[string]struct {
			caller  string
			change  func(*gatewaytest.KeyGrants)
			refused bool
			refusal string // "" for any
		}{
			"a grant that covers it": {"key-1", func(*gatewaytest.KeyGrants) {}, false, ""},
			"a narrowed grant":       {"key-1", func(g *gatewaytest.KeyGrants) { g.Set("key-1", "sandboxes:read") }, true, narrowed},
			"an unreadable grant":    {"key-1", func(g *gatewaytest.KeyGrants) { g.Fail(errors.New("postgres down")) }, true, ""},
			"a person's":             {"id-a", func(g *gatewaytest.KeyGrants) { g.Fail(errors.New("postgres down")) }, false, ""},
		} {
			t.Run(path+"/"+name, func(t *testing.T) {
				r := newRedeemFixture(t, tc.caller)
				redeem := r.mint(t, tc.caller, path)
				r.os.set("os-1", func(b *fakeBox) { b.state = "Paused" })
				tc.change(r.grants)

				refusal := redeem()
				if (refusal != "") != tc.refused || (tc.refusal != "" && refusal != tc.refusal) {
					t.Fatalf("the redeem answered %q, want refused %v %q", refusal, tc.refused, tc.refusal)
				}
				calls := r.os.lifecycleCalls()
				if !tc.refused {
					if !slices.Equal(calls, []string{"resume os-1"}) {
						t.Fatalf("lifecycle calls = %v, want the sandbox resumed", calls)
					}
					return
				}
				if len(calls) != 0 || r.os.state("os-1") != "Paused" {
					t.Fatalf("a refused redeem drove the lifecycle: %v (now %s)", calls, r.os.state("os-1"))
				}
				for _, run := range r.execs.snapshot() {
					if run.StoppedAt == nil || (run.Type == ExecutionTypeRuns && run.Command != "") {
						t.Fatalf("a refused redeem left the record %+v, want it ended with no command", run)
					}
				}
			})
		}
	}
}
