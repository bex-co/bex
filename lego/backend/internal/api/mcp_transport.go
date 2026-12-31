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
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"mime"
	"net/http"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// mcpStreamableHandler serves an MCP server over the stateless streamable-HTTP
// transport and answers the way Render's MCP server does (w4/779).
//
// render-oss/render-mcp-server runs mark3labs/mcp-go, whose POST handler
// writes a request's response as application/json, and switches to
// text/event-stream only when the handling sends a notification first
// (mcp-go v1.4.0, server/streamable_http.go, at the commit the tools pin
// names). The Go SDK fixes one of the two per handler, so two handlers share
// the one server. A tools/call that asks for progress (a progressToken in its
// _meta) goes to the event stream: progress lines from wait_agent_sessions are
// the only notifications bex sends while handling a call. mcpGoAnswerWriter
// answers it as JSON when its answer comes before any notification, as
// mcp-go does. Every other request is answered as JSON. /mcp/cloud-agents
// answers every request on Devin's event stream instead (devinAnswerWriter,
// w37/087). It serves POST and DELETE alone, and reads no more than 4 MiB of
// a body, as Devin's server does (admitDevinRequest, w37/091), so it holds no
// listening stream and has no session to end.
//
// The SDK's event stream answered tools/list's 700 KB uncompressed: withGzip
// never compresses text/event-stream, and the SDK's no-transform kept
// Cloudflare from compressing it either. Taking 1–12 s to arrive, it was most
// of the wait that made Claude Code and OpenCode give up on bex's tools.
// As JSON, withGzip sends it as about 100 KB.
//
// The event stream carries no keep-alive comment: mcp-go writes none on a
// POST's stream, and render-mcp-server sets no heartbeat (cmd/server.go). The
// go-sdk writes one after 30 s of quiet since v1.9.0 (w37/047).
//
// Each POST asks server for the server, so mounting the handler builds none.
func mcpStreamableHandler(server func() *mcp.Server, at mcpEndpoint) http.Handler {
	if at.active == nil {
		at.active = newMCPActiveSessions(time.Now)
	}
	if at.listens == nil {
		at.listens = new(core.StreamLeases)
	}
	at.listenCaps = cmp.Or(at.listenCaps, DefaultMCPListenCaps)
	get := func(*http.Request) *mcp.Server { return server() }
	stream := mcp.NewStreamableHTTPHandler(get, &mcp.StreamableHTTPOptions{Stateless: true, StreamKeepAlive: -1})
	single := mcp.NewStreamableHTTPHandler(get, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case at.path == cloudAgentsMountPath:
			if !admitDevinRequest(w, r) {
				return
			}
		case r.Method == http.MethodPost:
		case r.Method == http.MethodGet, r.Method == http.MethodDelete:
			at.serveGetOrDelete(w, r)
			return
		case r.Method == http.MethodHead:
			w.WriteHeader(http.StatusOK)
			return
		default:
			http.NotFound(w, r)
			return
		}
		if r.Body == nil {
			stream.ServeHTTP(w, r)
			return
		}
		body, err := io.ReadAll(r.Body)
		_ = r.Body.Close()
		if devinBodyRanOver(w, err) {
			return
		}
		if err != nil {
			// Let the SDK meet the same read error it always did.
			r.Body = io.NopCloser(io.MultiReader(bytes.NewReader(body), errReader{err}))
			stream.ServeHTTP(w, r)
			return
		}
		if r.Method == http.MethodDelete { // only /mcp/cloud-agents reads one
			answerDevinDelete(w, r.Header)
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		r, served, ok := at.session(w, r, body)
		if !ok {
			return
		}
		answer := &mcpAnswerWriter{ResponseWriter: w}
		ctx, page := withMCPListingPage(r.Context())
		r = r.WithContext(ctx)
		listing := &mcpListingWriter{ResponseWriter: answer, page: page, gzip: clientAcceptsGzip(r), devin: served.devin, modern: served.modern()}
		switch {
		case served.devin:
			func() {
				devin := newDevinAnswerWriter(listing, served, cmp.Or(at.devinPing, devinPingEvery))
				defer devin.finish()
				stream.ServeHTTP(devin, r)
			}()
		default:
			handler := single
			if served.progress {
				handler = stream
			}
			goAnswer := &mcpGoAnswerWriter{ResponseWriter: mcpCacheControlWriter{listing}, served: served, hold: served.progress}
			handler.ServeHTTP(goAnswer, r)
			goAnswer.finish()
		}
		answer.rethrow()
	})
}

