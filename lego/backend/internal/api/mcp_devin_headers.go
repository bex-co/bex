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
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// How Devin's MCP server reads a POST's headers, which /mcp/cloud-agents
// follows ahead of the body (w37/089, read live on mcp.deepwiki.com, the
// server mcp.devin.ai runs, on 2026-12-30; the MCP Python SDK 2.3.0 under
// FastMCP 4.2.12, served stateless on loopback, answered every row alike).
// Each header is read as Python reads it: its first value, in latin-1.
//
//   - Its transport security check comes first: a Content-Type that does not
//     start with application/json, in any case, or none, answers HTTP 400
//     "Invalid Content-Type header" in plain words with no content type
//     (server/transport_security.py).
//   - Its session manager then routes the POST by its Mcp-Protocol-Version
//     header (server/streamable_http_manager.py). None, or one of the four
//     versions the initialize handshake reaches, goes to the handshake
//     transport (server/streamable_http.py _handle_post_request). An Accept
//     without both application/json and text/event-stream answers 406 there,
//     and then a Content-Type none of whose types, split at commas before its
//     first ";", is application/json in that case answers 415, each a
//     JSON-RPC error with id null. Then it reads the body (readDevinMessage),
//     and no protocol version from the params' _meta.
//   - Any other value, an empty one too, goes to its 2026-07-28 entry
//     (answerDevinModern).

// devinHandshakeVersions are the protocol versions Devin's server reaches
// by the initialize handshake (mcp_types/version.py
// HANDSHAKE_PROTOCOL_VERSIONS), and devinModernVersion the one its
// 2026-07-28 entry serves (MODERN_PROTOCOL_VERSIONS).
var devinHandshakeVersions = []string{"2024-11-05", "2025-03-26", "2025-06-18", "2025-11-25"}

const devinModernVersion = "2026-07-28"

// devinRoute is how Devin's server goes on with a POST once it has read its
// headers.
type devinRoute uint8

const (
	// devinAsMCPGo is a POST bex reads as mcp-go does, as /mcp reads every
	// POST.
	devinAsMCPGo devinRoute = iota
	// devinAnswered is a POST refused for its headers, or answered by the
	// 2026-07-28 entry.
	devinAnswered
	// devinTransport is a POST whose body the handshake transport reads next.
	devinTransport
	// devinModern is a request that passed the 2026-07-28 entry's ladder,
	// which that entry serves next (serveDevinModern).
	devinModern
)

// routeDevinPost reads a POST's headers as Devin's server does, answers
// what it refuses, and says how it goes on, with the request the
// 2026-07-28 entry read for devinModern.
func routeDevinPost(w http.ResponseWriter, h http.Header, body []byte) (devinRoute, *pyValue) {
	contentType, typed := devinHeader(h, "Content-Type")
	// Sixteen bytes that fold to it are sixteen ASCII characters, as
	// Python's str.lower reads them.
	if !typed || len(contentType) < len("application/json") || !strings.EqualFold(contentType[:len("application/json")], "application/json") {
		writeDevinBare(w, http.StatusBadRequest, "Invalid Content-Type header")
		return devinAnswered, nil
	}
	if devinModernEra(h) {
		if message, serves := answerDevinModern(w, h, body); serves {
			return devinModern, message
		}
		return devinAnswered, nil
	}
	if json, sse := devinAccepts(h); !json || !sse {
		writeDevinRefusal(w, http.StatusNotAcceptable, jsonrpc.CodeInvalidRequest, "Not Acceptable: Client must accept both application/json and text/event-stream")
		return devinAnswered, nil
	}
	types, _, _ := strings.Cut(contentType, ";")
	if !slices.ContainsFunc(strings.Split(types, ","), func(t string) bool { return pyStrip(t) == "application/json" }) {
		writeDevinRefusal(w, http.StatusUnsupportedMediaType, jsonrpc.CodeInvalidRequest, "Unsupported Media Type: Content-Type must be application/json")
		return devinAnswered, nil
	}
	return devinTransport, nil
}

