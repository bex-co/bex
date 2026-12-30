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
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/sandboxexec"
	"github.com/bex-co/bex/lego/backend/internal/sessionegress"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway/gatewaytest"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// fakeBox is one sandbox in fakeOpenSandbox. A pause or resume moves it into
// the in-flight phase, and it settles on the next read, as the real server's
// Pausing→Paused and Resuming→Running transitions do.
type fakeBox struct {
	state, next string
	delay       int    // reads before next takes effect
	stuck       bool   // never settle (a resume that hangs)
	afterResume string // where a resume settles; default Running
	lag         bool   // a resume is accepted (202) but the box keeps reading Paused until the test moves it
	metadata    map[string]string
	created     time.Time
	expires     *time.Time // BatchSandbox spec.expireTime; nil = no timeout
	image       string     // the create's image URI
	env         map[string]string
	entrypoint  []string
	volumes     []osVolume // the create's storage mounts (w6/m888)
	// transitioned is when the box reached its state, as bex's patched server
	// reads it off the BatchSandbox's condition; nil answers the creation
	// time, as upstream's server does for every state.
	transitioned *time.Time
	// reason is why it is in that state, as the server words it.
	reason string
}

// fakeOpenSandbox is a stateful OpenSandbox lifecycle server for the idle
// suspension flows: list/get/pause/resume with the real server's 202/409
// answers, plus the metadata merge patch and renew-expiration (409 for a
// sandbox without an expiry) the lifetime stamps use.
type fakeOpenSandbox struct {
	t           *testing.T
	mu          sync.Mutex
	boxes       map[string]*fakeBox
	calls       []string
	listCalls   int
	writes      []string // ordered mutating calls (patch/renew/pause/resume/terminate)
	renewals    []string // "<id> <expiresAt>", in order
	pauseOK     bool
	pauseStatus int
	patchOK     bool
	renewStatus int

	// Create (w22/m311): POST /sandboxes adds a Running box carrying the request's
	// metadata. createDelay slows it (outside the lock, like a real pod start),
	// createStatus/createBody make it fail.
	nextID       int
	createDelay  time.Duration
	createStatus int
	createBody   string
	// createLost makes a create add its box and then end the connection
	// before the answer, as replacing the server's pod does (w3/m405).
	createLost bool
	// createListed and createReady hold a create as the real server's
	// synchronous create does while a large image pulls (w22/m791): until
	// createListed closes OpenSandbox lists nothing, then the box is listed
	// Pending until createReady closes. readyStatus/readyBody then fail it
	// instead, deleting the box, as the server does on its pod-ready timeout;
	// a box that failed or that a terminate deleted meanwhile fails the same
	// way. One that runs already answers the state it is in, suspended too
	// (deploy/opensandbox/patches/server-create-suspended.py).
	createListed, createReady chan struct{}
	readyStatus               int
	readyBody                 string
	// resumeStatus, when set, is what a resume answers instead of accepting it (a
	// failing runtime).
	resumeStatus int
	// resumeImages is each image a resume request named, in order. OpenSandbox
	// resumes a BatchSandbox from its own committed root filesystem, so bex
	// sends none; a resume that named one would boot the sandbox from it, and
	// the fake does (w22/m447).
	resumeImages []string
	// resumeHeld, when set (holdResumes), holds every resume request until it
	// closes, after sending the request's sandbox id on resumeArrived, so two
	// wakers of one sandbox both reach OpenSandbox before either is answered.
	resumeHeld    chan struct{}
	resumeArrived chan string
	// resumesAccepted counts the resumes answered 202.
	resumesAccepted int
	// terminateStatus, when set, is what a terminate answers instead of
	// removing the box (an OpenSandbox outage, w2/m359).
	terminateStatus int

	// Snapshots (w32/m285): POST /sandboxes/{id}/snapshots records a capture
	// in Creating, which a test settles (settleCapture); GET and DELETE
	// /snapshots/{id} read and delete it, and a delete is refused while it is
	// Creating, as the real server's are. captureStatus, when set, is what a
	// capture answers instead of accepting it.
	captures      map[string]*fakeCapture
	nextCapture   int
	captureStatus int
}

// fakeCapture is one OpenSandbox snapshot: a commit of a running sandbox.
// reason is its status.reason once it settles.
type fakeCapture struct {
	sandbox, name, state, reason string
}

func newFakeOpenSandbox(t *testing.T) (*fakeOpenSandbox, *Client) {
	f := &fakeOpenSandbox{t: t, boxes: map[string]*fakeBox{}, pauseOK: true, patchOK: true}
	srv := httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(srv.Close)
	return f, NewClient(srv.URL)
}

// add registers an ordinary sandbox owned by id-a in tea-a.
func (f *fakeOpenSandbox) add(id, state string, created time.Time, idle string, extra map[string]string) {
	md := map[string]string{
		metadataOwner: "id-a", metadataWorkspace: "tea-a", metadataRegime: metadataSandboxRegime,
		metadataNetworkPolicy: string(NetworkPolicyDenyAll), metadataComputeWeight: "553", metadataPlan: "starter",
	}
	if idle != "" {
		md[metadataIdleTimeout] = idle
	}
	for k, v := range extra {
		md[k] = v
	}
	box := &fakeBox{state: state, metadata: md, created: created}
	if timeout := timeoutFromMetadata(md[metadataTimeout]); timeout > 0 {
		exp := created.Add(time.Duration(timeout) * time.Second)
		box.expires = &exp
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.boxes[id] = box
}

func (f *fakeOpenSandbox) box(id string) fakeBox {
	f.mu.Lock()
	defer f.mu.Unlock()
	b := *f.boxes[id]
	b.metadata = maps.Clone(b.metadata)
	return b
}

func (f *fakeOpenSandbox) renewCalls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.renewals)
}

func (f *fakeOpenSandbox) state(id string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.boxes[id].state
}

func (f *fakeOpenSandbox) set(id string, mutate func(*fakeBox)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	mutate(f.boxes[id])
}

func (f *fakeOpenSandbox) lifecycleCalls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.calls)
}

// holdResumes holds every resume request from now on until release, sending
// each one's sandbox id on arrived as it comes in.
func (f *fakeOpenSandbox) holdResumes() (arrived <-chan string, release func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	held, in := make(chan struct{}), make(chan string, 8)
	f.resumeHeld, f.resumeArrived = held, in
	return in, sync.OnceFunc(func() { close(held) })
}

func (f *fakeOpenSandbox) writeOrder() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.writes)
}

func (f *fakeOpenSandbox) view(id string, b *fakeBox) osSandbox {
	created := b.created
	out := osSandbox{ID: id, Metadata: b.metadata, Created: &created}
	// The real server answers each sandbox's image, as created (w3/m367's
	// image_in_use check reads it from the list).
	out.Image.URI = b.image
	out.Status.State, out.Status.Reason = b.state, b.reason
	out.Status.LastTransitionAt = created.Format(time.RFC3339Nano)
	if b.transitioned != nil {
		out.Status.LastTransitionAt = b.transitioned.Format(time.RFC3339Nano)
	}
	return out
}