// mcpEndpoint is one streamable-HTTP MCP mount: the path it is served at,
// the metrics that count its sessionless POSTs (nil counts nothing), the
// channel whose close ends its held GET streams (nil holds them until the
// client leaves), and the sessions this process keeps among its active ones
// (nil: mcpStreamableHandler makes them, on the wall clock).
//
// Each held GET stream also holds a lease of listenCaps (zero:
// DefaultMCPListenCaps) in listens, which every mount of a Server shares (nil:
// the mount's own, which mcpStreamableHandler makes), across replicas through
// listenStore when it is set. workspaceOf names the caller's workspace for the
// workspace cap (nil, or "" for a caller with none: no workspace cap).
// devinPing is how often a request's event stream on /mcp/cloud-agents
// carries Devin's ping (zero: devinPingEvery).
type mcpEndpoint struct {
	path        string
	metrics     *OriginMetrics
	goingAway   <-chan struct{}
	active      *mcpActiveSessions
	listens     *core.StreamLeases
	listenCaps  core.StreamCaps
	listenStore core.StreamLeaseStore
	workspaceOf func(context.Context) string
	devinPing   time.Duration
}

// DefaultMCPListenCaps bound the held MCP GET streams, which /mcp alone holds
// since w37/091. A client holds one for each session it runs, so one
// subject's 100 is a hundred agents at once on one login or key, and a
// workspace's 500 leaves the other half of the total to everyone else. Past a
// cap the GET is refused and the client goes on over POST, as with a server
// that offers no listening stream: the go-sdk, TypeScript, Python and Rust
// clients all read a refused GET so. 1,000 across the replicas is at most a
// quarter of one replica's memory: a stream costs about 36 KiB and two
// goroutines, and 122 KiB with its request's headers at the listener's bound.
var DefaultMCPListenCaps = core.StreamCaps{Max: 1000, PerSubject: 100, PerWorkspace: 500}

const mcpListenRefusal = "too many active MCP listening streams"

// mcpEndpointPaths are the streamable-HTTP MCP mounts (server.go).
var mcpEndpointPaths = []string{"/mcp", cloudAgentsMountPath}

