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
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/bex-co/bex/lego/backend/internal/agentsession"
	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/logs"
	"github.com/bex-co/bex/lego/backend/internal/sandbox"
	"github.com/bex-co/bex/lego/backend/internal/sessionegress"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// mutableFreshChecker simulates OpenFGA's positive cache (Check) alongside its
// authoritative uncached path (CheckFresh), so tests can demote an Admin to
// Developer or revoke can_view_logs behind a stale positive cache.
type mutableFreshChecker struct {
	mu         sync.Mutex
	staleAllow map[string]bool // relation -> cached Check result (default true)
	freshAllow map[string]bool // relation -> authoritative CheckFresh result (default true)
}

func newMutableFreshChecker() *mutableFreshChecker {
	return &mutableFreshChecker{
		staleAllow: map[string]bool{},
		freshAllow: map[string]bool{},
	}
}

func (c *mutableFreshChecker) setFresh(relation string, allow bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.freshAllow[relation] = allow
}

func (c *mutableFreshChecker) Check(_ context.Context, _, relation, _ string) (bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if v, ok := c.staleAllow[relation]; ok {
		return v, nil
	}
	return true, nil
}

func (c *mutableFreshChecker) CheckFresh(_ context.Context, _, relation, _ string) (bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if v, ok := c.freshAllow[relation]; ok {
		return v, nil
	}
	return true, nil
}

type liveSandboxGroupStore struct {
	sandbox.GroupStore
	mu      sync.Mutex
	groups  map[string]store.SandboxGroup
	members map[string]map[string]store.SandboxGroupMember // ws -> sandboxID -> member
}

func newLiveSandboxGroupStore() *liveSandboxGroupStore {
	return &liveSandboxGroupStore{
		groups:  map[string]store.SandboxGroup{},
		members: map[string]map[string]store.SandboxGroupMember{},
	}
}

func (s *liveSandboxGroupStore) addGroup(ws, name string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	id := ids.New(ids.SandboxGroup)
	now := time.Now().UTC()
	s.groups[id] = store.SandboxGroup{
		ID:               id,
		WorkspaceID:      ws,
		Name:             name,
		Region:           store.SandboxGroupRegion,
		ConcurrencyLimit: 100,
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	return id
}

func (s *liveSandboxGroupStore) deleteGroup(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.groups, id)
}

func (s *liveSandboxGroupStore) bindMember(ws, groupID, sandboxID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.members[ws] == nil {
		s.members[ws] = map[string]store.SandboxGroupMember{}
	}
	s.members[ws][sandboxID] = store.SandboxGroupMember{
		GroupID: groupID,
	}
}

func (s *liveSandboxGroupStore) SandboxGroup(_ context.Context, workspaceID, id string) (store.SandboxGroup, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	g, ok := s.groups[id]
	if !ok || g.WorkspaceID != workspaceID {
		return store.SandboxGroup{}, store.ErrNotFound
	}
	return g, nil
}

func (s *liveSandboxGroupStore) SandboxGroupWorkspace(_ context.Context, id string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	g, ok := s.groups[id]
	if !ok {
		return "", store.ErrNotFound
	}
	return g.WorkspaceID, nil
}

func (s *liveSandboxGroupStore) SandboxGroupMembers(_ context.Context, workspaceID string) (map[string]store.SandboxGroupMember, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make(map[string]store.SandboxGroupMember, len(s.members[workspaceID]))
	for k, v := range s.members[workspaceID] {
		out[k] = v
	}
	return out, nil
}

type liveOpenSandboxBox struct {
	ID       string            `json:"id"`
	Metadata map[string]string `json:"metadata"`
	Created  time.Time         `json:"createdAt"`
	Image    struct {
		URI string `json:"uri"`
	} `json:"image"`
	Status struct {
		State string `json:"state"`
	} `json:"status"`
}

type liveOpenSandboxFixture struct {
	mu        sync.Mutex
	boxes     []liveOpenSandboxBox
	listCalls int
	srv       *httptest.Server
}

