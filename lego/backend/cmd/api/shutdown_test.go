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
	"os"
	"regexp"
	"strconv"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/serve"
)

// TestTheStreamDrainFitsInsideThePodsGracePeriod (w8-routine/446): the drain
// window, the hour a command stream is held after the listener closes and the
// grace it gets to say why it ends must fit in the grace period the manifest
// sets, or the kubelet's SIGKILL cuts the streams the drain waits for.
func TestTheStreamDrainFitsInsideThePodsGracePeriod(t *testing.T) {
	raw, err := os.ReadFile("../../../operator/config/api/deployment.yaml")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?m)^\s*terminationGracePeriodSeconds:\s*(\d+)\s*$`).FindSubmatch(raw)
	if m == nil {
		t.Fatal("config/api/deployment.yaml sets no terminationGracePeriodSeconds")
	}
	seconds, _ := strconv.Atoi(string(m[1]))
	grace := time.Duration(seconds) * time.Second
	if total := drainWindow + streamDrainBound + serve.StreamGrace; total > grace {
		t.Errorf("drain window %v + stream bound %v + stream grace %v = %v, more than the grace period %v", drainWindow, streamDrainBound, serve.StreamGrace, total, grace)
	}
}
