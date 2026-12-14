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

package rendertest

import (
	"fmt"
	"net/url"
	"slices"
	"strings"
	"sync"
)

// Divergence is one known, recorded difference between a bex response and the
// pinned Render schema.
type Divergence struct {
	// Contains is a substring of the Validate violation it excuses. Keep it
	// precise (lead with the JSON pointer's tail) so it cannot mask an
	// unrelated future error in the same operation.
	Contains string
	// ADR018 is the exact first cell of the "Allowlisted response-schema
	// divergences" row in docs/ADR018/api-contract.md recording the divergence;
	// TestAllowlistCitesADR018Rows fails a citation with no such row.
	ADR018 string
	// Suite is the test package whose full run reproduces the divergence:
	// SuiteAPI (the composed server) or SuiteApps (the bare service mux).
	Suite string
	// Query, when set, is the name=value pair a request opts out of Render's
	// contract with, such as includeBexEvents=true (w22/m984): the entry
	// excuses a violation only in the response to a request that carries it.
	// Unallowed sees no request, so it never applies such an entry.
	Query string
	// Extension marks a divergence only the answer to a bex extension has
	// (dryRun, includeBexEvents=true). Render's clients never make such a
	// request, so Wrap keeps the answer out of the SDK corpus (w22/m987).
	Extension bool
}

// The suites that report Unexercised entries from their TestMain.
const (
	SuiteAPI  = "internal/api"
	SuiteApps = "internal/apps"
)

// The ADR018 rows the entries cite.
const (
	RowMetadata       = "Resource metadata omitted when unknown"
	RowServiceDetails = "Partial serviceDetails projection"
	RowEvents         = "Service event types and details"
	RowDryRun         = "Dry-run previews"
	RowPostgres19     = "PostgreSQL 19 outside the pinned version enum"
)

// Allowlist maps a Render operationId to its recorded divergences. It only
// shrinks: TestAllowlistOnlyShrinks pins its size, and each suite's TestMain
// fails an entry no response in its full run reproduces any more. Remove an
// entry (and lower the pinned size) once bex conforms; fix a new violation
// rather than adding one.
var Allowlist = map[string][]Divergence{
	// Services: a partial serviceDetails, checked field by field against the
	// union member the service's type selects. Owner, region, dashboard link
	// and updatedAt are not entries: the fake API server stamps managedFields
	// (Stamped), and a server lacking a metadata source is excused by its
	// Source list (Wrap, Unallowed), not here. url is a web service or static
	// site with no public URL; a private service reads its address as url,
	// `<slug>:10000` before its image is read (w9/104), and an image service
	// reads Render's docker-shaped envSpecificDetails (w9/m473). env, runtime
	// and envSpecificDetails are a bex buildpack
	// build with no explicit runtime, which names no Render member.
	"list-services": details(SuiteAPI, "url"),
	"retrieve-service": join(
		details(SuiteAPI, "url"),
		details(SuiteApps, "env", "runtime", "envSpecificDetails"),
	),
	"create-service": join(
		details(SuiteAPI, "url"),
		dryRun(SuiteApps),
	),
	"update-service": details(SuiteAPI, "url"),

	// Postgres: version is an open question recorded in the RowMetadata row.
	// Render's 2026-11-23 OpenAPI dropped the nonexistent required "project"
	// field from postgresDetail (w4/m596), retiring those four entries.
	//
	// PostgreSQL 19: Render offers it for new databases since 2026-12-02
	// (its changelog, docs and Blueprint schema), while its public OpenAPI's
	// postgresVersion enum still ends at 18. A 19 database reads "19", as it
	// must, on the three operations a new one passes through (w3/m748). The
	// entries match nothing once the pinned enum lists 19, and go then.
	"create-postgres":   postgres19(),
	"list-postgres":     join(missing(RowMetadata, SuiteAPI, "version"), postgres19()),
	"retrieve-postgres": join(missing(RowMetadata, SuiteAPI, "version"), postgres19()),
	"recover-postgres":  missing(RowMetadata, SuiteAPI, "version"),
	"create-key-value":  dryRun(SuiteAPI),
	// Render's deprecated /redis spelling of the same Key Value (w3/m274).
	"create-redis": dryRun(SuiteAPI),

	// Events: the list answers only Render's types unless includeBexEvents=true
	// asks for bex's as well (w22/m984), so a bex-named type is excused only
	// in the response to that request; each event's details are checked
	// against the member its type names (w3/m302), and these are the
	// Render-required fields bex does not record.
	"list-events": join(
		[]Divergence{{Contains: `event/type: "`, ADR018: RowEvents, Suite: SuiteAPI, Query: IncludeBexEvents, Extension: true}},
		eventDetails(SuiteAPI, "deploy_ended", "status"),
		eventDetails(SuiteAPI, "build_ended", "status"),
		eventDetails(SuiteAPI, "pre_deploy_ended", "status"),
		eventDetails(SuiteAPI, "suspender_added", "suspendedByUser/email"),
		eventDetails(SuiteAPI, "disk_snapshot_restored", "diskId"),
	),
	// Render's pinned retrieve-event defines Initial Deploy Hook Started/Ended
	// in details.oneOf (and list-events lists both in eventTypeParam), yet
	// retrieve-event's properties.type.enum reuses the 68-value webhook enum
	// and omits both (w33/m750). Each entry excuses only that value and fails
	// as unexercised once a re-pin adds it to retrieve-event's enum. The
	// deprecated integer status on deploy_ended and pre_deploy_ended is the
	// same already-recorded omission list-events carries (w3/m302, exercised
	// on retrieve-event since w33/m751).
	"retrieve-event": join(
		[]Divergence{
			{Contains: `/type: "initial_deploy_hook_started" is not in the documented enum`, ADR018: RowEvents, Suite: SuiteAPI},
			{Contains: `/type: "initial_deploy_hook_ended" is not in the documented enum`, ADR018: RowEvents, Suite: SuiteAPI},
		},
		eventDetails(SuiteAPI, "deploy_ended", "status"),
		eventDetails(SuiteAPI, "pre_deploy_ended", "status"),
	),
}

