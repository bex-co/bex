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

package logs

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"k8s.io/apimachinery/pkg/types"

	ids "github.com/bex-co/bex/lego/backend/internal/id"
)

// TestLogInstanceIDsAndEveryIssuedForm pins w4/m736 on the logs surfaces: a
// line's `instance` label is `<service-id>-<5 characters>`; two pods of one
// page whose 5 characters collide are labeled apart, each by a lengthened id,
// and so are they in the instance label values; each such label filters to
// its own pod's lines, as does every form bex issued before (the 20-character
// id, the UID-derived id), a pod gone from the cluster included; the shared
// 5-character form filters to nothing; and a raw pod name, which Render
// refuses, is refused (w6/353).
func TestLogInstanceIDsAndEveryIssuedForm(t *testing.T) {
	const svcRes = "srv-loginst00000000001"
	var a, b string
	seen := map[string]string{}
	for i := 0; a == ""; i++ {
		name := fmt.Sprintf("web-rs-%07d", i)
		id := ids.ServiceInstanceID(svcRes, name)
		if prev, ok := seen[id]; ok {
			a, b = prev, name
		}
		seen[id] = name
	}
	const gone = "web-rs-gone" // in Loki only

	base := time.Date(2026, 11, 24, 11, 0, 0, 0, time.UTC)
	startStr, endStr := base.Format(time.RFC3339), base.Add(time.Minute).Format(time.RFC3339)
	app := logTenantNSApp("web", logTestWS, svcRes)
	podA, podB := podFor(app.Name, a), podFor(app.Name, b)
	podA.Namespace, podB.Namespace = app.Namespace, app.Namespace
	podA.UID = types.UID("uid-a")
	var streams []fakeStream
	for i, pod := range []string{a, b, gone} {
		msg := "line from " + pod
		streams = append(streams, fakeStream{
			labels: map[string]string{"namespace": app.Namespace, "app": app.Name, "container": "app", "type": LogTypeApp, "pod": pod, "level": "info"},
			stamps: []int64{base.Add(time.Duration(i+1) * time.Second).UnixNano()},
			text:   func(int64) string { return msg },
		})
	}
	loki := newFrontendLoki(t, streams...)
	svc := newService(nil, app, podA, podB)
	svc.History = NewLokiSource(loki.srv.URL, loki.srv.Client())
	svc.LabelValues = NewLokiLabelValuesSource(loki.srv.URL, loki.srv.Client())

	read := func(inst ...string) map[string]string { // message → instance label
		t.Helper()
		params := url.Values{"resource": {svcRes}, "type": {LogTypeApp}, "startTime": {startStr}, "endTime": {endStr}, "limit": {"100"}, "instance": inst}
		page := decodeLogList(t, serveREST(svc, http.MethodGet, "/v1/logs?"+params.Encode()))
		out := map[string]string{}
		for _, l := range page.Logs {
			for _, label := range l.Labels {
				if label.Name == "instance" {
					out[l.Message] = label.Value
				}
			}
		}
		return out
	}

	all := read()
	labelOf := map[string]string{a: all["line from "+a], b: all["line from "+b], gone: all["line from "+gone]}
	if len(all) != 3 || labelOf[a] == labelOf[b] {
		t.Fatalf("page = %v, want three lines under distinct instances", all)
	}
	if labelOf[gone] != ids.ServiceInstanceID(svcRes, gone) {
		t.Errorf("lone pod labeled %q, want the 5-character %q", labelOf[gone], ids.ServiceInstanceID(svcRes, gone))
	}
	shared := ids.ServiceInstanceID(svcRes, a)
	for _, pod := range []string{a, b} {
		if label := labelOf[pod]; len(label) <= len(shared) || !ids.MatchServiceInstance(label, svcRes, pod, "") {
			t.Errorf("colliding pod %s labeled %q, want a lengthened id of its own", pod, label)
		}
	}

	params := url.Values{"resource": {svcRes}, "label": {LabelInstance}, "startTime": {startStr}, "endTime": {endStr}}
	rec := serveREST(svc, http.MethodGet, "/v1/logs/values?"+params.Encode())
	var values []string
	if err := json.Unmarshal(rec.Body.Bytes(), &values); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("label values = %d %s", rec.Code, rec.Body.String())
	}
	if want := []string{labelOf[a], labelOf[b], labelOf[gone]}; !slices.Equal(values, slices.Sorted(slices.Values(want))) {
		t.Errorf("instance label values = %v, want %v", values, want)
	}

	for _, tc := range []struct {
		name, selector, pod string
	}{
		{"a's lengthened id", labelOf[a], a},
		{"b's lengthened id", labelOf[b], b},
		{"a's 20-character id", ids.LegacyNameInstanceID(svcRes, a), a},
		{"b's 20-character id", ids.LegacyNameInstanceID(svcRes, b), b},
		{"a's UID-derived id", ids.LegacyServiceInstanceID(svcRes, "uid-a"), a},
		{"the gone pod's id", labelOf[gone], gone},
		{"the gone pod's 20-character id", ids.LegacyNameInstanceID(svcRes, gone), gone},
	} {
		got := read(tc.selector)
		if len(got) != 1 || got["line from "+tc.pod] == "" {
			t.Errorf("%s %q filtered to %v, want only %s's line", tc.name, tc.selector, got, tc.pod)
		}
	}
	if got := read(shared); len(got) != 0 {
		t.Errorf("the shared 5-character id %q filtered to %v, want nothing", shared, got)
	}
	raw := url.Values{"resource": {svcRes}, "startTime": {startStr}, "endTime": {endStr}, "instance": {b}}
	if rec := serveREST(svc, http.MethodGet, "/v1/logs?"+raw.Encode()); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "invalid instance ID "+b) {
		t.Errorf("raw pod name %q = %d %s, want 400 invalid instance ID", b, rec.Code, rec.Body)
	}
}
