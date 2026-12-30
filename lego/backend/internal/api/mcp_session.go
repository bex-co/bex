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
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/mcputil"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// An MCP session's selected workspace (w37/m946). Render's server keeps the
// workspace select_workspace chose per MCP session, keyed by the
// Mcp-Session-Id it issued at initialize, in Redis with a 24-hour sliding
// expiry (render-mcp-server pkg/session, #287). A call that names no
// workspaceId uses that selection before its sole-workspace rule
// (pkg/workspace/tools.go Resolve). bex's transport stays stateless, so any
// replica serves any request: the HTTP handler issues and reads the session id
// itself, and the selection lives in the control-plane Postgres every replica
// reads (store.MCPSessionWorkspace).

// mcpSessionHeader and mcpProtocolVersionHeader are the streamable-HTTP
// session and protocol version headers.
const (
	mcpSessionHeader         = "Mcp-Session-Id"
	mcpProtocolVersionHeader = "Mcp-Protocol-Version"
)

// mcpSessionlessProtocol is the MCP protocol version that removed sessions.
const mcpSessionlessProtocol = "2026-07-28"

// mcpSessionIDPrefix is how mark3labs/mcp-go, Render's MCP SDK, spells a
// session id: the prefix, then a UUID (server/streamable_http.go
// StatelessGeneratingSessionIdManager).
const mcpSessionIDPrefix = "mcp-session-"

func newMCPSessionID() string { return mcpSessionIDPrefix + uuid.NewString() }

// validMCPSessionID is mcp-go's check: the format alone, never whether this
// replica issued the id, so a session continues on any replica.
func validMCPSessionID(id string) bool {
	rest, ok := strings.CutPrefix(id, mcpSessionIDPrefix)
	return ok && uuid.Validate(rest) == nil
}

type mcpSessionKey struct{}

func withMCPSession(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, mcpSessionKey{}, id)
}

// mcpSessionFrom is the MCP session the request belongs to, "" for a
// sessionless request.
func mcpSessionFrom(ctx context.Context) string {
	id, _ := ctx.Value(mcpSessionKey{}).(string)
	return id
}

