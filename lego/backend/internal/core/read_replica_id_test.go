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

package core

import "testing"

// SplitReadReplicaID inverts ReadReplicaID for a Postgres's dpg- id, and
// names nothing else a replica (w6/m871).
func TestSplitReadReplicaID(t *testing.T) {
	const primary = "dpg-d0000000000000000871"
	for _, name := range []string{"east", "a", "my-ro-replica"} {
		gotPrimary, gotName, ok := SplitReadReplicaID(ReadReplicaID(primary, name))
		if !ok || gotPrimary != primary || gotName != name {
			t.Errorf("split(%q) = %q, %q, %v", ReadReplicaID(primary, name), gotPrimary, gotName, ok)
		}
	}
	for _, id := range []string{
		primary,                              // the Postgres itself
		primary + "-ro-",                     // no name
		"red-d0000000000000000871-ro-east",   // a Key Value
		"srv-d0000000000000000871-ro-east",   // a service
		"pg-ro-east",                         // not a dpg- id
		"dpg-d000000000000000087-ro-east",    // a short xid
		"dpg-d0000000000000000871-rp-east",   // a replica's pooler label
		"dpg-d0000000000000000871x-ro-east",  // a longer xid
		"web-ro-dpg-d0000000000000000871-ro", // a service name
	} {
		if p, n, ok := SplitReadReplicaID(id); ok {
			t.Errorf("split(%q) = %q, %q, true; want no replica", id, p, n)
		}
	}
}
