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
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// devinHeaderAnswer is a row of testdata/devin_mcp_header_answers.json: a
// POST of w37/089 to Devin's MCP server on mcp.deepwiki.com/mcp (the server
// mcp.devin.ai runs), with no token, on 2026-12-30, and Devin's answer. Its
// headers are sent in order, each value latin-1 text, one byte a character,
// and its body as written or, in BodyHex, as bytes. The answer is its status,
// its content type ("" for none) and its bytes, or for HTTP 200 the message
// of the one event Devin's stream carries, a result written as its kind as
// devinAnswer writes one.
type devinHeaderAnswer struct {
	Header      [][2]string
	Body        string
	BodyHex     string
	Status      int
	ContentType string
	Answer      string
}

func devinHeaderAnswers(t *testing.T) []devinHeaderAnswer {
	raw, err := os.ReadFile("testdata/devin_mcp_header_answers.json")
	if err != nil {
		t.Fatal(err)
	}
	var rows []devinHeaderAnswer
	if err := json.Unmarshal(raw, &rows); err != nil {
		t.Fatal(err)
	}
	return rows
}

// request is the row's POST, in session when it is not "".
func (row devinHeaderAnswer) request(t *testing.T, session string) *http.Request {
	body := []byte(row.Body)
	if row.BodyHex != "" {
		var err error
		if body, err = hex.DecodeString(row.BodyHex); err != nil {
			t.Fatal(err)
		}
	}
	r := httptest.NewRequest(http.MethodPost, cloudAgentsMountPath, bytes.NewReader(body))
	r.Header = http.Header{}
	for _, field := range row.Header {
		var latin1 []byte
		for _, c := range field[1] {
			latin1 = append(latin1, byte(c))
		}
		// As an HTTP server reads a field: without the spaces and tabs around it.
		r.Header.Add(field[0], strings.Trim(string(latin1), " \t"))
	}
	if session != "" {
		r.Header.Set(mcpSessionHeader, session)
	}
	return r
}

// /mcp/cloud-agents answers each row of devinHeaderAnswers as Devin's server
// answered it live (w37/089): its transport security check's 400 for a
// Content-Type, its transport's 406 for an Accept and 415 for a Content-Type,
// and its 2026-07-28 entry's answers for any protocol version header but the
// four the handshake reaches, each byte for byte, whatever the session and
// before it; and the requests the handshake transport serves, as in
// TestMCPDevinAnswers, a 2026-07-28 _meta read as nothing.
func TestMCPDevinHeaderAnswers(t *testing.T) {
	srv, _, _, _ := soleWorkspaceServer(t)
	h := srv.mcpToolsetHTTPHandler(ToolsetCloudAgents)
	rows := devinHeaderAnswers(t)
	if len(rows) < 342 {
		t.Fatalf("%d rows, want w37/089's 342", len(rows))
	}
	for _, row := range rows {
		sessions := []string{newMCPSessionID(), "", "abc"}
		if row.Status == http.StatusOK {
			sessions = sessions[:1] // bex keeps mcp-go's sessions (w37/m990)
		}
		for _, session := range sessions {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, row.request(t, session))
			if got := devinHeaderAnswered(rec, row); got != "" {
				t.Errorf("%v %.200q in session %q = %s,\n want Devin's %d %q %.300q", row.Header, row.Body+row.BodyHex, session, got, row.Status, row.ContentType, row.Answer)
			}
		}
	}
}