// How Devin's MCP server answers a page on another origin, which
// /mcp/cloud-agents follows ahead of its auth gate (w37/096), and its RFC 9728
// document too (w37/101). Read live on mcp.devin.ai and, but for the document,
// mcp.deepwiki.com, with no token, on 2026-12-30: Starlette's CORSMiddleware,
// allowing every origin, method and header, with no credentials:
//
//   - Every answer varies on Origin, and one to a request that sends an
//     Origin, whatever it holds, lets any origin read it, a refusal and its
//     WWW-Authenticate included.
//   - An OPTIONS that sends an Origin and an Access-Control-Request-Method is
//     a preflight, answered with no token asked: 200 "OK", its
//     Access-Control-Request-Headers allowed as they came, or 400 "Disallowed
//     CORS " and what it refuses, a method devinCORSMethods does not name in
//     its case, or a private network.
//   - Any other OPTIONS answers the route's 405, with no token asked either,
//     and on the document's URL, which answers every method alike, the
//     document.
//
// No answer carries Access-Control-Allow-Credentials, so a browser lets no page
// read an answer to a request it put the session cookie on: a page gets only
// what the token it holds gets, as any other program does. The gate goes on
// refusing a write the cookie signs in from another origin.
//
// Devin's server issues no session, where bex's handshake transport asks for
// its own on every request after initialize, so the endpoint exposes
// Mcp-Session-Id too.
const (
	devinCORSMethods         = "DELETE, GET, HEAD, OPTIONS, PATCH, POST, PUT, QUERY"
	devinCORSMaxAge          = "600"
	devinCORSExposed         = "WWW-Authenticate"
	devinCORSEndpointExposed = devinCORSExposed + ", " + mcpSessionHeader
)

// admitDevinOrigin writes the CORS headers of a request's answer, which lets a
// page read the headers exposed names, and answers a preflight. It reports
// whether the request goes on.
func admitDevinOrigin(w http.ResponseWriter, r *http.Request, exposed string) bool {
	h := w.Header()
	_, named := devinHeader(r.Header, "Origin")
	if named {
		h.Set("Access-Control-Allow-Origin", "*")
	}
	if method, asks := devinHeader(r.Header, "Access-Control-Request-Method"); r.Method == http.MethodOptions && named && asks {
		answerDevinPreflight(w, r.Header, method)
		return false
	}
	h.Add("Vary", "Origin")
	if named {
		h.Set("Access-Control-Expose-Headers", exposed)
	}
	return true
}

// answerDevinPreflight answers a preflight that asks for method.
func answerDevinPreflight(w http.ResponseWriter, asked http.Header, method string) {
	h := w.Header()
	h.Add("Vary", "Origin, Access-Control-Request-Method, Access-Control-Request-Headers, Access-Control-Request-Private-Network")
	h.Set("Access-Control-Allow-Methods", devinCORSMethods)
	h.Set("Access-Control-Max-Age", devinCORSMaxAge)
	if headers, ok := devinHeader(asked, "Access-Control-Request-Headers"); ok {
		h.Set("Access-Control-Allow-Headers", headers)
	}
	var refused []string
	if !slices.Contains(strings.Split(devinCORSMethods, ", "), method) {
		refused = append(refused, "method")
	}
	if _, ok := devinHeader(asked, "Access-Control-Request-Private-Network"); ok {
		refused = append(refused, "private-network")
	}
	status, words := http.StatusOK, "OK"
	if len(refused) > 0 {
		status, words = http.StatusBadRequest, "Disallowed CORS "+strings.Join(refused, ", ")
	}
	h.Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(words))
}

// How Devin's MCP server answers a request by its method and its size, which
// /mcp/cloud-agents follows ahead of everything else it reads (w37/091, read
// live on mcp.deepwiki.com, with no token, on 2026-12-30). It offers no
// listening stream and no session to end:
//
//   - Its route serves POST and DELETE alone. Any other method, GET and HEAD
//     among them, whatever its headers, answers 405 text/plain "Method Not
//     Allowed" with Allow naming the two (Starlette's Route, in either order).
//   - Its session manager reads no more than 4 MiB of a POST's or a DELETE's
//     body (server/transport_security.py RequestBodyLimitMiddleware,
//     DEFAULT_MAX_REQUEST_BODY_SIZE): a Content-Length past it, or a body that
//     runs past it, answers 413 "Request body too large" in plain words with
//     no content type, before any header is read.
//   - Then a DELETE goes where a POST would by its Mcp-Protocol-Version
//     header. Its 2026-07-28 entry answers 405 with Allow: POST and no body,
//     and its stateless handshake transport, with no session to end, 405
//     -32600 "Method Not Allowed: Session termination not supported" with id
//     null, whatever the session, the Accept and the body.
const (
	devinMaxBodyBytes = 4 << 20
	devinBodyTooLarge = "Request body too large"
)

