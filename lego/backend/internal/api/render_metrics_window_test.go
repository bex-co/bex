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
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// w6/407: every /metrics read that takes a window, the 24 bex serves of the
// 26 the pinned document declares startTime and endTime on, answers a bound
// that does not parse or comes twice through the composed server as Render's
// live reads do (read 2026-12-25 on the reference account, read-only):
// `invalid filter parameter: could not parse input <v> for field startTime`
// for what Go's time.Parse(time.RFC3339) refuses, a blank one included, or a
// time with an offset (read 2026-12-26, w6/419), and
// `field startTime only accepts one value` for two, repeated or
// comma-separated, repeating a value only when it is made of an id's
// characters (ADR006). http-latency answers a quantile outside 0 to 1 `quantile
// must be between 0 and 1`. Render judges a window, a quantile, a step, a
// statusCode and an undeclared parameter in about the order the query names
// them; bex keeps one order, and both answer before the scope, the region,
// the resources' 404, the instance and the aggregationMethod.
func TestRenderMetricsWindowAndQuantileAnswerRendersLiveRead(t *testing.T) {
	const quantileOutOfRange = "quantile must be between 0 and 1"
	m := newRenderMetricsArgumentServer(t)
	webA, prjA := m.web, m.project
	unparsed := func(field, input string) string {
		return "invalid filter parameter: could not parse input " + input + " for field " + field
	}
	// hidden is the refusal of a value not made of an id's characters, which
	// is not repeated (ADR006).
	hidden := func(field string) string {
		return "invalid filter parameter: could not parse input for field " + field
	}
	oneValue := func(field string) string { return "field " + field + " only accepts one value" }

	walked := 0
	for path, item := range renderMetricsReads(t) {
		metric := "/v1" + path + "?"
		scope := renderMetricsScope(item)
		if path == "/metrics/filters/path" {
			// It takes no window (w6/327).
			m.refuses(metric+"service="+webA+"&startTime=bogus", http.StatusBadRequest, "invalid filter parameter: startTime is not a valid field")
			continue
		}
		for _, field := range []string{"startTime", "endTime"} {
			if item.Get.Parameters.GetByInAndName("query", field) == nil && item.Parameters.GetByInAndName("query", field) == nil {
				t.Errorf("%s: no record of whether Render's read takes %s", path, field)
			}
		}
		walked++
		nowhere := "srv-c185th5c2rvvnhbfiltg"
		if renderMetricsDatastorePaths[path] {
			nowhere = "dpg-c185th5c2rvvnhbfilug"
		}
		extra := ""
		if path == "/metrics/http-latency" {
			extra = "&quantile=0.5"
		}
		named := scope + "=" + nowhere + extra

		for _, field := range []string{"startTime", "endTime"} {
			for value, want := range map[string]string{
				"bogus":      unparsed(field, "bogus"),
				"":           unparsed(field, ""),
				"2026-12-25": unparsed(field, "2026-12-25"),
				"1766656800": unparsed(field, "1766656800"),
				// Not an id's characters, so not repeated.
				"BOGUS":                     hidden(field),
				"2026-12-25T10:00:00":       hidden(field),
				"2026-12-25t10:00:00z":      hidden(field),
				"2026-12-25%2010:00:00Z":    hidden(field),
				"2026-12-25T10:00:00+01:00": hidden(field), // + reads as a space
				// An offset does not parse, `%2B` read as a space or not
				// (w6/419).
				"2026-12-25T10:00:00-01:00":     hidden(field),
				"2026-12-25T10:00:00%2D00:00":   hidden(field),
				"2026-12-25T10:00:00%2B01:00":   hidden(field),
				"2026-12-25T10:00:00%252B01:00": hidden(field),
				"2026-12-25T10:00:00.Z":         hidden(field),
				"2026-02-30T00:00:00Z":          hidden(field),
				"2026-12-25T24:00:00Z":          hidden(field),
				"2026-12-25T10:00:60Z":          hidden(field),
				"%20":                           hidden(field),
				// Two values.
				"a,b": oneValue(field), "2026-12-25T10:00:00Z,2026-12-25T11:00:00Z": oneValue(field),
				"bogus&" + field + "=x":                                   oneValue(field),
				"2026-12-25T10:00:00Z&" + field + "=2026-12-25T11:00:00Z": oneValue(field),
			} {
				m.refuses(metric+named+"&"+field+"="+value, http.StatusBadRequest, want)
			}
			// A time it takes reaches the read: here the resource's 404.
			bound := m.start
			if field == "endTime" {
				bound = m.end
			}
			for _, value := range []string{
				bound.Format(time.RFC3339),
				bound.Add(500 * time.Millisecond).Format(time.RFC3339Nano),
				// Escaped twice, as Render's reads unescape it (w6/419).
				strings.Replace(bound.Format(time.RFC3339), "Z", "%255A", 1),
			} {
				m.refuses(metric+named+"&"+field+"="+value, http.StatusNotFound, "not found: "+nowhere)
			}
		}

		// Its place, for a bound that does not parse and one sent twice alike.
		for window, want := range map[string]string{
			"&startTime=bogus":                  unparsed("startTime", "bogus"),
			"&endTime=":                         unparsed("endTime", ""),
			"&startTime=a,b":                    oneValue("startTime"),
			"&startTime=bogus&endTime=bogus2":   unparsed("startTime", "bogus"),
			"&startTime=a&startTime=b&endTime=": oneValue("startTime"),
		} {
			// After a parameter the read does not declare.
			m.answersFirst(metric+named+window+"&foo=1", want)
			// Before everything else.
			others := []string{
				extra, // a read that names nothing
				"project=" + renderMetricsNoProject + extra,
				"region=oregon" + extra, // a region alone
				scope + "=" + webA + "&region=oregon" + extra,
				"project=" + prjA + "&region=mars" + extra,
				"project=" + prjA + "&region=oregon&region=ohio" + extra,
				scope + "=" + extra, // a blank resource
				"project=" + prjA + "&" + scope + "=" + nowhere + extra,
				named + "&resolutionSeconds=abc",
				named + "&resolutionSeconds=10",
				named + "&resolutionSeconds=60&resolutionSeconds=90",
			}
			if !strings.HasPrefix(path, "/metrics/filters/") {
				others = append(others,
					named+"&aggregationMethod=bogus",
					named+"&aggregationMethod=AVG&aggregationMethod=MAX",
					named+"&instance=bogus",
					scope+"="+webA+extra+"&instance=bogus",
					"instance="+nowhere+"-abcde"+extra,
				)
			}
			for _, args := range others {
				m.refuses(metric+strings.TrimPrefix(args, "&")+window, http.StatusBadRequest, want)
			}
		}
	}
	if walked != 24 {
		t.Errorf("walked %d /metrics reads, want the 24 bex serves that take a window", walked)
	}

	// http-requests' and http-latency's statusCode answers before a window
	// that does not parse, and their aggregateBy, http-latency's quantile and
	// a missing quantile after it.
	for _, read := range []string{"/v1/metrics/http-requests?", "/v1/metrics/http-latency?quantile=0.5&"} {
		read += "resource=" + webA
		m.refuses(read+"&statusCode=abc&startTime=bogus", http.StatusBadRequest, unparsed("statusCode", "abc"))
		m.refuses(read+"&aggregateBy=bogus&startTime=bogus", http.StatusBadRequest, unparsed("startTime", "bogus"))
	}
	latency := "/v1/metrics/http-latency?resource=" + webA
	for _, quantile := range []string{"abc", "2", "0.5&quantile=2"} {
		m.refuses(latency+"&quantile="+quantile+"&startTime=bogus", http.StatusBadRequest, unparsed("startTime", "bogus"))
	}
	m.refuses(latency+"&startTime=bogus", http.StatusBadRequest, unparsed("startTime", "bogus"))

	// A quantile that does not parse, a blank one included (w6/342).
	m.refuses(latency+"&quantile=abc", http.StatusBadRequest, unparsed("quantile", "abc"))
	m.refuses(latency+"&quantile=", http.StatusBadRequest, unparsed("quantile", ""))
	m.refuses(latency+"&quantile=0.5&quantile=1.5&quantile=abc", http.StatusBadRequest, unparsed("quantile", "abc"))
	// A quantile outside 0 to 1, both included, in Render's sentence.
	nowhere := "srv-c185th5c2rvvnhbfiltg"
	for _, quantile := range []string{"2", "-1", "1.5", "1.0000001", "Inf", "-Inf", "infinity", "2&quantile=0.5", "0.5&quantile=2"} {
		m.refuses(latency+"&quantile="+quantile, http.StatusBadRequest, quantileOutOfRange)
	}
	for _, quantile := range []string{"0", "1", "-0", "1e0", "0x1p-1", "0.5&quantile=0.9"} {
		m.refuses("/v1/metrics/http-latency?resource="+nowhere+"&quantile="+quantile, http.StatusNotFound, "not found: "+nowhere)
	}
	// After a parameter the read does not declare, a statusCode, a window
	// and a quantile that do not parse, and a step under 30.
	for _, other := range []string{"&foo=1", "&statusCode=abc", "&startTime=bogus", "&resolutionSeconds=10"} {
		m.answersFirst(latency+"&quantile=2"+other, quantileOutOfRange)
	}
	// Before everything the read judges itself.
	for _, args := range []string{
		"",                    // a read that names nothing
		"region=oregon",       // a region alone
		"resource=" + nowhere, // a resource that exists nowhere
		"resource=" + webA + "&resource=" + nowhere,
		"resource=",
		"project=" + renderMetricsNoProject,
		"resource=" + webA + "&region=oregon",
		"resource=" + webA + "&instance=bogus",
		"resource=" + webA + "&instance=" + nowhere + "-abcde",
		"resource=" + webA + "&aggregationMethod=bogus",
		"resource=" + webA + m.inverted,
		"resource=" + webA + "&aggregateBy=bogus",
	} {
		m.refuses("/v1/metrics/http-latency?"+strings.TrimPrefix(args+"&quantile=2", "&"), http.StatusBadRequest, quantileOutOfRange)
	}

	// A log read's times are its schema decoder's (w6/m1173).
	m.refuses("/v1/logs?ownerId=tea-cli&resource="+webA+"&startTime=bogus", http.StatusBadRequest,
		core.SchemaDecodedTimes.Refusal("startTime", "bogus", 0).Error())
}