// serveGetOrDelete answers /mcp's GET and DELETE as mark3labs/mcp-go v1.4.0's
// handleGet and handleDelete answer them for Render's server
// (server/streamable_http.go:1044 and :1254), where the go-sdk's stateless
// handler answered 405 (w37/m990). A request in the 2026-07-28 protocol, which
// has no sessions, answers 405 naming subscriptions/listen, and a protocol
// version neither SDK knows answers 400; a missing version is accepted.
// mcp-go writes its refusals as http.Error does.
//
// DELETE then answers 200 with no body whatever the session id: mcp-go's
// session id manager has nothing to terminate, and the selection lives on in
// its own store (render-mcp-server pkg/session), as it does here.
//
// GET opens the listening stream: 200 text/event-stream, flushed, and held
// with nothing sent on it until the client leaves. A GET past listenCaps is
// refused 429 instead. Render's server sends nothing on it either (no tool list
// changes at run time, no heartbeat). The request budget does not end it
// (budgetExempt), and the server's write timeout is lifted for it, as for a log
// tail. At shutdown the stream ends, and the client opens it again on another
// replica.
//
// A GET keeps its session among the active ones while it is held, and a
// DELETE lets go of the session (mcpActiveSessions).
func (at mcpEndpoint) serveGetOrDelete(w http.ResponseWriter, r *http.Request) {
	switch version := r.Header.Get(mcpProtocolVersionHeader); {
	case version >= mcpSessionlessProtocol:
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, r.Method+" is not supported in protocol version "+mcpSessionlessProtocol+": server-to-client messages use subscriptions/listen", http.StatusMethodNotAllowed)
		return
	case mcpUnknownProtocolVersion(version):
		http.Error(w, "Unsupported protocol version: "+version, http.StatusBadRequest)
		return
	}
	id := r.Header.Get(mcpSessionHeader)
	if r.Method == http.MethodDelete {
		at.active.end(id)
		w.WriteHeader(http.StatusOK)
		return
	}
	policy := core.StreamPolicy{Kind: core.StreamKindMCPListen, StreamCaps: at.listenCaps, Store: at.listenStore}
	_, release, err := at.listens.Acquire(r.Context(), policy, func() (string, error) {
		if at.workspaceOf == nil {
			return "", nil
		}
		return at.workspaceOf(r.Context()), nil
	})
	if err != nil {
		core.WriteStreamRefusal(w, policy, mcpListenRefusal)
		return
	}
	defer release()
	// Without an id, mcp-go makes up one no client knows.
	if id != "" {
		defer at.active.listen(id)()
	}
	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Time{})
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-store")
	h.Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)
	_ = rc.Flush()
	select {
	case <-r.Context().Done():
	case <-at.goingAway:
	}
}

// mcpKnownProtocolVersions are the protocol versions the go-sdk knows, the
// five mcp-go v1.4.0 knows too (mcp/version.go ValidProtocolVersions).
var mcpKnownProtocolVersions = mcp.SupportedProtocolVersions()

// mcpUnknownProtocolVersion reports a protocol version header that names a
// version neither SDK knows; a missing one is accepted, as mcp-go accepts it.
func mcpUnknownProtocolVersion(version string) bool {
	return version != "" && !slices.Contains(mcpKnownProtocolVersions, version)
}

// mcpRequestMethods are the methods bex serves, the ones it hands to the
// go-sdk. answerUnserved answers a request for any other, and every
// notification.
var mcpRequestMethods = []string{"initialize", "ping", "tools/list", "tools/call"}

// mcpRefusedMethods are the request methods mcp-go v1.4.0's dispatcher knows
// and refuses for Render's server, each with its sentence: that server has
// tools and no other capability, and speaks no protocol from 2026-07-28 on.
// The go-sdk would answer most of them, with an empty list of prompts or
// resources or a log level it accepts and never uses (w34-routine/560).
var mcpRefusedMethods = map[string]string{
	"logging/setLevel":         "logging not supported",
	"prompts/list":             "prompts not supported",
	"prompts/get":              "prompts not supported",
	"resources/list":           "resources not supported",
	"resources/templates/list": "resources not supported",
	"resources/read":           "resources not supported",
	"resources/subscribe":      "resources not supported",
	"resources/unsubscribe":    "resources not supported",
	"completion/complete":      "completions not supported",
	"tasks/get":                "tasks not supported",
	"tasks/list":               "tasks not supported",
	"tasks/result":             "tasks not supported",
	"tasks/cancel":             "tasks not supported",
	"server/discover":          `"server/discover" requires protocol version ` + mcpSessionlessProtocol + " or later",
	"subscriptions/listen":     `"subscriptions/listen" requires protocol version ` + mcpSessionlessProtocol + " or later",
}

