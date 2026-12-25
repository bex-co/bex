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

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// withRenderNotFound answers a REST route's not-found of a resource the route
// names in Render's sentence for that route (renderNotFound), wherever on the
// way it is written. It routes the request only when one is written.
func withRenderNotFound(rest *http.ServeMux, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		answer := func(resource string) (int, string, bool) {
			_, pattern := rest.Handler(r)
			return renderNotFoundAnswer(pattern, r.URL, resource)
		}
		next.ServeHTTP(core.AnswerNotFound(w, answer), r)
	})
}

// pathValue is the value a route's path gave one of its pattern's wildcards.
type pathValue func(wildcard string) string

// notFoundAnswers are a route's answers to a not-found, by the kind of
// resource not found (core.NotFoundResource).
type notFoundAnswers map[string]func(at pathValue) (status int, msg string)

// renderNotFound is what Render's REST answers when a route cannot find the
// resource it names, read live with the reference account's Render CLI login
// (2026-12-25, w6/390, w6/409), an id of any shape included (renderAnyIDReads).
// Each id is repeated only when it is made of an id's characters
// (core.RepeatedID, ADR006), where Render repeats any value. A key with a
// method holds for that route; one without, for every route at or under its
// path that the keys with a method do not answer. Render's writes were not
// read: they take the kind's sentence. The answer reads only the path, so an
// id another workspace holds, where a route answers it as not found, reads as
// one nothing holds.
var renderNotFound = map[string]notFoundAnswers{
	"/v1/services/{id}": {"service": serviceNotFound},
	"/v1/notification-settings/overrides/services/{id}": {"service": serviceNotFound},
	// A deploy list names the service without the colon, and a deploy, a job
	// or a custom domain is looked up alone: the service is never named.
	"GET /v1/services/{id}/deploys": {"service": func(at pathValue) (int, string) {
		return http.StatusNotFound, "not found: service" + core.RepeatedID(" ", at("id"))
	}},
	"GET /v1/services/{id}/deploys/{deployId}": both([]string{"service", "deploy"}, func(at pathValue) (int, string) {
		return http.StatusNotFound, "not found: deploy" + core.RepeatedID(" ", at("deployId")) + " for service" + core.RepeatedID(" ", at("id"))
	}),
	"GET /v1/services/{id}/jobs/{jobId}": both([]string{"service", "job"}, func(at pathValue) (int, string) {
		return http.StatusNotFound, "not found: job" + core.RepeatedID(": ", at("jobId"))
	}),
	"GET /v1/services/{id}/custom-domains/{name}": both([]string{"service", "custom domain"}, func(at pathValue) (int, string) {
		name := at("name")
		if strings.HasPrefix(name, "cdm-") {
			return http.StatusNotFound, "not found: custom domain" + core.RepeatedID(": ", name)
		}
		return http.StatusNotFound, "not found: customdomains" + core.RepeatedID(": ", name)
	}),
	"GET /v1/services/{id}/custom-domains": {"service": func(at pathValue) (int, string) {
		return http.StatusBadRequest, "service not found" + core.RepeatedID(": ", at("id"))
	}},
	// A service's variable and secret file routes answer a variable or a
	// secret file it does not have with `not found: <key>`.
	"GET /v1/services/{id}/env-vars": {"service": variablesServiceNotFound},
	"GET /v1/services/{id}/env-vars/{key}": {
		"service": variablesServiceNotFound, "env var": idNotFound("key"),
	},
	"GET /v1/services/{id}/secret-files": {"service": variablesServiceNotFound},
	"GET /v1/services/{id}/secret-files/{name}": {
		"service": variablesServiceNotFound, "secret file": idNotFound("name"),
	},
	"GET /v1/services/{id}/instances": {"service": func(at pathValue) (int, string) {
		switch id := at("id"); {
		case strings.HasPrefix(id, "crn"):
			return http.StatusBadRequest, "cannot list instances for cronjobs"
		case strings.HasPrefix(id, "srv"):
			return serviceNotFound(at)
		}
		return http.StatusBadRequest, "invalid service ID"
	}},
	"/v1/postgres/{id}":                 {"Postgres": idNotFound("id")},
	"GET /v1/postgres/{id}/export":      {"Postgres": plainNotFound},
	"/v1/key-value/{id}":                {"Key Value": kindNotFound("redisDB", "id")},
	"/v1/redis/{id}":                    {"Key Value": kindNotFound("redisDB", "id")},
	"/v1/env-groups/{id}":               {"env group": kindNotFound("env group", "id")},
	"/v1/registrycredentials/{id}":      {"registry credential": plainNotFound},
	"/v1/webhooks/{id}":                 {"webhook endpoint": kindNotFound("webhook", "id")},
	"/v1/blueprints/{id}":               {"blueprint": idNotFound("id")},
	"/v1/build-sources/{buildSourceId}": {"build source": plainNotFound},
	"/v1/projects/{id}":                 {"project": kindNotFound("project", "id")},
	"/v1/environments/{id}":             {"environment": kindNotFound("environment", "id")},
	"/v1/disks/{diskId}":                {"disk": plainNotFound},
	"/v1/events/{eventId}":              {"event": kindNotFound("event", "eventId")},
	// A sandbox's reads (w6/411): `not found` on the sandbox and its
	// executions, and on its ports `not found: sandbox`, which keeps its
	// sandbox_ingress_not_found. The writes, which were not read, keep bex's
	// `sandbox not found`, as the pinned CLI's suspend contract records.
	"GET /v1/sandboxes/{id}":                {"sandbox": plainNotFound},
	"GET /v1/sandboxes/{id}/execs":          {"sandbox": plainNotFound},
	"GET /v1/sandboxes/{id}/execs/{execId}": {"sandbox": plainNotFound},
	"GET /v1/sandboxes/{id}/ports":          {"sandbox": sandboxPortsNotFound},
	"GET /v1/sandboxes/{id}/ports/{port}":   {"sandbox": sandboxPortsNotFound},
}

