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

package apps

import (
	"encoding/json"
	"testing"
)

// A push or check_suite payload's head_commit.message reaches the deploy row
// as its commit_message, a text column Postgres refuses NUL in (SQLSTATE
// 22021). The payload is JSON, so a \u0000 decodes as a NUL rune: the event's
// commit info drops it, as the host commit reads do.
func TestWebhookCommitMessageIsStorable(t *testing.T) {
	const sha = "0123456789abcdef0123456789abcdef01234567"
	var ev pushEvent
	body := `{"after":"` + sha + `","head_commit":{"message":"fix: bad\u0000msg","timestamp":"2026-12-07T09:30:00Z"}}`
	if err := json.Unmarshal([]byte(body), &ev); err != nil {
		t.Fatal(err)
	}
	info := ev.commitInfo()
	if info.Hash != sha || info.Message != "fix: badmsg" || info.AuthorAt == nil {
		t.Fatalf("push commit info = %+v, want the NUL-dropped message %q", info, "fix: badmsg")
	}
	if got := newCommitInfo(sha, "fix: plain message", "").Message; got != "fix: plain message" {
		t.Fatalf("valid message = %q, want it unchanged", got)
	}
}
