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

package api

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// conformLogStreamStore is an in-memory logstreams.Store.
type conformLogStreamStore struct {
	mu   sync.Mutex
	rows map[string]store.LogStreamSetting
}

func newConformLogStreamStore() *conformLogStreamStore {
	return &conformLogStreamStore{rows: map[string]store.LogStreamSetting{}}
}

func (s *conformLogStreamStore) PutLogStreamSetting(_ context.Context, in store.LogStreamSetting) (store.LogStreamSetting, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rows[in.WorkspaceID+"/"+in.ResourceID] = in
	return in, nil
}

func (s *conformLogStreamStore) GetLogStreamSetting(_ context.Context, ws, id string) (store.LogStreamSetting, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.rows[ws+"/"+id]
	return r, ok, nil
}

func (s *conformLogStreamStore) ListLogStreamSettings(_ context.Context, ws string) ([]store.LogStreamSetting, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []store.LogStreamSetting
	for _, r := range s.rows {
		if r.WorkspaceID == ws {
			out = append(out, r)
		}
	}
	return out, nil
}

func (s *conformLogStreamStore) DeleteLogStreamSetting(_ context.Context, ws, id string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.rows[ws+"/"+id]
	delete(s.rows, ws+"/"+id)
	return ok, nil
}

// TestRenderConformanceLogStreams validates every log stream operation's
// answer against Render's pinned OpenAPI schema (w6/m1002), and that no answer
// carries the token.
func TestRenderConformanceLogStreams(t *testing.T) {
	const ws = "tea-conform"
	svcID := ids.New(ids.Service)
	app := conformApp("web", svcID)
	app.Labels[core.LabelTenant] = ws
	secrets := newMemSecretStore()

	h, _ := serverWith(t,
		&core.Base{
			Client:    fakeClient(app),
			Namespace: "default",
			Workspace: fakeWorkspace{"client-1": ws},
			// Stream writes take the export class: a key with a recorded creator.
			KeyCreators: coretest.KeyCreators{"client-1": "user-1"},
			Clock:       func() time.Time { return conformEpoch },
			Plans:       core.WorkspacePlanFunc(func(context.Context, string) (string, error) { return store.PlanScale, nil }),
		},
		Deps{Secrets: secrets, LogStreamStore: newConformLogStreamStore(), Region: "fsn1", DashboardURL: "https://dashboard.bex.co"},
	)

	const token = "tok-secret-value"
	owner := "/v1/logs/streams/owner/" + ws
	resource := "/v1/logs/streams/resource/" + svcID
	var bodies []string
	do := func(method, path, body string, want int) {
		t.Helper()
		bodies = append(bodies, conformDo(t, h, method, path, body, want).Body.String())
	}

	do(http.MethodGet, owner, "", http.StatusOK)
	do(http.MethodPut, owner, `{"endpoint":"8.8.8.8:6514","token":"`+token+`","preview":"drop"}`, http.StatusOK)
	do(http.MethodGet, owner, "", http.StatusOK)
	do(http.MethodPut, resource, `{"setting":"send","endpoint":"8.8.4.4:6514","token":"`+token+`"}`, http.StatusOK)
	do(http.MethodGet, resource, "", http.StatusOK)
	do(http.MethodPut, resource, `{"setting":"drop"}`, http.StatusOK)
	do(http.MethodGet, "/v1/logs/streams/resource?ownerId="+ws+"&setting=drop", "", http.StatusOK)
	do(http.MethodDelete, resource, "", http.StatusNoContent)
	do(http.MethodDelete, owner, "", http.StatusNoContent)

	for _, b := range bodies {
		if strings.Contains(b, token) {
			t.Errorf("a response carries the token: %s", b)
		}
	}
	if strings.Contains(strings.Join(bodies, ""), "token") {
		t.Errorf("a response names a token field: %v", bodies)
	}
}
