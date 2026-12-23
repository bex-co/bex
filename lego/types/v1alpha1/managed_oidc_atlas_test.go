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
	"strings"
	"testing"
)

// TestNewManagedOIDCAtlasTakesTheTrimmedValueAsTheAudience (w41/m6/t001):
// render.com/docs/oidc § MongoDB Atlas sets the same string on Atlas and in
// MONGODB_ATLAS_OIDC_AUDIENCE, so the audience is the value as written, after
// Render's trim, up to 255 bytes counted as bytes. A near miss of a reserved
// audience is an audience like any other.
func TestNewManagedOIDCAtlasTakesTheTrimmedValueAsTheAudience(t *testing.T) {
	for value, want := range map[string]string{
		"mongodb-atlas-prod":             "mongodb-atlas-prod",
		"  mongodb-atlas-prod  ":         "mongodb-atlas-prod",
		"\tmongodb-atlas-prod\n":         "mongodb-atlas-prod",
		"https://cloud.mongodb.com":      "https://cloud.mongodb.com",
		"Mongo Atlas Prod":               "Mongo Atlas Prod",
		strings.Repeat("a", 255):         strings.Repeat("a", 255),
		strings.Repeat("a", 253) + "é":   strings.Repeat("a", 253) + "é", // 255 bytes, 254 runes
		" " + strings.Repeat("a", 255):   strings.Repeat("a", 255),
		"api.openai.com.example":         "api.openai.com.example",
		"iam.googleapis.com.evil":        "iam.googleapis.com.evil",
		"myapi.openai.com":               "myapi.openai.com",
		"iam.googleapis.comx/":           "iam.googleapis.comx/",
		"api.openai.com/v1":              "api.openai.com/v1",
		"ftp://api.openai.com":           "ftp://api.openai.com",
		"sts.amazonaws.com.mongodb-prod": "sts.amazonaws.com.mongodb-prod",
	} {
		got := NewManagedOIDCAtlas(value)
		if got != (ManagedOIDCAtlas{Audience: want}) {
			t.Errorf("NewManagedOIDCAtlas(%q) = %+v, want the audience %q", value, got, want)
		}
	}
}

// TestNewManagedOIDCAtlasRefusesWhatRenderRefusesByName: an empty value, one
// over 255 bytes and one reserved for another provider mount nothing, and the
// deploy log names the variable and the reason. The reserved check ignores
// case, an http(s) scheme, a leading // and trailing slashes, and covers
// iam.googleapis.com's whole namespace.
func TestNewManagedOIDCAtlasRefusesWhatRenderRefusesByName(t *testing.T) {
	const notMounted = ", so no MongoDB Atlas identity token is mounted"
	const gcp = "MONGODB_ATLAS_OIDC_AUDIENCE is reserved for Google Cloud (iam.googleapis.com and its /... namespace)" + notMounted
	for value, want := range map[string]string{
		"":                                "MONGODB_ATLAS_OIDC_AUDIENCE is empty" + notMounted,
		"   ":                             "MONGODB_ATLAS_OIDC_AUDIENCE is empty" + notMounted,
		"\n\t":                            "MONGODB_ATLAS_OIDC_AUDIENCE is empty" + notMounted,
		strings.Repeat("a", 256):          "MONGODB_ATLAS_OIDC_AUDIENCE is 256 bytes long, more than the 255 an audience may have" + notMounted,
		strings.Repeat("a", 254) + "é":    "MONGODB_ATLAS_OIDC_AUDIENCE is 256 bytes long, more than the 255 an audience may have" + notMounted,
		"sts.amazonaws.com":               "MONGODB_ATLAS_OIDC_AUDIENCE is reserved for AWS (sts.amazonaws.com)" + notMounted,
		" STS.amazonaws.com ":             "MONGODB_ATLAS_OIDC_AUDIENCE is reserved for AWS (sts.amazonaws.com)" + notMounted,
		"HTTPS://API.OpenAI.com/":         "MONGODB_ATLAS_OIDC_AUDIENCE is reserved for OpenAI (api.openai.com)" + notMounted,
		"http://api.openai.com":           "MONGODB_ATLAS_OIDC_AUDIENCE is reserved for OpenAI (api.openai.com)" + notMounted,
		"//api.anthropic.com//":           "MONGODB_ATLAS_OIDC_AUDIENCE is reserved for Anthropic (api.anthropic.com)" + notMounted,
		"https://api.anthropic.com///":    "MONGODB_ATLAS_OIDC_AUDIENCE is reserved for Anthropic (api.anthropic.com)" + notMounted,
		"iam.googleapis.com":              gcp,
		"iam.googleapis.com/":             gcp,
		"//iam.googleapis.com/projects/1": gcp,
		"https://iam.googleapis.com/projects/1/locations/global/workloadIdentityPools/p/providers/q": gcp,
		"HTTP://IAM.googleapis.com/x/": gcp,
	} {
		got := NewManagedOIDCAtlas(value)
		if got != (ManagedOIDCAtlas{Refused: want}) {
			t.Errorf("NewManagedOIDCAtlas(%q) = %+v\nwant refused %q", value, got, want)
		}
	}
}

