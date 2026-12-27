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
	"net/http"
	"net/url"
	"strings"

	"github.com/getkin/kin-openapi/routers"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// withFilterQueryDecoded gives r and the validation clone, nil with route for
// a request outside the contract, the query decodeFilterQuery reads when
// Render reads it with its filter parser: on the lists that answer an
// undeclared parameter `foo is not a valid field` and on every /metrics read,
// bex's own /metrics paths, which no operation declares, included. Every other
// read parses its query as Go's url.ParseQuery does (read live 2026-12-27,
// w6/430).
func (c *renderOpenAPIContract) withFilterQueryDecoded(route *routers.Route, r, validationRequest *http.Request) (*http.Request, error) {
	if !strings.HasPrefix(r.URL.Path, "/v1/metrics/") &&
		(route == nil || c.undeclaredQuery[route.Operation] != undeclaredQueryFilterField) {
		return r, nil
	}
	operationID := ""
	if route != nil {
		operationID = compatOperationID(route.Operation.OperationID)
	}
	decoded, err := decodeFilterQuery(operationID, r.URL.RawQuery)
	if err != nil {
		return r, err
	}
	return withRawQuery(r, validationRequest, decoded), nil
}

// decodeFilterQuery reads a raw query as Render's filter parser does and
// answers it escaped again, so that url.ParseQuery reads of it what Render
// reads (read live 2026-12-26 on /metrics, w6/419, and 2026-12-27 on the
// lists, w6/430):
//   - `;` separates pairs beside `&`;
//   - a name is unescaped once, and a value once with the query and once more
//     piece by piece between its commas, so `%2B` reads as a space and `%252B`
//     as a `+`, and a comma escaped twice separates nothing (core.PieceComma);
//   - an escape that does not unescape, either time, in any name or value,
//     answers errInvalidQueryEscape before anything else is judged.
//
// A list's limit and cursor go through a second reader, Go's: unescaped once,
// and not read from a pair cut by a `;`. Only a service's events read both
// with the filter parser, each as its first piece. A /metrics read has neither.
//
// A name or piece no store can hold answers as bex's text guard does, which
// judged the query only as it was sent (withValidQueryText).
func decodeFilterQuery(operationID, rawQuery string) (string, error) {
	_, paged := renderCursors[operationID]
	var pairs []string
	for sent := range strings.SplitSeq(rawQuery, "&") {
		cut := strings.Contains(sent, ";")
		for pair := range strings.SplitSeq(sent, ";") {
			if pair == "" {
				continue
			}
			rawName, rawValue, _ := strings.Cut(pair, "=")
			name, err := url.QueryUnescape(rawName)
			if err != nil {
				return "", errInvalidQueryEscape
			}
			value, err := url.QueryUnescape(rawValue)
			if err != nil {
				return "", errInvalidQueryEscape
			}
			pieces := strings.Split(value, ",")
			for i, piece := range pieces {
				if pieces[i], err = url.QueryUnescape(piece); err != nil {
					return "", errInvalidQueryEscape
				}
			}
			page := paged && (name == "limit" || name == "cursor")
			switch {
			case page && operationID == "list-events":
				value = pieces[0]
			case page && cut:
				continue
			case !page:
				for i, piece := range pieces {
					pieces[i] = strings.ReplaceAll(piece, ",", core.PieceComma)
				}
				value = strings.Join(pieces, ",")
			}
			if !core.ValidText(name) || !core.ValidText(value) {
				return "", core.NewInvalidTextError("query parameter")
			}
			pairs = append(pairs, url.QueryEscape(name)+"="+url.QueryEscape(value))
		}
	}
	return strings.Join(pairs, "&"), nil
}

// errInvalidQueryEscape is Render's filter parser's refusal of a query holding
// an escape that does not unescape, in a name or a value, a parameter the read
// does not declare included, judged before every parameter and the path's id:
// `invalid query string: invalid URL escape "%zz"` (read live 2026-12-26,
// w6/419, and 2026-12-27, w6/430). It leaves the escape out, as bex leaves out
// a value not made of an id's characters (ADR006).
var errInvalidQueryEscape = core.BadRequestSentence("invalid query string: invalid URL escape")