// admitDevinRequest answers a request Devin's server answers by its method
// or by its declared length, and caps the body it reads next at
// devinMaxBodyBytes (devinBodyRanOver). It reports whether the request goes
// on.
func admitDevinRequest(w http.ResponseWriter, r *http.Request) bool {
	switch {
	case r.Method != http.MethodPost && r.Method != http.MethodDelete:
		h := w.Header()
		h.Set("Allow", "POST, DELETE")
		h.Set("Content-Type", "text/plain; charset=utf-8")
		h.Set("Content-Length", strconv.Itoa(len(http.StatusText(http.StatusMethodNotAllowed))))
		w.WriteHeader(http.StatusMethodNotAllowed)
		_, _ = w.Write([]byte(http.StatusText(http.StatusMethodNotAllowed)))
		return false
	case r.ContentLength > devinMaxBodyBytes:
		writeDevinBare(w, http.StatusRequestEntityTooLarge, devinBodyTooLarge)
		return false
	}
	if r.Body == nil {
		r.Body = http.NoBody
	}
	r.Body = http.MaxBytesReader(w, r.Body, devinMaxBodyBytes)
	return true
}

// devinBodyRanOver answers a body that ran past devinMaxBodyBytes, as err
// says when admitDevinRequest's cap stopped its read.
func devinBodyRanOver(w http.ResponseWriter, err error) bool {
	if _, over := errors.AsType[*http.MaxBytesError](err); !over {
		return false
	}
	writeDevinBare(w, http.StatusRequestEntityTooLarge, devinBodyTooLarge)
	return true
}

// answerDevinDelete answers a DELETE whose body Devin's server has read.
func answerDevinDelete(w http.ResponseWriter, h http.Header) {
	if devinModernEra(h) {
		w.Header().Set("Allow", http.MethodPost)
		writeDevinBare(w, http.StatusMethodNotAllowed, "")
		return
	}
	writeDevinRefusal(w, http.StatusMethodNotAllowed, jsonrpc.CodeInvalidRequest, "Method Not Allowed: Session termination not supported")
}

// devinModernEra reports a request Devin's session manager routes to its
// 2026-07-28 entry: one whose first Mcp-Protocol-Version header names none of
// the versions the handshake reaches, an empty one included.
func devinModernEra(h http.Header) bool {
	version, ok := devinHeader(h, mcpProtocolVersionHeader)
	return ok && !slices.Contains(devinHandshakeVersions, version)
}

// devinHeader is the first value of a header, as Starlette's headers.get
// reads it, and whether there is one.
func devinHeader(h http.Header, name string) (string, bool) {
	values := h.Values(name)
	if len(values) == 0 {
		return "", false
	}
	return values[0], true
}

// devinAccepts is the transport's check_accept_headers: whether Accept, its
// first value, names application/json and text/event-stream, by its types
// split at commas before their parameters, in any case, or a wildcard that
// covers them.
func devinAccepts(h http.Header) (json, sse bool) {
	accept, _ := devinHeader(h, "Accept")
	for _, part := range strings.Split(accept, ",") {
		mediaType, _, _ := strings.Cut(pyStrip(part), ";")
		switch t := strings.ToLower(pyStrip(mediaType)); t {
		case "*/*":
			json, sse = true, true
		case "application/json", "application/*":
			json = true
		case "text/event-stream", "text/*":
			sse = true
		}
	}
	return json, sse
}

// pyStrip is Python's str.strip of a header's latin-1 text: without the
// whitespace around it, the information separators, NEL and no-break space
// among it, byte by byte, since any other byte past ASCII is a character.
func pyStrip(s string) string {
	space := func(c byte) bool { return strings.IndexByte("\t\n\v\f\r\x1c\x1d\x1e\x1f \x85\xa0", c) >= 0 }
	for len(s) > 0 && space(s[0]) {
		s = s[1:]
	}
	for len(s) > 0 && space(s[len(s)-1]) {
		s = s[:len(s)-1]
	}
	return s
}

