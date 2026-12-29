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

package objectstorage_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/objectstorage"
	"github.com/bex-co/bex/lego/backend/internal/objectstorage/fakes3"
)

const copySource = "tea-x/obk-y/a"

// copyEnv is a store that holds copySource and an open upload, and its two copies.
type copyEnv struct {
	objectstorage.Store
	fake  *fakes3.Server
	calls map[string]func() (objectstorage.CopyResult, error)
}

// captureLog collects the process log's lines until the test ends.
func captureLog(t *testing.T) (lines func() []string) {
	t.Helper()
	var buf bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&buf) // the logger serializes its writes
	t.Cleanup(func() { log.SetOutput(prev) })
	return func() []string {
		return strings.FieldsFunc(buf.String(), func(r rune) bool { return r == '\n' })
	}
}

func newCopyEnv(t *testing.T) *copyEnv {
	t.Helper()
	store, fake := newTestStore(t)
	fake.Put(testBucket, copySource, []byte("12345"))
	src, err := store.Head(context.Background(), copySource)
	if err != nil {
		t.Fatal(err)
	}
	upload, err := store.CreateMultipart(context.Background(), "tea-x/obk-y/parts", objectstorage.ObjectHeaders{})
	if err != nil {
		t.Fatal(err)
	}
	return &copyEnv{Store: store, fake: fake, calls: copies(store, src, upload)}
}

// sent is how many copies reached the store with the condition and without it.
func (e *copyEnv) sent() (with, without int) {
	for _, r := range e.fake.Requests() {
		switch {
		case r.Header.Get("X-Amz-Copy-Source") == "":
		case r.Header.Get("X-Amz-Copy-Source-If-Match") != "":
			with++
		default:
			without++
		}
	}
	return with, without
}

func (e *copyEnv) wantSent(t *testing.T, when string, with, without int) {
	t.Helper()
	if a, b := e.sent(); a != with || b != without {
		t.Errorf("%s: %d copies were sent with the condition and %d without, want %d and %d", when, a, b, with, without)
	}
}

func TestAStoreThatRefusesTheCopyConditionStillCopies(t *testing.T) {
	for _, refusal := range []fakes3.Refusal{
		{Status: 501, Code: "NotImplemented"}, {Status: 400, Code: "InvalidArgument"}, {Status: 400, Code: "InvalidRequest"},
		{Status: 400, Code: "BadRequest"}, {Status: 405, Code: "MethodNotAllowed"}, {Status: 500, Code: "InternalError"},
		{Status: 200, Code: "NotImplemented"}, {Status: 200, Code: "InvalidArgument"},
	} {
		for _, call := range []string{"Copy", "UploadPartCopy"} {
			t.Run(fmt.Sprintf("%s %d %s", call, refusal.Status, refusal.Code), func(t *testing.T) {
				e := newCopyEnv(t)
				logged := captureLog(t)
				e.fake.RefuseCopyCondition(&refusal)
				// The first copy asks and is made again without the condition; the next do not ask.
				for i := range 5 {
					if res, err := e.calls[call](); err != nil || !res.Unconditional || res.ETag == "" {
						t.Fatalf("copy %d = %+v, %v, want one made without the condition", i+1, res, err)
					}
				}
				e.wantSent(t, "five copies", 1, 5)
				lines := logged()
				if len(lines) != 1 || !strings.Contains(lines[0], fmt.Sprintf("%d %q", statusRead(refusal), refusal.Code)) {
					t.Errorf("five copies logged %q, want one line with the store's answer", lines)
				}
				for _, line := range lines {
					if strings.Contains(line, "tea-") || strings.Contains(line, "obk-") {
						t.Errorf("the log line names whose object it was: %q", line)
					}
				}
				// After the pause one asks again, and a store that takes the header now is held to it.
				objectstorage.EndCopyConditionPause(e.Store)
				e.fake.RefuseCopyCondition(nil)
				if res, err := e.calls[call](); err != nil || res.Unconditional {
					t.Errorf("a copy once the store takes the condition = %+v, %v, want one made with it", res, err)
				}
				e.wantSent(t, "one copy more", 2, 5)
			})
		}
	}
}

// statusRead is the status the SDK reports: 500 for an error inside a 200.
func statusRead(r fakes3.Refusal) int {
	if r.Status == 200 {
		return 500
	}
	return r.Status
}