func newLiveOpenSandboxFixture(t *testing.T) *liveOpenSandboxFixture {
	t.Helper()
	f := &liveOpenSandboxFixture{}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodGet && r.URL.Path == "/sandboxes" {
			f.listCalls++
			items := slices.Clone(f.boxes)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"items": items,
				"pagination": map[string]any{
					"page":        1,
					"pageSize":    max(100, len(items)),
					"totalItems":  len(items),
					"hasNextPage": false,
				},
			})
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *liveOpenSandboxFixture) addHardened(ws, owner, publicID string, created time.Time) {
	f.mu.Lock()
	defer f.mu.Unlock()
	b := liveOpenSandboxBox{
		ID:      "os-" + publicID,
		Created: created.UTC(),
		Metadata: map[string]string{
			"bex.co/owner":              owner,
			agentsession.LabelWorkspace: ws,
			appv1alpha1.LabelRegime:     appv1alpha1.RegimeSandbox,
			"bex.co/network-policy":     string(sandbox.NetworkPolicyAllowAll),
			sessionegress.EgressLabel:   string(sandbox.NetworkPolicyAllowAll),
			appv1alpha1.LabelSandboxID:  publicID,
		},
	}
	b.Image.URI = "node:20"
	b.Status.State = "Running"
	f.boxes = append(f.boxes, b)
}

func (f *liveOpenSandboxFixture) listCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.listCalls
}

type liveGrantStore struct {
	mu sync.Mutex
	g  core.KeyGrant
}

func (g *liveGrantStore) APIKeyGrant(context.Context, string) (core.KeyGrant, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.g, nil
}

func (g *liveGrantStore) set(next core.KeyGrant) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.g = next
}

// fakeLokiServer implements Loki's /loki/api/v1/query_range endpoint so
// logs.NewLokiSource runs its real LogQL builder (including the sandbox=~"..."
// regex built from unexported q.sandboxes) and records every queried sandbox
// set without needing an external Loki container.
type fakeLokiServer struct {
	mu           sync.Mutex
	entries      []fakeLokiEntry
	queriedBoxes [][]string
	srv          *httptest.Server
}

type fakeLokiEntry struct {
	ns        string
	sandboxID string
	level     string
	at        time.Time
	msg       string
}

func newFakeLokiServer(t *testing.T) *fakeLokiServer {
	t.Helper()
	l := &fakeLokiServer{}
	l.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/loki/api/v1/query_range" {
			http.NotFound(w, r)
			return
		}
		q := r.URL.Query()
		logql := q.Get("query")
		ns := extractLogQLValue(logql, `namespace="`, `"`)
		boxes := extractLogQLSandboxes(logql)
		startNs := parseUnixNanoParam(q.Get("start"))
		endNs := parseUnixNanoParam(q.Get("end"))

		l.mu.Lock()
		l.queriedBoxes = append(l.queriedBoxes, slices.Clone(boxes))
		var streams []map[string]any
		for _, e := range l.entries {
			if e.ns != ns || !slices.Contains(boxes, e.sandboxID) {
				continue
			}
			ts := e.at.UnixNano()
			if startNs > 0 && ts < startNs {
				continue
			}
			if endNs > 0 && ts > endNs {
				continue
			}
			streams = append(streams, map[string]any{
				"stream": map[string]string{
					"namespace":       e.ns,
					logs.LabelSandbox: e.sandboxID,
					logs.LabelLevel:   e.level,
					logs.LabelType:    logs.LogTypeSandbox,
				},
				"values": [][]string{{fmt.Sprintf("%d", ts), e.msg}},
			})
		}
		l.mu.Unlock()

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status": "success",
			"data": map[string]any{
				"resultType": "streams",
				"result":     streams,
			},
		})
	}))
	t.Cleanup(l.srv.Close)
	return l
}

