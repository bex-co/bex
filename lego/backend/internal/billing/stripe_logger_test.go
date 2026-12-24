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

package billing

import (
	"bytes"
	"context"
	"log"
	"os"
	"strings"
	"testing"
	"time"
)

// captureStripeLogs runs f and returns what it wrote through bex-api's log and
// straight to stderr, where stripe-go's default logger prints.
func captureStripeLogs(t *testing.T, f func()) (logged, stderr string) {
	t.Helper()
	var buf bytes.Buffer
	prevOut, prevFlags := log.Writer(), log.Flags()
	log.SetOutput(&buf)
	log.SetFlags(0)
	file, err := os.CreateTemp(t.TempDir(), "stderr")
	if err != nil {
		t.Fatal(err)
	}
	prevStderr := os.Stderr
	os.Stderr = file
	defer func() {
		os.Stderr = prevStderr
		log.SetOutput(prevOut)
		log.SetFlags(prevFlags)
	}()
	f()
	written, err := os.ReadFile(file.Name())
	if err != nil {
		t.Fatal(err)
	}
	return buf.String(), string(written)
}

// w37/m1145: stripe-go's default logger printed an [ERROR] line for each
// duplicate meter event, which bex accepts (duplicateMeterEvent), 116 of them
// in six hours on production. A duplicate now logs nothing, and a Stripe
// refusal bex does not expect still prints, through bex-api's log.
func TestStripeLogsOnlyTheRefusalsBexDoesNotHandle(t *testing.T) {
	for _, tc := range []struct {
		name, body, want string
		accepted         bool
	}{
		{name: "duplicate meter event", accepted: true,
			body: `{"error":{"type":"invalid_request_error","message":"An event already exists with identifier tx1."}}`},
		{name: "unexpected refusal", want: "billing: stripe-go: Request error from Stripe (status 400)",
			body: `{"error":{"type":"invalid_request_error","message":"No such meter: instance_seconds"}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, _ := newStripeTest(t, func(_ string, path string) (int, string) {
				if strings.Contains(path, "/billing/meter_events") {
					return 400, tc.body
				}
				return 200, `{"id":"cus_1","object":"customer"}`
			})
			c.storeCustomer("tea-a", "cus_1")
			var result IngestResult
			logged, stderr := captureStripeLogs(t, func() {
				result = c.IngestBatch(context.Background(), []Event{
					{TransactionID: "tx1", CustomerID: "tea-a", EventType: "instance_seconds", Timestamp: time.Now(), Properties: map[string]string{"tier": "starter", "resource_kind": "service", "value": "1"}},
				})
			})
			if accepted := len(result.Accepted) == 1; accepted != tc.accepted {
				t.Fatalf("IngestBatch = %+v, want accepted %v", result, tc.accepted)
			}
			if strings.Contains(stderr, "[ERROR]") {
				t.Errorf("stripe-go printed past bex-api's log:\n%s", stderr)
			}
			sdkLines := 0
			for _, line := range strings.Split(logged, "\n") {
				if strings.HasPrefix(line, "billing: stripe-go: ") {
					sdkLines++
				}
			}
			switch {
			case tc.want == "" && sdkLines != 0:
				t.Errorf("a refusal bex accepts logged %d stripe-go line(s):\n%s", sdkLines, logged)
			case tc.want != "" && (sdkLines != 1 || !strings.Contains(logged, tc.want)):
				t.Errorf("an unexpected refusal logged %d stripe-go line(s), want one with %q:\n%s", sdkLines, tc.want, logged)
			}
		})
	}
}
