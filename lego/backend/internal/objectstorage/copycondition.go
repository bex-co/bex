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
	"errors"
	"log"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/aws/retry"
	awshttp "github.com/aws/aws-sdk-go-v2/aws/transport/http"
)

// copyConditionPause is how long a store that refused x-amz-copy-source-if-match is sent
// copies without it before one asks again.
const copyConditionPause = 10 * time.Minute

// copyCondition sends the copies of one S3 call to one store. Each names the source's ETag in
// x-amz-copy-source-if-match, which Wasabi's documentation does not mention, so a store that
// refuses the header itself gets the copy once more without it, and the next ones without it
// from the start: the parts of a multipart copy do not each ask twice. It goes once Wasabi is
// seen to take the header on both calls (ADR112 § Not verified).
type copyCondition struct {
	call string // the S3 call, for the log

	mu          sync.Mutex
	pausedUntil time.Time
}

// send runs copyIf with etag, or with nil where the store refuses the header.
func (c *copyCondition) send(etag *string, copyIf func(ifMatch *string) (CopyResult, error)) (CopyResult, error) {
	var status int
	var code string
	if !c.paused() {
		res, err := copyIf(etag)
		if status, code = refusedCondition(err); status == 0 {
			return res, err
		}
	}
	res, err := copyIf(nil)
	if err != nil {
		return CopyResult{}, err // not for the header, then: the next copy asks again
	}
	if status != 0 {
		c.pause(status, code)
	}
	res.Unconditional = true
	return res, nil
}

func (c *copyCondition) paused() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return time.Now().Before(c.pausedUntil)
}

// pause leaves the header out for a while. The line names no key: a key holds the workspace.
func (c *copyCondition) pause(status int, code string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	if now.Before(c.pausedUntil) {
		return // another copy, in flight at the same time, has said it
	}
	c.pausedUntil = now.Add(copyConditionPause)
	log.Printf("object storage: the store refused x-amz-copy-source-if-match on %s (%d %q) and took the copy without it; it is left out for %s", c.call, status, code, copyConditionPause)
}

// refusedCondition is the status and code of an answer that may refuse the condition header
// itself, or 0: no answer at all, one about the source (404, 409, 412, 416), the credential
// (401, 403) or the store's load (408, 429, 502 to 504, a throttle's code) is not one.
func refusedCondition(err error) (status int, code string) {
	var re *awshttp.ResponseError
	if !errors.As(err, &re) || isNotFound(err) || isNoSuchUpload(err) || isPreconditionFailed(err) {
		return 0, ""
	}
	var apiErr interface{ ErrorCode() string }
	if errors.As(err, &apiErr) {
		code = apiErr.ErrorCode()
	}
	// An error inside a 200 body reads as a 500, so its code has to say what it is.
	if (retry.ThrottleErrorCode{Codes: retry.DefaultThrottleErrorCodes}).IsErrorThrottle(err) == aws.TrueTernary ||
		slices.Contains([]string{"AccessDenied", "ServiceUnavailable", "TemporarilyUnavailable", "RequestRateLimitExceeded", "OperationAborted", "InvalidRange"}, code) {
		return 0, ""
	}
	switch status = re.HTTPStatusCode(); status {
	case http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound, http.StatusRequestTimeout, http.StatusConflict,
		http.StatusPreconditionFailed, http.StatusRequestedRangeNotSatisfiable, http.StatusTooManyRequests,
		http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return 0, ""
	}
	return status, code
}