// session places a streamable-HTTP POST in its MCP session at the point in
// mark3labs/mcp-go v1.4.0's handlePost where Render's server does
// (server/streamable_http.go:555), after answering what handlePost answers
// first, in its order and its words, with a session or without one (w37/m990,
// w37/052, w37/065):
//
//   - a Content-Type other than application/json: 400 "Invalid content type:
//     must be 'application/json'";
//   - a body mcp-go cannot read as one JSON-RPC message, a batch among them:
//     mcp-go's parse error;
//   - a message in the 2026-07-28 protocol, by its header or its params'
//     _meta, which neither server speaks (answerSessionlessProtocol);
//   - a protocol version neither SDK knows, on anything but an initialize:
//     400 "Unsupported protocol version: <v>". mcp-go serves an initialize
//     whatever its header names, so the go-sdk does not see that header;
//   - a client's JSON-RPC response (answerClientResponse).
//
// Then an initialize gets a new id in the Mcp-Session-Id response header,
// which keeps the session among this replica's active ones once it is sent,
// and every other request and notification must carry one in mcp-go's format,
// to any replica, or answers mcp-go's 404 "Invalid session ID", which tells
// the client to initialize. One that does keeps its session active. A missing
// id is counted
// (bex_api_mcp_sessionless_requests_total), so production says who meets
// that answer. An initialize, and any message in a session, then meets what
// mcp-go's dispatcher refuses before the go-sdk sees it (answerUnserved), and
// a request for a method bex serves what its request type refuses
// (serveAsMCPGo). It reports false when it has answered the request, and
// otherwise returns the request as the go-sdk handler is to see it
// (mcpGoSDKRequest) and how its answer is to be written.
//
// /mcp/cloud-agents reads a POST as Devin's MCP server does instead. It
// reads its headers first, and answers there what that server's 2026-07-28
// entry answers (w37/089, routeDevinPost). Then its transport reads the body
// (w37/m1154, readDevinMessage), and no protocol version from the params'
// _meta: its parse error and its refusal of a message no JSON-RPC model
// holds, HTTP 400 with id null; a client's response or error acknowledged
// with 202 in any session; and, after the session, a notification
// acknowledged with 202 and a request read as Devin's request models read it
// (devinMessage.dispatch), and answered on Devin's event stream (w37/087). A
// request that Devin's 2026-07-28 entry serves is served as there, with no
// session (serveDevinModern, w37/m1155).
func (at mcpEndpoint) session(w http.ResponseWriter, r *http.Request, body []byte) (*http.Request, mcpServed, bool) {
	route := devinAsMCPGo
	if at.path == cloudAgentsMountPath {
		var modern *pyValue
		switch route, modern = routeDevinPost(w, r.Header, body); route {
		case devinAnswered:
			return r, mcpServed{}, false
		case devinModern:
			return serveDevinModern(w, r, modern)
		}
	}
	version := r.Header.Get(mcpProtocolVersionHeader)
	var message mcpMessage
	var devin *devinMessage
	switch mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); {
	case route == devinTransport:
		read, ok := readDevinMessage(w, body)
		if !ok {
			return r, mcpServed{}, false
		}
		if read.kind == devinResponse {
			answerDevinAccepted(w)
			return r, mcpServed{}, false
		}
		message, devin = read.message, &read
	case err != nil || mediaType != "application/json":
		http.Error(w, "Invalid content type: must be 'application/json'", http.StatusBadRequest)
		return r, mcpServed{}, false
	case json.Unmarshal(body, &message) != nil:
		writeMCPGoError(w, http.StatusBadRequest, nil, jsonrpc.CodeParseError, "request body is not valid json", nil)
		return r, mcpServed{}, false
	}
	// Devin's transport reads no protocol version from the params' _meta.
	if metaVersion := message.protocolVersion(); devin == nil && (version >= mcpSessionlessProtocol || metaVersion >= mcpSessionlessProtocol) {
		answerSessionlessProtocol(w, r, message, version, metaVersion)
		return r, mcpServed{}, false
	}
	goSDK := func(ctx context.Context, body []byte) *http.Request {
		sdk := mcpGoSDKRequest(ctx, r, body)
		if devin != nil && version != "" {
			// Devin's transport reads the first, where the go-sdk refuses two.
			sdk.Header.Set(mcpProtocolVersionHeader, version)
		}
		return sdk
	}
	id := r.Header.Get(mcpSessionHeader)
	initialize := message.Method == "initialize"
	switch {
	case !initialize && mcpUnknownProtocolVersion(version):
		http.Error(w, "Unsupported protocol version: "+version, http.StatusBadRequest)
		return r, mcpServed{}, false
	case devin == nil && message.isResponse():
		at.answerClientResponse(w, id, message)
		return r, mcpServed{}, false
	case initialize:
		issued := newMCPSessionID()
		// mcp-go keeps the session once it answers with the session's id.
		defer func() {
			if w.Header().Get(mcpSessionHeader) == issued {
				at.active.open(issued)
			}
		}()
		served, ok := message.dispatch(w, body, issued, devin)
		if !ok {
			return r, mcpServed{}, false
		}
		w.Header().Set(mcpSessionHeader, issued)
		r = goSDK(r.Context(), served.body)
		if mcpUnknownProtocolVersion(version) {
			r.Header.Del(mcpProtocolVersionHeader)
		}
		return r, served, true
	case !validMCPSessionID(id):
		if id == "" {
			at.metrics.observeSessionlessMCP(at.path, message.Method, r.Header.Get("User-Agent"))
		}
		http.Error(w, "Invalid session ID", http.StatusNotFound)
		return r, mcpServed{}, false
	}
	at.active.touch(id)
	served, ok := message.dispatch(w, body, "", devin)
	if !ok {
		return r, mcpServed{}, false
	}
	return goSDK(withMCPSession(r.Context(), id), served.body), served, true
}

