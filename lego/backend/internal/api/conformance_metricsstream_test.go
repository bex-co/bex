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
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// conformMetricsStreamStore is an in-memory metricsstream.Store.
type conformMetricsStreamStore struct {
	mu   sync.Mutex
	rows map[string]store.MetricsStreamSetting
}

func (s *conformMetricsStreamStore) PutMetricsStreamSetting(_ context.Context, in store.MetricsStreamSetting) (store.MetricsStreamSetting, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rows[in.WorkspaceID] = in
	return in, nil
}

func (s *conformMetricsStreamStore) GetMetricsStreamSetting(_ context.Context, ws string) (store.MetricsStreamSetting, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.rows[ws]
	return r, ok, nil
}

func (s *conformMetricsStreamStore) DeleteMetricsStreamSetting(_ context.Context, ws string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.rows[ws]
	delete(s.rows, ws)
	return ok, nil
}

func metricsStreamServer(t *testing.T, plan string) (http.Handler, *memSecretStore) {
	t.Helper()
	secrets := newMemSecretStore()
	h, _ := serverWith(t,
		&core.Base{
			Client:    fakeClient(),
			Namespace: "default",
			Workspace: fakeWorkspace{"client-1": "tea-conform"},
			// Stream writes take the export class: a key with a recorded creator.
			KeyCreators: coretest.KeyCreators{"client-1": "user-1"},
			Clock:       func() time.Time { return conformEpoch },
			Plans:       core.WorkspacePlanFunc(func(context.Context, string) (string, error) { return plan, nil }),
		},
		Deps{Secrets: secrets, MetricsStreamStore: &conformMetricsStreamStore{rows: map[string]store.MetricsStreamSetting{}}, Region: "fsn1", DashboardURL: "https://dashboard.bex.co"},
	)
	return h, secrets
}

// TestRenderConformanceMetricsStream validates each metrics stream operation's
// answer against Render's pinned OpenAPI schema (w6/m1003), and that no answer
// carries the token or says whether one is stored, which only GraphQL does.
func TestRenderConformanceMetricsStream(t *testing.T) {
	const ws = "tea-conform"
	h, _ := metricsStreamServer(t, store.PlanPro)
	const token = "tok-secret-value"
	path := "/v1/metrics-stream/" + ws
	var bodies []string
	do := func(method, body string, want int) {
		t.Helper()
		bodies = append(bodies, conformDo(t, h, method, path, body, want).Body.String())
	}

	do(http.MethodGet, "", http.StatusNotFound)
	do(http.MethodPut, `{"provider":"CUSTOM","url":"https://8.8.8.8/otlp","token":"`+token+`"}`, http.StatusOK)
	do(http.MethodGet, "", http.StatusOK)
	// An update that leaves the url keeps the token; the answer never has one.
	do(http.MethodPut, `{"provider":"CUSTOM"}`, http.StatusOK)
	do(http.MethodDelete, "", http.StatusNoContent)
	do(http.MethodGet, "", http.StatusNotFound)

	if strings.Contains(strings.ToLower(strings.Join(bodies, "")), "token") {
		t.Errorf("a response names a token: %v", bodies)
	}
}

// TestMetricsStreamRefusals pins the named refusals: Hobby, a bad provider, a
// non-https URL, a private host, and Datadog without a key.
func TestMetricsStreamRefusals(t *testing.T) {
	path := "/v1/metrics-stream/tea-conform"
	hobby, _ := metricsStreamServer(t, store.PlanHobby)
	if body := conformDo(t, hobby, http.MethodPut, path, `{"provider":"CUSTOM","url":"https://8.8.8.8"}`, http.StatusBadRequest).Body.String(); !strings.Contains(body, "Pro plan") {
		t.Errorf("the Hobby refusal does not name the plan: %s", body)
	}

	pro, secrets := metricsStreamServer(t, store.PlanPro)
	for name, body := range map[string]string{
		"http":      `{"provider":"CUSTOM","url":"http://8.8.8.8"}`,
		"private":   `{"provider":"CUSTOM","url":"https://10.0.0.5"}`,
		"loopback":  `{"provider":"CUSTOM","url":"https://localhost:4318"}`,
		"provider":  `{"provider":"NOPE","url":"https://8.8.8.8"}`,
		"no url":    `{"provider":"CUSTOM"}`,
		"datadog":   `{"provider":"DATADOG","url":"https://8.8.8.8"}`,
		"userinfo":  `{"provider":"CUSTOM","url":"https://u:p@8.8.8.8"}`,
		"malformed": `{"provider":`,
	} {
		t.Run(name, func(t *testing.T) { conformDo(t, pro, http.MethodPut, path, body, http.StatusBadRequest) })
	}
	if len(secrets.m) != 0 {
		t.Errorf("a refused write stored a token: %v", secrets.m)
	}
}
