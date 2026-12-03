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

import "slices"

// recommendedProviders are the providers, by their ManagedOIDCProviders name,
// whose delivery a real provider has accepted from production: AWS after
// w2/m477 t006, Anthropic and OpenAI after w2/m478 t004, Google Cloud after
// w2/m479 t003. The dashboard recommends Managed OIDC only for these, so it
// never points a long-lived key's owner at a path no provider has accepted
// (docs/ADR116-managed-oidc.md D8, w1/m701). Each is added by w1/m701 t007
// once its live test has passed and bex's setup page has its section; none
// has yet.
var recommendedProviders = []string{}

// RecommendedProviders returns the providers the dashboard's Environment
// editor may recommend Managed OIDC for, as Render's does when it sees a
// long-lived key: none when this bex-api runs no issuer (BEX_OIDC_ISSUER_URL
// unset, so no service can get a token), else recommendedProviders.
func RecommendedProviders(issuer bool) []string {
	if !issuer {
		return []string{}
	}
	return slices.Clone(recommendedProviders)
}
