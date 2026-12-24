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

package github

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"unicode/utf8"
)

// A commit message is written to the deploys.commit_message and
// blueprint_syncs.commit_message text columns, which Postgres refuses to
// hold NUL or invalid UTF-8 (SQLSTATE 22021). The host answers JSON, and a
// NUL in the message survives decoding as a NUL rune, so the reads bound
// the message as stored: a deploy of that commit must not fail its row
// insert on every attempt.
func TestCommitMessagesAreStorable(t *testing.T) {
	bad := "{\"sha\":\"" + testCommitA + "\",\"commit\":{\"message\":\"fix: bad\\u0000msg\\u0000\",\"author\":{\"date\":\"2026-12-07T09:30:00Z\"}}}"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		if strings.Contains(r.URL.Path, "/commits/") {
			_, _ = w.Write([]byte(bad))
			return
		}
		_, _ = w.Write([]byte("[" + bad + "]"))
	}))
	defer srv.Close()
	c := &Client{baseURL: srv.URL, httpClient: srv.Client()}

	one, err := c.GetCommit(context.Background(), "tok", "octo", "app", testCommitA)
	if err != nil {
		t.Fatal(err)
	}
	if one.Message != "fix: badmsg" || !utf8.ValidString(one.Message) {
		t.Errorf("GetCommit message = %q, want the NUL-dropped %q", one.Message, "fix: badmsg")
	}

	list, err := c.ListCommits(context.Background(), "tok", "octo", "app", "main", 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].Message != "fix: badmsg" {
		t.Errorf("ListCommits = %+v, want one commit with message %q", list, "fix: badmsg")
	}

	// The anonymous GitLab/Bitbucket lookup decodes the same way.
	body := "{\"id\":\"" + gitlabCommit + "\",\"message\":\"fix: bad\\u0000msg\",\"authored_date\":\"2019-05-28T13:09:29.000-07:00\"}"
	info, ok := decodePublicHostCommit("gitlab.com", []byte(body), gitlabCommit[:7])
	if !ok {
		t.Fatal("decodePublicHostCommit refused the commit")
	}
	if info.Message != "fix: badmsg" {
		t.Errorf("decodePublicHostCommit message = %q, want %q", info.Message, "fix: badmsg")
	}
}
