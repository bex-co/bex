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
	"regexp"
	"strings"
)

// escapedIDCharacter is the escape of a character ids are made of: a letter, a
// digit, `-` or `_`.
var escapedIDCharacter = regexp.MustCompile(`%(?:3[0-9]|[46][1-9A-Fa-f]|[57][0-9Aa]|2[Dd]|5[Ff])`)

// withPathAsSent hands next the path of a Render operation with each parameter
// that holds an escapedIDCharacter as it was sent, where Go's ServeMux would
// unescape it: `/v1/services/s%72v-<id>` names no service, and answers as any
// other id of nothing does. Render's router reads such a path so (read live
// 2026-12-28 on a service, a deploy, an event, an owner, a project, an
// environment, a Postgres, a variable and a custom domain, w6/457).
//
// Every client read escapes only what a path needs escaped, which is none of
// these characters: bex's own, and Render's CLI, SDKs, MCP server and Terraform
// provider. An escape of any other character is still unescaped, so a name
// with a space or a `*` is found. A bex-native route and an object's key keep
// Go's reading.
//
// It wraps the whole REST mount, so every wrapper reads the path the handler
// does. bex's production edge unescapes these characters before bex-api sees
// the path (ADR018 § API contract, the Query string parse row).
func withPathAsSent(rest *http.ServeMux, contract *renderOpenAPIContract, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if sent := r.URL.EscapedPath(); escapedIDCharacter.MatchString(sent) {
			if pattern, ok := contract.renderPattern(rest, r); ok {
				u := *r.URL
				u.RawPath = parametersAsSent(pattern, sent)
				u.Path, _ = url.PathUnescape(u.RawPath)
				r = r.WithContext(r.Context())
				r.URL = &u
			}
		}
		next.ServeHTTP(w, r)
	})
}

// parametersAsSent escapes again, in the escaped path sent, each value of a
// one-segment parameter of the route pattern that holds an escapedIDCharacter.
func parametersAsSent(pattern, sent string) string {
	_, path, _ := strings.Cut(pattern, " ")
	segments := strings.Split(sent, "/")
	for i, name := range strings.Split(path, "/") {
		if i < len(segments) && strings.HasPrefix(name, "{") && !strings.HasSuffix(name, "...}") &&
			escapedIDCharacter.MatchString(segments[i]) {
			segments[i] = strings.ReplaceAll(segments[i], "%", "%25")
		}
	}
	return strings.Join(segments, "/")
}