// create serves POST /sandboxes.
func (f *fakeOpenSandbox) create(w http.ResponseWriter, r *http.Request) {
	var body createRequest
	_ = json.NewDecoder(r.Body).Decode(&body)
	f.mu.Lock()
	delay, status, failure := f.createDelay, f.createStatus, f.createBody
	listed, ready := f.createListed, f.createReady
	f.mu.Unlock()
	if delay > 0 {
		time.Sleep(delay)
	}
	if listed != nil {
		<-listed
	}
	if status != 0 {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(failure))
		return
	}
	f.mu.Lock()
	f.nextID++
	id := fmt.Sprintf("os-new-%d", f.nextID)
	box := &fakeBox{state: "Running", metadata: maps.Clone(body.Metadata), created: time.Now(), image: body.Image.URI, env: maps.Clone(body.Env), entrypoint: slices.Clone(body.Entrypoint), volumes: slices.Clone(body.Volumes)}
	f.boxes[id] = box
	f.calls = append(f.calls, "create "+id)
	if ready != nil {
		box.state = "Pending"
	}
	f.mu.Unlock()
	if ready != nil {
		<-ready
		f.mu.Lock()
		_, alive := f.boxes[id]
		status, failure = f.readyStatus, f.readyBody
		if !alive || (status == 0 && box.state == "Failed") {
			status, failure = http.StatusGatewayTimeout, podReadyTimeoutCode
		}
		switch {
		case status != 0:
			delete(f.boxes, id)
		case box.state == "Pending":
			box.state = "Running"
		}
		f.mu.Unlock()
		if status != 0 {
			w.WriteHeader(status)
			_, _ = w.Write([]byte(failure))
			return
		}
	}
	f.mu.Lock()
	lost, answer := f.createLost, osSandbox{ID: id}
	answer.Status = f.view(id, box).Status
	f.mu.Unlock()
	if lost {
		conn, _, err := w.(http.Hijacker).Hijack()
		if err != nil {
			f.t.Errorf("hijack the create: %v", err)
			return
		}
		// A cut answer, and not only a close: the race detector then sees that
		// what the test did before it comes first.
		_, _ = conn.Write([]byte("HTTP/1.1 201 Created\r\n"))
		_ = conn.Close()
		return
	}
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(answer)
}

// count is how many boxes are in one of the states.
func (f *fakeOpenSandbox) count(states ...string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, b := range f.boxes {
		if slices.Contains(states, b.state) {
			n++
		}
	}
	return n
}

// idOf is the substrate id of the box stamped with a public sandbox id.
func (f *fakeOpenSandbox) idOf(public string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	for id, b := range f.boxes {
		if b.metadata[metadataPublicID] == public {
			return id
		}
	}
	return ""
}