// pyLatin1 is a header's bytes as the str Python reads them as, one
// character a byte.
func pyLatin1(s string) string {
	b := make([]byte, 0, len(s))
	for i := range len(s) {
		b = utf8.AppendRune(b, rune(s[i]))
	}
	return string(b)
}

// writeDevinBare answers as Starlette's Response does with no media type:
// status, words, and no Content-Type, which Go would otherwise sniff.
func writeDevinBare(w http.ResponseWriter, status int, words string) {
	w.Header()["Content-Type"] = nil
	w.WriteHeader(status)
	_, _ = w.Write([]byte(words))
}

// writeDevinRefusal answers as Devin's transport refuses a POST: status,
// application/json, a JSON-RPC error with id null in its bytes, no newline.
func writeDevinRefusal(w http.ResponseWriter, status int, code int64, words string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(devinAnswerMessage(nil, nil, &jsonrpc.Error{Code: code, Message: words}))
}

// How Devin's server answers a POST at its 2026-07-28 entry
// (server/_streamable_http_modern.py handle_modern_request, read live on
// mcp.deepwiki.com on 2026-12-30), in its order, each JSON-RPC error as
// json.dumps writes it, ASCII only, with the status its code maps to
// (shared/inbound.py ERROR_CODE_HTTP_STATUS: 400 for each of these):
//
//   - an Accept without both application/json and text/event-stream: 406
//     with no body;
//   - a body Python's json.loads cannot read: -32700 "Parse error";
//   - an object with no id: -32600 "Body must be a single JSON-RPC request
//     or notification object" when JSONRPCNotification does not hold it, and
//     otherwise -32022 "Unsupported protocol version" naming the header's
//     version unless it is 2026-07-28, which answers 202 with no body; id
//     null, written last;
//   - anything else JSONRPCRequest does not hold: that -32600;
//   - an Mcp-Protocol-Version, Mcp-Method or Mcp-Name header sent twice:
//     -32020 "<name> header appears more than once", with the request's id;
//   - then the ladder of shared/inbound.py classify_inbound_request, with
//     the request's id: params._meta that is no object, or lacks the
//     protocol version or the client capabilities, -32602; a protocol
//     version header other than the _meta's, an Mcp-Method other than the
//     method, or, for tools/call, prompts/get and resources/read, an
//     Mcp-Name, decoded from its =?base64?…?= form, other than the name or
//     uri when there is one, -32020; a version other than 2026-07-28, -32022.
//
// A request that passes in 2026-07-28 Devin's server serves, and so does
// bex (serveDevinModern): answerDevinModern returns it, as json.loads read
// it.
func answerDevinModern(w http.ResponseWriter, h http.Header, body []byte) (request *pyValue, serves bool) {
	if json, sse := devinAccepts(h); !json || !sse {
		writeDevinBare(w, http.StatusNotAcceptable, "")
		return nil, false
	}
	message, ok := pyJSONLoads(body)
	if !ok {
		writeDevinModernError(w, nil, jsonrpc.CodeParseError, "Parse error", "")
		return nil, false
	}
	const invalidBody = "Body must be a single JSON-RPC request or notification object"
	if _, hasID := message.member("id"); message.kind == pyDict && !hasID {
		requested, _ := devinHeader(h, mcpProtocolVersionHeader)
		switch {
		case len(devinModel("", "", message, []devinField{devinVersion, devinMethod, devinParams})) > 0:
			writeDevinModernError(w, nil, jsonrpc.CodeInvalidRequest, invalidBody, "")
		case requested != devinModernVersion:
			writeDevinUnsupported(w, nil, pyLatin1(requested))
		default:
			writeDevinBare(w, http.StatusAccepted, "")
		}
		return nil, false
	}
	if len(devinModel("", "", message, []devinField{devinVersion, devinID(false), devinMethod, devinParams})) > 0 {
		writeDevinModernError(w, nil, jsonrpc.CodeInvalidRequest, invalidBody, "")
		return nil, false
	}
	id := message.byKey["id"]
	for _, name := range []string{mcpProtocolVersionHeader, "Mcp-Method", "Mcp-Name"} {
		if len(h.Values(name)) > 1 {
			writeDevinModernError(w, id, mcp.CodeHeaderMismatch, strings.ToLower(name)+" header appears more than once", "")
			return nil, false
		}
	}
	params, _ := message.member("params")
	meta, _ := params.member("_meta")
	version, hasVersion := meta.member(mcpMetaProtocolVersion)
	_, hasCapabilities := meta.member(mcp.MetaKeyClientCapabilities)
	named, nameBearing := devinNameBearing[message.byKey["method"].text]
	name, _ := params.member(named)
	nameBearing = nameBearing && !name.null()
	refuse := func(code int64, words string) (*pyValue, bool) {
		writeDevinModernError(w, id, code, words, "")
		return nil, false
	}
	switch {
	case meta == nil || meta.kind != pyDict:
		return refuse(jsonrpc.CodeInvalidParams, "params._meta must be an object carrying the required '"+mcpMetaProtocolVersion+"' and '"+mcp.MetaKeyClientCapabilities+"' envelope keys")
	case !hasVersion || !hasCapabilities:
		var missing []string
		if !hasVersion {
			missing = append(missing, mcpMetaProtocolVersion)
		}
		if !hasCapabilities {
			missing = append(missing, mcp.MetaKeyClientCapabilities)
		}
		return refuse(jsonrpc.CodeInvalidParams, "params._meta is missing the required envelope key(s): "+strings.Join(missing, ", "))
	case !devinHeaderIs(h, mcpProtocolVersionHeader, version):
		return refuse(mcp.CodeHeaderMismatch, "mcp-protocol-version header does not match the request envelope's protocol version")
	case !devinHeaderIs(h, "Mcp-Method", message.byKey["method"]):
		return refuse(mcp.CodeHeaderMismatch, "mcp-method header does not match the request body's method")
	case nameBearing && devinNameHeaderRaises(h):
		// Its decoder raises a ValueError the ladder does not catch, which
		// Starlette answers as any exception.
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("Internal Server Error"))
		return nil, false
	case nameBearing && !devinNameHeaderIs(h, name):
		return refuse(mcp.CodeHeaderMismatch, "mcp-name header does not match the request body's "+pythonRepr(named)+" parameter")
	case version.text != devinModernVersion:
		writeDevinUnsupported(w, id, version.text)
		return nil, false
	}
	return message, true
}

