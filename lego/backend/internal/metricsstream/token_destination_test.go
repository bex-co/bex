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

package metricsstream

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// token_destination_test.go: a stream's token goes only to the provider and
// URL it was saved for (ADR129 D4, D10), with the real Service and Exporter.

const urlA, urlB = "https://a.example.com", "https://b.example.com"

// likeBao answers an absent path as the OpenBao store does, with an empty map.
// written runs after each Put.
type likeBao struct {
	*memKV
	down    bool
	written func()
}

func (k *likeBao) Get(_ context.Context, p string) (map[string]string, error) {
	if k.down {
		return nil, errors.New("openbao is down")
	}
	return maps.Clone(k.m[p]), nil
}

func (k *likeBao) Put(ctx context.Context, p string, d map[string]string) error {
	if err := k.memKV.Put(ctx, p, d); err != nil {
		return err
	}
	if k.written != nil {
		k.written()
	}
	return nil
}

// streamRows is the settings table, for the service and the exporter. A write
// on an ended context fails, as Postgres's does, or with fail.
type streamRows struct {
	*memStore
	fakeSettings
	fail    error
	bounded bool
	// listed runs once, after the exporter's next read of the rows.
	listed func()
}

func (s *streamRows) PutMetricsStreamSetting(ctx context.Context, in store.MetricsStreamSetting) (store.MetricsStreamSetting, error) {
	if err := errors.Join(ctx.Err(), s.fail); err != nil {
		return store.MetricsStreamSetting{}, err
	}
	_, s.bounded = ctx.Deadline()
	return s.memStore.PutMetricsStreamSetting(ctx, in)
}

func (s *streamRows) ListAllMetricsStreamSettings(context.Context) ([]store.MetricsStreamSetting, error) {
	out := slices.Collect(maps.Values(s.memStore.rows))
	if listed := s.listed; listed != nil {
		s.listed = nil
		listed()
	}
	return out, nil
}

// toServer sends every request to srv, keeping the host it was for.
type toServer struct{ srv *httptest.Server }

func (r toServer) RoundTrip(req *http.Request) (*http.Response, error) {
	req = req.Clone(req.Context())
	req.Host, req.URL.Scheme, req.URL.Host = req.URL.Host, "http", r.srv.Listener.Addr().String()
	return http.DefaultTransport.RoundTrip(req)
}

type tokenStream struct {
	t    *testing.T
	svc  *Service
	rows *streamRows
	bao  *likeBao
	e    *Exporter
	sent []string
}

func newTokenStream(t *testing.T) *tokenStream {
	t.Helper()
	svc, st, kv := newTest("pro")
	s := &tokenStream{t: t, svc: svc, rows: &streamRows{memStore: st}, bao: &likeBao{memKV: kv}}
	svc.Store, svc.Secret = s.rows, s.bao
	s.restart()
	return s
}

// restart replaces the exporter with one that has read nothing.
func (s *tokenStream) restart() {
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		s.sent = append(s.sent, r.Host+" "+r.Header.Get("Authorization")+r.Header.Get("Api-Key"))
	}))
	s.t.Cleanup(srv.Close)
	e, unused := newExporter(&recorder{}, ProviderCustom, webWorkload(false))
	unused.Close()
	e.Settings, e.Tokens, e.HTTP = s.rows, s.bao, &http.Client{Transport: toServer{srv}}
	s.e = e
}

func (s *tokenStream) save(provider, url, token string) error {
	_, err := s.svc.Put(as("admin"), testWS, Input{Provider: &provider, URL: &url, Token: &token})
	return err
}

func (s *tokenStream) mustSave(provider, url, token string) {
	s.t.Helper()
	if err := s.save(provider, url, token); err != nil {
		s.t.Fatal(err)
	}
}

