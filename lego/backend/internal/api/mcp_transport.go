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
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"slices"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// mcpStreamableHandler serves srv over the stateless streamable-HTTP
// transport and answers the way Render's MCP server does (w4/779).
//
// render-oss/render-mcp-server runs mark3labs/mcp-go, whose POST handler
// writes a request's response as application/json, and switches to
// text/event-stream only when the handling sends a notification first
// (mcp-go v1.4.0, server/streamable_http.go, at the commit the tools pin
// names). The Go SDK fixes one of the two per handler, so two handlers share
// the one server. A request that asks for progress (a progressToken in its
// _meta) keeps the event stream: progress lines from wait_agent_sessions are
// the only notifications bex sends while handling a call. Every other request
// is answered as JSON.
//
// The SDK's event stream answered tools/list's 700 KB uncompressed: withGzip
// never compresses text/event-stream, and the SDK's no-transform kept
// Cloudflare from compressing it either. Taking 1–12 s to arrive, it was most
// of the wait that made Claude Code and OpenCode give up on bex's tools.
// As JSON, withGzip sends it as about 100 KB.
func mcpStreamableHandler(srv *mcp.Server, at mcpEndpoint) http.Handler {
	server := func(*http.Request) *mcp.Server { return srv }
	stream := mcp.NewStreamableHTTPHandler(server, &mcp.StreamableHTTPOptions{Stateless: true})
	single := mcp.NewStreamableHTTPHandler(server, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPost:
		case http.MethodGet, http.MethodDelete:
			at.serveGetOrDelete(w, r)
			return
		case http.MethodHead:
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
		if err != nil {
			// Let the SDK meet the same read error it always did.
			r.Body = io.NopCloser(io.MultiReader(bytes.NewReader(body), errReader{err}))
			stream.ServeHTTP(w, r)
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		initialize, asksForProgress := peekMCPMessages(body)
		r, ok := mcpHTTPSession(w, r, initialize)
		if !ok {
			return
		}
		if !initialize && mcpSessionFrom(r.Context()) == "" && r.Header.Get("Mcp-Protocol-Version") < mcpSessionlessProtocol {
			at.countSessionless(r, body)
		}
		if asksForProgress {
			stream.ServeHTTP(w, r)
			return
		}
		single.ServeHTTP(mcpJSONResponseWriter{w}, r)
	})
}

// mcpEndpoint is one streamable-HTTP MCP mount: the path it is served at,
// the metrics that count its sessionless POSTs (nil counts nothing), and the
// channel whose close ends its held GET streams (nil holds them until the
// client leaves).
type mcpEndpoint struct {
	path      string
	metrics   *OriginMetrics
	goingAway <-chan struct{}
}

// mcpEndpointPaths are the streamable-HTTP MCP mounts (server.go).
var mcpEndpointPaths = []string{"/mcp", cloudAgentsMountPath}

// serveGetOrDelete answers GET and DELETE as mark3labs/mcp-go v1.4.0's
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
// with nothing sent on it until the client leaves. Render's server sends
// nothing on it either (no tool list changes at run time, no heartbeat). The
// request budget does not end it (budgetExempt), and the server's write
// timeout is lifted for it, as for a log tail. At shutdown the stream ends,
// and the client opens it again on another replica.
func (at mcpEndpoint) serveGetOrDelete(w http.ResponseWriter, r *http.Request) {
	switch version := r.Header.Get("Mcp-Protocol-Version"); {
	case version >= mcpSessionlessProtocol:
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, r.Method+" is not supported in protocol version "+mcpSessionlessProtocol+": server-to-client messages use subscriptions/listen", http.StatusMethodNotAllowed)
		return
	case version != "" && !slices.Contains(mcpKnownProtocolVersions, version):
		http.Error(w, "Unsupported protocol version: "+version, http.StatusBadRequest)
		return
	}
	if r.Method == http.MethodDelete {
		w.WriteHeader(http.StatusOK)
		return
	}
	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Time{})
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache")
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

// countSessionless counts a POST other than initialize that carries no
// Mcp-Session-Id, in a protocol that has sessions: a request or notification
// that Render's server answers 404 "Invalid session ID" and bex still
// serves, so the count says who would meet that answer (w37/m990). A batch,
// a client's response and a body that does not parse are not counted: mcp-go
// answers each before its session check.
func (at mcpEndpoint) countSessionless(r *http.Request, body []byte) {
	if at.metrics == nil {
		return
	}
	var message struct {
		Method string `json:"method"`
	}
	if json.Unmarshal(body, &message) != nil || message.Method == "" {
		return
	}
	at.metrics.observeSessionlessMCP(at.path, message.Method, r.Header.Get("User-Agent"))
}

type errReader struct{ err error }

func (e errReader) Read([]byte) (int, error) { return 0, e.err }

// peekMCPMessages reports whether a POSTed JSON-RPC message, or any message of
// a batch, is an initialize request, and whether any carries
// params._meta.progressToken. A body that does not parse is neither: the SDK
// refuses it either way.
func peekMCPMessages(body []byte) (initialize, asksForProgress bool) {
	if !bytes.Contains(body, []byte(`"progressToken"`)) && !bytes.Contains(body, []byte(`"initialize"`)) {
		return false, false
	}
	type message struct {
		Method string `json:"method"`
		Params struct {
			Meta struct {
				ProgressToken json.RawMessage `json:"progressToken"`
			} `json:"_meta"`
		} `json:"params"`
	}
	var batch []message
	if trimmed := bytes.TrimSpace(body); len(trimmed) > 0 && trimmed[0] == '[' {
		if json.Unmarshal(trimmed, &batch) != nil {
			return false, false
		}
	} else {
		var m message
		if json.Unmarshal(body, &m) != nil {
			return false, false
		}
		batch = []message{m}
	}
	for _, m := range batch {
		token := bytes.TrimSpace(m.Params.Meta.ProgressToken)
		initialize = initialize || m.Method == "initialize"
		asksForProgress = asksForProgress || len(token) > 0 && !bytes.Equal(token, []byte("null"))
	}
	return initialize, asksForProgress
}

// mcpJSONResponseWriter drops the SDK's no-transform from a JSON answer. The
// SDK sets "no-cache, no-transform" on every POST answer, which keeps a stream
// intact through proxies but also tells Cloudflare never to change a body's
// encoding: a gzip answer from withGzip would then reach a client that never
// offered gzip. mcp-go sets no Cache-Control on a JSON answer at all; this
// keeps no-cache.
type mcpJSONResponseWriter struct{ http.ResponseWriter }

func (w mcpJSONResponseWriter) fixHeader() {
	h := w.Header()
	if mediaType, _, _ := mime.ParseMediaType(h.Get("Content-Type")); mediaType == "application/json" {
		h.Set("Cache-Control", "no-cache")
	}
}

func (w mcpJSONResponseWriter) WriteHeader(code int) {
	w.fixHeader()
	w.ResponseWriter.WriteHeader(code)
}

func (w mcpJSONResponseWriter) Write(b []byte) (int, error) {
	w.fixHeader()
	return w.ResponseWriter.Write(b)
}

// Unwrap lets http.ResponseController reach the writer underneath.
func (w mcpJSONResponseWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }
