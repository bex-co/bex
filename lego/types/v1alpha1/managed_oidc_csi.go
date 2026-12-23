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
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Per-instance Managed OIDC delivery (docs/ADR116-managed-oidc.md D9,
// w41/m9). A release decided with InstanceTokens mounts an ephemeral inline
// volume of ManagedOIDCCSIDriver in place of the shared <app>-oidc Secret. The
// node driver asks bex-api for the pod's own tokens before the container
// starts and again every few minutes, proving the pod with the pod's own
// ServiceAccount token, and bex-api signs each with a jti of its own. bex-api
// signs from what the operator wrote into the pod's spec (these volume
// attributes), never from what the driver says.

// ManagedOIDCCSIDriver is the node driver's name, its CSIDriver object's
// name, and the audience of the pod ServiceAccount token the kubelet hands it
// (the CSIDriver's tokenRequests), which bex-api reviews.
const ManagedOIDCCSIDriver = "managed-oidc.csi.bex.co"

// The volume attributes the operator writes into a pod's own spec, which
// bex-api signs from.
const (
	// ManagedOIDCCSIProviders is the providers the pod reads tokens for,
	// comma-separated in ManagedOIDCProviders order.
	ManagedOIDCCSIProviders = "providers"
	// ManagedOIDCCSIGCPWorkloadIdentityProvider and
	// ManagedOIDCCSIGCPServiceAccountEmail are the release's ManagedOIDCGCP,
	// present when the pod reads GCP's files.
	ManagedOIDCCSIGCPWorkloadIdentityProvider = "gcpWorkloadIdentityProvider"
	ManagedOIDCCSIGCPServiceAccountEmail      = "gcpServiceAccountEmail"
	// ManagedOIDCCSIMongoDBAtlasAudience is the release's
	// ManagedOIDCAtlas.Audience, present when the pod reads Atlas's token.
	ManagedOIDCCSIMongoDBAtlasAudience = "mongodbAtlasAudience"
)

// ManagedOIDCPodTokensPath is bex-api's in-cluster route (its :8091
// control-plane listener) that answers the node driver with one pod's files.
// The driver POSTs with the pod's ServiceAccount token as its bearer and no
// body. 200 carries ManagedOIDCPodTokens; 204 means no new tokens (the
// workspace is below Pro or the App lost Managed OIDC): the driver keeps what
// it holds, and a new pod starts with an empty directory. 401 is a token that
// does not review for ManagedOIDCCSIDriver, 404 a pod that is gone or has
// another uid, 403 a pod with no such volume or no App, 503 an issuer that
// cannot sign yet.
const ManagedOIDCPodTokensPath = "/internal/managed-oidc/pod-tokens"

// ManagedOIDCPodTokens is ManagedOIDCPodTokensPath's 200 answer: every file
// of the pod's token directory, by name.
//
// +kubebuilder:object:generate=false
type ManagedOIDCPodTokens struct {
	Files map[string][]byte `json:"files"`
}

// ManagedOIDCCSIAttributes is the volume attributes of a pod that reads s's
// mounted providers' tokens, nil when it mounts none.
func (s *ManagedOIDCStatus) ManagedOIDCCSIAttributes() map[string]string {
	names := s.Mounted()
	if len(names) == 0 {
		return nil
	}
	attrs := map[string]string{ManagedOIDCCSIProviders: strings.Join(names, ",")}
	if slices.Contains(names, ManagedOIDCGCPName) && s.GCP != nil {
		attrs[ManagedOIDCCSIGCPWorkloadIdentityProvider] = s.GCP.WorkloadIdentityProvider
		if s.GCP.ServiceAccountEmail != "" {
			attrs[ManagedOIDCCSIGCPServiceAccountEmail] = s.GCP.ServiceAccountEmail
		}
	}
	if slices.Contains(names, ManagedOIDCMongoDBAtlasName) && s.MongoDBAtlas != nil {
		attrs[ManagedOIDCCSIMongoDBAtlasAudience] = s.MongoDBAtlas.Audience
	}
	return attrs
}

// ManagedOIDCStatusFromCSIAttributes reads back the decision a pod's volume
// attributes record: an instance-token decision with Render's file names,
// allowed by the plan when it was made. It refuses attributes that name no
// provider, a provider that does not exist, or one twice.
func ManagedOIDCStatusFromCSIAttributes(attrs map[string]string) (*ManagedOIDCStatus, error) {
	if attrs[ManagedOIDCCSIProviders] == "" {
		return nil, errors.New("the volume names no Managed OIDC provider")
	}
	names := strings.Split(attrs[ManagedOIDCCSIProviders], ",")
	for i, name := range names {
		if _, ok := ManagedOIDCProviderNamed(name); !ok || slices.Contains(names[:i], name) {
			return nil, fmt.Errorf("the volume names an unknown or repeated Managed OIDC provider %q", name)
		}
	}
	st := &ManagedOIDCStatus{Providers: names, PlanAllowed: true, RenderFileNames: true, InstanceTokens: true}
	if slices.Contains(names, ManagedOIDCGCPName) {
		st.GCP = &ManagedOIDCGCP{
			WorkloadIdentityProvider: attrs[ManagedOIDCCSIGCPWorkloadIdentityProvider],
			ServiceAccountEmail:      attrs[ManagedOIDCCSIGCPServiceAccountEmail],
		}
	}
	if slices.Contains(names, ManagedOIDCMongoDBAtlasName) {
		st.MongoDBAtlas = &ManagedOIDCAtlas{Audience: attrs[ManagedOIDCCSIMongoDBAtlasAudience]}
	}
	return st, nil
}