// tick pushes once and checks what was sent, as "<host> <credential>".
func (s *tokenStream) tick(step string, want ...string) {
	s.t.Helper()
	s.sent = nil
	s.e.Tick(s.t.Context())
	if !slices.Equal(s.sent, want) {
		s.t.Errorf("%s: sent %q, want %q", step, s.sent, want)
	}
}

func TestATokenGoesOnlyToTheDestinationItWasSavedFor(t *testing.T) {
	const toA, toB = "a.example.com Bearer tok-a", "b.example.com Bearer tok-b"
	t.Run("a change, then an outage", func(t *testing.T) {
		s := newTokenStream(t)
		s.mustSave(ProviderCustom, urlA, "tok-a")
		s.tick("saved", toA)
		s.mustSave(ProviderCustom, urlB, "tok-b")
		s.bao.down = true
		s.tick("changed, OpenBao down")
		s.tick("still down")
		s.bao.down = false
		s.tick("back", toB)
		s.bao.down = true
		s.tick("down again", toB)
	})
	t.Run("a change of provider alone, then an outage", func(t *testing.T) {
		s := newTokenStream(t)
		s.mustSave(ProviderCustom, urlA, "tok-a")
		s.tick("saved", toA)
		s.mustSave(ProviderNewRelic, urlA, "tok-n")
		s.bao.down = true
		s.tick("changed, OpenBao down")
		s.bao.down = false
		s.tick("back", "a.example.com tok-n")
	})
	t.Run("a change, then an outage, from an entry that names no destination", func(t *testing.T) {
		s := newTokenStream(t)
		s.mustSave(ProviderCustom, urlA, "tok-a")
		s.bao.m[SecretPath(testWS)] = map[string]string{SecretKey: "tok-a"}
		s.tick("saved before entries named one", toA)
		s.bao.down = true
		s.tick("OpenBao down", toA)
		s.bao.down = false
		s.mustSave(ProviderCustom, urlB, "tok-b")
		s.bao.down = true
		s.tick("changed, OpenBao down")
	})
	t.Run("a read between the save's two writes", func(t *testing.T) {
		s := newTokenStream(t)
		s.mustSave(ProviderCustom, urlA, "tok-a")
		s.tick("saved", toA)
		s.rows.listed = func() { s.mustSave(ProviderCustom, urlB, "tok-b") }
		s.tick("between the writes", toA)
		s.tick("after them", toB)

		s.restart()
		s.rows.listed = func() { s.mustSave(ProviderCustom, urlA, "tok-a") }
		s.tick("between the writes, nothing read before")
		s.tick("after them", toA)
	})
	t.Run("a save whose row write failed", func(t *testing.T) {
		s := newTokenStream(t)
		s.mustSave(ProviderCustom, urlA, "tok-a")
		s.tick("saved", toA)
		s.failSave(ProviderCustom, urlB, "tok-b")
		s.tick("failed", toA)
		s.tick("the next push", toA)
		s.restart()
		s.tick("a new exporter")
		s.mustSave(ProviderCustom, urlA, "tok-a")
		s.tick("saved again", toA)
	})
	t.Run("removed", func(t *testing.T) {
		s := newTokenStream(t)
		s.mustSave(ProviderCustom, urlA, "tok-a")
		s.tick("saved", toA)
		if err := s.svc.Delete(as("admin"), testWS); err != nil {
			t.Fatal(err)
		}
		s.tick("removed")
		if len(s.e.tokens) != 0 {
			t.Error("the exporter still holds a removed stream's token")
		}
	})
}

func TestASaveStoresTheTokenWithItsDestination(t *testing.T) {
	s := newTokenStream(t)
	s.mustSave(ProviderCustom, " "+urlA+" ", "tok-a")
	// An exporter from before entries named a destination reads "token" alone.
	if got, want := s.bao.m[SecretPath(testWS)], (map[string]string{"token": "tok-a", "provider": ProviderCustom, "url": urlA}); !maps.Equal(got, want) {
		t.Errorf("the entry = %v, want %v", got, want)
	}
}

