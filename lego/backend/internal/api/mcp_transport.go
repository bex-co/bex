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
func mcpStreamableHandler(srv *mcp.Server) http.Handler {
	server := func(*http.Request) *mcp.Server { return srv }
	stream := mcp.NewStreamableHTTPHandler(server, &mcp.StreamableHTTPOptions{Stateless: true})
	single := mcp.NewStreamableHTTPHandler(server, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.Body == nil {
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
		if asksForProgress {
			stream.ServeHTTP(w, r)
			return
		}
		single.ServeHTTP(mcpJSONResponseWriter{w}, r)
	})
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
