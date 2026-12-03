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

package managedoidc

import (
	"slices"
	"testing"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func TestRecommendedProvidersNoneWithoutAnIssuer(t *testing.T) {
	saved := recommendedProviders
	t.Cleanup(func() { recommendedProviders = saved })
	recommendedProviders = []string{"aws", "openai"}

	if got := RecommendedProviders(false); got == nil || len(got) != 0 {
		t.Fatalf("RecommendedProviders(false) = %#v, want an empty list", got)
	}
	got := RecommendedProviders(true)
	if !slices.Equal(got, []string{"aws", "openai"}) {
		t.Fatalf("RecommendedProviders(true) = %v, want the fixed list", got)
	}
	// A caller cannot widen the list through the slice it was handed.
	got[0] = "gcp"
	if recommendedProviders[0] != "aws" {
		t.Fatalf("RecommendedProviders handed out its own list")
	}
}

// The dashboard reads the names as Render's provider ids (aws, gcp,
// anthropic, openai), which are ManagedOIDCProviders' names.
func TestRecommendedProvidersNameOnlyDeliveredProviders(t *testing.T) {
	for _, name := range recommendedProviders {
		if _, ok := appv1alpha1.ManagedOIDCProviderNamed(name); !ok {
			t.Errorf("recommended provider %q is not one ManagedOIDCProviders delivers", name)
		}
	}
}
