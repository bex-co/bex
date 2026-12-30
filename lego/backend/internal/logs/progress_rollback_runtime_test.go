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

package logs

import (
	"slices"
	"strings"
	"testing"
	"time"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func TestProgressLinesRollbackRuntimeNarration(t *testing.T) {
	base := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	pc := progressContext{serviceType: appv1alpha1.TypeWebService}

	t.Run("native rollback on updated base narrates runtime base without leaking internal registry", func(t *testing.T) {
		d := DeployProgress{
			ID:                  "dep-rb-1",
			Generation:          3,
			Status:              "live",
			PlatformImage:       true,
			CreatedAt:           base,
			StartedAt:           base.Add(time.Second),
			RolloutStartedAt:    base.Add(2 * time.Second),
			FinishedAt:          base.Add(10 * time.Second),
			RollbackRuntimeNote: "Using current Node 24.22.3 runtime base for rollback",
		}
		entries := progressLines(d, pc)
		var msgs []string
		for _, e := range entries {
			msgs = append(msgs, e.Message)
			if strings.Contains(e.Message, "zot") || strings.Contains(e.Message, "tea-") || strings.Contains(e.Message, "Building from") {
				t.Fatalf("rollback log leaked internal path or claimed a build: %q", e.Message)
			}
		}
		wantNote := "==> Using current Node 24.22.3 runtime base for rollback"
		if !slices.Contains(msgs, "==> Deploy queued") || !slices.Contains(msgs, wantNote) {
			t.Fatalf("missing expected rollback log lines in %q", msgs)
		}
		noteIdx := slices.Index(msgs, wantNote)
		queuedIdx := slices.Index(msgs, "==> Deploy queued")
		if noteIdx <= queuedIdx {
			t.Fatalf("runtime note must follow Deploy queued: %q", msgs)
		}
	})

	t.Run("fallback rollback explains why target image was kept", func(t *testing.T) {
		d := DeployProgress{
			ID:                  "dep-rb-2",
			Generation:          4,
			Status:              "live",
			PlatformImage:       true,
			CreatedAt:           base,
			StartedAt:           base.Add(time.Second),
			FinishedAt:          base.Add(8 * time.Second),
			RollbackRuntimeNote: "Keeping target deploy's original image for rollback: no current runtime base for Node 12.22.12",
		}
		entries := progressLines(d, pc)
		found := false
		for _, e := range entries {
			if e.Message == "==> Keeping target deploy's original image for rollback: no current runtime base for Node 12.22.12" {
				found = true
			}
		}
		if !found {
			t.Fatalf("expected fallback runtime explanation in %+v", entries)
		}
	})

	t.Run("docker and external image rollbacks stay unchanged with no runtime note", func(t *testing.T) {
		dockerRB := DeployProgress{
			ID:            "dep-rb-docker",
			Generation:    5,
			Status:        "live",
			PlatformImage: true,
			CreatedAt:     base,
			StartedAt:     base.Add(time.Second),
			FinishedAt:    base.Add(8 * time.Second),
		}
		for _, e := range progressLines(dockerRB, pc) {
			if strings.Contains(e.Message, "runtime base") || strings.Contains(e.Message, "Keeping target deploy") {
				t.Fatalf("docker rollback emitted unexpected native runtime line: %q", e.Message)
			}
		}
		imgRB := DeployProgress{
			ID:         "dep-rb-img",
			Generation: 6,
			Status:     "live",
			Rollback:   true,
			Image:      "docker.io/library/nginx:1.27",
			CreatedAt:  base,
			StartedAt:  base.Add(time.Second),
			FinishedAt: base.Add(8 * time.Second),
		}
		var imgMsgs []string
		for _, e := range progressLines(imgRB, pc) {
			imgMsgs = append(imgMsgs, e.Message)
		}
		if !slices.Contains(imgMsgs, "==> Deploying image docker.io/library/nginx:1.27") {
			t.Fatalf("external image rollback lost Deploying image line: %q", imgMsgs)
		}
	})
}