// devinNameBearing are the methods whose Mcp-Name header names a member of
// their params (shared/inbound.py NAME_BEARING_METHODS).
var devinNameBearing = map[string]string{"tools/call": "name", "prompts/get": "name", "resources/read": "uri"}

// devinHeaderIs reports a header whose first value, in latin-1, is the str v.
func devinHeaderIs(h http.Header, name string, v *pyValue) bool {
	value, ok := devinHeader(h, name)
	return ok && v.kind == pyStr && pyLatin1(value) == v.text
}

// devinNameHeaderIs reports an Mcp-Name header that names v once decoded
// (shared/inbound.py decode_header_value): a value in =?base64?…?= is the
// UTF-8 its canonical base64 spells, and any other is itself.
func devinNameHeaderIs(h http.Header, v *pyValue) bool {
	value, ok := devinHeader(h, "Mcp-Name")
	if !ok || v.kind != pyStr {
		return false
	}
	payload, encoded := devinBase64Payload(value)
	if !encoded {
		return pyLatin1(value) == v.text
	}
	decoded, err := base64.StdEncoding.DecodeString(payload)
	return err == nil && base64.StdEncoding.EncodeToString(decoded) == payload && utf8.Valid(decoded) && string(decoded) == v.text
}

// devinNameHeaderRaises reports an Mcp-Name in =?base64?…?= whose payload
// holds a character past ASCII, which Python's b64decode refuses with a
// ValueError that is no binascii.Error.
func devinNameHeaderRaises(h http.Header) bool {
	value, _ := devinHeader(h, "Mcp-Name")
	payload, encoded := devinBase64Payload(value)
	return encoded && strings.ContainsFunc(payload, func(r rune) bool { return r >= utf8.RuneSelf })
}

// devinBase64Payload is what an Mcp-Name in =?base64?…?= holds.
func devinBase64Payload(value string) (string, bool) {
	payload, encoded := strings.CutPrefix(value, "=?base64?")
	if !encoded || len(payload) < len("?=") {
		return "", false
	}
	return strings.CutSuffix(payload, "?=")
}