// eventDetails is the missing-field entries for one event type's details.
func eventDetails(suite, eventType string, fields ...string) []Divergence {
	out := make([]Divergence, 0, len(fields))
	for _, field := range fields {
		out = append(out, Divergence{Contains: MissingEventDetail(eventType, field), ADR018: RowEvents, Suite: suite})
	}
	return out
}

// postgres19 excuses version "19", and no other value, where the pinned
// postgresVersion enum has not caught up with Render's own PostgreSQL 19.
func postgres19() []Divergence {
	return []Divergence{{Contains: `version: "19" is not in the documented enum`, ADR018: RowPostgres19, Suite: SuiteAPI}}
}

// dryRun excuses a create's dry-run preview answering 200 (the bex dryRun
// extension) where Render documents only the create's 201.
func dryRun(suite string) []Divergence {
	return []Divergence{{Contains: "status 200: not a documented response", ADR018: RowDryRun, Suite: suite, Extension: true}}
}

func join(groups ...[]Divergence) []Divergence { return slices.Concat(groups...) }

// missing is the omission entries for the named fields, each a JSON pointer
// tail ("owner/email" is the email of a present owner).
func missing(row, suite string, fields ...string) []Divergence {
	out := make([]Divergence, 0, len(fields))
	for _, field := range fields {
		out = append(out, Divergence{Contains: missingProperty(field), ADR018: row, Suite: suite})
	}
	return out
}

// missingProperty is the tail of Validate's violation for a required field
// missing at the JSON pointer tail field ("owner/email" is a present owner's
// email).
func missingProperty(field string) string {
	return fmt.Sprintf(`/%s: property %q is missing`, field, field[strings.LastIndex(field, "/")+1:])
}

// details is missing for serviceDetails members.
func details(suite string, fields ...string) []Divergence {
	prefixed := make([]string, len(fields))
	for i, field := range fields {
		prefixed[i] = "serviceDetails/" + field
	}
	return missing(RowServiceDetails, suite, prefixed...)
}

var (
	hitsMu sync.Mutex
	hits   = map[string]bool{} // operationId + "\x00" + Contains
)

// IncludeBexEvents is the opt-in a list-events request adds bex's own event
// types with (w22/m984), the Query of the entry that excuses them.
const IncludeBexEvents = "includeBexEvents=true"

// allowedFor reports whether violation, in the response to a request with
// query, is a recorded divergence of operationID, and records the entry as
// exercised. An entry scoped to a Query applies only when query carries it.
func allowedFor(operationID, violation string, query url.Values) bool {
	for _, d := range Allowlist[operationID] {
		if d.applies(query) && strings.Contains(violation, d.Contains) {
			hitsMu.Lock()
			hits[operationID+"\x00"+d.Contains] = true
			hitsMu.Unlock()
			return true
		}
	}
	return false
}

// applies reports whether d may excuse a violation in the response to a
// request with query: always, unless d is scoped to a Query it lacks.
func (d Divergence) applies(query url.Values) bool {
	if d.Query == "" {
		return true
	}
	name, value, _ := strings.Cut(d.Query, "=")
	return slices.Contains(query[name], value)
}

// extensionAnswer reports whether an Extension entry excuses one of
// violations, in the response to a request with query: the answer to a bex
// extension, which Render's clients never request.
func extensionAnswer(operationID string, query url.Values, violations []string) bool {
	return slices.ContainsFunc(Allowlist[operationID], func(d Divergence) bool {
		return d.Extension && d.applies(query) && slices.ContainsFunc(violations, func(v string) bool {
			return strings.Contains(v, d.Contains)
		})
	})
}

// Unallowed returns the violations no Allowlist entry excuses, after dropping
// the omissions the server's unconfigured metadata sources explain.
func Unallowed(operationID string, violations []string, unconfigured ...Source) []string {
	return unallowedFor(operationID, nil, violations, unconfigured...)
}

// unallowedFor is Unallowed for a response to a request with query (Wrap).
func unallowedFor(operationID string, query url.Values, violations []string, unconfigured ...Source) []string {
	var out []string
	for _, v := range withoutUnconfigured(violations, unconfigured) {
		if !allowedFor(operationID, v, query) {
			out = append(out, v)
		}
	}
	return out
}

// Unexercised lists suite's Allowlist entries no violation has matched so far
// in this test binary, as "operationId: contains", sorted. After the suite's
// full run each is a divergence bex no longer has, and its entry should go.
func Unexercised(suite string) []string {
	hitsMu.Lock()
	defer hitsMu.Unlock()
	var out []string
	for op, entries := range Allowlist {
		for _, d := range entries {
			if d.Suite == suite && !hits[op+"\x00"+d.Contains] {
				out = append(out, op+": "+d.Contains)
			}
		}
	}
	slices.Sort(out)
	return out
}