// mcpMessage is what bex reads of a POSTed JSON-RPC message before the go-sdk
// does: the fields mark3labs/mcp-go v1.4.0's handlePost reads, with their
// types, so a body parses here exactly when it parses there, and the jsonrpc
// version and params, kept raw for the same reason.
type mcpMessage struct {
	JSONRPC mcpSentValues   `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  mcpSentValues   `json:"params"`
	Result  json.RawMessage `json:"result"`
	Error   json.RawMessage `json:"error"`
}

// mcpSentValues are the values of each member that reads into a field, in
// the message's order, where a json.RawMessage keeps the last. mcp-go reads
// each into the field's type, which can refuse the first of two.
type mcpSentValues []json.RawMessage

func (v *mcpSentValues) UnmarshalJSON(value []byte) error {
	*v = append(*v, bytes.Clone(value))
	return nil
}

// protocolVersion is the protocol version the message's params._meta names,
// "" when it names none, as mcp-go's detectRequestEra reads it.
func (m mcpMessage) protocolVersion() string {
	var params struct {
		Meta mcpSentValues `json:"_meta"`
	}
	for _, sent := range m.Params {
		if json.Unmarshal(sent, &params) != nil {
			return ""
		}
	}
	var meta map[string]any // the last sent
	for _, sent := range params.Meta {
		meta = nil
		if json.Unmarshal(sent, &meta) != nil {
			return ""
		}
	}
	version, _ := meta[mcpMetaProtocolVersion].(string)
	return version
}

// isResponse reports a client's JSON-RPC response: an id and no method.
func (m mcpMessage) isResponse() bool { return m.Method == "" && m.ID != nil }

// isEmptyResponse reports a client's response whose result and error are both
// empty, which mcp-go acknowledges with 202 in any protocol and session.
func (m mcpMessage) isEmptyResponse() bool {
	return m.isResponse() && mcpJSONEmpty(m.Result) && mcpJSONEmpty(m.Error)
}

// mcpJSONEmpty is mcp-go's isJSONEmpty (server/streamable_http.go) for a
// value encoding/json has checked: missing, null, {} or [].
func mcpJSONEmpty(raw json.RawMessage) bool {
	value := bytes.TrimSpace(raw)
	switch {
	case mcpJSONNull(value):
		return true
	case value[0] == '{' || value[0] == '[':
		return len(bytes.TrimSpace(value[1:len(value)-1])) == 0
	}
	return false
}

// answerUnserved answers a message the go-sdk is not to see as mcp-go
// v1.4.0's dispatcher answers it for Render's server (server/request_handler.go
// HandleMessage), in its order, and reports whether it did (w34-routine/559,
// w37/065). The go-sdk refuses most of these 400 in plain text before any
// middleware sees it, which a client reads as a broken transport.
//
//   - a jsonrpc that is no string: -32700 "Failed to parse message";
//   - a numeric id no float64 holds: -32600 "Invalid request id";
//   - a jsonrpc other than "2.0", or none: -32600 "Invalid JSON-RPC version";
//   - a notification, a message with no id or a null one, whatever its
//     method: -32700 "Failed to parse notification" when mcp-go cannot read its
//     params (mcpGoReadsNotification), and otherwise 202. The go-sdk has
//     nothing to do for one: each POST is a connection of its own there, so
//     it has no request to cancel, and it refuses some that mcp-go reads
//     (w37/102);
//   - a request that carries a result, which mcp-go takes for an answer to a
//     request of its own: 202;
//   - a request for a method bex does not serve: -32601 "Method <m> not found",
//     or the sentence mcp-go refuses that method with (mcpRefusedMethods).
//
// Each error is a JSON-RPC error under HTTP 200, since mcp-go maps error
// codes onto HTTP statuses only in the 2026-07-28 protocol, with the request's
// id as mcp-go writes it back (dispatchedID). session, when set, is the id an
// initialize opens, which mcp-go sends with any JSON answer to one.
func (m mcpMessage) answerUnserved(w http.ResponseWriter, session string) bool {
	refuse := func(id any, code int64, words string) bool {
		if session != "" {
			w.Header().Set(mcpSessionHeader, session)
		}
		writeMCPGoError(w, http.StatusOK, id, code, words, nil)
		return true
	}
	accept := func() bool {
		w.WriteHeader(http.StatusAccepted)
		return true
	}
	var version string
	for _, sent := range m.JSONRPC {
		if json.Unmarshal(sent, &version) != nil {
			return refuse(nil, jsonrpc.CodeParseError, "Failed to parse message")
		}
	}
	id, ok := m.dispatchedID()
	switch {
	case !ok:
		return refuse(nil, jsonrpc.CodeInvalidRequest, "Invalid request id")
	case version != "2.0":
		return refuse(id, jsonrpc.CodeInvalidRequest, "Invalid JSON-RPC version")
	case id == nil:
		for _, params := range m.Params {
			if !mcpGoReadsNotification(params) {
				return refuse(nil, jsonrpc.CodeParseError, "Failed to parse notification")
			}
		}
		return accept()
	case !mcpJSONNull(m.Result):
		return accept()
	case slices.Contains(mcpRequestMethods, m.Method):
		return false
	}
	refusal, known := mcpRefusedMethods[m.Method]
	if !known {
		refusal = "Method " + m.Method + " not found"
	}
	return refuse(id, jsonrpc.CodeMethodNotFound, refusal)
}

// dispatchedID is the message's id as mcp-go's dispatcher reads it and writes
// it back: a number as mcpGoNumberID reads it, and any other value as it
// decodes, nil for none. ok is false for a number mcp-go reads no id from.
func (m mcpMessage) dispatchedID() (id any, ok bool) {
	if len(m.ID) == 0 {
		return nil, true
	}
	decoder := json.NewDecoder(bytes.NewReader(m.ID))
	decoder.UseNumber()
	if decoder.Decode(&id) != nil {
		return nil, false
	}
	if number, isNumber := id.(json.Number); isNumber {
		return mcpGoNumberID(number)
	}
	return id, true
}

// requestID is the message's id as mcp-go's handlePost reads it into an
// mcp.RequestId: a string or a number as the dispatcher reads it, and nil for
// any other value, which RequestId does not hold.
func (m mcpMessage) requestID() any {
	id, _ := m.dispatchedID()
	switch id.(type) {
	case string, int64, float64, json.Number:
		return id
	}
	return nil
}

// mcpGoNumberID is the id mcp-go v1.4.0 reads from a JSON number (mcp/types.go
// RequestId.UnmarshalJSON, mcp/request_id_number.go): an integer that fits
// int64 as that int64, any other integer as written, and a fraction as the
// nearest float64, or as an int64 when that float64 is whole. ok is false for
// a fraction past float64's range. The exponent is read without expanding
// it, so 1e999999999 costs no more than its text.
func mcpGoNumberID(number json.Number) (any, bool) {
	text := number.String()
	mantissa, exponent := text, int64(0)
	if i := strings.IndexAny(text, "eE"); i >= 0 {
		mantissa = text[:i]
		// Past int64 the exponent saturates, and no digit count a body holds
		// can bring it back across zero.
		exponent, _ = strconv.ParseInt(text[i+1:], 10, 64)
		exponent = min(max(exponent, -1<<40), 1<<40)
	}
	sign, digits := "", mantissa
	if rest, negative := strings.CutPrefix(mantissa, "-"); negative {
		sign, digits = "-", rest
	}
	if whole, fraction, found := strings.Cut(digits, "."); found {
		digits = whole + fraction
		exponent -= int64(len(fraction))
	}
	digits = strings.TrimLeft(digits, "0")
	significant := strings.TrimRight(digits, "0")
	exponent += int64(len(digits) - len(significant))
	switch {
	case significant == "":
		return int64(0), true
	case exponent < 0:
		f, err := strconv.ParseFloat(text, 64)
		if err != nil {
			return nil, false
		}
		if f == math.Trunc(f) && f >= -(1<<63) && f < 1<<63 {
			return int64(f), true
		}
		return f, true
	case int64(len(significant))+exponent <= 19:
		if i, err := strconv.ParseInt(sign+significant+strings.Repeat("0", int(exponent)), 10, 64); err == nil {
			return i, true
		}
	}
	return number, true
}

// mcpJSONNull reports a value encoding/json has checked that is missing or
// null, which mcp-go reads into an any as nil.
func mcpJSONNull(raw json.RawMessage) bool {
	value := bytes.TrimSpace(raw)
	return len(value) == 0 || string(value) == "null"
}

// writeMCPGoError writes a JSON-RPC error as mcp-go v1.4.0 writes one: as
// application/json under status, encoded by a json.Encoder, so with its
// newline, and with data only when there is some.
func writeMCPGoError(w http.ResponseWriter, status int, id any, code int64, message string, data json.RawMessage) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(struct {
		JSONRPC string        `json:"jsonrpc"`
		ID      any           `json:"id"`
		Error   jsonrpc.Error `json:"error"`
	}{"2.0", id, jsonrpc.Error{Code: code, Message: message, Data: data}})
}

type errReader struct{ err error }

func (e errReader) Read([]byte) (int, error) { return 0, e.err }

// mcpAnswerWriter keeps a panic in writing an MCP answer to its own request
// (w36/029). The SDK writes from the goroutine that handled the message, past
// every MCP middleware, and the write runs bex's own wrappers there (the held
// audit rows, gzip, the request metrics). The panic becomes a failed write,
// which ends the SDK's answer, and rethrow raises it again on the request's
// own goroutine, where OriginMetrics counts and answers it as any HTTP
// handler's. By then the SDK has let go of the writer.
type mcpAnswerWriter struct {
	http.ResponseWriter
	panicked any
}

var errMCPAnswerPanicked = errors.New("writing the MCP answer panicked")

// keep is deferred around each write: it holds the panic for rethrow and fails
// the write with err.
func (w *mcpAnswerWriter) keep(err *error) {
	p := recover()
	if p == nil {
		return
	}
	*err = errMCPAnswerPanicked
	if p != http.ErrAbortHandler {
		// Raised again it has another stack, so it carries this one, which names
		// the fault, to bex-api's log.
		p = fmt.Sprintf("%v\n%s", p, debug.Stack())
	}
	w.panicked = p
}

func (w *mcpAnswerWriter) WriteHeader(code int) {
	if w.panicked != nil {
		return
	}
	defer w.keep(new(error))
	w.ResponseWriter.WriteHeader(code)
}

func (w *mcpAnswerWriter) Write(b []byte) (n int, err error) {
	if w.panicked != nil {
		return 0, errMCPAnswerPanicked // nothing follows a write that stopped halfway
	}
	defer w.keep(&err)
	return w.ResponseWriter.Write(b)
}

// FlushError is the flush http.ResponseController, and so the SDK, uses.
func (w *mcpAnswerWriter) FlushError() (err error) {
	if w.panicked != nil {
		return errMCPAnswerPanicked
	}
	defer w.keep(&err)
	return http.NewResponseController(w.ResponseWriter).Flush()
}

// Unwrap lets http.ResponseController reach the writer underneath.
func (w *mcpAnswerWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// rethrow raises the panic a write met, if any.
func (w *mcpAnswerWriter) rethrow() {
	if w.panicked != nil {
		panic(w.panicked)
	}
}

// mcpCacheControlWriter keeps the API's Cache-Control: no-store on an MCP
// answer, which can carry environment values, keys and query results (w4/522,
// w37/m1144). The SDK sets "no-cache, no-transform" on every POST answer. An
// event stream keeps no-transform, so no proxy holds or re-encodes it. A JSON
// answer drops it: it would also tell Cloudflare never to change a body's
// encoding, and a gzip answer from withGzip would then reach a client that
// never offered gzip. Render's server, mcp-go, sets no Cache-Control on a JSON
// answer and no-cache on a stream; no MCP client caches either.
//
// A stream also drops the X-Accel-Buffering: no that the go-sdk sets since
// v1.9.0: mcp-go never sends it, and only nginx reads it (w37/047).
type mcpCacheControlWriter struct{ http.ResponseWriter }

func (w mcpCacheControlWriter) fixHeader() {
	h := w.Header()
	switch mediaType, _, _ := mime.ParseMediaType(h.Get("Content-Type")); mediaType {
	case "application/json":
		h.Set("Cache-Control", "no-store")
	case "text/event-stream":
		h.Set("Cache-Control", "no-store, no-transform")
		h.Del("X-Accel-Buffering")
	}
}

func (w mcpCacheControlWriter) WriteHeader(code int) {
	w.fixHeader()
	w.ResponseWriter.WriteHeader(code)
}

func (w mcpCacheControlWriter) Write(b []byte) (int, error) {
	w.fixHeader()
	return w.ResponseWriter.Write(b)
}

// Unwrap lets http.ResponseController reach the writer underneath.
func (w mcpCacheControlWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// mcpGoAnswerWriter writes the go-sdk's answer to a request for a method bex
// serves as mark3labs/mcp-go v1.4.0's handlePost writes its own for Render's
// server (server/streamable_http.go), the event stream's lines included
// (w37/m1153):
//
//   - the request's id as mcp-go writes it back, in place of the stand-in the
//     go-sdk answered (serveAsMCPGo);
//   - encoded as mcp-go's json.Encoder encodes it, with <, >, & and the line
//     and paragraph separators escaped, and a JSON answer ending with its
//     newline;
//   - a tools/list result without the ttlMs and cacheScope the go-sdk adds to
//     every list result: mcp-go adds caching hints only in 2026-07-28
//     (server/response.go decorateResponse), which bex does not serve;
//   - an event stream only once a notification comes before the answer: with
//     hold set, the go-sdk's stream waits for its first event, and an answer
//     that comes first is written as JSON instead.
//
// The go-sdk writes each answer and each event in one Write.
type mcpGoAnswerWriter struct {
	http.ResponseWriter
	served mcpServed
	hold   bool
	status int // the status a held stream was given
}

func (w *mcpGoAnswerWriter) WriteHeader(code int) {
	if w.hold {
		w.status = code
		return
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *mcpGoAnswerWriter) Write(b []byte) (int, error) {
	n := len(b)
	if w.hold {
		w.hold = false
		if message, ok := bytes.CutPrefix(b, []byte("event: message\ndata: ")); ok && bytes.HasPrefix(message, []byte(mcpAnswerHead)) {
			h := w.Header()
			h.Set("Content-Type", "application/json")
			h.Del("Connection")
			h.Del("X-Accel-Buffering")
			b = bytes.TrimSuffix(message, []byte("\n\n"))
		}
		if w.status != 0 {
			w.ResponseWriter.WriteHeader(w.status)
		}
	}
	if _, err := w.ResponseWriter.Write(w.served.mcpGoBytes(b, w.Header().Get("Content-Type"))); err != nil {
		return 0, err
	}
	return n, nil
}

// FlushError is the flush http.ResponseController, and so the SDK, uses. A
// held stream has sent nothing yet.
func (w *mcpGoAnswerWriter) FlushError() error {
	if w.hold {
		return nil
	}
	return http.NewResponseController(w.ResponseWriter).Flush()
}

// finish sends a held stream's status when the go-sdk wrote no event.
func (w *mcpGoAnswerWriter) finish() {
	if w.hold && w.status != 0 {
		w.hold = false
		w.ResponseWriter.WriteHeader(w.status)
	}
}

// Unwrap lets http.ResponseController reach the writer underneath.
func (w *mcpGoAnswerWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// mcpGoEscaper escapes what encoding/json's encoder escapes in a string and
// the go-sdk's does not. None of these is JSON syntax, so each sits in a
// string.
var mcpGoEscaper = strings.NewReplacer("<", `\u003c`, ">", `\u003e`, "&", `\u0026`, "\u2028", `\u2028`, "\u2029", `\u2029`)

// mcpGoBytes is what mcp-go writes for b, one JSON answer or one event of a
// stream the go-sdk wrote for the request.
func (s mcpServed) mcpGoBytes(b []byte, contentType string) []byte {
	mediaType, _, _ := mime.ParseMediaType(contentType)
	if mediaType != "application/json" && mediaType != "text/event-stream" {
		return b
	}
	b = s.withID(b)
	if bytes.ContainsAny(b, "<>&\u2028\u2029") {
		b = []byte(mcpGoEscaper.Replace(string(b)))
	}
	if mediaType != "application/json" {
		return b
	}
	b = s.mcpGoResult(b)
	return append(b[:len(b):len(b)], '\n')
}

// mcpAnswerHead begins each answer the go-sdk writes, and none of its other
// messages: they are notifications, since a stateless server sends no request.
const mcpAnswerHead = `{"jsonrpc":"2.0","id":`

// withID is the go-sdk's answer b with the request's id in place of the
// stand-in it answered.
func (s mcpServed) withID(b []byte) []byte {
	if s.standIn == "" {
		return b
	}
	at := bytes.Index(b, []byte(mcpAnswerHead+s.standIn))
	if at < 0 {
		return b
	}
	at += len(mcpAnswerHead)
	return slices.Concat(b[:at], s.id, b[at+len(s.standIn):])
}

// mcpGoResult is the go-sdk's answer b with its result as mcp-go writes it:
// a tools/list result without ttlMs and cacheScope, and an initialize
// result's members in mcp-go's order.
func (s mcpServed) mcpGoResult(b []byte) []byte {
	switch s.method {
	case "tools/list":
		return dropMCPCacheable(b)
	case "initialize":
		return orderMCPGoInitializeResult(b)
	}
	return b
}

// mcpGoInitializeResult is the order of mcp-go's mcp.InitializeResult
// members, where the go-sdk's are sorted.
var mcpGoInitializeResult = []string{"_meta", "protocolVersion", "capabilities", "serverInfo", "instructions"}

// orderMCPGoInitializeResult writes an initialize answer's result members in
// mcp-go's order.
func orderMCPGoInitializeResult(answer []byte) []byte {
	rank := func(m mcpGoMember) int {
		if i := slices.Index(mcpGoInitializeResult, m.key); i >= 0 {
			return i
		}
		return len(mcpGoInitializeResult)
	}
	return editMCPResult(answer, func(result []mcpGoMember) []mcpGoMember {
		slices.SortStableFunc(result, func(a, b mcpGoMember) int { return rank(a) - rank(b) })
		return result
	})
}

// editMCPResult is answer with its result's members as edit leaves them; an
// answer with no result object is as it was.
func editMCPResult(answer []byte, edit func([]mcpGoMember) []mcpGoMember) []byte {
	members, ok := mcpObjectMembers(answer)
	if !ok {
		return answer
	}
	for i, member := range members {
		if result, ok := mcpObjectMembers(member.value); member.key == "result" && ok {
			members[i].value = mcpObject(edit(result))
		}
	}
	return mcpObject(members)
}

// dropMCPCacheable takes out the ttlMs and cacheScope the go-sdk writes first
// in a list result (mcp.Cacheable), "result":{"ttlMs":0,"cacheScope":"public",.
func dropMCPCacheable(b []byte) []byte {
	const result, ttl, scope = `"result":{`, `"ttlMs":`, `,"cacheScope":"`
	at := bytes.Index(b, []byte(result+ttl))
	if at < 0 {
		return b
	}
	start := at + len(result)
	rest := b[start+len(ttl):]
	rest, ok := bytes.CutPrefix(bytes.TrimLeft(rest, "-0123456789"), []byte(scope))
	end := bytes.IndexByte(rest, '"')
	if !ok || end < 0 {
		return b
	}
	rest = bytes.TrimPrefix(rest[end+1:], []byte(","))
	return slices.Concat(b[:start], rest)
}
