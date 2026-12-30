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

package logforward

import (
	"context"
	"errors"
	"net"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/logstreams"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// token_destination_test.go: a stream's token goes only to the endpoint it was
// saved for (ADR129 D4), with the settings and tokens as the real
// logstreams.Service writes them.

const (
	endpointA  = "a.example.com:6514"
	endpointB  = "b.example.com:6514"
	defaultsTo = "slow.example.com:6514"
	webID      = "srv-aaaaaaaaaaaaaaaaaaaa"
	otherID    = "srv-bbbbbbbbbbbbbbbbbbbb"
)

// streamRows is the settings table, for the service and the forwarder.
type streamRows struct {
	rows map[string]store.LogStreamSetting
	fail error
	// listed runs once, after the forwarder's next read of the rows.
	listed func()
}

func (s *streamRows) PutLogStreamSetting(_ context.Context, in store.LogStreamSetting) (store.LogStreamSetting, error) {
	if s.fail != nil {
		return store.LogStreamSetting{}, s.fail
	}
	s.rows[in.ResourceID] = in
	return in, nil
}

func (s *streamRows) GetLogStreamSetting(_ context.Context, _, id string) (store.LogStreamSetting, bool, error) {
	r, ok := s.rows[id]
	return r, ok, nil
}

func (s *streamRows) ListLogStreamSettings(ctx context.Context, _ string) ([]store.LogStreamSetting, error) {
	return s.ListAllLogStreamSettings(ctx)
}

func (s *streamRows) DeleteLogStreamSetting(_ context.Context, _, id string) (bool, error) {
	_, ok := s.rows[id]
	delete(s.rows, id)
	return ok, nil
}

func (s *streamRows) ListAllLogStreamSettings(context.Context) ([]store.LogStreamSetting, error) {
	var out []store.LogStreamSetting
	for _, r := range s.rows {
		out = append(out, r)
	}
	if listed := s.listed; listed != nil {
		s.listed = nil
		listed()
	}
	return out, nil
}

// bao answers as the OpenBao store does: an absent path is an empty map.
type bao struct {
	entries map[string]map[string]string
	down    bool
}

func (b *bao) Get(_ context.Context, path string) (map[string]string, error) {
	if b.down {
		return nil, errors.New("openbao is down")
	}
	if e, ok := b.entries[path]; ok {
		return e, nil
	}
	return map[string]string{}, nil
}
func (b *bao) Put(_ context.Context, path string, e map[string]string) error {
	b.entries[path] = e
	return nil
}
func (b *bao) Delete(_ context.Context, path string) error {
	delete(b.entries, path)
	return nil
}
func (b *bao) List(context.Context, string) ([]string, error) { return nil, nil }

// tokenStream is one stream, the workspace's default or a service's override
// beside a default that sends to defaultsTo, with its service and forwarder.
type tokenStream struct {
	t        *testing.T
	resource string
	rows     *streamRows
	bao      *bao
	svc      *logstreams.Service
	f        *Forwarder
	ca       testCA
	addrs    map[string]string
}

func newTokenStream(t *testing.T, resource string) *tokenStream {
	t.Helper()
	s := &tokenStream{
		t: t, resource: resource, ca: newTestCert(t), addrs: map[string]string{},
		rows: &streamRows{rows: map[string]store.LogStreamSetting{}}, bao: &bao{entries: map[string]map[string]string{}},
	}
	app := &appv1alpha1.App{ObjectMeta: objectIn("tea-a", "web", map[string]string{core.LabelAppID: webID})}
	s.svc = &logstreams.Service{
		Base: &core.Base{Client: kubeWith(app).(client.Client)}, Store: s.rows, Secret: s.bao,
		Resolve: func(context.Context, string) ([]net.IP, error) { return []net.IP{net.ParseIP("8.8.8.8")}, nil },
	}
	if resource != logstreams.OwnerResource {
		endpoint := defaultsTo
		if _, err := s.svc.PutOwner(t.Context(), "tea-a", logstreams.OwnerInput{Endpoint: &endpoint, Preview: logstreams.SettingSend}); err != nil {
			t.Fatal(err)
		}
	}
	s.restart()
	return s
}

// restart replaces the forwarder with one that has read nothing.
func (s *tokenStream) restart() {
	s.t.Helper()
	dir := Directory{"tea-a": {"app/web": {ID: webID, Slug: "web", Type: "web"}, "app/other": {ID: otherID, Slug: "other", Type: "web"}}}
	src := fakeSource{"tea-a": {appLine(t0, "web", "info", "from web"), appLine(t0.Add(time.Second), "other", "info", "from other")}}
	s.f = newForwarder(s.ca, nil, nil, dir, src, s.addrs, prometheus.NewRegistry())
	s.f.Settings, s.f.Tokens = s.rows, s.bao
	s.t.Cleanup(s.f.Stop)
}

func (s *tokenStream) save(endpoint, token string) error {
	if s.resource == logstreams.OwnerResource {
		_, err := s.svc.PutOwner(s.t.Context(), "tea-a", logstreams.OwnerInput{Endpoint: &endpoint, Token: &token, Preview: logstreams.SettingSend})
		return err
	}
	_, err := s.svc.PutResource(s.t.Context(), s.resource, logstreams.ResourceInput{Setting: logstreams.SettingSend, Endpoint: &endpoint, Token: &token})
	return err
}

func (s *tokenStream) mustSave(endpoint, token string) {
	s.t.Helper()
	if err := s.save(endpoint, token); err != nil {
		s.t.Fatal(err)
	}
}

// sync syncs the forwarder and checks the stream's destination and the token
// it is sent, as "<endpoint> <token>"; "" is a held stream.
func (s *tokenStream) sync(step, want string) {
	s.t.Helper()
	s.f.Sync(s.t.Context())
	var got []string
	for _, sender := range s.f.senders {
		if sender.spec.Endpoint != defaultsTo {
			got = append(got, sender.spec.Endpoint+" "+sender.spec.Token)
		}
	}
	if g := strings.Join(got, ", "); g != want {
		s.t.Errorf("%s: the stream sends to %q, want %q", step, g, want)
	}
}

func TestATokenGoesOnlyToTheEndpointItWasSavedFor(t *testing.T) {
	for name, resource := range map[string]string{"the workspace default": logstreams.OwnerResource, "a service override": webID} {
		t.Run(name, func(t *testing.T) {
			t.Run("a change, then an outage", func(t *testing.T) {
				s := newTokenStream(t, resource)
				s.mustSave(endpointA, "tok-a")
				s.sync("saved", endpointA+" tok-a")
				s.mustSave(endpointB, "tok-b")
				s.bao.down = true
				s.sync("changed, OpenBao down", "")
				s.sync("still down", "")
				s.bao.down = false
				s.sync("back", endpointB+" tok-b")
				s.bao.down = true
				s.sync("down again", endpointB+" tok-b")
			})
			t.Run("a change, then an outage, from an entry that names no endpoint", func(t *testing.T) {
				s := newTokenStream(t, resource)
				s.mustSave(endpointA, "tok-a")
				s.bao.entries[logstreams.SecretPath("tea-a", resource)] = map[string]string{logstreams.SecretKey: "tok-a"}
				s.sync("saved before entries named one", endpointA+" tok-a")
				s.bao.down = true
				s.sync("OpenBao down", endpointA+" tok-a")
				s.bao.down = false
				s.mustSave(endpointB, "tok-b")
				s.bao.down = true
				s.sync("changed, OpenBao down", "")
			})
			t.Run("a read between the save's two writes", func(t *testing.T) {
				s := newTokenStream(t, resource)
				s.mustSave(endpointA, "tok-a")
				s.sync("saved", endpointA+" tok-a")
				s.rows.listed = func() { s.mustSave(endpointB, "tok-b") }
				s.sync("between the writes", endpointA+" tok-a")
				s.sync("after them", endpointB+" tok-b")

				s.restart()
				s.rows.listed = func() { s.mustSave(endpointA, "tok-a") }
				s.sync("between the writes, nothing read before", "")
				s.sync("after them", endpointA+" tok-a")
			})
			t.Run("a save whose row write failed", func(t *testing.T) {
				s := newTokenStream(t, resource)
				s.mustSave(endpointA, "tok-a")
				s.sync("saved", endpointA+" tok-a")
				s.rows.fail = errors.New("the row was not written")
				if err := s.save(endpointB, "tok-b"); err == nil {
					t.Fatal("the save succeeded")
				}
				s.rows.fail = nil
				s.sync("failed", endpointA+" tok-a")
				s.sync("the next sync", endpointA+" tok-a")
				s.restart()
				s.sync("a new forwarder", "")
				s.bao.down = true
				s.sync("then OpenBao down", "")
				s.bao.down = false
				s.mustSave(endpointA, "tok-a2")
				s.sync("saved again", endpointA+" tok-a2")
			})
			t.Run("OpenBao down since the forwarder started", func(t *testing.T) {
				s := newTokenStream(t, resource)
				s.mustSave(endpointA, "tok-a")
				s.bao.down = true
				s.sync("down", endpointA+" ")
				s.bao.down = false
				s.sync("up", endpointA+" tok-a")
			})
			t.Run("removed", func(t *testing.T) {
				s := newTokenStream(t, resource)
				s.mustSave(endpointA, "tok-a")
				s.sync("saved", endpointA+" tok-a")
				delete(s.rows.rows, resource)
				s.sync("removed", "")
				if len(s.f.tokens) != 0 {
					t.Error("the forwarder still holds a removed stream's token")
				}
			})
		})
	}
}

// TestAHeldOverridesLinesDoNotFollowTheDefault: while an override's own token
// cannot be read, its service's lines go nowhere, and another service's still
// reach the workspace default.
func TestAHeldOverridesLinesDoNotFollowTheDefault(t *testing.T) {
	s := newTokenStream(t, webID)
	def, a := newReceiver(t, s.ca, false), newReceiver(t, s.ca, false)
	s.addrs[defaultsTo], s.addrs[endpointA] = def.ln.Addr().String(), a.ln.Addr().String()
	s.mustSave(endpointA, "tok-a")
	s.bao.entries[logstreams.SecretPath("tea-a", webID)]["endpoint"] = endpointB
	s.sync("the entry is for another endpoint", "")
	s.f.tick(t.Context(), "tea-a", s.f.readFrom(t0.Add(-time.Second)))
	// The other service's line is the later one, so web's would be here first.
	if got := def.wait(t, 1); slices.ContainsFunc(got, func(l string) bool { return !strings.HasSuffix(l, "from other") }) {
		t.Errorf("the default received %q, want the other service's line alone", got)
	}
	if got := a.lines(); len(got) != 0 {
		t.Errorf("the held stream's endpoint received %q", got)
	}
}
