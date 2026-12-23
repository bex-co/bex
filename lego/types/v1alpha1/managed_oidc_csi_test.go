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
	"maps"
	"reflect"
	"testing"
)

// TestManagedOIDCCSIAttributesRoundTrip: the attributes the operator writes
// into a pod's volume read back as the decision bex-api signs from, a
// provider's inputs only when the pod reads its files, and a decision the
// plan refused writes none (w41/m9).
func TestManagedOIDCCSIAttributesRoundTrip(t *testing.T) {
	st := &ManagedOIDCStatus{Generation: 7, Providers: []string{"aws", "gcp", "mongodb-atlas"}, PlanAllowed: true, RenderFileNames: true, InstanceTokens: true,
		GCP:          &ManagedOIDCGCP{WorkloadIdentityProvider: "projects/1/locations/global/workloadIdentityPools/p/providers/x", ServiceAccountEmail: "ci@p.iam.gserviceaccount.com"},
		MongoDBAtlas: &ManagedOIDCAtlas{Audience: "atlas, with a comma"}}
	attrs := st.ManagedOIDCCSIAttributes()
	want := map[string]string{
		ManagedOIDCCSIProviders:                   "aws,gcp,mongodb-atlas",
		ManagedOIDCCSIGCPWorkloadIdentityProvider: st.GCP.WorkloadIdentityProvider,
		ManagedOIDCCSIGCPServiceAccountEmail:      st.GCP.ServiceAccountEmail,
		ManagedOIDCCSIMongoDBAtlasAudience:        "atlas, with a comma",
	}
	if !maps.Equal(attrs, want) {
		t.Fatalf("attributes = %v, want %v", attrs, want)
	}
	back, err := ManagedOIDCStatusFromCSIAttributes(attrs)
	if err != nil {
		t.Fatal(err)
	}
	back.Generation = st.Generation
	if !reflect.DeepEqual(back, st) {
		t.Fatalf("read back %+v, want %+v", back, st)
	}

	// Inputs of a provider the pod does not read stay out of its spec.
	aws := &ManagedOIDCStatus{Providers: []string{"aws"}, PlanAllowed: true, GCP: st.GCP, MongoDBAtlas: st.MongoDBAtlas}
	if got := aws.ManagedOIDCCSIAttributes(); !maps.Equal(got, map[string]string{ManagedOIDCCSIProviders: "aws"}) {
		t.Fatalf("an AWS-only pod's attributes = %v", got)
	}
	refused := &ManagedOIDCStatus{Providers: []string{"aws"}}
	if got := refused.ManagedOIDCCSIAttributes(); got != nil {
		t.Fatalf("a decision below Pro writes attributes %v", got)
	}
}

// TestManagedOIDCStatusFromCSIAttributesRefusesWhatNamesNoProvider: bex-api
// signs nothing for a volume that names no provider, an unknown one, or one
// twice.
func TestManagedOIDCStatusFromCSIAttributesRefusesWhatNamesNoProvider(t *testing.T) {
	for _, providers := range []string{"", "aws,azure", "aws,aws", "aws,", ",aws"} {
		if st, err := ManagedOIDCStatusFromCSIAttributes(map[string]string{ManagedOIDCCSIProviders: providers}); err == nil {
			t.Errorf("providers %q read as %+v, want a refusal", providers, st)
		}
	}
	if _, err := ManagedOIDCStatusFromCSIAttributes(nil); err == nil {
		t.Error("a volume without attributes was accepted")
	}
}
