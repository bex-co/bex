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
	"time"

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
		{"high egress suspended", true, map[string]string{AnnotationHighEgressSuspended: "2026-12-05T00:00:00Z"}, true},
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

// TestAppSuspensionHolds pins the set of holds (w5/m776): the owner's hold
// sits beside the platform's, a lift removes only its own, and a suspension
// written before the owner's mark existed reads as the owner's.
func TestAppSuspensionHolds(t *testing.T) {
	at := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	app := func(suspended bool, annotations map[string]string) *App {
		return &App{ObjectMeta: metav1.ObjectMeta{Annotations: annotations}, Spec: AppSpec{Suspended: suspended}}
	}

	t.Run("legacy suspension is the owner's", func(t *testing.T) {
		a := app(true, nil)
		if !a.UserSuspended() || a.PlatformSuspended() {
			t.Fatalf("UserSuspended=%v PlatformSuspended=%v, want true false", a.UserSuspended(), a.PlatformSuspended())
		}
		if (&App{}).UserSuspended() || (*App)(nil).UserSuspended() {
			t.Fatal("a running or nil App has no owner's hold")
		}
	})

	t.Run("a platform hold on a legacy suspension keeps the owner's", func(t *testing.T) {
		a := app(true, nil)
		a.HoldSuspension(AnnotationFreeHoursSuspended, "2026-12", at)
		if got := a.Annotations[AnnotationUserSuspended]; got != "2026-12-04T10:00:00Z" {
			t.Fatalf("owner's mark = %q, want it written down at the platform hold", got)
		}
		if !a.UserSuspended() || !a.PlatformSuspended() {
			t.Fatal("both holds must read")
		}
		if held := a.LiftSuspension(AnnotationFreeHoursSuspended); !held || !a.Spec.Suspended {
			t.Fatal("lifting the platform's hold must leave the owner's in place")
		}
		if a.Annotations[AnnotationFreeHoursSuspended] != "" || !a.UserSuspended() || a.PlatformSuspended() {
			t.Fatalf("after the lift: annotations %v", a.Annotations)
		}
		if held := a.LiftSuspension(AnnotationUserSuspended); held || a.Spec.Suspended || a.Annotations[AnnotationUserSuspended] != "" {
			t.Fatalf("lifting the owner's last hold must resume: %v %v", a.Spec.Suspended, a.Annotations)
		}
	})

	t.Run("a platform hold alone is not the owner's", func(t *testing.T) {
		a := app(false, nil)
		a.HoldSuspension(AnnotationCrashLoopSuspended, at.Format(time.RFC3339), at)
		if a.UserSuspended() || a.Annotations[AnnotationUserSuspended] != "" || !a.Spec.Suspended {
			t.Fatalf("a crash loop on a running service must not record an owner's hold: %v", a.Annotations)
		}
		if a.SuspensionHeldWithout(AnnotationCrashLoopSuspended) {
			t.Fatal("nothing holds it once the crash loop lifts")
		}
		if held := a.LiftSuspension(AnnotationCrashLoopSuspended); held || a.Spec.Suspended {
			t.Fatal("lifting the only hold must resume")
		}
	})

	t.Run("the owner's lift leaves another platform hold", func(t *testing.T) {
		a := app(true, map[string]string{AnnotationUserSuspended: "x", AnnotationBillingEnforcement: "tea-1:3"})
		if !a.SuspensionHeldWithout(AnnotationUserSuspended, AnnotationCrashLoopSuspended) {
			t.Fatal("billing enforcement still holds it")
		}
		if held := a.LiftSuspension(AnnotationUserSuspended); !held || a.UserSuspended() {
			t.Fatalf("held=%v UserSuspended=%v, want true false", held, a.UserSuspended())
		}
	})
}
