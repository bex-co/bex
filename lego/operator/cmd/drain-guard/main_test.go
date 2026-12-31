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
	"flag"
	"os"
	"strings"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	"k8s.io/apimachinery/pkg/labels"
	"sigs.k8s.io/yaml"

	"github.com/bex-co/bex/lego/operator/internal/drainguard"
)

// Production's Deployment turns the sandbox pool's hold on; without it a roll
// ends every running sandbox at once.
func TestProductionHoldsTheSandboxPool(t *testing.T) {
	raw, err := os.ReadFile("../../config/drain-guard/deployment.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var dep appsv1.Deployment
	if err := yaml.Unmarshal(raw, &dep); err != nil {
		t.Fatal(err)
	}
	container := dep.Spec.Template.Spec.Containers[0]
	for _, e := range container.Env {
		t.Setenv(e.Name, e.Value)
	}
	var o options
	if err := sandboxFlags(flag.NewFlagSet("drain-guard", flag.ContinueOnError), &o); err != nil {
		t.Fatal(err)
	}
	for _, arg := range container.Args {
		if value, ok := strings.CutPrefix(arg, "--machine-selector="); ok {
			o.selector = value
		}
	}
	// A pool in both would be steered as a serving pool, which closes the old
	// node before another takes its sandboxes.
	for selector, want := range map[string]bool{o.sandboxSelector: true, o.selector: false} {
		sel, err := labels.Parse(selector)
		if err != nil || sel.Empty() {
			t.Fatalf("selector %q: %v", selector, err)
		}
		if got := sel.Matches(labels.Set{"nodepool": "bex-sandbox"}); got != want {
			t.Errorf("%q matches the sandbox pool: %v, want %v", selector, got, want)
		}
	}
	if o.sandboxMaxHold <= drainguard.DefaultMaxHold {
		t.Errorf("the sandbox pool is held for %v at most, want hours: a turn may run for 4", o.sandboxMaxHold)
	}
}

func TestSandboxFlagsRefuseABoundThatIsNotADuration(t *testing.T) {
	t.Setenv("BEX_DRAIN_GUARD_SANDBOX_MAX_HOLD", "6 hours")
	if err := sandboxFlags(flag.NewFlagSet("drain-guard", flag.ContinueOnError), &options{}); err == nil {
		t.Fatal("a bound that does not parse was accepted")
	}
	t.Setenv("BEX_DRAIN_GUARD_SANDBOX_MAX_HOLD", "8h")
	var o options
	err := sandboxFlags(flag.NewFlagSet("drain-guard", flag.ContinueOnError), &o)
	if err != nil || o.sandboxMaxHold != 8*time.Hour {
		t.Fatalf("bound = %v (%v), want 8h", o.sandboxMaxHold, err)
	}
}