// dispatch answers what the dispatcher refuses before the go-sdk sees the
// message, Devin's on /mcp/cloud-agents (devin set) and mcp-go's elsewhere,
// and otherwise reports how the go-sdk is to read it. session is the id an
// initialize opens.
func (m mcpMessage) dispatch(w http.ResponseWriter, body []byte, session string, devin *devinMessage) (mcpServed, bool) {
	if devin != nil {
		return devin.dispatch(w)
	}
	if m.answerUnserved(w, session) {
		return mcpServed{}, false
	}
	return m.serveAsMCPGo(w, body, session)
}

// answerSessionlessProtocol answers a message in the 2026-07-28 protocol as
// mcp-go v1.4.0's handlePost and validateModernRequest answer it for Render's
// server, which serves only the versions before it (render-mcp-server
// cmd/server.go, WithStreamableHTTPProtocolVersions(mcp.LegacyProtocolVersions()...)),
// as bex does (mcpProtocolVersions), whatever the session (w37/065). A
// client's empty response is acknowledged with 202; anything else answers 400
// with a JSON-RPC error and the id mcp-go reads (requestID), in mcp-go's order:
//
//   - a client's other response: -32600, since 2026-07-28 has no requests
//     from the server;
//   - a Last-Event-ID: -32020, since its streams do not resume;
//   - no protocol version header, or no version in params._meta: -32020 or
//     -32602;
//   - two versions that differ: -32020;
//   - otherwise -32022 "unsupported protocol version: …", with the versions
//     bex speaks in its data. A client that offered 2026-07-28 reads them and
//     falls back to initialize.
func answerSessionlessProtocol(w http.ResponseWriter, r *http.Request, message mcpMessage, version, metaVersion string) {
	if message.isEmptyResponse() {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	refuse := func(code int64, words string, data json.RawMessage) {
		writeMCPGoError(w, http.StatusBadRequest, message.requestID(), code, words, data)
	}
	switch {
	case message.isResponse():
		refuse(jsonrpc.CodeInvalidRequest, "client-to-server responses are not supported in protocol version "+mcpSessionlessProtocol+
			": server-initiated requests were replaced by multi round-trip requests", nil)
	case r.Header.Get("Last-Event-ID") != "":
		refuse(mcp.CodeHeaderMismatch, "Last-Event-ID is not supported in protocol version "+mcpSessionlessProtocol+
			": streams are not resumable, re-issue the request with a new ID", nil)
	case version == "":
		refuse(mcp.CodeHeaderMismatch, mcpProtocolVersionHeader+" header is required for requests carrying "+mcpMetaProtocolVersion, nil)
	case metaVersion == "":
		refuse(jsonrpc.CodeInvalidParams, "missing or invalid _meta field "+mcpMetaProtocolVersion, nil)
	case version != metaVersion:
		refuse(mcp.CodeHeaderMismatch, mcpProtocolVersionHeader+" header "+version+" does not match request "+mcpMetaProtocolVersion+" "+metaVersion, nil)
	default:
		data, _ := json.Marshal(struct {
			Supported []string `json:"supported"`
			Requested string   `json:"requested"`
		}{mcpProtocolVersions, metaVersion})
		refuse(mcp.CodeUnsupportedProtocolVersion, fmt.Sprintf("unsupported protocol version: %q (supported: %v)", metaVersion, mcpProtocolVersions), data)
	}
}

// mcpGoSDKRequest is r in ctx for the go-sdk handler, with a copy of its
// header the go-sdk takes, and body, when set, in place of the one sent.
// mcp-go never reads Accept, which the go-sdk refuses without both
// application/json and text/event-stream, and before 2026-07-28 it ignores a
// POST's Last-Event-ID, which the go-sdk refuses. Its Content-Type the
// endpoint has read already, as mcp-go reads it, which the go-sdk does too,
// or as Devin's transport does.
func mcpGoSDKRequest(ctx context.Context, r *http.Request, body []byte) *http.Request {
	r = r.WithContext(ctx)
	r.Header = r.Header.Clone()
	r.Header.Set("Accept", "application/json, text/event-stream")
	r.Header.Set("Content-Type", "application/json")
	r.Header.Del("Last-Event-ID")
	if body != nil {
		r.Body, r.ContentLength = io.NopCloser(bytes.NewReader(body)), int64(len(body))
		r.Header.Del("Content-Length")
	}
	return r
}

// mcpServed is how bex hands a request for a method it serves to the go-sdk,
// and writes the go-sdk's answer, so it reads and answers as mcp-go v1.4.0's
// dispatcher does for Render's server (w37/m1153). The zero value is a
// notification's, which the go-sdk reads as it was sent.
type mcpServed struct {
	method string
	// body, when set, is the message the go-sdk is to read instead of the
	// one sent: the request as mcp-go read it, its members under their own
	// names, with standIn for an id the go-sdk does not keep.
	body []byte
	// standIn is the id the go-sdk answers in place of id, the request's id
	// as mcp-go writes it back; "" when the go-sdk keeps the request's id.
	standIn string
	id      []byte
	// progress reports a tools/call that asks for progress, which bex answers
	// on an event stream once a notification comes before its answer.
	progress bool
	// devin reports a request /mcp/cloud-agents read as Devin's server reads
	// it, which it answers on Devin's event stream (devinAnswerWriter).
	devin bool
	// modernID, when set, is the id of a request Devin's 2026-07-28 entry
	// serves, as it writes it back, which is answered as there.
	modernID []byte
}

// modern reports a request answered as Devin's 2026-07-28 entry answers it.
func (s mcpServed) modern() bool { return s.modernID != nil }

// serveAsMCPGo reads a request for a method bex serves as mcp-go's
// dispatcher reads it into the method's request type (readMCPGo). One the
// type cannot hold is answered as HandleMessage answers it: HTTP 200, -32600
// "unparsable <method> request: <encoding/json's words>", with the id as
// mcp-go writes it back and, for an initialize, the session it opens.
// Otherwise it reports how the go-sdk is to read it:
//
//   - an id mcp-go writes back as the go-sdk would not (an object, an array,
//     a boolean, a fraction, an integer past int64, a string with characters
//     mcp-go's encoder escapes) becomes a stand-in only this request carries,
//     which mcpGoAnswerWriter writes back as mcp-go's id. In the stateless
//     handler each POST is a connection of its own, so no other message can
//     name the request by its id;
//   - a message the go-sdk reads otherwise than mcp-go (keys in another
//     case, a key twice, members mcp-go does not read, no protocol version
//     or params where mcp-go assumes them) is written anew from what mcp-go
//     read.
//
// A notification, which has no request type, is the go-sdk's as it was sent.
func (m mcpMessage) serveAsMCPGo(w http.ResponseWriter, body []byte, session string) (mcpServed, bool) {
	id, _ := m.dispatchedID()
	if id == nil || !slices.Contains(mcpRequestMethods, m.Method) {
		return mcpServed{}, true
	}
	read := readMCPGo(m.Method, body)
	if read.fault != "" {
		if session != "" {
			w.Header().Set(mcpSessionHeader, session)
		}
		writeMCPGoError(w, http.StatusOK, id, jsonrpc.CodeInvalidRequest, "unparsable "+m.Method+" request: "+read.fault, nil)
		return mcpServed{}, false
	}
	return m.served(read), true
}

// served is how the go-sdk is to read the request, whose params were read
// as read holds them: written anew unless read is canonical, and with a
// stand-in for an id the go-sdk does not keep.
func (m mcpMessage) served(read mcpGoRead) mcpServed {
	id, _ := m.dispatchedID()
	served := mcpServed{method: m.Method, progress: read.progress}
	sent := bytes.TrimSpace(m.ID)
	if !mcpGoSDKKeepsID(id) {
		served.id, _ = json.Marshal(id)
		served.standIn = `"` + mcpStandInIDPrefix + uuid.NewString() + `"`
		sent = []byte(served.standIn)
	}
	if !read.canonical || served.standIn != "" {
		method, _ := json.Marshal(m.Method)
		served.body = slices.Concat([]byte(`{"jsonrpc":"2.0","id":`), sent, []byte(`,"method":`), method, []byte(`,"params":`), read.params, []byte(`}`))
	}
	return served
}

// mcpStandInIDPrefix begins the id bex hands the go-sdk for one it does not
// keep.
const mcpStandInIDPrefix = "bex-mcp-go-id-"

// mcpGoSDKKeepsID reports an id, as dispatchedID reads it, that the go-sdk
// answers with the bytes mcp-go writes back: an integer int64 holds, or a
// string of printable ASCII that no encoder escapes. The go-sdk writes a
// fraction as an integer, saturates one past int64 and refuses the rest,
// and its encoder does not escape <, > and &, as mcp-go's json.Encoder does.
func mcpGoSDKKeepsID(id any) bool {
	switch id := id.(type) {
	case int64:
		return true
	case string:
		for _, c := range []byte(id) {
			if c < 0x20 || c > 0x7e || strings.IndexByte(`"\<>&`, c) >= 0 {
				return false
			}
		}
		return true
	}
	return false
}

// answerClientResponse answers a client's JSON-RPC response as mcp-go
// v1.4.0's handlePost and handleSamplingResponse do for Render's server. One
// whose result and error are both missing, null, {} or [] is acknowledged
// with 202 (isJSONEmpty). Any other answers a request the server
// sent, and bex sends none, so it is refused in the first of mcp-go's words
// that applies: no session id, one in another format, an id that is no
// integer, a session this replica does not keep among its active ones
// (mcpActiveSessions), and then no such request.
func (at mcpEndpoint) answerClientResponse(w http.ResponseWriter, session string, message mcpMessage) {
	var requestID int64
	switch {
	case message.isEmptyResponse():
		w.WriteHeader(http.StatusAccepted)
	case session == "":
		http.Error(w, "Missing session ID for sampling response", http.StatusBadRequest)
	case !validMCPSessionID(session):
		http.Error(w, "Invalid session ID", http.StatusNotFound)
	case json.Unmarshal(message.ID, &requestID) != nil:
		http.Error(w, "Invalid request ID in sampling response", http.StatusBadRequest)
	case !at.active.has(session):
		http.Error(w, "No active session found for the given session ID", http.StatusNotFound)
	default:
		http.Error(w, "No pending sampling request found for the given request ID", http.StatusBadRequest)
	}
}

// mcpSessionIdleTTL is how long render-mcp-server keeps an idle session's
// transport state (cmd/server.go, WithSessionIdleTTL).
const mcpSessionIdleTTL = 30 * time.Minute

// mcpActiveSessionsMax bounds the sessions one mount keeps active, so a
// caller who opens session after session cannot grow a replica's memory
// without end; past it a new session is not kept. 100,000 is about 10 MiB.
const mcpActiveSessionsMax = 100_000

// mcpActiveSessions are the sessions one MCP mount of this process keeps
// among its active ones, as mark3labs/mcp-go v1.4.0 keeps activeSessions on
// one instance of Render's server (server/streamable_http.go), each with when
// it was last active (sessionLastActive). Only answerClientResponse asks
// (w37/052, w37/073).
//
//   - The initialize that issues a session's id opens it (handlePost, :1033).
//   - A GET held for a session that is not active keeps it active until the
//     GET ends (handleGet).
//   - A DELETE of the session ends it (handleDelete).
//   - Every other POST in the session, and a GET's start, make it active
//     again (touchSession).
//   - It is gone once idle for mcpSessionIdleTTL, the earliest that mcp-go's
//     sweeper, which runs every half of it, takes it out
//     (sweepExpiredSessions).
//
// Another replica keeps its own, as each instance of Render's server does.
type mcpActiveSessions struct {
	now      func() time.Time
	mu       sync.Mutex
	lastSeen map[string]time.Time
	swept    time.Time
}

func newMCPActiveSessions(now func() time.Time) *mcpActiveSessions {
	return &mcpActiveSessions{now: now, lastSeen: map[string]time.Time{}}
}

// held reports whether id is active at now, and forgets it once it is not.
// The caller holds mu.
func (s *mcpActiveSessions) held(id string, now time.Time) bool {
	seen, ok := s.lastSeen[id]
	if ok && now.Sub(seen) >= mcpSessionIdleTTL {
		delete(s.lastSeen, id)
		return false
	}
	return ok
}

// open keeps a session its initialize issued, and takes out the idle ones
// every half of mcpSessionIdleTTL, as mcp-go's sweeper does.
func (s *mcpActiveSessions) open(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	if now.Sub(s.swept) >= mcpSessionIdleTTL/2 {
		s.swept = now
		for id := range s.lastSeen {
			s.held(id, now)
		}
	}
	if len(s.lastSeen) < mcpActiveSessionsMax {
		s.lastSeen[id] = now
	}
}

// listen keeps id active while a GET is held for it, and returns what lets
// go of it when the GET ends: nothing when it was active already.
func (s *mcpActiveSessions) listen(id string) (end func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	held := s.held(id, now)
	s.lastSeen[id] = now
	if held {
		return func() {}
	}
	return func() { s.end(id) }
}

// touch makes an active session active again.
func (s *mcpActiveSessions) touch(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if now := s.now(); s.held(id, now) {
		s.lastSeen[id] = now
	}
}

func (s *mcpActiveSessions) has(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.held(id, s.now())
}

func (s *mcpActiveSessions) end(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.lastSeen, id)
}