// devinHeaderAnswered is how rec differs from the row's answer, "" when it
// does not.
func devinHeaderAnswered(rec *httptest.ResponseRecorder, row devinHeaderAnswer) string {
	got := rec.Body.String()
	if row.Status == http.StatusOK {
		message, ok := devinStreamMessage(rec)
		if !ok {
			return "no event stream: " + rec.Result().Status + " " + strings.Join(rec.Header()["Content-Type"], ",") + " " + got
		}
		if strings.HasSuffix(row.Answer, `"}`) && strings.Contains(row.Answer, `,"result":"`) {
			var answer, want struct {
				ID     json.RawMessage
				Result json.RawMessage
			}
			_ = json.Unmarshal([]byte(row.Answer), &want)
			if json.Unmarshal([]byte(message), &answer) != nil || !bytes.Equal(answer.ID, want.ID) || `"`+devinResultKind(answer.Result)+`"` != string(want.Result) {
				return "a result of another kind: " + message
			}
			return ""
		}
		if message != row.Answer {
			return "the message " + message
		}
		return ""
	}
	contentType := strings.Join(rec.Header()["Content-Type"], ",")
	if rec.Code != row.Status || contentType != row.ContentType || got != row.Answer || rec.Header().Get(mcpSessionHeader) != "" {
		return rec.Result().Status + " " + contentType + " " + got + " (session " + rec.Header().Get(mcpSessionHeader) + ")"
	}
	return ""
}

// The rows too large for the file, read live on mcp.deepwiki.com the same
// day at its 2026-07-28 entry: Python's json.loads reads 9,994 arrays or
// objects deep and an integer of 4,300 digits, its sign aside, and no more.
func TestMCPDevinModernEntryReadsAsPythonsJSON(t *testing.T) {
	srv, _, _, _ := soleWorkspaceServer(t)
	h := srv.mcpToolsetHTTPHandler(ToolsetCloudAgents)
	const parseError = `{"jsonrpc":"2.0","error":{"code":-32700,"message":"Parse error"},"id":null}`
	noMeta := func(id string) string {
		return `{"jsonrpc":"2.0","id":` + id + `,"error":{"code":-32602,"message":"params._meta must be an object carrying the required 'io.modelcontextprotocol/protocolVersion' and 'io.modelcontextprotocol/clientCapabilities' envelope keys"}}`
	}
	ping := func(id, x string) string {
		return `{"jsonrpc":"2.0","id":` + id + `,"method":"ping","params":{"x":` + x + `}}`
	}
	nines := strings.Repeat("9", 4300)
	for _, c := range []struct{ name, body, want string }{
		{"9,994 deep in arrays", ping("1", strings.Repeat("[", 9992)+strings.Repeat("]", 9992)), noMeta("1")},
		{"9,995 deep in arrays", ping("1", strings.Repeat("[", 9993)+strings.Repeat("]", 9993)), parseError},
		{"9,994 deep in objects", ping("1", strings.Repeat(`{"a":`, 9991)+"{}"+strings.Repeat("}", 9991)), noMeta("1")},
		{"9,995 deep in objects", ping("1", strings.Repeat(`{"a":`, 9992)+"{}"+strings.Repeat("}", 9992)), parseError},
		{"an id of 4,300 digits", ping(nines, "1"), noMeta(nines)},
		{"a negative id of 4,300 digits", ping("-"+nines, "1"), noMeta("-" + nines)},
		{"an id of 4,301 digits", ping(nines+"9", "1"), parseError},
	} {
		row := devinHeaderAnswer{
			Header: [][2]string{{"Content-Type", "application/json"}, {"Accept", "application/json, text/event-stream"}, {mcpProtocolVersionHeader, "2025-01-01"}},
			Body:   c.body, Status: http.StatusBadRequest, ContentType: "application/json", Answer: c.want,
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, row.request(t, ""))
		if got := devinHeaderAnswered(rec, row); got != "" {
			t.Errorf("%s = %.300s, want %.300s", c.name, got, c.want)
		}
	}
}

