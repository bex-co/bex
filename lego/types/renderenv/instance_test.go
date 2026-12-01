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

package renderenv

import (
	"regexp"
	"testing"
)

// TestPublicInstanceIDEndsInAFiveCharacterSlug pins RENDER_INSTANCE_ID's shape
// to Render's `<service-id>-<5-character slug>` (w4/m736): the 20-character
// suffix bex used to stamp is gone, and the id stays a function of the pod
// name alone, so it can be stamped before the pod exists.
func TestPublicInstanceIDEndsInAFiveCharacterSlug(t *testing.T) {
	const service = "srv-dbcad3603oos73cqipm0"
	shape := regexp.MustCompile(`^` + service + `-[0-9a-v]{5}$`)
	for _, pod := range []string{"web-7d4b9c-abcde", "tea-x-env-5ff6c9466c-l4hnb", ""} {
		got := PublicInstanceID(service, pod)
		if !shape.MatchString(got) {
			t.Errorf("pod %q: id %q, want %s-<5 base32-hex characters>", pod, got, service)
		}
		if again := PublicInstanceID(service, pod); again != got {
			t.Errorf("pod %q: id is not stable: %q then %q", pod, got, again)
		}
	}
	// The backend's TestServiceInstanceIDMatchesTheInPodDerivation pins the
	// two derivations to each other; this pins them to a value, the first 5
	// characters of the 20-character id bex issued for this pod before.
	if got, want := PublicInstanceID(service, "web-7d4b9c-abcde"), service+"-dqeq4"; got != want {
		t.Errorf("id %q, want %q", got, want)
	}
}