// mcpMetaProtocolVersion is the _meta key a 2026-07-28 message names its
// protocol version under, in the body as well as the header.
const mcpMetaProtocolVersion = "io.modelcontextprotocol/protocolVersion"

// MCPSessionStore holds each MCP session's selected workspace, per caller.
// The control-plane store implements it (store.PGStore); without one, each
// bex-api process keeps its own (memMCPSessions).
type MCPSessionStore interface {
	MCPSessionWorkspace(ctx context.Context, sessionID, subject string, now time.Time) (string, error)
	SetMCPSessionWorkspace(ctx context.Context, sessionID, subject, workspaceID string, now time.Time) error
}

// memMCPSessions is MCPSessionStore in one process's memory, with the same
// sliding expiry. Render's server keeps the same in-memory store when it runs
// without Redis.
type memMCPSessions struct {
	mu   sync.Mutex
	rows map[[2]string]memMCPSession
}

type memMCPSession struct {
	workspace string
	expires   time.Time
}

func newMemMCPSessions() *memMCPSessions {
	return &memMCPSessions{rows: map[[2]string]memMCPSession{}}
}

func (m *memMCPSessions) MCPSessionWorkspace(_ context.Context, sessionID, subject string, now time.Time) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := [2]string{sessionID, subject}
	row, ok := m.rows[key]
	if !ok || !now.Before(row.expires) {
		return "", nil
	}
	row.expires = now.Add(store.MCPSessionTTL)
	m.rows[key] = row
	return row.workspace, nil
}