// A header's bytes past ASCII are latin-1 characters to Devin's transport,
// whose str.strip takes NEL and no-break space for whitespace and any other
// as a character (read from the MCP Python SDK 2.3.0 under FastMCP 4.2.12,
// served on loopback, 2026-12-30).
func TestMCPDevinHeaderBytes(t *testing.T) {
	srv, _, _, _ := soleWorkspaceServer(t)
	h := srv.mcpToolsetHTTPHandler(ToolsetCloudAgents)
	const both = "application/json, text/event-stream"
	for _, c := range []struct {
		contentType, accept string
		status              int
	}{
		{"application/json\xa0", both, http.StatusOK},
		{"application/json\x85", both, http.StatusOK},
		{"application/json\xff", both, http.StatusUnsupportedMediaType},
		{"\xa0application/json", both, http.StatusBadRequest},
		{"application/json\xa0", "application/json\xa0, text/event-stream\xff", http.StatusNotAcceptable},
	} {
		r := mcpPost(`{"jsonrpc":"2.0","id":1,"method":"ping"}`, map[string]string{"Content-Type": c.contentType, "Accept": c.accept})
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if rec.Code != c.status {
			t.Errorf("Content-Type %q, Accept %q = %d %q, want Devin's %d", c.contentType, c.accept, rec.Code, rec.Body.String(), c.status)
		}
	}
}

// /mcp/cloud-agents answers a request by its method as Devin's server
// answered it live on mcp.deepwiki.com, with no token, on 2026-12-30
// (w37/091). Its route serves POST and DELETE alone: GET, HEAD, PUT, PATCH
// and OPTIONS each answer 405 text/plain "Method Not Allowed", Allow naming
// the two in either order, whatever their headers (a HEAD's words dropped on
// the wire). A DELETE ends no session:
// one in a protocol version outside the four the handshake reaches answers
// its 2026-07-28 entry's 405 with Allow: POST and no body, and any other its
// handshake transport's 405 -32600, with or without a session, an Accept or a
// body. Neither holds a stream or issues a session.
func TestMCPDevinMethodAnswers(t *testing.T) {
	srv, _, _, _ := soleWorkspaceServer(t)
	h := srv.mcpToolsetHTTPHandler(ToolsetCloudAgents)
	const (
		terminate = `{"jsonrpc":"2.0","id":null,"error":{"code":-32600,"message":"Method Not Allowed: Session termination not supported"}}`
		sse       = "text/event-stream"
	)
	headers := [][][2]string{
		nil,
		{{"Accept", sse}, {mcpProtocolVersionHeader, "2025-06-18"}, {mcpSessionHeader, newMCPSessionID()}},
		{{"Accept", sse}, {mcpProtocolVersionHeader, "2026-07-28"}},
		{{"Accept", ""}, {mcpProtocolVersionHeader, "2025-01-01"}},
		{{"Accept", sse}, {"Last-Event-ID", "3"}},
		{{"Accept", "application/json, text/event-stream"}},
	}
	type answer struct {
		status                   int
		contentType, allow, body string
	}
	check := func(what string, r *http.Request, want answer) {
		t.Helper()
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second) // a held stream ends here
		defer cancel()
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r.WithContext(ctx))
		allow := rec.Header().Get("Allow")
		if allow == "DELETE, POST" { // Devin's route names them in either order
			allow = "POST, DELETE"
		}
		if rec.Code != want.status || strings.Join(rec.Header()["Content-Type"], ",") != want.contentType || allow != want.allow ||
			rec.Body.String() != want.body || rec.Header().Get(mcpSessionHeader) != "" {
			t.Errorf("%s = %d %q Allow %q %q (session %q), want Devin's %d %q Allow %q %q", what, rec.Code, rec.Header()["Content-Type"], rec.Header().Get("Allow"),
				rec.Body.String(), rec.Header().Get(mcpSessionHeader), want.status, want.contentType, want.allow, want.body)
		}
	}
	notAllowed := answer{http.StatusMethodNotAllowed, "text/plain; charset=utf-8", "POST, DELETE", "Method Not Allowed"}
	for _, method := range []string{http.MethodGet, http.MethodHead, http.MethodPut, http.MethodPatch, http.MethodOptions} {
		for _, header := range headers {
			r := devinHeaderAnswer{Header: header}.request(t, "")
			r.Method = method
			check(fmt.Sprintf("%s %v", method, header), r, notAllowed)
		}
	}

	handshake := answer{http.StatusMethodNotAllowed, "application/json", "", terminate}
	modern := answer{http.StatusMethodNotAllowed, "", http.MethodPost, ""}
	for _, c := range []struct {
		header [][2]string
		body   string
		want   answer
	}{
		{nil, "", handshake},
		{[][2]string{{mcpProtocolVersionHeader, "2025-06-18"}}, "", handshake},
		{[][2]string{{mcpProtocolVersionHeader, "2025-11-25"}, {mcpSessionHeader, "abc"}}, "", handshake},
		{[][2]string{{mcpSessionHeader, newMCPSessionID()}}, "", handshake},
		{[][2]string{{"Content-Type", "text/plain"}}, "x", handshake},
		{[][2]string{{mcpProtocolVersionHeader, "2026-07-28"}}, "", modern},
		{[][2]string{{mcpProtocolVersionHeader, "2025-01-01"}}, "", modern},
		{[][2]string{{mcpProtocolVersionHeader, ""}}, "", modern},
		{[][2]string{{mcpProtocolVersionHeader, "2026-07-28"}, {"Accept", "application/json, text/event-stream"}}, "", modern},
	} {
		r := devinHeaderAnswer{Header: c.header, Body: c.body}.request(t, "")
		r.Method = http.MethodDelete
		check(fmt.Sprintf("DELETE %v %q", c.header, c.body), r, c.want)
	}
}

