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

package github

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func hookTestClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	keyPEM, key := testKeyPEM(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tok, err := jwt.Parse(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "), func(*jwt.Token) (any, error) { return &key.PublicKey, nil })
		if err != nil || !tok.Valid {
			t.Errorf("%s %s without the App's JWT: %v", r.Method, r.URL, err)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if iss, _ := tok.Claims.GetIssuer(); iss != "7" {
			t.Errorf("JWT issuer = %q, want the App id", iss)
		}
		handler(w, r)
	}))
	t.Cleanup(srv.Close)
	c, err := NewClient(Config{AppID: "7", PrivateKey: keyPEM, Slug: "bex"})
	if err != nil {
		t.Fatal(err)
	}
	c.baseURL = srv.URL
	c.httpClient.Transport = retryTransport{base: http.DefaultTransport, wait: func(int) time.Duration { return 0 }}
	return c
}

// The listing reads GitHub's cursor pages newest first and stops on the
// first page that reaches back past since, keeping only what is not older.
func TestListHookDeliveriesPagesBackToTheCutoff(t *testing.T) {
	since := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	var pages atomic.Int32
	var base string
	c := hookTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/app/hook/deliveries" || r.URL.Query().Get("per_page") != "100" {
			t.Errorf("listing request %s", r.URL)
		}
		pages.Add(1)
		switch r.URL.Query().Get("cursor") {
		case "":
			w.Header().Set("Link", fmt.Sprintf(`<%s/app/hook/deliveries?per_page=100&cursor=v1_2>; rel="next"`, base))
			fmt.Fprint(w, `[
				{"id": 30, "guid": "g-ok", "delivered_at": "2026-12-23T10:20:00Z", "redelivery": true, "status": "OK", "status_code": 202, "event": "push"},
				{"id": 29, "guid": "g-503", "delivered_at": "2026-12-23T10:10:00Z", "redelivery": false, "status": "Invalid HTTP Response: 503", "status_code": 503, "event": "push"}]`)
		case "v1_2":
			w.Header().Set("Link", fmt.Sprintf(`<%s/app/hook/deliveries?per_page=100&cursor=v1_3>; rel="next"`, base))
			fmt.Fprint(w, `[
				{"id": 28, "guid": "g-timeout", "delivered_at": "2026-12-23T10:05:00Z", "redelivery": false, "status": "timed out", "status_code": 0, "event": "check_suite", "action": "completed"},
				{"id": 27, "guid": "g-old", "delivered_at": "2026-12-23T09:59:59Z", "redelivery": false, "status": "Invalid HTTP Response: 503", "status_code": 503, "event": "push"}]`)
		default:
			t.Errorf("read past the cutoff: %s", r.URL)
			fmt.Fprint(w, `[]`)
		}
	})
	base = c.baseURL

	got, err := c.ListHookDeliveries(context.Background(), since)
	if err != nil {
		t.Fatal(err)
	}
	if pages.Load() != 2 {
		t.Fatalf("pages read = %d, want 2", pages.Load())
	}
	if len(got) != 3 || got[0].GUID != "g-ok" || got[1].GUID != "g-503" || got[2].GUID != "g-timeout" {
		t.Fatalf("listed %+v, want g-ok, g-503, g-timeout", got)
	}
	if !got[0].Redelivery || got[0].ServerFailed() {
		t.Errorf("g-ok = %+v, want a redelivery that was answered", got[0])
	}
	if got[1].StatusCode != 503 || !got[1].ServerFailed() || got[1].Redelivery {
		t.Errorf("g-503 = %+v, want an original attempt that failed 503", got[1])
	}
	if got[2].StatusCode != 0 || !got[2].ServerFailed() || got[2].Event != "check_suite" {
		t.Errorf("g-timeout = %+v, want a check_suite attempt with no answer", got[2])
	}
	if want := time.Date(2026, 12, 23, 10, 10, 0, 0, time.UTC); !got[1].DeliveredAt.Equal(want) {
		t.Errorf("delivered_at = %s, want %s", got[1].DeliveredAt, want)
	}
}

// A 4xx bex answered is its own refusal, never a failure to redeliver.
func TestHookDeliveryServerFailed(t *testing.T) {
	for code, want := range map[int]bool{0: true, 200: false, 202: false, 400: false, 401: false, 404: false, 500: true, 502: true, 503: true} {
		if got := (HookDelivery{StatusCode: code}).ServerFailed(); got != want {
			t.Errorf("ServerFailed(%d) = %v, want %v", code, got, want)
		}
	}
}