func (m *memMCPSessions) SetMCPSessionWorkspace(_ context.Context, sessionID, subject, workspaceID string, now time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for key, row := range m.rows {
		if !now.Before(row.expires) {
			delete(m.rows, key)
		}
	}
	m.rows[[2]string{sessionID, subject}] = memMCPSession{workspace: workspaceID, expires: now.Add(store.MCPSessionTTL)}
	return nil
}

// mcpSessions reads and writes the calling session's selection: the session
// the request belongs to, for the caller that sent it, so another credential
// presenting the same session id reads nothing.
type mcpSessions struct {
	store MCPSessionStore
	now   func() time.Time
}

// errNoMCPSession is Render's refusal to store a selection with no session to
// hold it (render-mcp-server pkg/session/session.go requestSession).
var errNoMCPSession = core.BadRequestSentence("cannot persist workspace without a session")

// selected is the workspace the calling session selected, "" when the request
// has no session or the session selected none or let it expire.
func (s mcpSessions) selected(ctx context.Context) (string, error) {
	id := mcpSessionFrom(ctx)
	if id == "" || s.store == nil {
		return "", nil
	}
	return s.store.MCPSessionWorkspace(ctx, id, core.SubjectFrom(ctx), s.now())
}

// selectWorkspace stores workspaceID as the calling session's selection.
func (s mcpSessions) selectWorkspace(ctx context.Context, workspaceID string) error {
	id := mcpSessionFrom(ctx)
	if id == "" || s.store == nil {
		return errNoMCPSession
	}
	return s.store.SetMCPSessionWorkspace(ctx, id, core.SubjectFrom(ctx), workspaceID, s.now())
}