// devinCORSServer is the whole handler with the API's CORS on for the
// dashboard's origin.
func devinCORSServer(t *testing.T) http.Handler {
	srv := NewServer(&core.Base{Client: fakeClient(), Namespace: "default"}, Deps{})
	srv.HydraAdminURL = fakeHydraURL(t)
	srv.KratosURL = fakeKratos(t).URL
	srv.OAuthIssuer, srv.OAuthResource = "https://oauth.bex.co", "https://api.bex.co/mcp"
	srv.CORSOrigin = corsTestOrigin
	return buildHandler(t, srv)
}

// An OPTIONS on /mcp/cloud-agents answers as mcp.devin.ai and
// mcp.deepwiki.com did on 2026-12-30 (w37/096), with no token asked and
// whatever one it carries: a preflight Starlette's CORS answer, and any other
// the route's 405.
func TestMCPDevinPreflight(t *testing.T) {
	h := devinCORSServer(t)
	const (
		origin, method = "Origin", "Access-Control-Request-Method"
		headers        = "Access-Control-Request-Headers"
		network        = "Access-Control-Request-Private-Network"
		anyOrigin      = "https://example.com"
	)
	type answer struct {
		status int
		body   string
		cors   http.Header
	}
	preflight := func(status int, body string, allowHeaders ...string) answer {
		return answer{status, body, devinPreflightHeaders(allowHeaders...)}
	}
	ok := func(allowHeaders ...string) answer { return preflight(http.StatusOK, "OK", allowHeaders...) }
	refused := func(what string) answer { return preflight(http.StatusBadRequest, "Disallowed CORS "+what) }
	bare := answer{http.StatusMethodNotAllowed, "Method Not Allowed", http.Header{"Allow": {"POST, DELETE"}, "Vary": {"Origin"}}}
	readable := answer{bare.status, bare.body, bare.cors.Clone()}
	readable.cors.Set("Access-Control-Allow-Origin", "*")
	readable.cors.Set("Access-Control-Expose-Headers", "WWW-Authenticate, Mcp-Session-Id")
	for _, c := range []struct {
		header [][2]string
		want   answer
	}{
		{[][2]string{{origin, anyOrigin}, {method, "POST"}, {headers, "authorization, content-type"}}, ok("authorization, content-type")},
		{[][2]string{{origin, corsTestOrigin}, {method, "POST"}}, ok()},
		{[][2]string{{origin, "null"}, {method, "POST"}}, ok()},
		{[][2]string{{origin, ""}, {method, "POST"}}, ok()},
		{[][2]string{{origin, anyOrigin}, {method, "QUERY"}}, ok()},
		{[][2]string{{origin, anyOrigin}, {method, "GET"}, {headers, ""}}, ok("")},
		{[][2]string{{origin, anyOrigin}, {method, "POST"}, {headers, "X-Foo,mcp-session-id ,  Bar"}}, ok("X-Foo,mcp-session-id ,  Bar")},
		{[][2]string{{origin, anyOrigin}, {method, "POST"}, {headers, "a"}, {headers, "b"}}, ok("a")},
		{[][2]string{{origin, anyOrigin}, {method, "BREW"}}, refused("method")},
		{[][2]string{{origin, anyOrigin}, {method, "post"}}, refused("method")},
		{[][2]string{{origin, anyOrigin}, {method, ""}}, refused("method")},
		{[][2]string{{origin, anyOrigin}, {method, "POST"}, {network, "true"}}, refused("private-network")},
		{[][2]string{{origin, anyOrigin}, {method, "BREW"}, {network, "true"}}, refused("method, private-network")},
		{nil, bare},
		{[][2]string{{method, "POST"}, {headers, "authorization"}}, bare},
		{[][2]string{{origin, anyOrigin}}, readable},
	} {
		for _, credential := range [][2]string{{}, {"Authorization", "Bearer nope"}, {"Authorization", "Bearer " + testToken}, {"Cookie", liveCookie}} {
			r := devinHeaderAnswer{Header: c.header}.request(t, "")
			r.Method = http.MethodOptions
			if credential[0] != "" {
				r.Header.Set(credential[0], credential[1])
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, r)
			what := fmt.Sprintf("OPTIONS %q with credential %q", c.header, credential)
			if rec.Code != c.want.status || rec.Body.String() != c.want.body || rec.Header().Get("Content-Type") != "text/plain; charset=utf-8" || rec.Header().Get("WWW-Authenticate") != "" {
				t.Errorf("%s = %d %q (%s), want Devin's %d %q", what, rec.Code, rec.Body.String(), rec.Header().Get("Content-Type"), c.want.status, c.want.body)
			}
			if got := devinCORSHeaders(rec.Header()); !maps.EqualFunc(got, c.want.cors, slices.Equal) {
				t.Errorf("%s: headers %q, want Devin's %q", what, got, c.want.cors)
			}
		}
	}
}

