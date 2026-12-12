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

package resourcemeta

import (
	"context"
	"errors"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

type recordingResolver struct {
	calls int
	ids   []string
}

func (r *recordingResolver) ResolveResourceOwners(_ context.Context, ids []string) map[string]Owner {
	r.calls++
	r.ids = append([]string(nil), ids...)
	return map[string]Owner{"tea-a": {ID: "tea-a", Name: "acme", Type: "team"}}
}

func TestResolveOwnersBatchesUniqueNonEmptyIDs(t *testing.T) {
	r := &recordingResolver{}
	got := ResolveOwners(context.Background(), r, []string{"tea-a", "", "tea-a", "tea-b"})
	if r.calls != 1 || len(r.ids) != 2 || r.ids[0] != "tea-a" || r.ids[1] != "tea-b" {
		t.Fatalf("resolver calls=%d ids=%v", r.calls, r.ids)
	}
	if got["tea-a"].Name != "acme" {
		t.Fatalf("resolved = %#v", got)
	}
}

func TestConfigAndTimestampOmissionRules(t *testing.T) {
	configured := Config{DashboardBaseURL: "https://dashboard.bex.co/root?discard=yes"}
	if got := configured.DashboardURL("services", "srv-one"); got != "https://dashboard.bex.co/root/services/srv-one" {
		t.Fatalf("dashboard URL = %q", got)
	}
	if got := (Config{DashboardBaseURL: "/relative"}).DashboardURL("services", "srv-one"); got != "" {
		t.Fatalf("relative dashboard URL = %q", got)
	}

	obj := &metav1.PartialObjectMetadata{}
	obj.SetCreationTimestamp(metav1.NewTime(time.Date(2026, 7, 15, 12, 0, 0, 0, time.UTC)))
	if got := UpdatedAt(obj); got != "" {
		t.Fatalf("legacy timestamp copied creation time: %q", got)
	}
	Touch(obj, time.Date(2026, 7, 15, 13, 0, 0, 123, time.UTC))
	if got := UpdatedAt(obj); got != "2026-07-15T13:00:00.000000123Z" {
		t.Fatalf("touched timestamp = %q", got)
	}
	managed := metav1.NewTime(time.Date(2026, 7, 15, 14, 0, 0, 0, time.UTC))
	obj.SetManagedFields([]metav1.ManagedFieldsEntry{{Manager: "operator", Time: &managed}})
	// w4/373: with the annotation present it is authoritative — a later
	// managed-field time (a reconciler write) must not move updatedAt.
	if got := UpdatedAt(obj); got != "2026-07-15T13:00:00.000000123Z" {
		t.Fatalf("annotation must win over managed fields: %q", got)
	}
}

func TestUpdatedAtIgnoresStatusSubresourceWrites(t *testing.T) {
	at := func(hour int) *metav1.Time {
		ts := metav1.NewTime(time.Date(2026, 7, 15, hour, 0, 0, 0, time.UTC))
		return &ts
	}

	// Annotated object + a NEWER status-subresource entry (the operator's
	// crash-loop status writes): updatedAt stays the annotation (w4/373).
	annotated := &metav1.PartialObjectMetadata{}
	Touch(annotated, time.Date(2026, 7, 15, 13, 0, 0, 0, time.UTC))
	annotated.SetManagedFields([]metav1.ManagedFieldsEntry{
		{Manager: "bex-controller", Subresource: "status", Time: at(15)},
	})
	if got := UpdatedAt(annotated); got != "2026-07-15T13:00:00Z" {
		t.Fatalf("status write moved updatedAt: %q", got)
	}

	// Legacy object, no annotation: the main-resource entry counts, the
	// status entry does not.
	legacy := &metav1.PartialObjectMetadata{}
	legacy.SetManagedFields([]metav1.ManagedFieldsEntry{
		{Manager: "kubectl", Time: at(12)},
		{Manager: "bex-controller", Subresource: "status", Time: at(15)},
	})
	if got := UpdatedAt(legacy); got != "2026-07-15T12:00:00Z" {
		t.Fatalf("legacy fallback = %q, want the main-resource time", got)
	}

	// Legacy object with only a status entry: no update time at all.
	statusOnly := &metav1.PartialObjectMetadata{}
	statusOnly.SetManagedFields([]metav1.ManagedFieldsEntry{
		{Manager: "bex-controller", Subresource: "status", Time: at(15)},
	})
	if got := UpdatedAt(statusOnly); got != "" {
		t.Fatalf("status-only object updatedAt = %q, want empty", got)
	}
}

// w4/579: a create stamps the annotation with bex-api's nanosecond clock
// before the write, and the API server keeps creation to the whole second, so
// a stamp can land before its own creationTimestamp. updatedAt is never
// earlier than createdAt; a later write keeps its own time.
func TestUpdatedAtIsNeverBeforeCreation(t *testing.T) {
	created := metav1.NewTime(time.Date(2026, 11, 3, 8, 56, 38, 0, time.UTC))
	for name, tc := range map[string]struct {
		stamp time.Time
		want  string
	}{
		"stamped 0.3s before its creation": {created.Add(-300 * time.Millisecond), "2026-11-03T08:56:38Z"},
		"stamped after its creation":       {created.Add(745 * time.Millisecond), "2026-11-03T08:56:38.745Z"},
	} {
		obj := &metav1.PartialObjectMetadata{}
		obj.SetCreationTimestamp(created)
		Touch(obj, tc.stamp)
		if got := UpdatedAt(obj); got != tc.want {
			t.Errorf("%s: updatedAt = %q, want %q", name, got, tc.want)
		}
	}
	legacy := &metav1.PartialObjectMetadata{}
	legacy.SetCreationTimestamp(created)
	early := metav1.NewTime(created.Add(-time.Second))
	legacy.SetManagedFields([]metav1.ManagedFieldsEntry{{Manager: "bex-api", Time: &early}})
	if got := UpdatedAt(legacy); got != "2026-11-03T08:56:38Z" {
		t.Errorf("legacy managed-field time before creation = %q, want the creationTimestamp", got)
	}
}

// Render's dashboard URL scheme (docs/render-artifacts/dashboard-routes.md):
// type-aware service segments with the CLI's `web` fallback, `/d/` for
// Postgres, `/r/` for Key Value.
func TestServiceDashboardRouteMatchesRenderScheme(t *testing.T) {
	cases := map[string]string{
		"web_service":       "web",
		"private_service":   "pserv",
		"background_worker": "worker",
		"cron_job":          "cron",
		"static_site":       "static",
		"":                  "web", // unknown/unset falls back like Render's CLI
		"someday_new_type":  "web",
	}
	for serviceType, want := range cases {
		if got := ServiceDashboardRoute(serviceType); got != want {
			t.Errorf("ServiceDashboardRoute(%q) = %q, want %q", serviceType, got, want)
		}
	}
	c := Config{DashboardBaseURL: "https://dashboard.bex.co"}
	if got := c.DashboardURL(ServiceDashboardRoute("cron_job"), "srv-x"); got != "https://dashboard.bex.co/cron/srv-x" {
		t.Errorf("service URL = %q", got)
	}
	if got := c.DashboardURL(PostgresDashboardRoute, "dpg-x"); got != "https://dashboard.bex.co/d/dpg-x" {
		t.Errorf("postgres URL = %q", got)
	}
	if got := c.DashboardURL(KeyValueDashboardRoute, "red-x"); got != "https://dashboard.bex.co/r/red-x" {
		t.Errorf("key-value URL = %q", got)
	}
}

func TestRenderRegionPreservesPlacementAndProvidesCLICompatibleReadback(t *testing.T) {
	for _, tc := range []struct{ input, public string }{
		{" fsn1 ", "frankfurt"}, {"frankfurt", "frankfurt"}, {"oregon", "oregon"}, {"", ""}, {"  ", ""},
	} {
		if got := RenderRegion(tc.input); got != tc.public {
			t.Errorf("RenderRegion(%q) = %q, want %q", tc.input, got, tc.public)
		}
	}
}

// TestCheckRequestedRegionSpeaksOnlyRendersVocabulary pins w8/415: a create
// accepts an omitted region and Render's five, and refuses everything else,
// BEX_REGION's own spelling included, with the pinned Render CLI's message,
// which names no bex placement.
func TestCheckRequestedRegionSpeaksOnlyRendersVocabulary(t *testing.T) {
	for _, region := range append([]string{""}, RenderRegions...) {
		if err := CheckRequestedRegion(region); err != nil {
			t.Errorf("region %q refused: %v", region, err)
		}
	}
	const want = "bad request: region must be one of: frankfurt, ohio, oregon, singapore, virginia"
	for _, region := range []string{"fsn1", " fsn1 ", "mars", "Vietnam", "Oregon", " oregon", "us-west-2", "local-capd"} {
		err := CheckRequestedRegion(region)
		if !errors.Is(err, core.ErrBadRequest) || err.Error() != want {
			t.Errorf("region %q: err = %v, want %q", region, err, want)
		}
	}
}

// TestResourceRegionReadsBackTheCreatedRegion pins w9/105 and w10/m1020: a
// resource reads back the Render region it was created with, as on Render, and
// one whose create named none (or a value outside Render's enum, which the
// create refuses before it stamps) is recorded and reads back frankfurt, the
// alias of the one data center bex runs in (ADR128), whatever the platform
// places it in. Every create records the data center its region maps to,
// fsn1.
func TestResourceRegionReadsBackTheCreatedRegion(t *testing.T) {
	if DefaultRegion != "frankfurt" {
		t.Fatalf("DefaultRegion = %q, want frankfurt (ADR128)", DefaultRegion)
	}
	for _, tc := range []struct {
		requested, want string
	}{
		{"oregon", "oregon"},
		{"ohio", "ohio"},
		{"frankfurt", "frankfurt"},
		{"singapore", "singapore"},
		{"virginia", "virginia"},
		{"", "frankfurt"},
		{"fsn1", "frankfurt"},
		{"Vietnam", "frankfurt"},
		{"local-capd", "frankfurt"},
	} {
		obj := &metav1.ObjectMeta{}
		StampRegion(obj, tc.requested)
		if got := ResourceRegion(obj); got != tc.want {
			t.Errorf("created with %q: region = %q, want %q", tc.requested, got, tc.want)
		}
		if got := CreateRegion(tc.requested); got != tc.want {
			t.Errorf("CreateRegion(%q) = %q, want %q", tc.requested, got, tc.want)
		}
		if got := obj.Annotations[AnnotRegion]; got != tc.want {
			t.Errorf("created with %q: recorded region = %q, want %q", tc.requested, got, tc.want)
		}
		if got := obj.Annotations[AnnotDataCenter]; got != "fsn1" {
			t.Errorf("created with %q: recorded data center = %q, want fsn1", tc.requested, got)
		}
		if got := ResourceDataCenter(obj); got.ID != "fsn1" || got.Name != "Falkenstein, Germany" {
			t.Errorf("created with %q: data center = %+v, want fsn1, Falkenstein, Germany", tc.requested, got)
		}
	}
}

// TestALegacyResourceReadsBackOregon pins what w10/m1020 keeps: a resource
// that records no region (created without one before the default moved)
// reads back oregon, as it did, and is in fsn1; a hand-edited annotation
// outside Render's enum is never echoed.
func TestALegacyResourceReadsBackOregon(t *testing.T) {
	for _, annotations := range []map[string]string{nil, {AnnotRegion: ""}, {AnnotRegion: "mars"}, {AnnotRegion: "fsn1"}} {
		obj := &metav1.ObjectMeta{Annotations: annotations}
		if got := ResourceRegion(obj); got != "oregon" {
			t.Errorf("annotations %v: region = %q, want oregon", annotations, got)
		}
		if got := ResourceDataCenter(obj); got.ID != "fsn1" {
			t.Errorf("annotations %v: data center = %q, want fsn1", annotations, got.ID)
		}
	}
	if got := EffectiveRegion(""); got != LegacyRegion || LegacyRegion != "oregon" {
		t.Errorf("EffectiveRegion(\"\") = %q, LegacyRegion = %q, want oregon", got, LegacyRegion)
	}
}

// TestStampRegionKeepsARecordedDataCenter: the data center never changes
// after creation, so a later stamp (a build source's git build region) keeps
// the one recorded, and replaces only one the catalog does not hold.
func TestStampRegionKeepsARecordedDataCenter(t *testing.T) {
	obj := &metav1.ObjectMeta{Annotations: map[string]string{AnnotDataCenter: "fsn1", AnnotRegion: "oregon"}}
	StampRegion(obj, "virginia")
	if obj.Annotations[AnnotRegion] != "virginia" || obj.Annotations[AnnotDataCenter] != "fsn1" {
		t.Fatalf("annotations = %v, want region virginia and data center fsn1", obj.Annotations)
	}
	obj = &metav1.ObjectMeta{Annotations: map[string]string{AnnotDataCenter: "nowhere"}}
	StampRegion(obj, "")
	if obj.Annotations[AnnotDataCenter] != "fsn1" {
		t.Fatalf("an unknown recorded data center = %q after a stamp, want fsn1", obj.Annotations[AnnotDataCenter])
	}
}