// writeDevinUnsupported is the entry's refusal of a protocol version it does
// not serve, with id, or null last when it is nil.
func writeDevinUnsupported(w http.ResponseWriter, id *pyValue, requested string) {
	data := `{"supported":["` + devinModernVersion + `"],"requested":` + pyJSONQuote(requested) + `}`
	writeDevinModernError(w, id, mcp.CodeUnsupportedProtocolVersion, "Unsupported protocol version", data)
}

// writeDevinModernError writes a JSON-RPC error as the 2026-07-28 entry does
// (_write): the HTTP status its code maps to (devinModernStatus),
// application/json, json.dumps' compact bytes with ensure_ascii, and the id
// after the error when it is null. data is JSON in those bytes, "" for none.
func writeDevinModernError(w http.ResponseWriter, id *pyValue, code int64, words, data string) {
	failure := `{"code":` + strconv.FormatInt(code, 10) + `,"message":` + pyJSONQuote(words)
	if data != "" {
		failure += `,"data":` + data
	}
	failure += "}"
	answer := `{"jsonrpc":"2.0","error":` + failure + `,"id":null}`
	if id != nil {
		answer = `{"jsonrpc":"2.0","id":` + string(devinModernID(id)) + `,"error":` + failure + `}`
	}
	writeDevinModernJSON(w, devinModernStatus(code), []byte(answer))
}

// devinModernID is a request's id as json.dumps writes it back: an int's
// digits, or a str in pyJSONQuote's bytes.
func devinModernID(id *pyValue) []byte {
	if id.kind == pyInt {
		return []byte(id.text)
	}
	return []byte(pyJSONQuote(id.text))
}

// writeDevinModernJSON writes an answer of the 2026-07-28 entry that is no
// event stream: status, application/json, and the answer, with the API's
// no-store (TestMCPAnswersAreNoStore).
func writeDevinModernJSON(w http.ResponseWriter, status int, answer []byte) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write(answer)
}

// devinModernStatus is the HTTP status the 2026-07-28 entry answers an
// error with, by its code (shared/inbound.py ERROR_CODE_HTTP_STATUS): 404
// for -32601, 400 for the codes a request's own fault raises, and 200 for
// any other.
func devinModernStatus(code int64) int {
	switch code {
	case jsonrpc.CodeMethodNotFound:
		return http.StatusNotFound
	case jsonrpc.CodeParseError, jsonrpc.CodeInvalidRequest, jsonrpc.CodeInvalidParams,
		mcp.CodeHeaderMismatch, mcp.CodeMissingRequiredClientCapabilities, mcp.CodeUnsupportedProtocolVersion:
		return http.StatusBadRequest
	}
	return http.StatusOK
}

// pyJSONDepthLimit is how deep Python's json.loads nests arrays and objects
// in Devin's server before its C recursion limit ends it, empty ones
// included (read live on mcp.deepwiki.com on 2026-12-30: 9,994 deep was
// read, 9,995 was not).
const pyJSONDepthLimit = 9994

// pyJSONLoads reads body as Python's json.loads reads bytes, and reports
// false where it raises: it decodes the bytes in the encoding
// json.detect_encoding names, UTF-8 by default, with surrogatepass, and
// reads NaN, Infinity and -Infinity, a lone surrogate, and an integer of up
// to 4,300 digits, its sign aside. Its strs hold a surrogate as UTF-8 spells
// any other character.
func pyJSONLoads(body []byte) (*pyValue, bool) {
	text, ok := pyDecodeJSONBytes(body)
	if !ok {
		return nil, false
	}
	v, err := jiter{data: text, python: true}.parse()
	return v, err == nil
}

