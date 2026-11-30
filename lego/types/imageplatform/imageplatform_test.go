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

package imageplatform

import (
	"strings"
	"testing"
)

func TestParsePlatform(t *testing.T) {
	for value, want := range map[string]Platform{
		"":            DefaultPlatform,
		"linux/amd64": DefaultPlatform,
		"linux/arm64": {OS: "linux", Architecture: "arm64"},
	} {
		if got, err := ParsePlatform(value); err != nil || got != want {
			t.Errorf("ParsePlatform(%q) = %+v, %v; want %+v", value, got, err, want)
		}
	}
	// The union of the refuse cases the backend admission check and the
	// operator reconciler each pinned before the rule unified here: an
	// unlisted platform must stay refused on both sides at once.
	for _, value := range []string{
		"amd64", "arm64", "linux", "linux/", "linux/arm",
		"windows/amd64", "linux/arm/v7", "linux/arm64/v8",
		"Linux/amd64", " linux/amd64",
	} {
		if _, err := ParsePlatform(value); err == nil || !strings.Contains(err.Error(), "linux/amd64 or linux/arm64") {
			t.Errorf("ParsePlatform(%q) err = %v; want a refusal naming the accepted values", value, err)
		}
	}
}

func TestDefaultPlatformIsProduction(t *testing.T) {
	if DefaultPlatform != (Platform{OS: "linux", Architecture: "amd64"}) {
		t.Errorf("DefaultPlatform = %+v; want production's linux/amd64", DefaultPlatform)
	}
	if DefaultPlatform.String() != "Linux/amd64" {
		t.Errorf("DefaultPlatform.String() = %q; want the refusal spelling", DefaultPlatform.String())
	}
}