func (l *fakeLokiServer) add(ns, sandboxID, msg string, at time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.entries = append(l.entries, fakeLokiEntry{
		ns:        ns,
		sandboxID: sandboxID,
		level:     "info",
		at:        at.UTC(),
		msg:       msg,
	})
}

func (l *fakeLokiServer) resetQueries() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.queriedBoxes = nil
}

func (l *fakeLokiServer) queries() [][]string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Clone(l.queriedBoxes)
}

func extractLogQLValue(logql, prefix, suffix string) string {
	_, rest, ok := strings.Cut(logql, prefix)
	if !ok {
		return ""
	}
	val, _, ok := strings.Cut(rest, suffix)
	if !ok {
		return ""
	}
	return val
}

func extractLogQLSandboxes(logql string) []string {
	if exact := extractLogQLValue(logql, `sandbox="`, `"`); exact != "" {
		return []string{exact}
	}
	regex := extractLogQLValue(logql, `sandbox=~"`, `"`)
	if regex == "" {
		return nil
	}
	regex = strings.TrimPrefix(regex, "^(?:")
	regex = strings.TrimPrefix(regex, "^(")
	regex = strings.TrimSuffix(regex, ")$")
	regex = strings.TrimPrefix(regex, "^")
	regex = strings.TrimSuffix(regex, "$")
	parts := strings.Split(regex, "|")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func parseUnixNanoParam(raw string) int64 {
	var n int64
	for _, ch := range raw {
		if ch < '0' || ch > '9' {
			return 0
		}
		n = n*10 + int64(ch-'0')
	}
	return n
}

type apiRenderLog struct {
	ID        string `json:"id"`
	Message   string `json:"message"`
	Timestamp string `json:"timestamp"`
	Labels    []struct {
		Name  string `json:"name"`
		Value string `json:"value"`
	} `json:"labels"`
}

func (l apiRenderLog) label(name string) string {
	for _, lbl := range l.Labels {
		if lbl.Name == name {
			return lbl.Value
		}
	}
	return ""
}

type apiTailClient struct {
	transport string
	closeConn func()
	logs      chan apiRenderLog
	termErr   chan string
	wsCode    chan int
	done      chan struct{}
}

func openAPILiveTail(t *testing.T, baseURL, transport, path string) *apiTailClient {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	c := &apiTailClient{
		transport: transport,
		logs:      make(chan apiRenderLog, 64),
		termErr:   make(chan string, 4),
		wsCode:    make(chan int, 1),
		done:      make(chan struct{}),
	}
	switch transport {
	case "ndjson", "sse":
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+path, nil)
		if err != nil {
			cancel()
			t.Fatal(err)
		}
		if transport == "sse" {
			req.Header.Set("Accept", "text/event-stream")
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			cancel()
			t.Fatalf("%s GET %s: %v", transport, path, err)
		}
		if resp.StatusCode != http.StatusOK {
			body, _ := io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			cancel()
			t.Fatalf("%s GET %s = %d %s, want 200", transport, path, resp.StatusCode, body)
		}
		c.closeConn = func() {
			cancel()
			_ = resp.Body.Close()
		}
		go func() {
			defer close(c.done)
			defer resp.Body.Close()
			sc := bufio.NewScanner(resp.Body)
			pendingErr := false
			for sc.Scan() {
				line := sc.Text()
				if transport == "sse" {
					if line == "event: error" {
						pendingErr = true
						continue
					}
					data, ok := strings.CutPrefix(line, "data: ")
					if !ok {
						continue
					}
					if pendingErr {
						pendingErr = false
						var msg string
						if json.Unmarshal([]byte(data), &msg) == nil {
							c.termErr <- msg
						} else {
							c.termErr <- data
						}
						continue
					}
					var l apiRenderLog
					if json.Unmarshal([]byte(data), &l) == nil {
						c.logs <- l
					}
					continue
				}
				if strings.TrimSpace(line) == "" {
					continue
				}
				var errObj struct {
					Error string `json:"error"`
				}
				if json.Unmarshal([]byte(line), &errObj) == nil && errObj.Error != "" {
					c.termErr <- errObj.Error
					continue
				}
				var l apiRenderLog
				if json.Unmarshal([]byte(line), &l) == nil {
					c.logs <- l
				}
			}
		}()
	case "ws":
		wsURL := "ws" + strings.TrimPrefix(baseURL, "http") + path
		conn, resp, err := websocket.DefaultDialer.Dial(wsURL, nil)
		if err != nil {
			cancel()
			t.Fatalf("ws GET %s: dial failed (%v): %v", path, resp, err)
		}
		c.closeConn = func() {
			cancel()
			_ = conn.Close()
		}
		go func() {
			defer close(c.done)
			defer conn.Close()
			for {
				_, payload, err := conn.ReadMessage()
				if err != nil {
					var ce *websocket.CloseError
					if errors.As(err, &ce) {
						c.wsCode <- ce.Code
					}
					return
				}
				var l apiRenderLog
				if json.Unmarshal(payload, &l) == nil {
					if strings.HasPrefix(l.Message, "==> ") {
						c.termErr <- strings.TrimPrefix(l.Message, "==> ")
						continue
					}
					c.logs <- l
				}
			}
		}()
	default:
		cancel()
		t.Fatalf("unknown transport %q", transport)
	}
	t.Cleanup(c.closeConn)
	return c
}