// pyDecodeJSONBytes is b decoded as json.loads decodes bytes
// (json.detect_encoding, then bytes.decode with surrogatepass): UTF-32 or
// UTF-16 by their byte order mark or their zero bytes, and otherwise UTF-8,
// past its byte order mark. It returns UTF-8, each surrogate spelled as any
// other character; ok is false where the decoder raises.
func pyDecodeJSONBytes(b []byte) ([]byte, bool) {
	unit, bigEndian := 0, false // bytes per code unit
	switch {
	case bytes.HasPrefix(b, []byte{0, 0, 0xFE, 0xFF}):
		unit, bigEndian, b = 4, true, b[4:]
	case bytes.HasPrefix(b, []byte{0xFF, 0xFE, 0, 0}):
		unit, b = 4, b[4:]
	case bytes.HasPrefix(b, []byte{0xFE, 0xFF}):
		unit, bigEndian, b = 2, true, b[2:]
	case bytes.HasPrefix(b, []byte{0xFF, 0xFE}):
		unit, b = 2, b[2:]
	case bytes.HasPrefix(b, []byte{0xEF, 0xBB, 0xBF}):
		b = b[3:]
	case len(b) >= 4 && b[0] == 0 && b[1] == 0:
		unit, bigEndian = 4, true
	case len(b) >= 4 && b[0] == 0:
		unit, bigEndian = 2, true
	case len(b) >= 4 && b[1] == 0 && b[2] == 0 && b[3] == 0:
		unit = 4
	case len(b) >= 4 && b[1] == 0:
		unit = 2
	case len(b) == 2 && (b[0] == 0 || b[1] == 0):
		unit, bigEndian = 2, b[0] == 0
	}
	if unit == 0 {
		for i := 0; i < len(b); {
			r, size := utf8.DecodeRune(b[i:])
			if r == utf8.RuneError && size == 1 {
				if !pySurrogateAt(b, i) {
					return nil, false
				}
				size = 3
			}
			i += size
		}
		return b, true
	}
	if len(b)%unit != 0 {
		return nil, false
	}
	read := func(i int) uint32 {
		var n uint32
		for k := range unit {
			shift := 8 * k
			if bigEndian {
				shift = 8 * (unit - 1 - k)
			}
			n |= uint32(b[i+k]) << shift
		}
		return n
	}
	out := make([]byte, 0, len(b))
	for i := 0; i < len(b); i += unit {
		n := read(i)
		if unit == 2 && 0xD800 <= n && n <= 0xDBFF && i+2 < len(b) {
			if low := read(i + 2); 0xDC00 <= low && low <= 0xDFFF {
				n, i = (n-0xD800)<<10|(low-0xDC00)+0x10000, i+2
			}
		}
		if n > utf8.MaxRune {
			return nil, false
		}
		out = appendPyRune(out, rune(n))
	}
	return out, true
}

// pySurrogateAt reports a surrogate spelled as UTF-8 spells any other
// character at s[i], which surrogatepass decodes and Go's decoder does not.
func pySurrogateAt[T string | []byte](s T, i int) bool {
	return s[i] == 0xED && i+2 < len(s) && s[i+1]&0xE0 == 0xA0 && s[i+2]&0xC0 == 0x80
}

// appendPyRune writes r as UTF-8 spells it, a surrogate included, which
// Python's str holds and Go's encoder writes as U+FFFD.
func appendPyRune(out []byte, r rune) []byte {
	if 0xD800 <= r && r <= 0xDFFF {
		return append(out, 0xED, byte(0xA0|(r>>6)&0x1F), byte(0x80|r&0x3F))
	}
	return utf8.AppendRune(out, r)
}

// pyRunes are the characters of s, a str pyJSONLoads read, a surrogate
// among them.
func pyRunes(s string) []rune {
	var rs []rune
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && size == 1 && pySurrogateAt(s, i) {
			r, size = 0xD000|rune(s[i+1]&0x3F)<<6|rune(s[i+2]&0x3F), 3
		}
		rs, i = append(rs, r), i+size
	}
	return rs
}

// pyJSONQuote is s as Python's json.dumps writes a str, with ensure_ascii:
// ", \ and \b, \f, \n, \r, \t escaped by their letters, and every other
// character outside space to ~ as \u and four lowercase hex digits, a
// surrogate pair's two for one past U+FFFF.
func pyJSONQuote(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range pyRunes(s) {
		switch {
		case devinEscapes[r] != "":
			b.WriteString(devinEscapes[r])
		case r >= ' ' && r <= '~':
			b.WriteRune(r)
		case r > 0xFFFF:
			r -= 0x10000
			fmt.Fprintf(&b, `\u%04x\u%04x`, 0xD800+(r>>10), 0xDC00+(r&0x3FF))
		default:
			fmt.Fprintf(&b, `\u%04x`, r)
		}
	}
	b.WriteByte('"')
	return b.String()
}
