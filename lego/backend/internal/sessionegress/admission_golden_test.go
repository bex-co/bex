/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0
*/

package sessionegress

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// TestRenderedPoliciesGolden writes down every shape of CiliumNetworkPolicy
// bex-api renders. The operator's "Sandbox egress admission" spec offers each
// one to the deployed admission policies, so a rendering they refuse fails
// there and not in a tenant's session. BEX_UPDATE_GOLDEN=1 rewrites it.
func TestRenderedPoliciesGolden(t *testing.T) {
	const namespace = "tea-00000000000000000000-sandbox"
	policies := map[string]any{}
	hosts := func(n int) []string {
		var out []string
		for i := range n {
			out = append(out, fmt.Sprintf("host-%03d.packages.example.com", i))
		}
		return out
	}
	session := func(name string, phase Phase, model string, egress Egress) {
		t.Helper()
		policy, err := RenderPolicy(Config{ModelProxyPort: 8084}, namespace, "ags-00000000000000000000", phase, model, egress)
		if err != nil {
			t.Fatal(name, err)
		}
		policies["session "+name] = policy.Object
	}
	for tier, egress := range map[string]Egress{
		"registries": {}, "custom": {Hosts: hosts(maxExtraDestinations)}, "full": {FullInternet: true},
	} {
		session("setup "+tier, PhaseSetup, "https://api.anthropic.com", egress)
		session("agent "+tier, PhaseAgent, "https://api.anthropic.com", egress)
		session("build "+tier, PhaseBuild, "", egress)
	}
	for _, host := range modelProviderDomains {
		session("model "+host, PhaseSetup, "https://"+host, Egress{FullInternet: true})
	}
	for name, domains := range map[string][]string{
		"exact":    {"example.com"},
		"wildcard": {"*.example.com"},
		"mixed":    {"example.com", "*.example.com", "api.example.org"},
		"longest":  append(hosts(MaxSandboxRules-1), "*.example.com"),
	} {
		for suffix, group := range map[string]string{"": "", " in a group": "sbg-00000000000000000000"} {
			policy, err := RenderSandboxPolicy(namespace, "sbx-00000000000000000000", group, slices.Clone(domains))
			if err != nil {
				t.Fatal(name, err)
			}
			policies["sandbox "+name+suffix] = policy.Object
		}
	}

	// One policy to a line, sorted by name.
	names := make([]string, 0, len(policies))
	for name := range policies {
		names = append(names, name)
	}
	slices.Sort(names)
	var got bytes.Buffer
	for i, name := range names {
		line, err := json.Marshal(policies[name])
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(&got, "%s%q: %s", map[bool]string{true: "{\n", false: ",\n"}[i == 0], name, line)
	}
	got.WriteString("\n}\n")

	golden := filepath.Join("testdata", "rendered-policies.json")
	if os.Getenv("BEX_UPDATE_GOLDEN") == "1" {
		if err := os.WriteFile(golden, got.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got.Bytes(), want) {
		t.Fatalf("the rendered policies differ from %s: rewrite it with BEX_UPDATE_GOLDEN=1, then run the operator's \"Sandbox egress admission\" spec against it", golden)
	}
}