// A next link that leaves GitHub, or one already read, is not followed.
func TestListHookDeliveriesRefusesALoopingOrForeignCursor(t *testing.T) {
	for name, link := range map[string]string{
		"looping": "%s/app/hook/deliveries?per_page=100",
		"foreign": "https://evil.example/app/hook/deliveries?cursor=x",
	} {
		t.Run(name, func(t *testing.T) {
			var base string
			c := hookTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				if strings.Contains(link, "%s") {
					w.Header().Set("Link", fmt.Sprintf(`<`+link+`>; rel="next"`, base))
				} else {
					w.Header().Set("Link", `<`+link+`>; rel="next"`)
				}
				fmt.Fprint(w, `[{"id": 1, "guid": "g", "delivered_at": "2026-12-23T10:00:00Z", "status_code": 202}]`)
			})
			base = c.baseURL
			if _, err := c.ListHookDeliveries(context.Background(), time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)); !errors.Is(err, errHookDeliveriesBound) {
				t.Fatalf("err = %v, want the page bound", err)
			}
		})
	}
}

func TestHookDeliveryPushReadsThePushFromThePayload(t *testing.T) {
	c := hookTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/app/hook/deliveries/29" {
			t.Errorf("payload request %s %s", r.Method, r.URL)
		}
		fmt.Fprint(w, `{"id": 29, "guid": "g-503", "request": {"headers": {"X-GitHub-Event": "push", "X": [1, {"ref": "no"}]},
			"payload": {"ref": "refs/heads/main", "before": null, "after": "abc", "commits": [{"id": "1", "added": ["a"]}],
			"installation": {"id": 77, "node_id": "x"}, "repository": {"id": 5, "name": "app", "owner": {"login": "acme", "id": 9}}}},
			"response": {"payload": "{\"ref\": \"wrong\"}"}}`)
	})
	got, err := c.HookDeliveryPush(context.Background(), 29)
	if err != nil {
		t.Fatal(err)
	}
	if want := (HookPush{Ref: "refs/heads/main", After: "abc", InstallationID: 77, Owner: "acme", Repo: "app"}); got != want {
		t.Fatalf("push = %+v, want %+v", got, want)
	}
}

// w2/m1207: a payload of GitHub's 25 MB is read as a small one is, without
// holding the answer, and a payload that is not a push reads as no push.
func TestHookDeliveryPushReadsALargePayload(t *testing.T) {
	commit := []byte(`{"id":"0123456789012345678901234567890123456789","message":"a commit","added":["src/a.go","src/b.go"]},`)
	for name, size := range map[string]int{"5 MiB": 5 << 20, "25 MB": 25_000_000} {
		t.Run(name, func(t *testing.T) {
			c := hookTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				fmt.Fprint(w, `{"id":29,"request":{"payload":{"ref":"refs/heads/main","commits":[`)
				for sent := 0; sent < size; sent += len(commit) {
					_, _ = w.Write(commit)
				}
				fmt.Fprint(w, `{}],"after":"def","installation":{"id":7},"repository":{"name":"big","owner":{"login":"acme"}}}}}`)
			})
			got, err := c.HookDeliveryPush(context.Background(), 29)
			if err != nil {
				t.Fatal(err)
			}
			if want := (HookPush{Ref: "refs/heads/main", After: "def", InstallationID: 7, Owner: "acme", Repo: "big"}); got != want {
				t.Fatalf("push = %+v, want %+v", got, want)
			}
		})
	}

	// Once ref, after, installation and repository are read, the rest of the
	// answer is never read: here it is cut short, and the push still reads.
	c := hookTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"id":29,"request":{"payload":{"after":"def","repository":{"name":"big","owner":{"login":"acme"}},"installation":{"id":7},"ref":"refs/heads/main","commits":[{"id":`)
	})
	if got, err := c.HookDeliveryPush(context.Background(), 29); err != nil || got.Ref != "refs/heads/main" || got.InstallationID != 7 {
		t.Fatalf("answer cut after the push's fields => %+v, %v; want the push", got, err)
	}

	c = hookTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"id":29,"request":{"payload":null}}`)
	})
	if got, err := c.HookDeliveryPush(context.Background(), 29); err != nil || got != (HookPush{}) {
		t.Fatalf("null payload => %+v, %v; want no push", got, err)
	}
}