func (f *fakeOpenSandbox) serve(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost && r.URL.Path == "/sandboxes" {
		f.create(w, r)
		return
	}
	if strings.HasPrefix(r.URL.Path, "/snapshots/") {
		f.serveCapture(w, r, strings.TrimPrefix(r.URL.Path, "/snapshots/"))
		return
	}
	if id, ok := strings.CutSuffix(strings.TrimPrefix(r.URL.Path, "/sandboxes/"), "/resume"); ok && r.Method == http.MethodPost {
		f.mu.Lock()
		held, arrived := f.resumeHeld, f.resumeArrived
		f.mu.Unlock()
		if held != nil {
			arrived <- id
			<-held
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	path := strings.TrimPrefix(r.URL.Path, "/sandboxes")
	if r.Method == http.MethodGet && path == "" {
		f.listCalls++
		out := []osSandbox{}
		for _, id := range slices.Sorted(maps.Keys(f.boxes)) {
			out = append(out, f.view(id, f.boxes[id]))
		}
		// More than one page (a group at Pro's 5,000 sandboxes) is answered
		// in OpenSandbox's paged shape, which the client needs to read it all.
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		size, _ := strconv.Atoi(r.URL.Query().Get("pageSize"))
		if size > 0 && len(out) > size {
			from := min(max(page-1, 0)*size, len(out))
			to := min(from+size, len(out))
			_ = json.NewEncoder(w).Encode(map[string]any{
				"items":      out[from:to],
				"pagination": listPagination{TotalItems: len(out), HasNextPage: to < len(out)},
			})
			return
		}
		_ = json.NewEncoder(w).Encode(out)
		return
	}
	parts := strings.Split(strings.TrimPrefix(path, "/"), "/")
	b, ok := f.boxes[parts[0]]
	if !ok {
		http.NotFound(w, r)
		return
	}
	switch {
	case r.Method == http.MethodGet && len(parts) == 1:
		switch {
		case b.next == "" || b.stuck:
		case b.delay > 0:
			b.delay--
		default:
			b.state, b.next = b.next, ""
		}
		_ = json.NewEncoder(w).Encode(f.view(parts[0], b))
	case r.Method == http.MethodPost && len(parts) == 2 && parts[1] == "pause":
		f.calls = append(f.calls, "pause "+parts[0])
		f.writes = append(f.writes, "pause "+parts[0])
		if f.pauseStatus != 0 {
			w.WriteHeader(f.pauseStatus)
			return
		}
		if !f.pauseOK {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		if b.state != "Running" {
			w.WriteHeader(http.StatusConflict)
			return
		}
		b.state, b.next = "Pausing", "Paused"
		w.WriteHeader(http.StatusAccepted)
	case r.Method == http.MethodPost && len(parts) == 2 && parts[1] == "snapshots":
		f.calls = append(f.calls, "snapshot "+parts[0])
		if f.captureStatus != 0 {
			w.WriteHeader(f.captureStatus)
			return
		}
		if b.state != "Running" {
			w.WriteHeader(http.StatusConflict)
			return
		}
		var body struct {
			Name string `json:"name"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		f.nextCapture++
		id := fmt.Sprintf("%08x-0000-4000-8000-%012x", f.nextCapture, f.nextCapture)
		if f.captures == nil {
			f.captures = map[string]*fakeCapture{}
		}
		f.captures[id] = &fakeCapture{sandbox: parts[0], name: body.Name, state: osSnapshotCreating}
		w.WriteHeader(http.StatusAccepted)
		_, _ = fmt.Fprintf(w, `{"id":%q,"sandboxId":%q,"name":%q,"status":{"state":"Creating"}}`, id, parts[0], body.Name)
	case r.Method == http.MethodPost && len(parts) == 2 && parts[1] == "resume":
		f.calls = append(f.calls, "resume "+parts[0])
		f.writes = append(f.writes, "resume "+parts[0])
		var named struct {
			Image struct {
				URI string `json:"uri"`
			} `json:"image"`
		}
		if r.Body != nil {
			_ = json.NewDecoder(r.Body).Decode(&named)
		}
		if named.Image.URI != "" {
			f.resumeImages = append(f.resumeImages, named.Image.URI)
			b.image = named.Image.URI
		}
		if f.resumeStatus != 0 {
			w.WriteHeader(f.resumeStatus)
			return
		}
		if b.state != "Paused" {
			w.WriteHeader(http.StatusConflict)
			return
		}
		f.resumesAccepted++
		if b.lag {
			w.WriteHeader(http.StatusAccepted) // accepted, but the list still reads Paused
			return
		}
		b.state, b.next = "Resuming", "Running"
		if b.afterResume != "" {
			b.next = b.afterResume
		}
		w.WriteHeader(http.StatusAccepted)
	case r.Method == http.MethodDelete && len(parts) == 1:
		f.calls = append(f.calls, "terminate "+parts[0])
		if f.terminateStatus != 0 {
			w.WriteHeader(f.terminateStatus)
			return
		}
		delete(f.boxes, parts[0])
		w.WriteHeader(http.StatusNoContent)
	case r.Method == http.MethodPatch && len(parts) == 2 && parts[1] == "metadata":
		f.writes = append(f.writes, "patch "+parts[0])
		if !f.patchOK {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		var patch map[string]string
		if err := json.NewDecoder(r.Body).Decode(&patch); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		maps.Copy(b.metadata, patch)
		_ = json.NewEncoder(w).Encode(f.view(parts[0], b))
	case r.Method == http.MethodPost && len(parts) == 2 && parts[1] == "renew-expiration":
		f.writes = append(f.writes, "renew "+parts[0])
		if f.renewStatus != 0 {
			w.WriteHeader(f.renewStatus)
			return
		}
		var body struct {
			ExpiresAt time.Time `json:"expiresAt"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if b.expires == nil {
			w.WriteHeader(http.StatusConflict) // no automatic expiration
			return
		}
		f.renewals = append(f.renewals, parts[0]+" "+body.ExpiresAt.UTC().Format(time.RFC3339))
		b.expires = &body.ExpiresAt
		_ = json.NewEncoder(w).Encode(body)
	default:
		http.NotFound(w, r)
	}
}

// serveCapture serves GET and DELETE /snapshots/{id}.
func (f *fakeOpenSandbox) serveCapture(w http.ResponseWriter, r *http.Request, id string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	c, ok := f.captures[id]
	if !ok {
		http.NotFound(w, r)
		return
	}
	switch r.Method {
	case http.MethodGet:
		reason := c.reason
		if reason == "" {
			reason = "r"
		}
		_, _ = fmt.Fprintf(w, `{"id":%q,"sandboxId":%q,"name":%q,"status":{"state":%q,"reason":%q,"message":"m"}}`, id, c.sandbox, c.name, c.state, reason)
	case http.MethodDelete:
		f.calls = append(f.calls, "delete snapshot "+id)
		if c.state == osSnapshotCreating {
			w.WriteHeader(http.StatusConflict)
			return
		}
		delete(f.captures, id)
		w.WriteHeader(http.StatusNoContent)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

// settleCapture moves a capture to state (osSnapshotReady or osSnapshotFailed).
func (f *fakeOpenSandbox) settleCapture(id, state string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.captures[id].state = state
}

// failCapture fails a capture with the server's reason.
func (f *fakeOpenSandbox) failCapture(id, reason string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.captures[id].state, f.captures[id].reason = osSnapshotFailed, reason
}

// captureIDs is the captures the server still holds.
func (f *fakeOpenSandbox) captureIDs() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Sorted(maps.Keys(f.captures))
}

// fakeActivity mirrors store.PGStore's sandbox_activity semantics in memory.
type fakeActivity struct {
	mu      sync.Mutex
	last    map[string]time.Time
	claims  map[string]time.Time
	touches map[string]int
	pruned  []string
}

func newFakeActivity() *fakeActivity {
	return &fakeActivity{last: map[string]time.Time{}, claims: map[string]time.Time{}, touches: map[string]int{}}
}

func (f *fakeActivity) TouchSandboxActivity(_ context.Context, ws, id string, at time.Time) (*time.Time, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	k := ws + "/" + id
	f.touches[k]++
	if at.After(f.last[k]) {
		f.last[k] = at
	}
	if c, ok := f.claims[k]; ok {
		return &c, nil
	}
	return nil, nil
}

func (f *fakeActivity) ClaimSandboxIdleSuspend(_ context.Context, ws, id string, since, cutoff, now, staleBefore time.Time) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	k := ws + "/" + id
	if _, ok := f.last[k]; !ok {
		f.last[k] = since
	}
	if f.last[k].After(cutoff) {
		return false, nil
	}
	if c, ok := f.claims[k]; ok && !c.Before(staleBefore) {
		return false, nil
	}
	f.claims[k] = now
	return true, nil
}

func (f *fakeActivity) ClearSandboxSuspendClaim(_ context.Context, ws, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.claims, ws+"/"+id)
	return nil
}

func (f *fakeActivity) PruneSandboxActivity(_ context.Context, ws string, live []string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pruned = slices.Clone(live)
	return nil
}

func (f *fakeActivity) touchCount(id string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.touches["tea-a/"+id]
}

func (f *fakeActivity) lastActivity(id string) time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.last["tea-a/"+id]
}

func (f *fakeActivity) claimed(id string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	_, ok := f.claims["tea-a/"+id]
	return ok
}

type idleFixture struct {
	os       *fakeOpenSandbox
	activity *fakeActivity
	meter    *fakeMeterStore
	svc      *Service
	sweeper  *IdleSuspender
	now      time.Time
	gwStates []string   // the sandbox's state each time the exec gateway was dialed
	gwArgv   [][]string // the argv of each command the exec gateway was asked to run
	mu       sync.Mutex
	// clientGone ends each command's stream before its exit, as when its
	// client left while it runs (commands_test.go).
	clientGone bool
	// The command registry probe's answer (commands_test.go): its stdout and
	// exit code, and the ids each probe asked about.
	probeOut     string
	probeExit    int
	probeAsked   [][]string
	probeSubject string
	// The command stop's answer (execution_stop_test.go): its stdout and exit
	// code, or stopRaw as the gateway's whole event stream; each stop's
	// grace, wait and execution id, and the subject it ran under.
	stopOut     string
	stopExit    int
	stopRaw     string
	stopAsked   [][]string
	stopSubject string
}

func newIdleFixture(t *testing.T) *idleFixture {
	t.Helper()
	f := &idleFixture{activity: newFakeActivity(), meter: &fakeMeterStore{keys: []store.SandboxTenantKey{{WorkspaceID: "tea-a", APIKey: "key-a"}}}}
	f.now = time.Date(2026, 11, 7, 12, 0, 0, 0, time.UTC)
	var client *Client
	f.os, client = newFakeOpenSandbox(t)
	secret := []byte("idle-exec-secret")
	gw := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/sandbox-files") {
			// File transfers: the ticket path is covered by file_connect_test.
			w.WriteHeader(http.StatusNoContent)
			return
		}
		// Tickets are minted on the fixture's clock.
		claims, err := sandboxexec.Verify(secret, r.Header.Get(sandboxexec.TicketHeader), f.now)
		if err != nil {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		f.mu.Lock()
		if len(claims.Command) > 4 && claims.Command[2] == commandProbe {
			f.probeAsked = append(f.probeAsked, slices.Clone(claims.Command[5:]))
			f.probeSubject = claims.Subject
			out, code := f.probeOut, f.probeExit
			f.mu.Unlock()
			data, _ := json.Marshal(map[string]string{"stream": "stdout", "data": out})
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = fmt.Fprintf(w, "event: output\ndata: %s\n\nevent: exit\ndata: {\"exit_code\":%d}\n\n", data, code)
			return
		}
		if len(claims.Command) > 7 && claims.Command[2] == commandStop {
			f.stopAsked = append(f.stopAsked, slices.Clone(claims.Command[5:]))
			f.stopSubject = claims.Subject
			out, code, raw := f.stopOut, f.stopExit, f.stopRaw
			f.mu.Unlock()
			w.Header().Set("Content-Type", "text/event-stream")
			if raw != "" {
				_, _ = w.Write([]byte(raw))
				return
			}
			data, _ := json.Marshal(map[string]string{"stream": "stdout", "data": out})
			_, _ = fmt.Fprintf(w, "event: output\ndata: %s\n\nevent: exit\ndata: {\"exit_code\":%d}\n\n", data, code)
			return
		}
		f.gwStates = append(f.gwStates, f.os.state(claims.SandboxID))
		f.gwArgv = append(f.gwArgv, slices.Clone(claims.Command))
		gone := f.clientGone
		f.mu.Unlock()
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("event: output\ndata: {\"stream\":\"stdout\",\"data\":\"marker\\n\"}\n\n"))
		if !gone {
			_, _ = w.Write([]byte("event: exit\ndata: {\"exit_code\":0}\n\n"))
		}
	}))
	t.Cleanup(gw.Close)
	f.svc = &Service{
		Base:       &core.Base{Namespace: "default", Workspace: fakeWorkspace{"id-a": "tea-a"}, Clock: func() time.Time { return f.now }},
		Client:     client,
		Exec:       &ExecConfig{Secret: secret, GatewayURL: gw.URL, FileGatewayURL: gw.URL + "/sandbox-files", Client: gw.Client(), Nonces: &sshgateway.NonceGuard{Store: &gatewaytest.FakeStore{}}},
		Meter:      &Meter{Store: f.meter, Now: func() time.Time { return f.now }},
		Activity:   f.activity,
		ResumePoll: time.Millisecond,
		// A create with a record answers before its pod runs (w22/m791);
		// settleCreates waits for those.
		pendingCreates: &sync.WaitGroup{},
	}
	f.sweeper = &IdleSuspender{Service: f.svc, Tenants: f.meter}
	return f
}

