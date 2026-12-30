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

package main

import (
	"testing"
	"time"
)

func TestParseFlagsDefaultsAreTheProductCaps(t *testing.T) {
	o, err := parseFlags(nil)
	if err != nil {
		t.Fatal(err)
	}
	want := options{
		root: "/srv/sfs/data", listen: ":8080", metricsListen: ":9100", quota: "xfs",
		filesystemLimit: 100 << 30, workspaceLimit: 200 << 30, workspaceFileLimit: 26_214_400,
		rebalanceInterval: 15 * time.Second,
	}
	if o != want {
		t.Fatalf("defaults = %+v, want %+v", o, want)
	}
}

func TestParseFlagsReadsQuantities(t *testing.T) {
	o, err := parseFlags([]string{
		"--filesystem-limit=8Mi", "--workspace-limit=12M", "--quota=none", "--rebalance-interval=1s",
	})
	if err != nil {
		t.Fatal(err)
	}
	if o.filesystemLimit != 8<<20 || o.workspaceLimit != 12_000_000 || o.quota != "none" ||
		o.rebalanceInterval != time.Second {
		t.Fatalf("parsed %+v", o)
	}
}

func TestParseFlagsRefusesBadValues(t *testing.T) {
	for _, args := range [][]string{
		{"--quota=ext4"},
		{"--filesystem-limit=lots"},
		{"--filesystem-limit=0"},
		{"--workspace-limit=-1Gi"},
		{"--workspace-limit=1.5"},
		{"--workspace-file-limit=0"},
		{"--workspace-file-limit=1Mi"},
		{"--rebalance-interval=0s"},
		{"stray"},
	} {
		if _, err := parseFlags(args); err == nil {
			t.Errorf("parseFlags(%q) succeeded", args)
		}
	}
}
