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

package store

import (
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestPushTokenDigestIsStableAndDomainSeparated(t *testing.T) {
	a := pushTokenDigest("expo", "secret")
	if len(a) != 64 || a != pushTokenDigest("expo", "secret") {
		t.Fatalf("digest = %q", a)
	}
	if a == pushTokenDigest("other", "secret") || a == pushTokenDigest("expo", "other") {
		t.Fatal("push token digest is not provider/token domain-separated")
	}
}

func TestPushSubscriptionDatabaseErrorsNeverLeakFailingToken(t *testing.T) {
	secret := "ExponentPushToken[do-not-log-me]"
	err := classifyPushSubscriptionError("device push subscription", &pgconn.PgError{
		Code: "23514", ConstraintName: "device_push_subscriptions_token_check",
		Detail: "Failing row contains (tea-a, alice, phone, expo, ios, " + secret + ")",
	})
	if !errors.Is(err, ErrInvalid) {
		t.Fatalf("classified error = %v", err)
	}
	if strings.Contains(err.Error(), secret) || strings.Contains(err.Error(), "Failing row") {
		t.Fatalf("classified error leaked database detail: %v", err)
	}
}

// Both push-subscription stores share one error taxonomy with classify: a
// value Postgres text refuses (22021) is the caller's ErrInvalid, never the
// generic store failure, and no branch leaks the failing row.
func TestPushSubscriptionClassifiersShareTheTaxonomy(t *testing.T) {
	secret := "ExponentPushToken[do-not-log-me]"
	classifiers := map[string]func(error) error{
		"device":  func(err error) error { return classifyPushSubscriptionError("device push subscription", err) },
		"webpush": func(err error) error { return classifyPushSubscriptionError("webpush subscription", err) },
	}
	cases := []struct {
		name string
		in   error
		want error // nil: generic failure, no taxonomy wrap
	}{
		{"invalid text", &pgconn.PgError{Code: "22021", Detail: secret}, ErrInvalid},
		{"unique violation", &pgconn.PgError{Code: "23505", Detail: secret}, ErrConflict},
		{"missing reference", &pgconn.PgError{Code: "23503", Detail: secret}, ErrNotFound},
		{"check violation", &pgconn.PgError{Code: "23514", Detail: secret}, ErrInvalid},
		{"other pg error", &pgconn.PgError{Code: "XX000", Detail: secret}, nil},
		{"plain error", errors.New(secret), nil},
	}
	for name, classifyErr := range classifiers {
		for _, tc := range cases {
			err := classifyErr(tc.in)
			if tc.want == nil {
				if errors.Is(err, ErrInvalid) || errors.Is(err, ErrConflict) || errors.Is(err, ErrNotFound) {
					t.Errorf("%s/%s = %v, want generic failure", name, tc.name, err)
				}
			} else if !errors.Is(err, tc.want) {
				t.Errorf("%s/%s = %v, want errors.Is %v", name, tc.name, err, tc.want)
			}
			if strings.Contains(err.Error(), secret) || strings.Contains(err.Error(), "Failing row") {
				t.Errorf("%s/%s leaked database detail: %v", name, tc.name, err)
			}
		}
	}
}