// settleCreates waits for the creates that answered before their pod ran to
// settle (finishCreate).
func (f *idleFixture) settleCreates() {
	f.svc.pendingCreates.Wait()
}

func (f *idleFixture) dialedStates() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.gwStates)
}

// phases is the sandbox's meter phase sequence, repeats collapsed (every
// authorized read also samples the phase).
func (f *idleFixture) phases(id string) []string {
	f.meter.mu.Lock()
	defer f.meter.mu.Unlock()
	var out []string
	for _, o := range f.meter.observations {
		if o.SandboxID == id && (len(out) == 0 || out[len(out)-1] != o.Phase) {
			out = append(out, o.Phase)
		}
	}
	return out
}

func TestIdleSweeperSuspendsOnlySandboxesPastTheirIdleTimeout(t *testing.T) {
	f := newIdleFixture(t)
	created := f.now.Add(-20 * time.Minute)
	f.os.add("os-default", "Running", created, "900", nil)                  // Render's default, untouched 20 min
	f.os.add("os-five", "Running", f.now.Add(-6*time.Minute), "300", nil)   // --idle-timeout 300, 6 min
	f.os.add("os-minute", "Running", f.now.Add(-61*time.Second), "60", nil) // --idle-timeout 60, untouched 61 s
	f.os.add("os-minute-busy", "Running", created, "60", nil)               // --idle-timeout 60, exec 59 s ago
	f.os.add("os-disabled", "Running", created, "0", nil)                   // --idle-timeout 0
	f.os.add("os-legacy", "Running", created, "", nil)                      // pre-w2/m278: reports 0
	f.os.add("os-young", "Running", f.now.Add(-10*time.Minute), "900", nil)
	f.os.add("os-busy", "Running", created, "900", nil)
	f.os.add("os-paused", "Paused", created, "900", nil)
	f.os.add("os-agent", "Running", created, "900", map[string]string{metadataAgentSession: "ags-1"})
	f.os.add("os-foreign", "Running", created, "900", map[string]string{metadataWorkspace: "tea-b"})
	if _, err := f.activity.TouchSandboxActivity(context.Background(), "tea-a", "os-busy", f.now.Add(-2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if _, err := f.activity.TouchSandboxActivity(context.Background(), "tea-a", "os-minute-busy", f.now.Add(-59*time.Second)); err != nil {
		t.Fatal(err)
	}

	if n := f.sweeper.Sweep(context.Background()); n != 3 {
		t.Fatalf("suspended %d sandboxes, want 3", n)
	}
	calls := f.os.lifecycleCalls()
	slices.Sort(calls)
	if want := []string{"pause os-default", "pause os-five", "pause os-minute"}; !slices.Equal(calls, want) {
		t.Fatalf("lifecycle calls = %v, want %v", calls, want)
	}
	// Billing closes the running interval at the moment of suspension.
	for _, id := range []string{"os-default", "os-five", "os-minute"} {
		if got := f.phases(id); !slices.Equal(got, []string{"suspending"}) {
			t.Errorf("%s meter phases = %v, want [suspending]", id, got)
		}
	}
	if len(f.activity.pruned) != 11 {
		t.Errorf("pruned against %d live sandboxes, want all 11 listed", len(f.activity.pruned))
	}
	// A second pass pauses nothing more: the paused ones are no longer running.
	if n := f.sweeper.Sweep(context.Background()); n != 0 {
		t.Fatalf("second sweep suspended %d", n)
	}
	// The detail reports the in-flight and settled phases as Render does.
	sb, err := f.svc.Get(callerCtx(), "os-default")
	if err != nil {
		t.Fatal(err)
	}
	if sb.Status != StatusSuspended || sb.IdleTimeoutSeconds != 900 {
		t.Fatalf("detail = %s idle %d, want suspended / 900", sb.Status, sb.IdleTimeoutSeconds)
	}
}

func TestIdleSweeperReleasesItsClaimWhenThePauseFails(t *testing.T) {
	f := newIdleFixture(t)
	f.os.add("os-1", "Running", f.now.Add(-time.Hour), "900", nil)
	f.os.pauseOK = false
	if n := f.sweeper.Sweep(context.Background()); n != 0 {
		t.Fatalf("suspended %d with a failing pause", n)
	}
	if f.activity.claimed("os-1") {
		t.Fatal("a failed pause left its claim behind, which would stall the next exec")
	}
	if len(f.meter.observations) != 0 {
		t.Fatalf("a failed pause recorded meter phases %v", f.meter.observations)
	}
}

// TestIdleSandboxSuspendsAndExecResumesIt is the t003 flow: an idle sandbox
// is suspended by the sweeper, and the next exec resumes it, waits for it to
// run, and only then runs the command.
func TestIdleSandboxSuspendsAndExecResumesIt(t *testing.T) {
	f := newIdleFixture(t)
	f.os.add("os-1", "Running", f.now.Add(-16*time.Minute), "900", nil)
	if n := f.sweeper.Sweep(context.Background()); n != 1 {
		t.Fatalf("sweep suspended %d, want 1", n)
	}
	if got := f.os.state("os-1"); got != "Pausing" {
		t.Fatalf("state after sweep = %s, want Pausing", got)
	}
	sb, err := f.svc.Get(callerCtx(), "os-1") // settles to Paused; a read never resumes
	if err != nil || sb.Status != StatusSuspended {
		t.Fatalf("detail = %+v %v, want suspended", sb, err)
	}

	f.now = f.now.Add(time.Hour)
	rr := httptest.NewRecorder()
	if err := f.svc.StreamExec(callerCtx(), ExecRequest{OwnerID: "tea-a", SandboxID: "os-1", Command: "cat /root/marker"}, rr, rr.Flush); err != nil {
		t.Fatalf("exec on a suspended sandbox: %v", err)
	}
	if !strings.Contains(rr.Body.String(), "marker") || !strings.Contains(rr.Body.String(), `"exit_code":0`) {
		t.Fatalf("exec output = %s", rr.Body.String())
	}
	if got := f.os.lifecycleCalls(); !slices.Equal(got, []string{"pause os-1", "resume os-1"}) {
		t.Fatalf("lifecycle calls = %v", got)
	}
	if got := f.dialedStates(); !slices.Equal(got, []string{"Running"}) {
		t.Fatalf("exec reached the gateway with the sandbox in %v, want only Running", got)
	}
	if got := f.phases("os-1"); !slices.Equal(got, []string{"suspending", "suspended", "resuming"}) {
		t.Fatalf("meter phases = %v, want suspending, suspended, resuming", got)
	}
	if f.activity.claimed("os-1") {
		t.Fatal("the sweeper claim survived the resume")
	}
	// The exec restarted the idle window: the sandbox is not idle again.
	if n := f.sweeper.Sweep(context.Background()); n != 0 {
		t.Fatalf("a just-resumed sandbox was suspended again (%d)", n)
	}
}

// TestExecArrivingDuringAClaimWaitsForThePauseAndResumes closes the race in
// which an exec reads a sandbox as running just after a sweeper claimed it:
// the exec must not run into the pause.
func TestExecArrivingDuringAClaimWaitsForThePauseAndResumes(t *testing.T) {
	f := newIdleFixture(t)
	f.os.add("os-1", "Running", f.now.Add(-time.Hour), "900", nil)
	if ok, _ := f.activity.ClaimSandboxIdleSuspend(context.Background(), "tea-a", "os-1", f.now.Add(-time.Hour), f.now.Add(-15*time.Minute), f.now, f.now.Add(-suspendClaimGrace)); !ok {
		t.Fatal("claim")
	}
	// The sweeper's pause lands after the exec has read the sandbox.
	f.os.set("os-1", func(b *fakeBox) { b.next, b.delay = "Paused", 2 })
	if _, err := f.svc.ExecBuffered(callerCtx(), ExecRequest{OwnerID: "tea-a", SandboxID: "os-1", Command: "true"}); err != nil {
		t.Fatal(err)
	}
	if got := f.os.lifecycleCalls(); !slices.Equal(got, []string{"resume os-1"}) {
		t.Fatalf("lifecycle calls = %v, want one resume", got)
	}
	if got := f.dialedStates(); !slices.Equal(got, []string{"Running"}) {
		t.Fatalf("gateway dialed in %v", got)
	}
}

func TestStaleClaimDoesNotHoldAnExec(t *testing.T) {
	f := newIdleFixture(t)
	f.os.add("os-1", "Running", f.now.Add(-time.Hour), "900", nil)
	f.activity.claims["tea-a/os-1"] = f.now.Add(-time.Minute) // its sweeper died before pausing
	if _, err := f.svc.ExecBuffered(callerCtx(), ExecRequest{OwnerID: "tea-a", SandboxID: "os-1", Command: "true"}); err != nil {
		t.Fatal(err)
	}
	if calls := f.os.lifecycleCalls(); len(calls) != 0 {
		t.Fatalf("lifecycle calls = %v, want none", calls)
	}
	if f.activity.claimed("os-1") {
		t.Fatal("stale claim not cleared")
	}
}

func TestResumeWaitIsBoundedAndNamed(t *testing.T) {
	f := newIdleFixture(t)
	f.svc.Base.Clock = nil // real time, so the wait's deadline passes
	f.os.add("os-1", "Paused", time.Now().Add(-time.Hour), "900", nil)
	f.os.set("os-1", func(b *fakeBox) { b.stuck = true })
	_, err := f.svc.ExecBuffered(withResumeWait(callerCtx(), 30*time.Millisecond), ExecRequest{OwnerID: "tea-a", SandboxID: "os-1", Command: "true"})
	wantCode(t, err, CodeSandboxResuming)
	if !strings.Contains(err.Error(), "retry") {
		t.Errorf("message %q does not tell the caller to retry", err.Error())
	}
	if len(f.dialedStates()) != 0 {
		t.Fatal("the command reached a sandbox that was not running")
	}
}

func TestFailedResumeIsNamed(t *testing.T) {
	f := newIdleFixture(t)
	f.os.add("os-1", "Paused", f.now.Add(-time.Hour), "900", nil)
	f.os.set("os-1", func(b *fakeBox) { b.afterResume = "Failed" })
	_, err := f.svc.ExecBuffered(callerCtx(), ExecRequest{OwnerID: "tea-a", SandboxID: "os-1", Command: "true"})
	wantCode(t, err, "SANDBOX_RESUME_FAILED")
}

func TestAgentSessionSandboxesAreNotIdleManaged(t *testing.T) {
	f := newIdleFixture(t)
	f.os.add("os-agent", "Paused", f.now.Add(-time.Hour), "", map[string]string{metadataAgentSession: "ags-1"})
	_, _ = f.svc.ExecBuffered(callerCtx(), ExecRequest{OwnerID: "tea-a", SandboxID: "os-agent", Command: "true"})
	if calls := f.os.lifecycleCalls(); len(calls) != 0 {
		t.Fatalf("generic exec drove the agent-session lifecycle: %v", calls)
	}
	if f.activity.touchCount("os-agent") != 0 {
		t.Fatal("agent-session sandbox activity tracked")
	}
}

// TestEveryInteractionPathRecordsActivity is t002: each exec, run-token,
// file-token and file-transfer path bumps activity; reading status does not
// (Render: checking a sandbox's status doesn't resume it).
func TestEveryInteractionPathRecordsActivity(t *testing.T) {
	ctx := callerCtx()
	for _, tc := range []struct {
		name string
		do   func(*idleFixture) error
	}{
		{"stream exec", func(f *idleFixture) error {
			rr := httptest.NewRecorder()
			return f.svc.StreamExec(ctx, ExecRequest{OwnerID: "tea-a", SandboxID: "os-1", Command: "true"}, rr, rr.Flush)
		}},
		{"buffered exec (MCP)", func(f *idleFixture) error {
			_, err := f.svc.ExecBuffered(ctx, ExecRequest{OwnerID: "tea-a", SandboxID: "os-1", Command: "true"})
			return err
		}},
		{"run connect token", func(f *idleFixture) error {
			_, err := f.svc.ConnectRun(ctx, ConnectRequest{OwnerID: "tea-a", SandboxID: "os-1", Operation: ConnectOperationStream, Command: "true"}, "https://api.example")
			return err
		}},
		{"file connect token", func(f *idleFixture) error {
			_, err := f.svc.ConnectFile(ctx, FileConnectRequest{OwnerID: "tea-a", SandboxID: "os-1", Operation: "upload", Path: "/root/f"}, "https://api.example")
			return err
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newIdleFixture(t)
			f.os.add("os-1", "Running", f.now.Add(-time.Hour), "900", nil)
			if err := tc.do(f); err != nil {
				t.Fatal(err)
			}
			if f.activity.touchCount("os-1") == 0 {
				t.Fatal("no activity recorded")
			}
		})
	}
	t.Run("status reads", func(t *testing.T) {
		f := newIdleFixture(t)
		f.os.add("os-1", "Paused", f.now.Add(-time.Hour), "900", nil)
		if _, err := f.svc.Get(ctx, "os-1"); err != nil {
			t.Fatal(err)
		}
		if _, err := f.svc.List(ctx); err != nil {
			t.Fatal(err)
		}
		if f.activity.touchCount("os-1") != 0 || len(f.os.lifecycleCalls()) != 0 {
			t.Fatal("a status read counted as activity or resumed the sandbox")
		}
	})
}

// TestFileTransferResumesAndHoldsTheSandboxActive covers the redeem half of
// a file transfer: it wakes a suspended sandbox and keeps it active for the
// whole transfer.
func TestFileTransferResumesAndHoldsTheSandboxActive(t *testing.T) {
	f := newIdleFixture(t)
	f.svc.Base.Clock = nil // token bounds are checked against real time
	f.os.add("os-1", "Running", time.Now().Add(-time.Hour), "900", nil)
	mux := http.NewServeMux()
	f.svc.RegisterREST(mux)
	root := http.NewServeMux()
	root.Handle("/v1/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { mux.ServeHTTP(w, r.WithContext(callerCtx())) }))
	root.Handle(ConnectFileUploadPattern, f.svc.ConnectFileHandler())
	api := httptest.NewServer(root)
	t.Cleanup(api.Close)
	minted := (&fileConnectFixture{api: api}).mint(t, "upload", "/root/f")
	// Suspended between the mint and the transfer.
	f.os.set("os-1", func(b *fakeBox) { b.state = "Paused" })
	before := f.activity.touchCount("os-1")
	resp := redeemFile(t, minted, strings.NewReader("data"))
	if resp.StatusCode >= 300 {
		t.Fatalf("redeem status %d", resp.StatusCode)
	}
	if got := f.os.lifecycleCalls(); !slices.Equal(got, []string{"resume os-1"}) {
		t.Fatalf("lifecycle calls = %v, want one resume", got)
	}
	// One touch on entry and one when the transfer ends. The closing touch
	// runs as the handler returns, which can trail the client reading the
	// response, so wait briefly for it.
	got := 0
	for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		if got = f.activity.touchCount("os-1") - before; got >= 2 {
			break
		}
	}
	if got < 2 {
		t.Fatalf("transfer recorded %d touches, want start and end", got)
	}
}

func TestOpenExecStreamHeartbeatsActivity(t *testing.T) {
	f := newIdleFixture(t)
	f.os.add("os-1", "Running", f.now.Add(-time.Hour), "900", nil)
	release := make(chan struct{})
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.(http.Flusher).Flush()
		<-release
		_, _ = w.Write([]byte("event: exit\ndata: {\"exit_code\":0}\n\n"))
	}))
	t.Cleanup(slow.Close)
	f.svc.Exec.GatewayURL = slow.URL
	f.svc.ActivityHeartbeat = 2 * time.Millisecond
	done := make(chan error, 1)
	go func() {
		_, err := f.svc.ExecBuffered(callerCtx(), ExecRequest{OwnerID: "tea-a", SandboxID: "os-1", Command: "sleep 600"})
		done <- err
	}()
	deadline := time.After(5 * time.Second)
	for f.activity.touchCount("os-1") < 5 {
		select {
		case <-deadline:
			t.Fatalf("only %d touches while the command ran", f.activity.touchCount("os-1"))
		case <-time.After(time.Millisecond):
		}
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

// An open stream re-touches its sandbox every activityHeartbeat, and a touch
// can take sshgateway.ActivityTouchTimeout to land, so a sweep can find its newest touch
// that old. That must stay inside the shortest window a create accepts, or a
// sandbox created with --idle-timeout 60 would be suspended under a long file
// transfer, which no command record keeps awake (w8/m783 lowered the floor
// from 300 to 60, where a one-minute heartbeat no longer fit).
func TestHeartbeatKeepsAnOpenStreamInsideTheShortestIdleWindow(t *testing.T) {
	stalest := activityHeartbeat + sshgateway.ActivityTouchTimeout
	if shortest := time.Duration(minIdleTimeout) * time.Second; stalest >= shortest {
		t.Fatalf("an open stream's touch can be %s old at a sweep, not under the %s minimum idle timeout", stalest, shortest)
	}
}

func TestResolveIdleTimeout(t *testing.T) {
	ptr := func(v int) *int { return &v }
	for _, tc := range []struct {
		in   *int
		want int
		ok   bool
	}{
		{nil, 900, true}, {ptr(0), 0, true}, {ptr(300), 300, true}, {ptr(86400), 86400, true},
		{ptr(86401), 0, false}, {ptr(-1), 0, false},
		// The floor is 60, as Render's OpenAPI (round 10, w3/m746) and Render
		// CLI v2.41.0 give it (w8/m783); 300 was the floor before.
		{ptr(60), 60, true}, {ptr(61), 61, true}, {ptr(299), 299, true},
		{ptr(59), 0, false}, {ptr(1), 0, false},
	} {
		got, err := resolveIdleTimeout(tc.in)
		if (err == nil) != tc.ok || got != tc.want {
			t.Errorf("resolveIdleTimeout(%v) = %d, %v", tc.in, got, err)
		}
	}
	// The refusal names the range it enforces.
	_, err := resolveIdleTimeout(ptr(59))
	var coded *core.CodedError
	if !errors.As(err, &coded) || coded.Params["minimumNonZero"] != 60 || coded.Params["max"] != 86400 ||
		!strings.Contains(coded.Error(), "between 60 and 86400") {
		t.Errorf("refusal of 59 = %#v, want minimumNonZero 60, max 86400 and the range in the message", err)
	}
	for v, want := range map[string]int{"": 0, "900": 900, "0": 0, "junk": 0, "-5": 0} {
		if got := idleTimeoutFromMetadata(v); got != want {
			t.Errorf("idleTimeoutFromMetadata(%q) = %d, want %d", v, got, want)
		}
	}
}

func TestSuspendLifecycleStatusesMatchRender(t *testing.T) {
	for state, want := range map[string]Status{
		"Running": StatusRunning, "Pausing": StatusSuspending, "Paused": StatusSuspended,
		"Resuming": StatusResuming, "Allocated": StatusCreating, "Failed": StatusErrored,
	} {
		if got := mapOpenSandboxStatus(state); got != want {
			t.Errorf("%s → %s, want %s", state, got, want)
		}
	}
	// Only running accrues compute; every suspend phase has its own name.
	for state, want := range map[string]string{"Pausing": "suspending", "Paused": "suspended", "Resuming": "resuming"} {
		if got := canonicalMeterPhase(state); got != want {
			t.Errorf("meter phase of %s = %s, want %s", state, got, want)
		}
	}
}

func TestExplicitLifecycleConflictIsNamed(t *testing.T) {
	f := newIdleFixture(t)
	// Suspending an already suspending or suspended sandbox is idempotent
	// (Render suspend-sandbox, round 9, w4/m596 t003).
	f.os.add("os-paused", "Paused", f.now.Add(-time.Hour), "900", nil)
	if err := f.svc.Suspend(callerCtx(), "os-paused"); err != nil {
		t.Fatalf("suspending a paused sandbox = %v, want idempotent nil", err)
	}
	f.os.add("os-pausing", "Pausing", f.now.Add(-time.Hour), "900", nil)
	if err := f.svc.Suspend(callerCtx(), "os-pausing"); err != nil {
		t.Fatalf("suspending a pausing sandbox = %v, want idempotent nil", err)
	}
	// Suspending a non-running sandbox (creating/errored) answers 409 sandbox_not_running.
	for id, state := range map[string]string{"os-creating": "Allocated", "os-failed": "Failed"} {
		f.os.add(id, state, f.now.Add(-time.Minute), "900", nil)
		err := f.svc.Suspend(callerCtx(), id)
		var coded *core.CodedError
		if !errors.As(err, &coded) || coded.Code != CodeSandboxNotRunning {
			t.Fatalf("suspending %s (%s) = %v, want %s", id, state, err, CodeSandboxNotRunning)
		}
	}
	// Resuming a running sandbox keeps SANDBOX_LIFECYCLE_CONFLICT.
	f.os.add("os-running", "Running", f.now.Add(-time.Hour), "900", nil)
	err := f.svc.Resume(callerCtx(), "os-running")
	var coded *core.CodedError
	if !errors.As(err, &coded) || coded.Code != "SANDBOX_LIFECYCLE_CONFLICT" {
		t.Fatalf("resuming a running sandbox = %v, want SANDBOX_LIFECYCLE_CONFLICT", err)
	}
}

// reconcile runs one inventory pass over tea-a on the fixture's clock.
func (f *idleFixture) reconcile(t *testing.T) InventoryCounts {
	t.Helper()
	counts, err := NewAgentSessionLifecycle(f.svc).ReconcileWorkspaceInventory(context.Background(), "tea-a", "key-a", f.now,
		func(context.Context, string) (SessionClaim, error) { return SessionClaim{}, nil })
	if err != nil {
		t.Fatal(err)
	}
	return counts
}

func rfc3339(t time.Time) string { return t.UTC().Format(time.RFC3339) }

// TestResumeRestartsRuntimeTimeoutAndSuspensionKeepsTheSandbox is the t010
// flow (Render's sandboxes-limits): an idle-suspended sandbox outlives its
// runtime timeout while suspended, the OpenSandbox expiry is moved off
// createdAt + timeout for the suspended window, and the exec that resumes it
// restarts the timeout from the resume, on both the reconcile and the expiry.
func TestResumeRestartsRuntimeTimeoutAndSuspensionKeepsTheSandbox(t *testing.T) {
	f := newIdleFixture(t)
	created := f.now.Add(-16 * time.Minute)
	f.os.add("os-1", "Running", created, "900", map[string]string{metadataTimeout: "3600"})
	if n := f.sweeper.Sweep(context.Background()); n != 1 {
		t.Fatalf("sweep suspended %d, want 1", n)
	}
	suspendedAt := f.now
	box := f.os.box("os-1")
	if box.metadata[metadataSuspendedAt] != stampMetadataTime(suspendedAt) {
		t.Fatalf("suspension stamp = %q, want %s", box.metadata[metadataSuspendedAt], stampMetadataTime(suspendedAt))
	}
	if box.expires == nil || !box.expires.Equal(suspendedAt.Add(suspendedRetention)) {
		t.Fatalf("suspended expiry = %v, want suspension + 30 days", box.expires)
	}

	// Two days suspended: far past createdAt + 3600 s, still resumable.
	f.now = f.now.Add(48 * time.Hour)
	if c := f.reconcile(t); c.Terminated != 0 || c.LongLived != 1 {
		t.Fatalf("reconcile of a sandbox suspended past its timeout = %+v, want kept as long_lived", c)
	}
	resumedAt := f.now
	if _, err := f.svc.ExecBuffered(callerCtx(), ExecRequest{OwnerID: "tea-a", SandboxID: "os-1", Command: "true"}); err != nil {
		t.Fatalf("exec on a sandbox suspended for 2 days: %v", err)
	}
	box = f.os.box("os-1")
	if box.metadata[metadataResumedAt] != stampMetadataTime(resumedAt) {
		t.Fatalf("resume stamp = %q, want %s", box.metadata[metadataResumedAt], stampMetadataTime(resumedAt))
	}
	if want := []string{"os-1 " + rfc3339(suspendedAt.Add(suspendedRetention)), "os-1 " + rfc3339(resumedAt.Add(time.Hour))}; !slices.Equal(f.os.renewCalls(), want) {
		t.Fatalf("renewals = %v, want %v", f.os.renewCalls(), want)
	}

	// The timeout runs from the resume: kept at 59 min, reaped at 60.
	f.now = resumedAt.Add(59 * time.Minute)
	if c := f.reconcile(t); c.Terminated != 0 {
		t.Fatalf("reaped %d before resume + timeout", c.Terminated)
	}
	f.now = resumedAt.Add(time.Hour)
	if c := f.reconcile(t); c.Terminated != 1 {
		t.Fatalf("reaped %d at resume + timeout, want 1", c.Terminated)
	}
}

// TestSuspendedSandboxIsReapedAfterThirtyDays: the suspended window bounds
// every sandbox, including one with no timeout (which has no OpenSandbox
// expiry to move, so none is renewed).
func TestSuspendedSandboxIsReapedAfterThirtyDays(t *testing.T) {
	f := newIdleFixture(t)
	f.os.add("os-1", "Running", f.now.Add(-time.Hour), "900", map[string]string{metadataTimeout: timeoutNone})
	if err := f.svc.Suspend(callerCtx(), "os-1"); err != nil {
		t.Fatalf("suspend: %v", err)
	}
	suspendedAt := f.now
	if got := f.os.box("os-1").metadata[metadataSuspendedAt]; got != stampMetadataTime(suspendedAt) {
		t.Fatalf("suspension stamp = %q", got)
	}
	if got := f.os.renewCalls(); len(got) != 0 {
		t.Fatalf("renewed a no-timeout sandbox's expiry: %v", got)
	}
	f.os.set("os-1", func(b *fakeBox) { b.state, b.next = "Paused", "" })
	f.now = suspendedAt.Add(suspendedRetention - time.Second)
	if c := f.reconcile(t); c.Terminated != 0 {
		t.Fatalf("reaped a sandbox suspended under 30 days")
	}
	f.now = suspendedAt.Add(suspendedRetention)
	if c := f.reconcile(t); c.Terminated != 1 {
		t.Fatalf("reaped %d at 30 days suspended, want 1", c.Terminated)
	}
}

// TestExplicitResumeRestartsTimeout: the resume verb stamps and renews like
// wake-on-exec, and an idempotent suspend on an already-suspended sandbox
// succeeds without restarting the suspended window (w4/m596, Render 202).
func TestExplicitResumeRestartsTimeout(t *testing.T) {
	f := newIdleFixture(t)
	suspendedAt := f.now.Add(-10 * 24 * time.Hour)
	f.os.add("os-1", "Paused", f.now.Add(-11*24*time.Hour), "900", map[string]string{
		metadataTimeout: "86400", metadataSuspendedAt: stampMetadataTime(suspendedAt),
	})
	if err := f.svc.Suspend(callerCtx(), "os-1"); err != nil {
		t.Fatalf("idempotent suspend of a suspended sandbox failed: %v", err)
	}
	if got := f.os.box("os-1").metadata[metadataSuspendedAt]; got != stampMetadataTime(suspendedAt) {
		t.Fatalf("an idempotent suspend restamped the suspension: %q", got)
	}
	if err := f.svc.Resume(callerCtx(), "os-1"); err != nil {
		t.Fatalf("resume: %v", err)
	}
	if got := f.os.box("os-1").metadata[metadataResumedAt]; got != stampMetadataTime(f.now) {
		t.Fatalf("resume stamp = %q", got)
	}
	if want := []string{"os-1 " + rfc3339(f.now.Add(24*time.Hour))}; !slices.Equal(f.os.renewCalls(), want) {
		t.Fatalf("renewals = %v, want %v", f.os.renewCalls(), want)
	}
}

// TestLifetimeStampFailureRefusesTheTransition: the stamp is the
// transition's precondition. Without it the sweeper leaves the sandbox
// running (and releases its claim), and a resume is refused rather than run
// against a timeout the reconcile would read from creation.
func TestLifetimeStampFailureRefusesTheTransition(t *testing.T) {
	f := newIdleFixture(t)
	f.os.add("os-run", "Running", f.now.Add(-time.Hour), "900", nil)
	f.os.add("os-paused", "Paused", f.now.Add(-time.Hour), "900", nil)
	f.os.patchOK = false
	if n := f.sweeper.Sweep(context.Background()); n != 0 {
		t.Fatalf("suspended %d without a stamp", n)
	}
	if f.activity.claimed("os-run") {
		t.Fatal("a failed stamp left the sweeper claim behind")
	}
	if err := f.svc.Resume(callerCtx(), "os-paused"); err == nil {
		t.Fatal("resume without a stamp succeeded")
	}
	if calls := f.os.lifecycleCalls(); len(calls) != 0 {
		t.Fatalf("lifecycle calls = %v, want none", calls)
	}
}

// TestWakeOnExecStampsSandboxGroupOnSuspendedBox verifies w2/m535 t002/t005:
// waking a suspended sandbox via exec patches bex.co/sandbox-group before the
// substrate recreates the Pod, so Pod-bound credential brokering works right
// after idle resume (including for sandboxes suspended before m535).
func TestWakeOnExecStampsSandboxGroupOnSuspendedBox(t *testing.T) {
	f := newIdleFixture(t)
	groupID := "sbg-0123456789abcdefghij"
	f.svc.Groups = &fakeGroupStore{
		defaultGroup: store.SandboxGroup{ID: groupID, WorkspaceID: "tea-a", Name: "default", IsDefault: true, ConcurrencyLimit: 100},
		groups: map[string]store.SandboxGroup{
			groupID: {ID: groupID, WorkspaceID: "tea-a", Name: "default", IsDefault: true, ConcurrencyLimit: 100},
		},
		members: map[string]store.SandboxGroupMember{
			"os-1": {GroupID: groupID},
		},
	}
	f.os.add("os-1", "Paused", f.now.Add(-time.Hour), "900", nil)
	if _, err := f.svc.ExecBuffered(callerCtx(), ExecRequest{OwnerID: "tea-a", SandboxID: "os-1", Command: "true"}); err != nil {
		t.Fatalf("wake-on-exec failed: %v", err)
	}
	if got := f.os.box("os-1").metadata[sessionegress.SandboxGroupLabel]; got != groupID {
		t.Fatalf("resumed box %s = %q, want %q", sessionegress.SandboxGroupLabel, got, groupID)
	}
}
