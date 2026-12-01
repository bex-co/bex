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

package metrics

import (
	"context"
	"fmt"
	"testing"

	"k8s.io/apimachinery/pkg/types"

	ids "github.com/bex-co/bex/lego/backend/internal/id"
)

// collidingPodNames returns two pod names whose 5-character instance ids
// under resourceID are the same.
func collidingPodNames(t *testing.T, resourceID string) (string, string) {
	t.Helper()
	seen := map[string]string{}
	for i := 0; i < 1<<22; i++ {
		name := fmt.Sprintf("web-rs-%07d", i)
		id := ids.ServiceInstanceID(resourceID, name)
		if prev, ok := seen[id]; ok {
			return prev, name
		}
		seen[id] = name
	}
	t.Fatal("no two pod names share a 5-character id")
	return "", ""
}

// TestMetricsInstanceIDsAndEveryIssuedForm pins w4/m736 on a metrics read: a
// lone pod's INSTANCE label is `<resource>-<5 characters>`; two live pods
// whose 5 characters collide are labeled apart, each by a lengthened id that
// filters to its own series; the shared 5-character form filters to nothing;
// and every form bex issued before (the 20-character id, the UID-derived id,
// the raw pod name) still filters to its own pod, a pod gone from the cluster
// included.
func TestMetricsInstanceIDsAndEveryIssuedForm(t *testing.T) {
	a, b := collidingPodNames(t, "web")
	const gone = "web-rs-gone"
	podA, podB := podWithLimits(a), podWithLimits(b)
	podA.UID = types.UID("uid-a")
	// Fresh series on every read, as Prometheus answers: the projection
	// rewrites labels in place.
	source := func(context.Context, ResourceMetricsRangeRequest) ([]MetricSeries, error) {
		return []MetricSeries{twoPoints(a, 0.1, 0.1), twoPoints(b, 0.2, 0.2), twoPoints(gone, 0.3, 0.3)}, nil
	}
	svc := rangeService(source, nil, sampleApp("web"), podA, podB)

	read := func(instances ...string) map[string]float64 {
		t.Helper()
		series, err := svc.Metrics(context.Background(), MetricQuery{App: "web", Metric: MetricCPU, Instances: instances})
		if err != nil {
			t.Fatalf("Metrics(%v): %v", instances, err)
		}
		out := map[string]float64{}
		for _, ser := range series {
			out[ser.Labels["instance"]] = ser.Points[0].Value
		}
		return out
	}

	all := read()
	labelOf := map[string]string{}
	for label, v := range all {
		labelOf[map[float64]string{0.1: a, 0.2: b, 0.3: gone}[v]] = label
	}
	if len(all) != 3 || labelOf[a] == labelOf[b] {
		t.Fatalf("labels = %v, want three distinct instances", all)
	}
	if labelOf[gone] != ids.ServiceInstanceID("web", gone) {
		t.Errorf("lone pod labeled %q, want the 5-character %q", labelOf[gone], ids.ServiceInstanceID("web", gone))
	}
	shared := ids.ServiceInstanceID("web", a)
	for _, pod := range []string{a, b} {
		if label := labelOf[pod]; len(label) <= len(shared) || !ids.MatchServiceInstance(label, "web", pod, "") {
			t.Errorf("colliding pod %s labeled %q, want a lengthened id of its own", pod, label)
		}
	}

	for _, tc := range []struct {
		name, selector, pod string
	}{
		{"a's lengthened id", labelOf[a], a},
		{"b's lengthened id", labelOf[b], b},
		{"a's 20-character id", ids.LegacyNameInstanceID("web", a), a},
		{"b's 20-character id", ids.LegacyNameInstanceID("web", b), b},
		{"a's UID-derived id", ids.LegacyServiceInstanceID("web", "uid-a"), a},
		{"b's raw name", b, b},
		{"the gone pod's id", labelOf[gone], gone},
		{"the gone pod's 20-character id", ids.LegacyNameInstanceID("web", gone), gone},
		{"the gone pod's raw name", gone, gone},
	} {
		got := read(tc.selector)
		if len(got) != 1 || got[labelOf[tc.pod]] == 0 {
			t.Errorf("%s %q filtered to %v, want only %s", tc.name, tc.selector, got, labelOf[tc.pod])
		}
	}
	if got := read(shared); len(got) != 0 {
		t.Errorf("the shared 5-character id %q filtered to %v, want nothing", shared, got)
	}
}
