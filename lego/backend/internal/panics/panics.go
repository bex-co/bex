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

// Package panics logs and counts the panics bex-api's request handlers
// recover, so that one crashing route, resolver or tool raises BexApiPanic
// whichever surface it is on.
package panics

import (
	"log"
	"runtime/debug"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// total belongs to the process rather than to api.OriginMetrics: gqlutil and
// mcputil recover inside registration helpers no metrics value reaches.
var total = prometheus.NewCounterVec(prometheus.CounterOpts{
	Namespace: "bex", Subsystem: "api", Name: "panics_total",
	Help: "Panics recovered in a bex-api request, by surface: an HTTP handler (rest/graphql/mcp/auth/internal), a GraphQL resolver (graphql) or an MCP tool or request (mcp). Zero in steady state.",
}, []string{"surface"})

// Register registers bex_api_panics_total with every surface at 0: a series
// that first appears at 1 is invisible to increase(), and a replica's first
// panic must alert.
func Register(reg prometheus.Registerer) {
	for _, surface := range []string{
		core.TransportREST, core.TransportGraphQL, core.TransportMCP, core.TransportAuth, core.TransportInternal,
	} {
		total.WithLabelValues(surface)
	}
	reg.MustRegister(total)
}

// Record counts a recovered panic on surface, one of core's Transport*
// constants, and logs it with its stack. Call it from the deferred function
// that recovered, while the stack still holds the frames that panicked. where
// is the route pattern, field, tool or MCP method, never a path or an
// argument. The value and the stack can carry customer data: they go to
// bex-api's own log and nowhere else.
func Record(surface, where string, value any) {
	total.WithLabelValues(surface).Inc()
	log.Printf("bex-api: panic: %s %s: %v\n%s", surface, where, value, debug.Stack())
}
