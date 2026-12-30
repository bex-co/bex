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
	"context"
	"fmt"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

// TestPGDeployWindowBatches reads the windows of a service's 330 deploys batch
// by batch (w3-routine/345). Every deploy open at some moment of the window is
// read once and no other, and after each batch the deploys still to come finished
// before reached, or were created after it when the read goes forward. Some
// deploys took hours while others came and went, 120 finished at one moment, and
// two are open.
func TestPGDeployWindowBatches(t *testing.T) {
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	if err := Migrate(uri); err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	pool, err := NewControlPlanePool(ctx, uri, 2)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	s := NewPGStore(pool)
	stamp := time.Now().Format("150405.000000")
	tenant, err := s.CreateTenant(ctx, "windows-"+stamp, PlanPro)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM tenants WHERE id = $1`, tenant.ID) })
	service := func(name string) string {
		app, err := s.CreateApp(ctx, App{TenantID: tenant.ID, Name: name, Image: "nginx:1", Branch: "main", Port: 80, Replicas: 1, Tier: "starter"})
		if err != nil {
			t.Fatal(err)
		}
		// The deploy its creation opened is not one of the test's.
		if _, err := pool.Exec(ctx, `DELETE FROM deploys WHERE app_id = $1`, app.ID); err != nil {
			t.Fatal(err)
		}
		return app.ID
	}
	from := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	at := func(minutes int) time.Time { return from.Add(time.Duration(minutes) * time.Minute) }

	type span struct {
		id                string
		created, finished time.Time
	}
	var spans []span
	app, other := service("windows"), service("windows-other")
	for i := range 330 {
		d := span{fmt.Sprintf("dep-windows-%s-%03d", stamp, i), at(10 * i), at(10*i + 3)}
		status := "live"
		switch {
		case i == 40 || i == 200:
			d.finished = at(10*i + 1200)
		case i >= 210:
			d.finished = at(3400) // a hundred and more canceled at once
			status = "canceled"
		}
		spans = append(spans, d)
		for _, row := range []struct{ app, id string }{{app, d.id}, {other, d.id + "-other"}} {
			if _, err := pool.Exec(ctx, `INSERT INTO deploys (id, app_id, trigger, image, generation, status, created_at, finished_at)
				VALUES ($1, $2, 'manual', 'nginx:1', $3, $4, $5, $6)`, row.id, row.app, i/2+1, status, d.created, d.finished); err != nil {
				t.Fatal(err)
			}
		}
	}
	for i, open := range []string{"status) VALUES ($1, $2, 'manual', $3, 'update_in_progress'", "status, overlap_pending) VALUES ($1, $2, 'manual', $3, 'queued', true"} {
		d := span{id: fmt.Sprintf("dep-windows-%s-open%d", stamp, i), created: at(3000 + i)}
		spans = append(spans, d)
		if _, err := pool.Exec(ctx, `INSERT INTO deploys (id, app_id, trigger, created_at, `+open+`)`, d.id, app, d.created); err != nil {
			t.Fatal(err)
		}
	}

	for _, w := range []DeployWindow{
		{},
		{Since: at(0), End: at(4000)},
		{Since: at(405), End: at(2205)},
		{Since: at(1500), End: at(1501)},
		{End: at(1000)},
		{Since: at(3400)},
		{Since: at(-100), End: at(-50)},
	} {
		for _, w.Forward = range []bool{false, true} {
			name := fmt.Sprintf("%s to %s, forward %v", w.Since.Format(time.DateTime), w.End.Format(time.DateTime), w.Forward)
			var want []string
			for _, d := range spans {
				if (w.End.IsZero() || !d.created.After(w.End)) && (d.finished.IsZero() || !d.finished.Before(w.Since)) {
					want = append(want, d.id)
				}
			}
			seen := map[string]bool{}
			for batch := 1; ; batch++ {
				if batch > 10 {
					t.Fatalf("%s: the batches do not end", name)
				}
				deploys, reached, err := s.DeploysInWindow(ctx, app, w)
				if err != nil {
					t.Fatalf("%s: %v", name, err)
				}
				if len(deploys) > core.MaxPageLimit+120 {
					t.Errorf("%s: a batch of %d deploys", name, len(deploys))
				}
				for _, d := range deploys {
					if !slices.Contains(want, d.ID) || seen[d.ID] {
						t.Errorf("%s: %s is not open in it, or is read twice", name, d.ID)
					}
					seen[d.ID] = true
				}
				if reached.IsZero() {
					break
				}
				for _, d := range spans {
					late := d.finished.IsZero() || !d.finished.Before(reached)
					if w.Forward {
						late = !d.created.After(reached)
					}
					if late && !seen[d.id] && slices.Contains(want, d.id) {
						t.Errorf("%s: batch %d reached %s without %s", name, batch, reached.Format(time.DateTime), d.id)
					}
				}
				w.After = reached
			}
			if len(seen) != len(want) {
				t.Errorf("%s: %d deploys, want %d", name, len(seen), len(want))
			}
			w.After = time.Time{}
		}
	}

	// Two deploys ran each release.
	named, err := s.DeploysOfReleases(ctx, app, []string{spans[0].id, spans[9].id + "-other"}, 5)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, d := range named {
		got = append(got, d.ID)
	}
	if want := []string{spans[9].id, spans[8].id, spans[1].id, spans[0].id}; !slices.Equal(got, want) {
		t.Errorf("the deploys of the first release and the fifth are %v, want %v", got, want)
	}
}