// sandboxPortsNotFound is a sandbox's ports reads' `not found: sandbox`,
// which names no id.
func sandboxPortsNotFound(pathValue) (int, string) {
	return http.StatusNotFound, "not found: sandbox"
}

// serviceNotFound is Render's `not found: service: <id>`.
var serviceNotFound = kindNotFound("service", "id")

// variablesServiceNotFound is a service's variable and secret file routes'
// answer: an id Render reads as a service's, one starting `srv` or `crn`, is
// serviceNotFound, and any other `not found: resource not found: <id>`.
func variablesServiceNotFound(at pathValue) (int, string) {
	id := at("id")
	if strings.HasPrefix(id, "srv") || strings.HasPrefix(id, "crn") {
		return serviceNotFound(at)
	}
	return http.StatusNotFound, "not found: resource not found" + core.RepeatedID(": ", id)
}

// kindNotFound is `not found: <kind>: <the wildcard's value>`.
func kindNotFound(kind, wildcard string) func(pathValue) (int, string) {
	return func(at pathValue) (int, string) {
		return http.StatusNotFound, "not found: " + kind + core.RepeatedID(": ", at(wildcard))
	}
}

// idNotFound is `not found: <the wildcard's value>`.
func idNotFound(wildcard string) func(pathValue) (int, string) {
	return func(at pathValue) (int, string) {
		return http.StatusNotFound, "not found" + core.RepeatedID(": ", at(wildcard))
	}
}

// plainNotFound is `not found` alone.
func plainNotFound(pathValue) (int, string) { return http.StatusNotFound, "not found" }

// both is answer for each kind.
func both(kinds []string, answer func(pathValue) (int, string)) notFoundAnswers {
	answers := notFoundAnswers{}
	for _, kind := range kinds {
		answers[kind] = answer
	}
	return answers
}

// renderNotFoundAnswer is renderNotFound's answer on the route pattern names,
// for a path u, to a not-found of resource: the route's own key first, then
// its path and each path above it.
func renderNotFoundAnswer(pattern string, u *url.URL, resource string) (int, string, bool) {
	method, path, ok := strings.Cut(pattern, " ")
	if !ok {
		method, path = "", pattern
	}
	at := wildcardValues(path, u.EscapedPath())
	if answer := renderNotFound[method+" "+path][resource]; method != "" && answer != nil {
		status, msg := answer(at)
		return status, msg, true
	}
	for ; strings.Count(path, "/") > 1; path = path[:strings.LastIndex(path, "/")] {
		if answer := renderNotFound[path][resource]; answer != nil {
			status, msg := answer(at)
			return status, msg, true
		}
	}
	return 0, "", false
}

// wildcardValues reads the values an escaped path gives the wildcards of the
// pattern path it matched.
func wildcardValues(pattern, escaped string) pathValue {
	names, segments := strings.Split(pattern, "/"), strings.Split(escaped, "/")
	return func(wildcard string) string {
		for i, name := range names {
			if name == "{"+wildcard+"}" && i < len(segments) {
				if value, err := url.PathUnescape(segments[i]); err == nil {
					return value
				}
				return segments[i] // escaped, so never repeated
			}
		}
		return ""
	}
}