// devinPreflightHeaders are the CORS headers Devin's server answers a preflight
// with, one that asks for allowHeaders when it names any.
func devinPreflightHeaders(allowHeaders ...string) http.Header {
	h := http.Header{
		"Access-Control-Allow-Origin":  {"*"},
		"Access-Control-Allow-Methods": {"DELETE, GET, HEAD, OPTIONS, PATCH, POST, PUT, QUERY"},
		"Access-Control-Max-Age":       {"600"},
		"Vary":                         {"Origin, Access-Control-Request-Method, Access-Control-Request-Headers, Access-Control-Request-Private-Network"},
	}
	if allowHeaders != nil {
		h["Access-Control-Allow-Headers"] = allowHeaders
	}
	return h
}

// devinCORSHeaders are the CORS headers of an answer, its Allow and its Vary,
// without the Accept-Encoding withGzip adds.
func devinCORSHeaders(h http.Header) http.Header {
	out := http.Header{}
	for name, values := range h {
		if strings.HasPrefix(name, "Access-Control-") || name == "Allow" {
			out[name] = values
		}
	}
	for _, v := range h.Values("Vary") {
		if v != "Accept-Encoding" {
			out.Add("Vary", v)
		}
	}
	return out
}

// Every answer of /mcp/cloud-agents to a request that sends an Origin can be
// read from any origin, a refusal's challenge and the session initialize
// opens included, and one to a request that sends none carries no CORS header
// but varies on it, as Devin's server's (w37/096). None allows credentials, and
// a write the session cookie signs in from another origin is refused as before.
func TestMCPDevinCrossOriginAnswers(t *testing.T) {
	h := devinCORSServer(t)
	const ping = `{"jsonrpc":"2.0","id":1,"method":"ping"}`
	bearer := [2]string{"Authorization", "Bearer " + testToken}
	session := [2]string{mcpSessionHeader, newMCPSessionID()}
	for name, c := range map[string]struct {
		method string
		body   string
		header [][2]string
		status int
	}{
		"initialize":                 {http.MethodPost, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"page","version":"1"}}}`, [][2]string{bearer}, http.StatusOK},
		"a request":                  {http.MethodPost, ping, [][2]string{bearer, session}, http.StatusOK},
		"a notification":             {http.MethodPost, `{"jsonrpc":"2.0","method":"notifications/initialized"}`, [][2]string{bearer, session}, http.StatusAccepted},
		"no session":                 {http.MethodPost, ping, [][2]string{bearer}, http.StatusNotFound},
		"a body that is no JSON":     {http.MethodPost, `{`, [][2]string{bearer}, http.StatusBadRequest},
		"a body past the cap":        {http.MethodPost, strings.Repeat(" ", devinMaxBodyBytes+1), [][2]string{bearer}, http.StatusRequestEntityTooLarge},
		"no credential":              {http.MethodPost, ping, nil, http.StatusUnauthorized},
		"a token Hydra refuses":      {http.MethodPost, ping, [][2]string{{"Authorization", "Bearer nope"}}, http.StatusUnauthorized},
		"GET":                        {http.MethodGet, "", [][2]string{bearer}, http.StatusMethodNotAllowed},
		"GET with no credential":     {http.MethodGet, "", nil, http.StatusUnauthorized},
		"DELETE":                     {http.MethodDelete, "", [][2]string{bearer}, http.StatusMethodNotAllowed},
		"the cookie, a page's write": {http.MethodPost, ping, [][2]string{{"Cookie", liveCookie}, {"Sec-Fetch-Site", "cross-site"}}, http.StatusForbidden},
	} {
		for _, origin := range []string{"https://example.com", corsTestOrigin, "null", "", "none"} {
			if name == "the cookie, a page's write" && origin == corsTestOrigin {
				continue // the one origin the gate trusts
			}
			r := httptest.NewRequest(c.method, cloudAgentsMountPath, strings.NewReader(c.body))
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("Accept", "application/json, text/event-stream")
			want := http.Header{"Vary": {"Origin"}}
			if origin != "none" {
				r.Header.Set("Origin", origin)
				want["Access-Control-Allow-Origin"] = []string{"*"}
				want["Access-Control-Expose-Headers"] = []string{"WWW-Authenticate, Mcp-Session-Id"}
			}
			for _, field := range c.header {
				r.Header.Set(field[0], field[1])
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, r)
			if rec.Code != c.status {
				t.Errorf("%s, Origin %q = %d %q, want %d", name, origin, rec.Code, rec.Body.String(), c.status)
			}
			got := devinCORSHeaders(rec.Header())
			got.Del("Allow")
			if !maps.EqualFunc(got, want, slices.Equal) {
				t.Errorf("%s, Origin %q: headers %q, want Devin's %q", name, origin, got, want)
			}
			if (rec.Header().Get("WWW-Authenticate") != "") != (c.status == http.StatusUnauthorized) || (rec.Header().Get(mcpSessionHeader) != "") != (name == "initialize") {
				t.Errorf("%s, Origin %q: challenge %q, session %q", name, origin, rec.Header().Get("WWW-Authenticate"), rec.Header().Get(mcpSessionHeader))
			}
		}
	}
}

// /mcp/cloud-agents reads at most 4 MiB of a POST's or a DELETE's body, as
// Devin's server did live on mcp.deepwiki.com on 2026-12-30 (w37/091), behind
// bex-api's own auth gate and whatever BEX_MAX_BODY_BYTES says: 4,194,304
// bytes are served, and one more answers 413 "Request body too large" with no
// content type, by its Content-Length or as it runs over, before the
// Content-Type or the protocol version is read and before a DELETE's answer.
// A GET or a PUT that carries one answers the route's 405 instead.
func TestMCPDevinBodyCap(t *testing.T) {
	ping := func(size int) string {
		const head, tail = `{"jsonrpc":"2.0","id":1,"method":"ping","params":{"pad":"`, `"}}`
		return head + strings.Repeat("a", size-len(head)-len(tail)) + tail
	}
	atCap, overCap := ping(devinMaxBodyBytes), ping(devinMaxBodyBytes+1)
	for _, global := range []int64{2 << 20, 0, 8 << 20} {
		srv := NewServer(&core.Base{Client: fakeClient(), Namespace: "default"}, Deps{})
		srv.HydraAdminURL = fakeHydraURL(t)
		srv.MaxBodyBytes = global
		h := buildHandler(t, srv)
		send := func(method, body string, header map[string]string, chunked bool) *httptest.ResponseRecorder {
			r := httptest.NewRequest(method, cloudAgentsMountPath, strings.NewReader(body))
			if chunked {
				r.Body, r.ContentLength = io.NopCloser(strings.NewReader(body)), -1
			}
			r.Header.Set("Authorization", "Bearer "+testToken)
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("Accept", "application/json, text/event-stream")
			r.Header.Set(mcpProtocolVersionHeader, "2025-06-18")
			r.Header.Set(mcpSessionHeader, newMCPSessionID())
			for name, value := range header {
				r.Header.Set(name, value)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, r)
			return rec
		}
		what := func(method string, size int, how string) string {
			return fmt.Sprintf("%s of %d bytes %s with BEX_MAX_BODY_BYTES %d", method, size, how, global)
		}
		for _, how := range []string{"by its length", "chunked"} {
			chunked := how == "chunked"
			if rec := send(http.MethodPost, atCap, nil, chunked); devinHeaderAnswered(rec, devinHeaderAnswer{Status: http.StatusOK, Answer: `{"jsonrpc":"2.0","id":1,"result":{}}`}) != "" {
				t.Errorf("%s = %d %q, want it served", what("POST", len(atCap), how), rec.Code, rec.Body.String())
			}
			for name, header := range map[string]map[string]string{
				"":                    nil,
				"as text/plain":       {"Content-Type": "text/plain"},
				"in 2026-07-28":       {mcpProtocolVersionHeader: "2026-07-28"},
				"accepting text only": {"Accept": "text/plain"},
			} {
				for _, method := range []string{http.MethodPost, http.MethodDelete} {
					rec := send(method, overCap, header, chunked)
					if rec.Code != http.StatusRequestEntityTooLarge || rec.Header()["Content-Type"] != nil || rec.Body.String() != devinBodyTooLarge {
						t.Errorf("%s %s = %d %q %q, want Devin's 413", what(method, len(overCap), how), name, rec.Code, rec.Header()["Content-Type"], rec.Body.String())
					}
				}
			}
			if rec := send(http.MethodDelete, atCap, nil, chunked); rec.Code != http.StatusMethodNotAllowed || rec.Header().Get("Content-Type") != "application/json" {
				t.Errorf("%s = %d %q, want Devin's 405", what("DELETE", len(atCap), how), rec.Code, rec.Body.String())
			}
			for _, method := range []string{http.MethodGet, http.MethodPut} {
				if rec := send(method, overCap, nil, chunked); rec.Code != http.StatusMethodNotAllowed || rec.Body.String() != "Method Not Allowed" {
					t.Errorf("%s = %d %q, want the route's 405", what(method, len(overCap), how), rec.Code, rec.Body.String())
				}
			}
		}
		// A length past the cap is refused before a byte is read.
		r := httptest.NewRequest(http.MethodPost, cloudAgentsMountPath, errReader{errors.New("the body was read")})
		r.ContentLength = devinMaxBodyBytes + 1
		r.Header.Set("Authorization", "Bearer "+testToken)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if rec.Code != http.StatusRequestEntityTooLarge || rec.Body.String() != devinBodyTooLarge {
			t.Errorf("a POST whose Content-Length is %d, with BEX_MAX_BODY_BYTES %d = %d %q, want Devin's 413", r.ContentLength, global, rec.Code, rec.Body.String())
		}
	}
}