// Every fixed audience bex mints for another provider is one an Atlas
// audience may not take: Render reserves exactly those, and a token minted
// for one would be accepted by that provider too.
func TestEveryOtherProvidersAudienceIsReservedFromAtlas(t *testing.T) {
	for _, p := range ManagedOIDCProviders {
		if p.Audience == "" {
			continue
		}
		if got := NewManagedOIDCAtlas(p.Audience); got.Refused == "" {
			t.Errorf("%s's audience %q is not reserved: %+v", p.Name, p.Audience, got)
		}
	}
	gcp := ManagedOIDCGCP{WorkloadIdentityProvider: "projects/1/locations/global/workloadIdentityPools/p/providers/q"}
	if got := NewManagedOIDCAtlas(gcp.Audience()); got.Refused == "" {
		t.Errorf("a GCP audience %q is not reserved: %+v", gcp.Audience(), got)
	}
}

// AudienceOf reads each release's own audience for GCP and MongoDB Atlas,
// and the fixed one for the rest; a release that recorded none has none,
// which the signer refuses rather than minting for nobody.
func TestManagedOIDCStatusAudienceOf(t *testing.T) {
	atlas, _ := ManagedOIDCProviderNamed(ManagedOIDCMongoDBAtlasName)
	gcp, _ := ManagedOIDCProviderNamed(ManagedOIDCGCPName)
	aws, _ := ManagedOIDCProviderNamed("aws")
	st := &ManagedOIDCStatus{
		GCP:          &ManagedOIDCGCP{WorkloadIdentityProvider: testGCPProvider},
		MongoDBAtlas: &ManagedOIDCAtlas{Audience: "mongodb-atlas-prod"},
	}
	for p, want := range map[ManagedOIDCProvider]string{
		aws:   "sts.amazonaws.com",
		gcp:   "https://iam.googleapis.com/" + testGCPProvider,
		atlas: "mongodb-atlas-prod",
	} {
		if got := st.AudienceOf(p); got != want {
			t.Errorf("AudienceOf(%s) = %q, want %q", p.Name, got, want)
		}
	}
	none := &ManagedOIDCStatus{MongoDBAtlas: &ManagedOIDCAtlas{Refused: atlasEmpty}}
	for _, p := range []ManagedOIDCProvider{gcp, atlas} {
		if got := none.AudienceOf(p); got != "" {
			t.Errorf("a release without %s's input: AudienceOf = %q, want none", p.Name, got)
		}
	}
	if got := (*ManagedOIDCStatus)(nil).AudienceOf(aws); got != "sts.amazonaws.com" {
		t.Errorf("a nil decision: AudienceOf(aws) = %q", got)
	}
}
