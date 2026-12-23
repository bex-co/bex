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
	"fmt"
	"strings"
)

// MongoDB Atlas (docs/ADR116-managed-oidc.md D13, w41/m6). render.com/docs/oidc
// § MongoDB Atlas (read 2026-12-22): the Atlas Workload Identity Provider's
// Audience is "a unique string of up to 255 bytes, such as
// mongodb-atlas-prod", and MONGODB_ATLAS_OIDC_AUDIENCE is "The Audience value
// you set in Step 1", so the token's aud is the variable's value. Its
// troubleshooting: "After Render trims leading and trailing whitespace, the
// value of MONGODB_ATLAS_OIDC_AUDIENCE is nonempty and at most 255 bytes. The
// value does not match any audience that Render reserves for a different
// provider: sts.amazonaws.com, api.anthropic.com, api.openai.com,
// iam.googleapis.com and its /... namespace. Render's reserved audience check
// is case-insensitive and ignores http://, https://, a leading //, and
// trailing slashes."

const (
	// ManagedOIDCMongoDBAtlasName is the MongoDB Atlas provider's name in
	// ManagedOIDCProviders.
	ManagedOIDCMongoDBAtlasName = "mongodb-atlas"
	// MongoDBAtlasOIDCAudienceEnv is the MongoDB Atlas provider's trigger,
	// whose value is the token's audience.
	MongoDBAtlasOIDCAudienceEnv = "MONGODB_ATLAS_OIDC_AUDIENCE"
	// mongoDBAtlasMaxAudienceBytes is the longest audience Render takes, in
	// bytes after trimming.
	mongoDBAtlasMaxAudienceBytes = 255
)

// ManagedOIDCAtlas is one release's MongoDB Atlas input, read by the operator
// from the release's environment: the audience bex-api mints the token for,
// or why the variable cannot be one.
type ManagedOIDCAtlas struct {
	// Audience is the trimmed MONGODB_ATLAS_OIDC_AUDIENCE, as written: the
	// token's aud claim.
	// +optional
	Audience string `json:"audience,omitempty"`
	// Refused is why the variable cannot be an audience, as the deploy log
	// says it. The release then mounts no MongoDB Atlas token.
	// +optional
	Refused string `json:"refused,omitempty"`
}

// mongoDBAtlasReserved is Render's reserved audiences, normalized, each with
// the provider it belongs to as the deploy log names it. Google Cloud's
// covers its namespace too (mongoDBAtlasReservedFor).
var mongoDBAtlasReserved = map[string]string{
	"sts.amazonaws.com":  "AWS (sts.amazonaws.com)",
	"api.anthropic.com":  "Anthropic (api.anthropic.com)",
	"api.openai.com":     "OpenAI (api.openai.com)",
	"iam.googleapis.com": "Google Cloud (iam.googleapis.com and its /... namespace)",
}

// The deploy log's explanations for an audience that cannot be used.
const (
	atlasNotMounted  = ", so no MongoDB Atlas identity token is mounted"
	atlasEmpty       = MongoDBAtlasOIDCAudienceEnv + " is empty" + atlasNotMounted
	atlasTooLongFmt  = MongoDBAtlasOIDCAudienceEnv + " is %d bytes long, more than the %d an audience may have" + atlasNotMounted
	atlasReservedFmt = MongoDBAtlasOIDCAudienceEnv + " is reserved for %s" + atlasNotMounted
)

// NewManagedOIDCAtlas reads a release's MONGODB_ATLAS_OIDC_AUDIENCE (value,
// set, blank included). The audience is the value without its surrounding
// whitespace; one that is empty, longer than 255 bytes or reserved for another
// provider is Refused by name, as Render refuses it.
func NewManagedOIDCAtlas(value string) ManagedOIDCAtlas {
	audience := strings.TrimSpace(value)
	switch {
	case audience == "":
		return ManagedOIDCAtlas{Refused: atlasEmpty}
	case len(audience) > mongoDBAtlasMaxAudienceBytes:
		return ManagedOIDCAtlas{Refused: fmt.Sprintf(atlasTooLongFmt, len(audience), mongoDBAtlasMaxAudienceBytes)}
	}
	if owner, ok := mongoDBAtlasReservedFor(audience); ok {
		return ManagedOIDCAtlas{Refused: fmt.Sprintf(atlasReservedFmt, owner)}
	}
	return ManagedOIDCAtlas{Audience: audience}
}

// mongoDBAtlasReservedFor is the provider audience is reserved for, compared
// as Render compares: case-insensitively, without an http:// or https://
// scheme, then without a leading //, then without trailing slashes.
func mongoDBAtlasReservedFor(audience string) (string, bool) {
	a := strings.ToLower(audience)
	for _, scheme := range []string{"https://", "http://"} {
		if rest, found := strings.CutPrefix(a, scheme); found {
			a = rest
			break
		}
	}
	a = strings.TrimRight(strings.TrimPrefix(a, "//"), "/")
	if host, _, nested := strings.Cut(a, "/"); nested && host == "iam.googleapis.com" {
		a = host
	}
	owner, ok := mongoDBAtlasReserved[a]
	return owner, ok
}
