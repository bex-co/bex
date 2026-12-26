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
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/agentsession"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/sandboxexec"
	"github.com/bex-co/bex/lego/backend/internal/sandboxfiles"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway/gatewaytest"
)

// The platform's copy carries a ticket that replaces what is at its path, and
// a 409 is the one answer that says the sandbox's own disk refused it.
func TestUploadAgentSessionFilesTellsARefusingDiskFromAFailingGateway(t *testing.T) {
	secret := []byte("exec-secret")
	for status, refused := range map[int]bool{
		http.StatusNoContent:  false,
		http.StatusConflict:   true,
		http.StatusBadGateway: false,
	} {
		upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			sb := osSandbox{ID: "os-agent", Metadata: map[string]string{
				metadataOwner: "id-a", metadataWorkspace: "tea-a", metadataRegime: metadataSandboxRegime,
				metadataNetworkPolicy: string(NetworkPolicyDenyAll), agentsession.LabelSession: "ags-one",
			}}
			sb.Status.State = "running"
			_ = json.NewEncoder(w).Encode(sb)
		}))
		t.Cleanup(upstream.Close)
		calls := 0
		gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls++
			claims, err := sandboxfiles.Verify(secret, r.Header.Get(sandboxfiles.TicketHeader), time.Now())
			if err != nil || !claims.ReplacesDestination(sandboxexec.SystemSubject) {
				t.Errorf("ticket = %+v, %v; want the platform's own replacing upload", claims, err)
			}
			w.WriteHeader(status)
		}))
		t.Cleanup(gateway.Close)
		lifecycle := &AgentSessionLifecycle{service: &Service{
			Base:   &core.Base{Namespace: "default", Workspace: fakeWorkspace{"id-a": "tea-a"}},
			Client: NewClient(upstream.URL),
			Exec: &ExecConfig{Secret: secret, FileGatewayURL: gateway.URL, Client: gateway.Client(),
				Nonces: &sshgateway.NonceGuard{Store: &gatewaytest.FakeStore{}}},
		}}
		err := lifecycle.UploadAgentSessionFiles(context.Background(), "tea-a", "ags-one", "os-agent",
			sandboxfiles.AgentAttachmentsPath, func() io.ReadCloser { return io.NopCloser(strings.NewReader("tar")) })
		if calls != 1 || (err == nil) != (status == http.StatusNoContent) || errors.Is(err, ErrAgentCopyRefused) != refused {
			t.Errorf("gateway %d: %d calls, err = %v; want refused = %v after one", status, calls, err, refused)
		}
	}
}