// rememberSoleWorkspace is Render's list_workspaces: a listing of exactly one
// workspace selects it for the session (render-mcp-server pkg/owner/tools.go
// listWorkspaces). A sessionless request has nothing to store it in.
func (s mcpSessions) rememberSoleWorkspace(ctx context.Context, listed mcp.Result) error {
	result, ok := listed.(*mcp.CallToolResult)
	if !ok || result.IsError || len(result.Content) == 0 || mcpSessionFrom(ctx) == "" {
		return nil
	}
	text, ok := result.Content[0].(*mcp.TextContent)
	if !ok {
		return nil
	}
	var owners []struct {
		ID string `json:"id"`
	}
	if json.Unmarshal([]byte(text.Text), &owners) != nil || len(owners) != 1 || owners[0].ID == "" {
		return nil
	}
	return s.selectWorkspace(ctx, owners[0].ID)
}

type selectWorkspaceArgs struct {
	OwnerID string `json:"ownerID" jsonschema:"The ID of the workspace to select"`
}

// registerMCPSessionTools serves Render's select_workspace and
// get_selected_workspace (render-mcp-server pkg/owner/tools.go), with
// Render's descriptions, titles, hints and answers. Both are caller-scoped:
// neither takes workspaceId.
func registerMCPSessionTools(srv *mcp.Server, gate mcpWorkspaceGate) {
	mcputil.AddTool(srv, &mcp.Tool{
		Name:  "select_workspace",
		Title: "Select workspace",
		Description: "Deprecated: this tool is scheduled for removal; pass the confirmed workspaceId directly on each tool call instead. " +
			"Select a workspace for clients that rely on MCP session state. This tool should only be used after explicitly asking the user to select one, " +
			"it should not be invoked as part of an automated process. Having the wrong workspace selected can lead to destructive actions being performed on unintended resources.",
		Annotations: mcputil.NonDestructiveAnnotations(true, false),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in selectWorkspaceArgs) (*mcp.CallToolResult, any, error) {
		if err := gate.canAccessWorkspace(ctx, in.OwnerID); err != nil {
			return mcpCallError(ctx, err), nil, nil
		}
		if err := gate.sessions.selectWorkspace(ctx, in.OwnerID); err != nil {
			return mcpCallError(ctx, core.MCPError(err)), nil, nil
		}
		return mcputil.RenderPlainText(fmt.Sprintf("Workspace %s selected", in.OwnerID))
	})
	mcputil.AddTool(srv, &mcp.Tool{
		Name:  "get_selected_workspace",
		Title: "Get selected workspace",
		Description: "Get the workspace stored in the session compatibility fallback. " +
			"Request-scoped workspaces supplied with an explicit workspaceId are not reflected by this tool. " +
			"When no workspace is selected, the result says so and explains how to choose one.",
		Annotations: mcputil.ReadOnlyAnnotations(),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
		workspace, err := gate.sessions.selected(ctx)
		if err != nil {
			return mcpCallError(ctx, core.MCPError(err)), nil, nil
		}
		if workspace == "" {
			// A normal result, not an error, since render-mcp-server a4d6fd3
			// (#307): some clients reduce an error result to a bare code, which
			// hides the steps for choosing a workspace.
			return mcputil.RenderPlainText(errNoWorkspace.Error())
		}
		return mcputil.RenderPlainText(fmt.Sprintf("The currently selected workspace is: %s", workspace))
	})
}
