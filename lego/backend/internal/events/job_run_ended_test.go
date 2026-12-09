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

package events

import (
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/store"
)

// A job_run_ended feed event names the finished job: the feed stores the
// jobs service's fact (source key JobRunEndedKey) with a "fact:" prefix, and
// the projection must read the id back through that prefix. REST and MCP
// share toRenderEvent, so this pins both surfaces' jobId.
func TestJobRunEndedCarriesTheFinishedJob(t *testing.T) {
	// Built by the real writer, not a hand-written string: the projection
	// must agree with the verb that recorded the fact.
	feedKey := "fact:" + store.JobRunEndedKey("job-1")
	for _, tc := range []struct {
		name string
		key  string
		want string
	}{
		{"recorded fact", feedKey, "job-1"},
		{"empty id manufactures nothing", "fact:job::run_ended", ""},
		{"another fact shape manufactures nothing", "fact:cron:srv-1:nightly-1:ended", ""},
		{"unprefixed source key still reads", "job:job-2:run_ended", "job-2"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			row := store.ServiceEventRow{
				Key: tc.key, At: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC),
				Source: store.EventSourceFact, FactType: TypeJobRunEnded,
				FactStatus: store.EventStatusSucceeded,
			}
			ev := view(row, "srv-1")
			if ev.Type != TypeJobRunEnded {
				t.Fatalf("type = %q, want %q", ev.Type, TypeJobRunEnded)
			}
			if ev.Details.JobID != tc.want {
				t.Errorf("Details.JobID = %q, want %q", ev.Details.JobID, tc.want)
			}
			if got := toRenderEvent(ev).Details.JobID; got != tc.want {
				t.Errorf("render jobId = %q, want %q", got, tc.want)
			}
		})
	}
}
