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

import "testing"

// TestDatadogSecretNames pins the two names: Secrets already stand under them
// beside every database with Datadog monitoring, and the Pod webhook takes no
// others.
func TestDatadogSecretNames(t *testing.T) {
	const id = "dpg-d98210cbbpdc73dcrkvg"
	if got, want := DatadogAgentSecretName(id), id+"-datadog-agent"; got != want {
		t.Errorf("agent Secret = %q, want %q", got, want)
	}
	key := DatadogAPIKeySecretName(id, "0123456789abcdef0123456789abcdef")
	if want := id + "-datadog-5d273c68b58c6b3d"; key != want {
		t.Errorf("key Secret = %q, want %q", key, want)
	}
	if again := DatadogAPIKeySecretName(id, "0123456789abcdef0123456789abcdef"); again != key {
		t.Errorf("the same key is named %q, then %q", key, again)
	}
	if other := DatadogAPIKeySecretName(id, "another"); other == key {
		t.Errorf("two keys share the name %q", key)
	}
}

// TestAreDatadogSecretNames: the names the writers mint pass for the database
// they were minted for, and nothing else does.
func TestAreDatadogSecretNames(t *testing.T) {
	const id = "dpg-d98210cbbpdc73dcrkvg"
	agent, key := DatadogAgentSecretName(id), DatadogAPIKeySecretName(id, "k")
	for name, tc := range map[string]struct {
		agent, key string
		want       bool
	}{
		"one database's":            {agent, key, true},
		"another database's agent":  {DatadogAgentSecretName("dpg-other"), key, false},
		"another database's key":    {agent, DatadogAPIKeySecretName("dpg-other", "k"), false},
		"swapped":                   {key, agent, false},
		"the agent's as the key":    {agent, agent, false},
		"another agent Secret":      {"another-secret", key, false},
		"another key Secret":        {agent, "another-secret", false},
		"a longer digest":           {agent, key + "0", false},
		"a digest in capitals":      {agent, id + "-datadog-00112233445566AA", false},
		"a trailing newline":        {agent, key + "\n", false},
		"no database id":            {DatadogAgentSecretName(""), DatadogAPIKeySecretName("", "k"), false},
		"no names":                  {"", "", false},
		"the database's own secret": {agent, id + "-app", false},
	} {
		if got := AreDatadogSecretNames(tc.agent, tc.key); got != tc.want {
			t.Errorf("%s: AreDatadogSecretNames(%q, %q) = %v, want %v", name, tc.agent, tc.key, got, tc.want)
		}
	}
}