func (c *apiTailClient) nextLog(t *testing.T) apiRenderLog {
	t.Helper()
	select {
	case l := <-c.logs:
		return l
	case <-c.done:
		t.Fatalf("%s closed before delivering next log", c.transport)
		return apiRenderLog{}
	case <-time.After(5 * time.Second):
		t.Fatalf("%s timed out waiting for next log", c.transport)
		return apiRenderLog{}
	}
}

func (c *apiTailClient) expectEnded(t *testing.T, wantSubstr string) {
	t.Helper()
	select {
	case <-c.done:
	case <-time.After(5 * time.Second):
		t.Fatalf("%s stream did not close", c.transport)
	}
	select {
	case msg := <-c.termErr:
		if wantSubstr != "" && !strings.Contains(msg, wantSubstr) {
			t.Errorf("%s terminal error = %q, want substring %q", c.transport, msg, wantSubstr)
		}
	default:
		t.Errorf("%s stream closed without terminal error frame", c.transport)
	}
	if c.transport == "ws" {
		select {
		case code := <-c.wsCode:
			if code != logs.CloseTailRefused {
				t.Errorf("ws close code = %d, want CloseTailRefused (%d)", code, logs.CloseTailRefused)
			}
		default:
			t.Errorf("ws closed without CloseTailRefused (%d)", logs.CloseTailRefused)
		}
	}
}

type apiFakeWorkspace map[string]string

func (w apiFakeWorkspace) Tenant(_ context.Context, id core.Identity) (string, bool) {
	ws, ok := w[id.Subject]
	return ws, ok
}

func (w apiFakeWorkspace) IsMember(_ context.Context, id core.Identity, tenantID string) (bool, error) {
	return w[id.Subject] == tenantID, nil
}

func waitUntil(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("condition never held")
		}
		time.Sleep(15 * time.Millisecond)
	}
}

