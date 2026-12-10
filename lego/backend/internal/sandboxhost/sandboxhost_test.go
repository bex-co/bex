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

package sandboxhost

import (
	"strings"
	"testing"

	ids "github.com/bex-co/bex/lego/backend/internal/id"
)

const sbx = "sbx-d4mvfo6vpot3h9ff1nlg"

func TestLabelAndParseRoundTripEveryPortRenderAccepts(t *testing.T) {
	for _, port := range []int{MinPort, 80, 8080, ExecdPort - 1, MaxPort} {
		label, ok := Label(sbx, port)
		if !ok {
			t.Fatalf("Label(%d) refused", port)
		}
		if len(label) > 63 {
			t.Fatalf("label %q is %d characters, past a DNS label's 63", label, len(label))
		}
		gotID, gotPort, ok := Parse(label)
		if !ok || gotID != sbx || gotPort != port {
			t.Fatalf("Parse(%q) = %q, %d, %v", label, gotID, gotPort, ok)
		}
	}
	if label, _ := Label(sbx, 8080); label != sbx+"--8080" {
		t.Fatalf("label = %q, want Render's {SANDBOX_ID}--{PORT_NUMBER}", label)
	}
}

func TestLabelRefusesWhatRenderDoesNot(t *testing.T) {
	for _, tc := range []struct {
		id   string
		port int
	}{
		{sbx, 0}, {sbx, -1}, {sbx, MaxPort + 1},
		{"sbg-d4mvfo6vpot3h9ff1nlg", 8080}, // another kind
		{"sbx-short", 8080},
		{"", 8080},
	} {
		if label, ok := Label(tc.id, tc.port); ok {
			t.Errorf("Label(%q, %d) = %q, want refused", tc.id, tc.port, label)
		}
	}
}

func TestParseAcceptsOnlyTheCanonicalLabel(t *testing.T) {
	for _, label := range []string{
		sbx + "--08080",                 // leading zero: a second spelling of 8080
		sbx + "--0",                     // below the range
		sbx + "--65536",                 // above it
		sbx + "--123456",                // six digits
		sbx + "--+80",                   // sign
		sbx + "--8080x",                 // trailing junk
		sbx + "-8080",                   // one dash
		sbx + "--",                      // no port
		sbx,                             // no separator
		strings.ToUpper(sbx) + "--8080", // Parse sees labels as given; ParseHost lowers hosts
		"sbg-d4mvfo6vpot3h9ff1nlg--8080",
		"pub-d4mvfo6vpot3h9ff1nlg",
		"web--8080",
	} {
		if id, port, ok := Parse(label); ok {
			t.Errorf("Parse(%q) = %q, %d; want refused", label, id, port)
		}
	}
}

func TestParseHostNormalizesCaseAPortAndATrailingDot(t *testing.T) {
	for _, host := range []string{
		sbx + "--8080.onbex.co",
		strings.ToUpper(sbx) + "--8080.ONBEX.CO",
		sbx + "--8080.onbex.co.",
		sbx + "--8080.onbex.co:443",
		sbx + "--8080",
	} {
		id, port, ok := ParseHost(host)
		if !ok || id != sbx || port != 8080 {
			t.Errorf("ParseHost(%q) = %q, %d, %v", host, id, port, ok)
		}
	}
	for _, host := range []string{"onbex.co", "x." + sbx + "--8080.onbex.co", "", "[::1]:443"} {
		if _, _, ok := ParseHost(host); ok {
			t.Errorf("ParseHost(%q) accepted", host)
		}
	}
}

func TestReservedIsExactlyTheLabelShape(t *testing.T) {
	label, _ := Label(ids.New(ids.Sandbox), 3000)
	if !Reserved(label) || !Reserved(strings.ToUpper(label)) {
		t.Fatalf("Reserved(%q) = false: a service could take a sandbox port's host", label)
	}
	for _, slug := range []string{"sbx-demo", "web", sbx, sbx + "--8080-x1y2", sbx + "--0"} {
		if Reserved(slug) {
			t.Errorf("Reserved(%q) = true, want false: only the exact shape is reserved", slug)
		}
	}
}
