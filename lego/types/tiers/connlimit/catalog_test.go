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

package connlimit_test

import (
	"slices"
	"testing"

	"github.com/bex-co/bex/lego/types/tiers"
	"github.com/bex-co/bex/lego/types/tiers/connlimit"
)

// TestConnectionLimitsAreTheCatalogs keeps connlimit, which the SNI proxies
// size their routes from, in step with the catalog the operator sizes servers
// from (w6/154): each ladder names exactly the catalog's plans, and every plan
// id, an empty one and an unknown one resolve to the same limit on both sides.
// Parse already refuses a tier without a limit and a default connlimit does not
// share; this catches a limit left behind for a plan the catalog dropped.
func TestConnectionLimitsAreTheCatalogs(t *testing.T) {
	if got, want := connlimit.Postgres.Plans(), slices.Sorted(slices.Values(tiers.Postgres.IDs())); !slices.Equal(got, want) {
		t.Errorf("connlimit.Postgres names %v, the catalog %v", got, want)
	}
	if got, want := connlimit.Valkey.Plans(), slices.Sorted(slices.Values(tiers.Valkey.IDs())); !slices.Equal(got, want) {
		t.Errorf("connlimit.Valkey names %v, the catalog %v", got, want)
	}
	for _, plan := range append(tiers.Postgres.IDs(), "", "gold") {
		if got, want := connlimit.Postgres.Resolve(plan), tiers.Postgres.Resolve(plan).MaxConnections; got != want {
			t.Errorf("Postgres plan %q: the proxies size %d, the operator %d", plan, got, want)
		}
	}
	for _, plan := range append(tiers.Valkey.IDs(), "", "gold") {
		if got, want := connlimit.Valkey.Resolve(plan), tiers.Valkey.Resolve(plan).ConnectionLimit; got != want {
			t.Errorf("Key Value plan %q: the proxies size %d, the operator %d", plan, got, want)
		}
	}
}