// TestASaveOutlivesItsRequest: a caller who leaves once the token is written
// still gets the row and the audit row that go with it.
func TestASaveOutlivesItsRequest(t *testing.T) {
	s := newTokenStream(t)
	var audited []string
	s.svc.Audit = auditFunc(func(ctx context.Context, ev core.AuditEvent) error {
		if ctx.Err() == nil {
			audited = append(audited, ev.Verb)
		}
		return ctx.Err()
	})
	ctx, leave := context.WithCancel(as("admin"))
	s.bao.written = leave
	if _, err := s.svc.Put(ctx, testWS, Input{Provider: str(ProviderCustom), URL: str(urlA), Token: str("tok-a")}); err != nil {
		t.Errorf("the save = %v", err)
	}
	if row := s.rows.memStore.rows[testWS]; row.URL != urlA || !row.HasToken {
		t.Errorf("the row = %+v, want the saved URL and its token", row)
	}
	if !s.rows.bounded {
		t.Error("the row write has no time limit")
	}
	if !slices.Equal(audited, []string{core.AuditVerbCreateMetricsStream}) {
		t.Errorf("audited %q, want the create", audited)
	}
}

type auditFunc func(context.Context, core.AuditEvent) error

func (f auditFunc) Record(ctx context.Context, ev core.AuditEvent) error { return f(ctx, ev) }

// failSave is a save whose token is written and whose row is not.
func (s *tokenStream) failSave(provider, url, token string) {
	s.t.Helper()
	s.rows.fail = errors.New("the row was not written")
	if err := s.save(provider, url, token); err == nil {
		s.t.Error("the save succeeded")
	}
	s.rows.fail = nil
}

// TestASaveKeepsOnlyItsOwnDestinationsToken: a save that sends no token and
// changes no destination keeps the stored one, unless what is stored is for
// another destination; then the stream has none, and says so.
func TestASaveKeepsOnlyItsOwnDestinationsToken(t *testing.T) {
	for _, tc := range []struct {
		name string
		// after runs between the first save and the one that keeps.
		after func(s *tokenStream)
		want  bool
	}{
		{"nothing changed", func(*tokenStream) {}, true},
		{"an entry that names no destination", func(s *tokenStream) { s.bao.m[SecretPath(testWS)] = map[string]string{SecretKey: "tok-a"} }, true},
		{"OpenBao down", func(s *tokenStream) { s.bao.down = true }, true},
		{"a save of another URL whose row write failed", func(s *tokenStream) { s.failSave(ProviderCustom, urlB, "tok-b") }, false},
	} {
		s := newTokenStream(t)
		s.mustSave(ProviderCustom, urlA, "tok-a")
		tc.after(s)
		got, err := s.svc.Put(as("admin"), testWS, Input{URL: str(urlA)})
		if err != nil || got.HasToken != tc.want {
			t.Errorf("%s: the save says a token is stored: %v, %v; want %v", tc.name, got.HasToken, err, tc.want)
		}
		if _, stored := s.bao.m[SecretPath(testWS)]; stored != tc.want {
			t.Errorf("%s: a token is stored: %v, want %v", tc.name, stored, tc.want)
		}
	}
}

// TestDatadogNeedsATokenOfItsOwn: another destination's token does not stand
// in for the one a Datadog stream must have.
func TestDatadogNeedsATokenOfItsOwn(t *testing.T) {
	s := newTokenStream(t)
	s.mustSave(ProviderDatadog, urlA, "tok-a")
	if _, err := s.svc.Put(as("admin"), testWS, Input{URL: str(urlA)}); err != nil {
		t.Errorf("a save that keeps its own token = %v", err)
	}
	s.failSave(ProviderCustom, urlB, "tok-b")
	if _, err := s.svc.Put(as("admin"), testWS, Input{URL: str(urlA)}); !errors.Is(err, core.ErrBadRequest) {
		t.Errorf("a save with no token of its own = %v, want a bad request", err)
	}
}
