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

package controller

import (
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/util/validation"
	"sigs.k8s.io/yaml"
)

func TestServiceNameForHost(t *testing.T) {
	for host, want := range map[string]string{
		"api-x1y2":                    "api-x1y2", // a DNS-1035 label names its own Service
		"9router":                     "slug--9router",
		"9router-discovery":           "slug--9router-discovery",
		"0":                           "slug--0",
		"9-x":                         "slug--9-x",
		"9" + strings.Repeat("a", 56): "slug--9" + strings.Repeat("a", 56), // 63 with the prefix
		"9" + strings.Repeat("a", 57): "",                                  // 64 with the prefix: no Service can carry it
		"":                            "",
		"-api":                        "",
		"api.x":                       "",
	} {
		got := serviceNameForHost(host)
		if got != want {
			t.Errorf("serviceNameForHost(%q) = %q, want %q", host, got, want)
		}
		if got != "" && len(validation.IsDNS1035Label(got)) != 0 {
			t.Errorf("serviceNameForHost(%q) = %q, which the API server refuses as a Service name", host, got)
		}
	}
}

// corefileRule is one `regex FROM TO` rule of CoreDNS's rewrite plugin, applied
// as the plugin applies it: FROM must match, and each {N} in TO becomes the
// Nth submatch.
type corefileRule struct {
	from *regexp.Regexp
	to   string
}

func (r corefileRule) apply(name string) (string, bool) {
	groups := r.from.FindStringSubmatch(name)
	if groups == nil {
		return name, false
	}
	out := r.to
	for i, g := range groups {
		out = strings.ReplaceAll(out, "{"+strconv.Itoa(i)+"}", g)
	}
	return out, true
}

// readCorefileRule reads the rule whose line starts with prefix ("name regex",
// "answer name") from the Corefile GitOps installs.
func readCorefileRule(t *testing.T, corefile, prefix string) corefileRule {
	t.Helper()
	for line := range strings.SplitSeq(corefile, "\n") {
		rest, ok := strings.CutPrefix(strings.TrimSpace(line), prefix+" ")
		if !ok {
			continue
		}
		fields := strings.Fields(rest)
		if len(fields) != 2 {
			t.Fatalf("Corefile rule %q: want FROM TO, got %q", prefix, rest)
		}
		return corefileRule{from: regexp.MustCompile(fields[0]), to: fields[1]}
	}
	t.Fatalf("the Corefile has no %q rule", prefix)
	return corefileRule{}
}

// The cluster's CoreDNS asks for the Service the operator names for a host
// that starts with a digit, and answers with the name that was asked for, so
// `9router:<port>` resolves from a peer (w22/068). Every other name passes
// through untouched. Verified against the CoreDNS v1.11.1 and v1.14.2 images
// with the same two rules.
func TestCorefileRewritesADigitHost(t *testing.T) {
	data, err := os.ReadFile("../../../../deploy/gitops/base/coredns.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var cm corev1.ConfigMap
	if err := yaml.Unmarshal(data, &cm); err != nil {
		t.Fatal(err)
	}
	corefile := cm.Data["Corefile"]
	query := readCorefileRule(t, corefile, "name regex")
	answer := readCorefileRule(t, corefile, "answer name")

	const ns = "tea-d4ri0a1k3s0c73e0g2m0"
	fqdn := func(host string) string { return host + "." + ns + ".svc.cluster.local." }
	for _, host := range []string{"9router", "9router-discovery", "0", "4-x-p9vq"} {
		service := serviceNameForHost(host)
		asked, ok := query.apply(fqdn(host))
		if !ok || asked != fqdn(service) {
			t.Errorf("CoreDNS asks for %q for %q, want the operator's Service %q", asked, fqdn(host), fqdn(service))
		}
		if back, ok := answer.apply(asked); !ok || back != fqdn(host) {
			t.Errorf("CoreDNS answers %q for %q, want the name that was asked for, %q", back, asked, fqdn(host))
		}
	}
	for _, name := range []string{
		fqdn("api-x1y2"),                         // a Service named after its host
		fqdn("slug--9router"),                    // the Service itself, by its own name
		"9router.svc.cluster.local.",             // the second search domain: no namespace label
		"9router." + fqdn("headless-svc"),        // a headless Service's endpoint record
		"10-0-0-1." + ns + ".pod.cluster.local.", // a pod record
		"9router.example.com.",
	} {
		if got, ok := query.apply(name); ok {
			t.Errorf("CoreDNS rewrites %q to %q; only a digit-first host in a namespace is rewritten", name, got)
		}
	}
}
