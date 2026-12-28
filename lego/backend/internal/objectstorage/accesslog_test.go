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

package objectstorage

import (
	"fmt"
	"testing"
	"time"
)

// TestAnAccessRecordIsTheServersWords: whatever a client puts into the parts of a
// line it chooses, a record that reads one way holds the fields the server wrote.
func TestAnAccessRecordIsTheServersWords(t *testing.T) {
	const at = "27/Dec/2026:10:00:00 +0000"
	when, err := time.Parse(accessLogTime, at)
	if err != nil {
		t.Fatal(err)
	}
	words := []string{
		"", `"`, " ", "\u00a0", `" "`, ` HTTP/1.1`, ` HTTP/1.1"`, `" 200 `, `"GET `, `"GET /x`, `x "GET /x HTTP/1.1`,
		` HTTP/1.1" 200 - 9 9 1 1 "" "`, `x "GET /x HTTP/1.1" 200 - 9 9 1 1 "" "" -`, "\"\u00a0200\u00a0-\u00a09\u00a09\u00a0",
		` HTTP/1.1" - - - 9 - - "" "`, `" - x`,
	}
	statuses := map[string]int64{"206": 206, "-": 0}
	one := 0
	for _, key := range words {
		for _, target := range words {
			for _, referrer := range words {
				for _, agent := range words {
					for status, said := range statuses {
						want := accessRecord{requestID: "id", operation: "REST.GET.OBJECT", at: when, target: "/t" + target, oneStart: true, oneEnd: true, status: said, sent: 5, size: 7}
						line := fmt.Sprintf(`o b [%s] ip r id REST.GET.OBJECT k%s "GET %s HTTP/1.1" %s - 5 7 1 1 "%s" "%s" -`, at, key, want.target, status, referrer, agent)
						got, ok := parseAccessRecord(line, false)
						if !ok {
							t.Fatalf("not read: %s", line)
						}
						if !got.oneStart || !got.oneEnd {
							continue
						}
						one++
						if got != want {
							t.Fatalf("read %+v, want %+v: %s", got, want, line)
						}
					}
				}
			}
		}
	}
	// 9 of the words hold neither a method nor a status after a quote, and 3 more a
	// method, which can start nothing after the request has ended.
	if want := len(statuses) * 9 * 9 * 12 * 12; one != want {
		t.Errorf("%d lines read one way, want %d", one, want)
	}
}
