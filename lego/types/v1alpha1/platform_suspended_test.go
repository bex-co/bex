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

package v1alpha1

import (
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func TestAppPlatformSuspended(t *testing.T) {
	var nilApp *App
	if nilApp.PlatformSuspended() {
		t.Fatal("nil App must not report PlatformSuspended")
	}

	for _, tc := range []struct {
		name        string
		suspended   bool
		annotations map[string]string
		want        bool
	}{
		{"running without annotations", false, nil, false},
		{"running with stale platform annotation", false, map[string]string{AnnotationFreeHoursSuspended: "2026-11"}, false},
		{"owner suspended", true, nil, false},
		{"owner suspended with unrelated annotation", true, map[string]string{AnnotationLastActive: "2026-11-29T00:00:00Z"}, false},
		{"free hours suspended", true, map[string]string{AnnotationFreeHoursSuspended: "2026-11"}, true},
		{"bandwidth suspended", true, map[string]string{AnnotationBandwidthSuspended: "2026-11"}, true},
		{"crash loop suspended", true, map[string]string{AnnotationCrashLoopSuspended: "2026-11-29T00:00:00Z"}, true},
		{"billing enforcement suspended", true, map[string]string{AnnotationBillingEnforcement: "tea-1:3"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := &App{
				ObjectMeta: metav1.ObjectMeta{Annotations: tc.annotations},
				Spec:       AppSpec{Suspended: tc.suspended},
			}
			if got := app.PlatformSuspended(); got != tc.want {
				t.Errorf("PlatformSuspended() = %v, want %v", got, tc.want)
			}
		})
	}
}