// An answer cut short or past the bound is an error, never a push read from
// part of it; GitHub's refusals keep their meaning.
func TestHookDeliveryPushRefusesWhatItCannotRead(t *testing.T) {
	for name, answer := range map[string]string{
		"cut":         `{"id":29,"request":{"payload":{"ref":"refs/heads/main","commits":[{"id":`,
		"not json":    `<html>`,
		"not objects": `{"request":{"payload":"ref=x"}}`,
	} {
		c := hookTestClient(t, func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, answer) })
		if got, err := c.HookDeliveryPush(context.Background(), 29); err == nil {
			t.Errorf("%s answer => %+v, want an error", name, got)
		}
	}
	c := hookTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		fmt.Fprint(w, `{"message":"Not Found"}`)
	})
	if _, err := c.HookDeliveryPush(context.Background(), 29); !errors.Is(err, ErrHookDeliveryGone) {
		t.Fatalf("404 => %v, want ErrHookDeliveryGone", err)
	}
}

// The redelivery posts to the attempt's /attempts with the App's JWT and
// takes GitHub's 202 as done.
func TestRedeliverHookDeliveryPostsAnAttempt(t *testing.T) {
	var posted atomic.Int32
	c := hookTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/app/hook/deliveries/29/attempts" {
			t.Errorf("redelivery request %s %s", r.Method, r.URL)
		}
		posted.Add(1)
		w.WriteHeader(http.StatusAccepted)
		fmt.Fprint(w, `{}`)
	})
	if err := c.RedeliverHookDelivery(context.Background(), 29); err != nil {
		t.Fatal(err)
	}
	if posted.Load() != 1 {
		t.Fatalf("posts = %d, want 1", posted.Load())
	}
}

// GitHub's refusals come back as distinct errors, each still an *APIError,
// and a 5xx on the POST is not retried (a redelivery is not idempotent).
func TestHookDeliveryRefusalsAreDistinct(t *testing.T) {
	cases := []struct {
		status  int
		headers map[string]string
		want    error
	}{
		{http.StatusUnauthorized, nil, ErrAppJWTRefused},
		{http.StatusForbidden, nil, ErrAppJWTRefused},
		{http.StatusNotFound, nil, ErrHookDeliveryGone},
		{http.StatusUnprocessableEntity, nil, ErrHookDeliveryTooOld},
		{http.StatusBadRequest, nil, ErrHookDeliveryTooOld},
	}
	for _, tc := range cases {
		t.Run(http.StatusText(tc.status), func(t *testing.T) {
			c := hookTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tc.status)
				fmt.Fprint(w, `{"message": "no"}`)
			})
			err := c.RedeliverHookDelivery(context.Background(), 29)
			var apiErr *APIError
			if !errors.Is(err, tc.want) || !errors.As(err, &apiErr) || apiErr.Status != tc.status {
				t.Fatalf("err = %v, want %v over a %d", err, tc.want, tc.status)
			}
			for _, other := range []error{ErrAppJWTRefused, ErrHookDeliveryGone, ErrHookDeliveryTooOld} {
				if other != tc.want && errors.Is(err, other) {
					t.Fatalf("err = %v also reads as %v", err, other)
				}
			}
		})
	}
	t.Run("rate limited", func(t *testing.T) {
		c := hookTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("X-Ratelimit-Remaining", "0")
			w.WriteHeader(http.StatusForbidden)
		})
		err := c.RedeliverHookDelivery(context.Background(), 29)
		var apiErr *APIError
		if errors.Is(err, ErrAppJWTRefused) || !errors.As(err, &apiErr) || !apiErr.RateLimited {
			t.Fatalf("err = %v, want a rate limit, not a refused JWT", err)
		}
	})
	t.Run("server error", func(t *testing.T) {
		var posts atomic.Int32
		c := hookTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
			posts.Add(1)
			w.WriteHeader(http.StatusBadGateway)
		})
		err := c.RedeliverHookDelivery(context.Background(), 29)
		var apiErr *APIError
		if !errors.As(err, &apiErr) || apiErr.Status != http.StatusBadGateway || posts.Load() != 1 {
			t.Fatalf("err = %v after %d posts, want one 502", err, posts.Load())
		}
	})
	t.Run("listing refused", func(t *testing.T) {
		c := hookTestClient(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusUnauthorized) })
		if _, err := c.ListHookDeliveries(context.Background(), time.Now().Add(-time.Hour)); !errors.Is(err, ErrAppJWTRefused) {
			t.Fatalf("err = %v, want a refused JWT", err)
		}
	})
}
