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
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/bex-co/bex/lego/backend/internal/agentsessions"
	"github.com/bex-co/bex/lego/backend/internal/clitelemetry"
	"github.com/bex-co/bex/lego/backend/internal/core"
)

// withRESTJSONBody is the one place an authenticated REST write's JSON body is
// held to bex's input rules (w2/m1039), as GraphQL's and MCP's arguments are:
//
//   - every JSON body decodes strictly: an unknown field or a second JSON value
//     is a 400 from core.DecodeJSON, where a typo used to read as an empty value
//     and wipe what the route stored (a key's grants, the billing details);
//   - a string no store can hold, a NUL or invalid UTF-8, is `400 INVALID_TEXT`
//     naming the top-level field, before any handler, authorization check or
//     store sees it (w4/519).
//
// Two kinds of route keep a sender's schema: the signed public hooks (git and
// Stripe webhooks, deploy hooks, the sandbox connect and avatar routes) are
// mounted outside the REST mount, listed in restPublicJSONRoutes; and
// restLenientJSONRoutes names the authenticated routes whose body schema a
// client we do not ship owns. A body that is not JSON is left to its handler.
// restLenientJSONRoutes are the authenticated REST writes that ignore an
// unknown body field, each with its reason. The invalid-text guard still
// applies to them.
var restLenientJSONRoutes = map[string]string{
	clitelemetry.IngestRoute: "the body is the imported Render CLI's analytics event, sent fire-and-forget by a client bex does not ship; a field a later CLI release adds must not drop the event (clitelemetry/rest.go)",
}

// restPublicJSONRoutes are the JSON-bodied routes mounted outside the REST
// mount, which decode as their senders send and are not held to the rules
// above. TestRESTPublicJSONRoutesAreOutsideTheRESTMount keeps each unreachable
// through the REST mux.
var restPublicJSONRoutes = map[string]string{
	"POST /v1/webhooks/git":    "a git provider's signed push or pull-request delivery; the provider owns the payload schema",
	"POST /v1/webhooks/stripe": "Stripe's signed event; Stripe owns the payload schema",
	"POST /v1/deploy-hooks/":   "a deploy hook's URL carries its own secret; the caller is a git host or a script that sends whatever it sends",
	"POST /deploy/":            "the same deploy hook on its short path",
}

// withUnmatchedBodyUnread answers a request that no route of rest matches
// without waiting for its body, which no handler would read: the gates behind
// it see none, and the connection closes after the answer, since net/http
// otherwise reads what is left of a body before it answers.
func withUnmatchedBodyUnread(rest *http.ServeMux, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Body != nil && r.Body != http.NoBody {
			if _, pattern := rest.Handler(r); pattern == "" {
				w.Header().Set("Connection", "close")
				r = r.WithContext(r.Context())
				r.Body = http.NoBody
			}
		}
		next.ServeHTTP(w, r)
	})
}

func withRESTJSONBody(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, lenient := restLenientJSONRoutes[r.Method+" "+r.URL.Path]; !lenient {
			r = r.WithContext(core.WithStrictJSONDecoding(r.Context()))
		}
		if r.Body == nil || r.Body == http.NoBody || r.URL.Path == agentsessions.AttachmentUploadPath {
			next.ServeHTTP(w, r)
			return
		}
		data, err := io.ReadAll(r.Body)
		// A read error (the body limit's) reaches the handler's decode as it
		// would have: the bytes read, then the error.
		if err != nil {
			r.Body = io.NopCloser(io.MultiReader(bytes.NewReader(data), errReader{err}))
			next.ServeHTTP(w, r)
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(data))
		if _, bad := invalidBodyText(r, data); bad {
			core.WriteErr(w, core.NewInvalidTextError("request body field"))
			return
		}
		next.ServeHTTP(w, r)
	})
}

// invalidBodyText names the first top-level field of a JSON body whose string
// content, nested lists and objects included, is not core.ValidText, or
// "request body" when the bytes themselves are not UTF-8 (encoding/json would
// otherwise swap each bad byte for U+FFFD). A secret file's contents are held
// to validFileValue, as on GraphQL and MCP. Bodies that are not a JSON object
// are left to the handler's own decoding error.
func invalidBodyText(r *http.Request, data []byte) (string, bool) {
	var fields map[string]any
	if json.Unmarshal(data, &fields) != nil {
		return "", false
	}
	if !utf8.Valid(data) {
		return "request body", true
	}
	files := writesSecretFiles(r)
	names := make([]string, 0, len(fields))
	for name := range fields {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		valid := validBodyValue(fields[name], files)
		if files && name == "content" {
			valid = validFileValue(fields[name])
		}
		if !core.ValidText(name) || !valid {
			return strings.ToValidUTF8(strings.ReplaceAll(name, "\x00", ""), ""), true
		}
	}
	return "", false
}

// validBodyValue is validTextValue with a secret file's `content` held to
// validFileValue on the routes that write secret files.
func validBodyValue(v any, files bool) bool {
	switch v := v.(type) {
	case []any:
		return !slices.ContainsFunc(v, func(item any) bool { return !validBodyValue(item, files) })
	case map[string]any:
		for k, item := range v {
			valid := validBodyValue
			if files && k == "content" {
				valid = func(v any, _ bool) bool { return validFileValue(v) }
			}
			if !core.ValidText(k) || !valid(item, files) {
				return false
			}
		}
		return true
	}
	return validTextValue(v)
}