func TestAnAnswerAboutSomethingElseIsNotARefusalOfTheCopyCondition(t *testing.T) {
	for _, answer := range []fakes3.Refusal{
		{Status: 412, Code: "PreconditionFailed"}, {Status: 200, Code: "PreconditionFailed"},
		{Status: 403, Code: "AccessDenied"}, {Status: 403, Code: "SignatureDoesNotMatch"}, {Status: 200, Code: "AccessDenied"},
		{Status: 404, Code: "NoSuchKey"}, {Status: 404, Code: "NoSuchUpload"}, {Status: 200, Code: "NoSuchKey"},
		{Status: 429, Code: "TooManyRequests"}, {Status: 503, Code: "SlowDown"}, {Status: 200, Code: "SlowDown"},
		{Status: 503, Code: "TemporarilyUnavailable"}, {Status: 200, Code: "ServiceUnavailable"}, {Status: 502, Code: "BadGateway"},
		{Status: 409, Code: "OperationAborted"}, {Status: 416, Code: "InvalidRange"}, {Status: 400, Code: "InvalidRange"},
	} {
		for _, call := range []string{"Copy", "UploadPartCopy"} {
			t.Run(fmt.Sprintf("%s %d %s", call, answer.Status, answer.Code), func(t *testing.T) {
				e := newCopyEnv(t)
				e.fake.RefuseCopyCondition(&answer)
				for range 2 {
					_, err := e.calls[call]()
					if err == nil {
						t.Fatal("the copy was made without the condition")
					}
					if changed := errors.Is(err, objectstorage.ErrCopySourceChanged); changed != (answer.Code == "PreconditionFailed") {
						t.Errorf("the copy = %v", err)
					}
				}
				e.wantSent(t, "two copies", 2, 0)
			})
		}
	}
}

func TestACopyThatFailsWithoutTheConditionTooLeavesItOn(t *testing.T) {
	for _, call := range []string{"Copy", "UploadPartCopy"} {
		t.Run(call, func(t *testing.T) {
			e := newCopyEnv(t)
			logged := captureLog(t)
			e.fake.RefuseCopyCondition(&fakes3.Refusal{Status: 400, Code: "InvalidRequest"})
			e.fake.Delete(testBucket, copySource)
			if _, err := e.calls[call](); !errors.Is(err, objectstorage.ErrObjectNotFound) {
				t.Errorf("the copy = %v, want what the store says without the condition, ErrObjectNotFound", err)
			}
			e.wantSent(t, "a copy that cannot be made", 1, 1)
			e.fake.RefuseCopyCondition(nil)
			e.fake.Put(testBucket, copySource, []byte("12345"))
			if res, err := e.calls[call](); err != nil || res.Unconditional {
				t.Errorf("the next copy = %+v, %v, want one made with the condition", res, err)
			}
			if lines := logged(); len(lines) != 0 {
				t.Errorf("logged %q, want nothing", lines)
			}
		})
	}
}

func TestARefusalOnOneCopyCallLeavesTheOtherConditional(t *testing.T) {
	for refused, other := range map[string]string{"Copy": "UploadPartCopy", "UploadPartCopy": "Copy"} {
		e := newCopyEnv(t)
		e.fake.RefuseCopyCondition(&fakes3.Refusal{Status: 501, Code: "NotImplemented"})
		if _, err := e.calls[refused](); err != nil {
			t.Fatal(err)
		}
		e.fake.RefuseCopyCondition(nil)
		if res, err := e.calls[other](); err != nil || res.Unconditional {
			t.Errorf("%s after a refusal on %s = %+v, %v, want one made with the condition", other, refused, res, err)
		}
		if res, err := e.calls[refused](); err != nil || !res.Unconditional {
			t.Errorf("%s inside its pause = %+v, %v, want one made without the condition", refused, res, err)
		}
	}
}

func TestCopiesInFlightTogetherLogOneRefusal(t *testing.T) {
	e := newCopyEnv(t)
	logged := captureLog(t)
	e.fake.RefuseCopyCondition(&fakes3.Refusal{Status: 501, Code: "NotImplemented"})
	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() {
			if _, err := e.calls["UploadPartCopy"](); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if with, without := e.sent(); without != 10 || with < 1 || with > 10 {
		t.Errorf("%d copies were sent with the condition and %d without, want 1 to 10 and 10", with, without)
	}
	if lines := logged(); len(lines) != 1 {
		t.Errorf("logged %q, want one line", lines)
	}
}