// TestSandboxLogsLiveTailWithRealSandboxResolver wires the real sandbox.Service
// resolver (sandboxLogSource) into logs.Service behind GET /v1/logs/subscribe
// across WebSocket, SSE (including the dashboard Logs tab's ownerId + sandbox
// query shape), and NDJSON, proving w36/008 end to end:
//   - after an Admin->Developer demotion behind a stale positive cache, a named
//     tail of another member's sandbox ends and an unfiltered group tail stops
//     delivering the hidden sandbox by the next check while continuing to stream
//     the caller's own sandboxes;
//   - a newly visible sandbox joins an open unfiltered group tail;
//   - revoking the log grant (role can_view_logs or scoped API key grant) ends
//     the stream;
//   - deleting the group ends the stream; and
//   - growing a refreshed group past 100 sandboxes ends the unfiltered tail
//     before querying the log store.
func TestSandboxLogsLiveTailWithRealSandboxResolver(t *testing.T) {
	const (
		ws      = "tea-d4b2c0j5lhkc73a1b2c0"
		adminID = "id-admin"
		otherID = "id-other"
	)
	ns := store.SandboxNamespace(ws)
	transports := []string{"ws", "sse", "ndjson"}

	setup := func(t *testing.T, caller core.Identity) (
		srvURL string,
		groupID string,
		sbxAdmin string,
		sbxOther string,
		checker *mutableFreshChecker,
		grants *liveGrantStore,
		groups *liveSandboxGroupStore,
		osFix *liveOpenSandboxFixture,
		loki *fakeLokiServer,
	) {
		t.Helper()
		checker = newMutableFreshChecker()
		grants = &liveGrantStore{g: core.AllKeyGrant()}
		groups = newLiveSandboxGroupStore()
		groupID = groups.addGroup(ws, "live-group")
		osFix = newLiveOpenSandboxFixture(t)
		loki = newFakeLokiServer(t)

		sbxAdmin = ids.New(ids.Sandbox)
		sbxOther = ids.New(ids.Sandbox)
		now := time.Now().UTC()
		osFix.addHardened(ws, adminID, sbxAdmin, now.Add(-5*time.Second))
		osFix.addHardened(ws, otherID, sbxOther, now.Add(-4*time.Second))
		groups.bindMember(ws, groupID, sbxAdmin)
		groups.bindMember(ws, groupID, sbxOther)

		base := &core.Base{
			Authz:     checker,
			Workspace: apiFakeWorkspace{adminID: ws, otherID: ws, caller.Subject: ws},
			KeyGrants: grants,
		}
		sbSvc := &sandbox.Service{
			Base:   base,
			Client: sandbox.NewClient(osFix.srv.URL),
			Groups: groups,
		}
		logsSvc := &logs.Service{
			Base:                  base,
			History:               logs.NewLokiSource(loki.srv.URL, loki.srv.Client()),
			Sandboxes:             sandboxLogSource{sbSvc},
			RequestPollInterval:   15 * time.Millisecond,
			RevalidateInterval:    35 * time.Millisecond,
			TailHeartbeatInterval: time.Hour,
		}
		mux := http.NewServeMux()
		logsSvc.RegisterREST(mux)
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			mux.ServeHTTP(w, r.WithContext(core.WithIdentity(r.Context(), caller)))
		}))
		t.Cleanup(srv.Close)
		return srv.URL, groupID, sbxAdmin, sbxOther, checker, grants, groups, osFix, loki
	}

	adminSession := core.Identity{Subject: adminID, Method: "session"}

	// 1. Demotion on named tail (including dashboard Logs tab SSE with ownerId)
	// ends the stream cleanly across WS, SSE, and NDJSON.
	for _, transport := range transports {
		t.Run("demotion-named-tail/"+transport, func(t *testing.T) {
			srvURL, groupID, _, sbxOther, checker, _, _, _, loki := setup(t, adminSession)
			t0 := time.Now().UTC()
			loki.add(ns, sbxOther, "other-before-demotion", t0)
			startParam := url.QueryEscape(t0.Add(-time.Second).Format(time.RFC3339))

			// Exercise the dashboard Logs tab's exact query parameters on SSE (ownerId + sandbox).
			path := fmt.Sprintf("/v1/logs/subscribe?resource=%s&ownerId=%s&sandbox=%s&startTime=%s",
				groupID, ws, sbxOther, startParam)
			tail := openAPILiveTail(t, srvURL, transport, path)
			if l := tail.nextLog(t); l.Message != "other-before-demotion" || l.label(logs.LabelSandbox) != sbxOther {
				t.Fatalf("%s initial = %+v, want other-before-demotion", transport, l)
			}

			// Demote Admin to Developer behind a stale positive cache on can_manage.
			checker.setFresh(core.RelCanManage, false)
			tail.expectEnded(t, "sandbox not found")
		})
	}

	// 2. Demotion on unfiltered group tail stops delivering the hidden sandbox
	// by the next check while continuing to deliver the caller's own sandboxes,
	// AND a newly started visible sandbox joins the same open group tail.
	for _, transport := range transports {
		t.Run("demotion-and-discovery-group-tail/"+transport, func(t *testing.T) {
			srvURL, groupID, sbxAdmin, sbxOther, checker, _, groups, osFix, loki := setup(t, adminSession)
			t0 := time.Now().UTC()
			loki.add(ns, sbxAdmin, "admin-initial", t0)
			loki.add(ns, sbxOther, "other-initial", t0.Add(time.Millisecond))
			startParam := url.QueryEscape(t0.Add(-time.Second).Format(time.RFC3339))

			tail := openAPILiveTail(t, srvURL, transport,
				fmt.Sprintf("/v1/logs/subscribe?resource=%s&startTime=%s", groupID, startParam))
			seen := map[string]bool{}
			for range 2 {
				seen[tail.nextLog(t).Message] = true
			}
			if !seen["admin-initial"] || !seen["other-initial"] {
				t.Fatalf("%s initial = %v, want both admin-initial and other-initial", transport, seen)
			}

			// Demote Admin to Developer (stale positive cache on can_manage) and
			// start a brand-new sandbox owned by adminID in the same group.
			sbxJoined := ids.New(ids.Sandbox)
			osFix.addHardened(ws, adminID, sbxJoined, time.Now().UTC())
			groups.bindMember(ws, groupID, sbxJoined)
			beforeLists := osFix.listCount()
			checker.setFresh(core.RelCanManage, false)
			// Wait for two fresh reloads so the main loop has adopted the refreshed slice.
			waitUntil(t, func() bool { return osFix.listCount() >= beforeLists+2 })
			loki.resetQueries()

			tAfter := time.Now().UTC().Add(50 * time.Millisecond)
			loki.add(ns, sbxOther, "other-after-demotion", tAfter)
			loki.add(ns, sbxAdmin, "admin-after-demotion", tAfter.Add(time.Millisecond))
			loki.add(ns, sbxJoined, "joined-new-sandbox", tAfter.Add(2*time.Millisecond))

			gotMsgs := map[string]apiRenderLog{}
			for len(gotMsgs) < 2 {
				l := tail.nextLog(t)
				if l.Message == "other-after-demotion" || l.label(logs.LabelSandbox) == sbxOther {
					t.Fatalf("%s delivered hidden sandbox %s after demotion: %+v", transport, sbxOther, l)
				}
				gotMsgs[l.Message] = l
			}
			if gotMsgs["admin-after-demotion"].label(logs.LabelSandbox) != sbxAdmin ||
				gotMsgs["joined-new-sandbox"].label(logs.LabelSandbox) != sbxJoined ||
				gotMsgs["joined-new-sandbox"].label("resource") != groupID {
				t.Errorf("%s post-refresh logs = %+v", transport, gotMsgs)
			}
			for _, q := range loki.queries() {
				if slices.Contains(q, sbxOther) {
					t.Errorf("%s queried hidden sandbox %s in Loki after demotion: %v", transport, sbxOther, q)
				}
			}
		})
	}

	// 3. Revoking can_view_logs behind a stale positive cache ends the stream
	// across WS, SSE, and NDJSON.
	for _, transport := range transports {
		t.Run("revoke-log-permission/"+transport, func(t *testing.T) {
			srvURL, groupID, sbxAdmin, _, checker, _, _, _, loki := setup(t, adminSession)
			t0 := time.Now().UTC()
			loki.add(ns, sbxAdmin, "before-revoke", t0)
			startParam := url.QueryEscape(t0.Add(-time.Second).Format(time.RFC3339))

			tail := openAPILiveTail(t, srvURL, transport,
				fmt.Sprintf("/v1/logs/subscribe?resource=%s&startTime=%s", groupID, startParam))
			if l := tail.nextLog(t); l.Message != "before-revoke" {
				t.Fatalf("%s initial = %+v", transport, l)
			}
			checker.setFresh(core.RelCanViewLogs, false)
			tail.expectEnded(t, "forbidden")
		})
	}

	// 4. Revoking the scoped API key's log or sandbox-history grant ends the stream.
	for _, revoked := range []struct {
		name    string
		entries []string
	}{
		{"drop-sandboxes-history", []string{"monitoring:read"}},
		{"drop-monitoring-logs", []string{"sandboxes:read"}},
	} {
		t.Run("revoke-key-grant/"+revoked.name, func(t *testing.T) {
			keyCaller := core.Identity{Subject: adminID, ClientID: "key-w36008", Method: core.MethodOAuth2}
			srvURL, groupID, sbxAdmin, _, _, grants, _, _, loki := setup(t, keyCaller)
			t0 := time.Now().UTC()
			loki.add(ns, sbxAdmin, "before-key-revoke", t0)
			startParam := url.QueryEscape(t0.Add(-time.Second).Format(time.RFC3339))

			tail := openAPILiveTail(t, srvURL, "ws",
				fmt.Sprintf("/v1/logs/subscribe?resource=%s&startTime=%s", groupID, startParam))
			if l := tail.nextLog(t); l.Message != "before-key-revoke" {
				t.Fatalf("initial = %+v", l)
			}
			grants.set(core.KeyGrantFromEntries(revoked.entries))
			tail.expectEnded(t, "API key")
		})
	}

	// 5. Deleting the group ends the stream across WS, SSE, and NDJSON.
	for _, transport := range transports {
		t.Run("delete-group/"+transport, func(t *testing.T) {
			srvURL, groupID, sbxAdmin, _, _, _, groups, _, loki := setup(t, adminSession)
			t0 := time.Now().UTC()
			loki.add(ns, sbxAdmin, "before-delete", t0)
			startParam := url.QueryEscape(t0.Add(-time.Second).Format(time.RFC3339))

			tail := openAPILiveTail(t, srvURL, transport,
				fmt.Sprintf("/v1/logs/subscribe?resource=%s&startTime=%s", groupID, startParam))
			if l := tail.nextLog(t); l.Message != "before-delete" {
				t.Fatalf("%s initial = %+v", transport, l)
			}
			groups.deleteGroup(groupID)
			tail.expectEnded(t, "sandbox group not found")
		})
	}

	// 6. Growing a refreshed group past 100 sandboxes ends the unfiltered tail
	// with too_many_resources before querying Loki with >100 sandboxes.
	for _, transport := range transports {
		t.Run("grow-past-100-limit/"+transport, func(t *testing.T) {
			srvURL, groupID, sbxAdmin, _, _, _, groups, osFix, loki := setup(t, adminSession)
			t0 := time.Now().UTC()
			loki.add(ns, sbxAdmin, "before-overflow", t0)
			startParam := url.QueryEscape(t0.Add(-time.Second).Format(time.RFC3339))

			tail := openAPILiveTail(t, srvURL, transport,
				fmt.Sprintf("/v1/logs/subscribe?resource=%s&startTime=%s", groupID, startParam))
			if l := tail.nextLog(t); l.Message != "before-overflow" {
				t.Fatalf("%s initial = %+v", transport, l)
			}
			now := time.Now().UTC()
			for range 100 {
				id := ids.New(ids.Sandbox)
				osFix.addHardened(ws, adminID, id, now)
				groups.bindMember(ws, groupID, id)
			}
			tail.expectEnded(t, "at most 100")
			for _, q := range loki.queries() {
				if len(q) > 100 {
					t.Errorf("%s queried Loki with %d sandboxes (> 100 limit)", transport, len(q))
				}
			}
		})
	}
}
