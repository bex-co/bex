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

package sshgateway

import (
	"context"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/apps"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
)

type recordingResolver struct {
	name   string
	seen   string
	calls  int
	target apps.SSHInstanceTarget
}

func (r *recordingResolver) ResolveSSHSession(_ context.Context, username string) (apps.SSHInstanceTarget, error) {
	r.seen = username
	r.calls++
	return r.target, nil
}

func TestCompositeRoutesByIDKind(t *testing.T) {
	agsID := ids.New(ids.AgentSession)
	srvID := ids.New(ids.Service)
	sbxID := ids.New(ids.Sandbox)
	shlID := ids.New(ids.Shell)
	cases := []struct {
		name     string
		username string
		want     string // the resolver it reaches
	}{
		{"agent session id", agsID, "agent"},
		{"bare service id", srvID, "apps"},
		{"service instance id", srvID + "-abcd", "apps"},
		{"ephemeral shell", shlID + "." + srvID, "apps"},
		{"sandbox id", sbxID, "sandbox"},
		{"sandbox id with a pod suffix", sbxID + "-0", "sandbox"},
		{"bare sandbox prefix", "sbx-", "apps"},
		{"sandbox prefix, no xid", "sbx-abc", "apps"},
		{"malformed username", "not-an-id", "apps"},
		{"empty username", "", "apps"},
		{"single segment", "root", "apps"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resolvers := map[string]*recordingResolver{"apps": {}, "agent": {}, "sandbox": {}}
			c := CompositeResolver{Apps: resolvers["apps"], AgentSessions: resolvers["agent"], Sandboxes: resolvers["sandbox"]}
			if _, err := c.ResolveSSHSession(context.Background(), tc.username); err != nil {
				t.Fatalf("resolve: %v", err)
			}
			for name, r := range resolvers {
				if want := name == tc.want; (r.seen == tc.username && r.calls == 1) != want || (!want && r.calls != 0) {
					t.Fatalf("username %q reached %s %d times, want it only at %s", tc.username, name, r.calls, tc.want)
				}
			}
		})
	}
}

// Without a sandbox resolver (the gateway predates it), an sbx- username
// goes to Apps as before.
func TestCompositeNilSandboxResolverFallsThroughToApps(t *testing.T) {
	appsR := &recordingResolver{}
	sbxID := ids.New(ids.Sandbox)
	if _, err := (CompositeResolver{Apps: appsR}).ResolveSSHSession(context.Background(), sbxID); err != nil || appsR.seen != sbxID {
		t.Fatalf("nil sandbox resolver: apps.seen=%q err=%v", appsR.seen, err)
	}
}

// A nil AgentSessions resolver (feature not wired) must fall through to Apps for
// every username, including ags-… ones — never panic.
func TestCompositeNilAgentResolverFallsThroughToApps(t *testing.T) {
	appsR := &recordingResolver{name: "apps"}
	c := CompositeResolver{Apps: appsR}
	agsID := ids.New(ids.AgentSession)
	if _, err := c.ResolveSSHSession(context.Background(), agsID); err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if appsR.seen != agsID {
		t.Fatalf("nil agent resolver should fall through to Apps, apps.seen=%q", appsR.seen)
	}
}
