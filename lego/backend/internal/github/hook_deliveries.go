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
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

// hook_deliveries.go reads and redelivers the App's own webhook deliveries
// (w37/m1141). "GitHub does not automatically redeliver failed deliveries"
// (docs.github.com/en/webhooks/using-webhooks/handling-failed-webhook-deliveries),
// and a delivery bex answered with a 5xx, or not within GitHub's 10 s, carried
// a push that never deployed. All three calls take the App's JWT.

// HookRedeliveryWindow is how far back GitHub keeps and redelivers deliveries:
// "You can redeliver webhook deliveries from the past 3 days"
// (docs.github.com/en/webhooks/testing-and-troubleshooting-webhooks/redelivering-webhooks).
const HookRedeliveryWindow = 72 * time.Hour

const (
	hookDeliveriesPerPage = 100
	// maxHookDeliveryPages bounds one listing at 50,000 deliveries, well past
	// the three days production's App delivers (about 4,000 a day in December
	// 2026), so only a runaway listing is cut.
	maxHookDeliveryPages      = 500
	maxHookDeliveriesPageSize = 8 << 20
	maxHookPayloadBytes       = 4 << 20
	maxHookAnswerBytes        = 1 << 20
)

var (
	// ErrAppJWTRefused is GitHub refusing the App's JWT (401, or a 403 that is
	// not a rate limit): a wrong App id, key or clock.
	ErrAppJWTRefused = errors.New("github: the App's JWT was refused")
	// ErrHookDeliveryGone is a delivery id GitHub no longer holds (404).
	ErrHookDeliveryGone = errors.New("github: no such webhook delivery")
	// ErrHookDeliveryTooOld is GitHub refusing to redeliver (400 or 422), which
	// it does for a delivery older than HookRedeliveryWindow.
	ErrHookDeliveryTooOld = errors.New("github: the webhook delivery cannot be redelivered")

	errHookDeliveriesBound = errors.New("github: webhook delivery listing exceeded its page bound")
)

// HookDelivery is one attempt GitHub made to deliver an App webhook, in
// GitHub's wire shape; bex never serves it. A redelivery is a new attempt
// with the same GUID (GitHub's X-GitHub-Delivery) and Redelivery set.
type HookDelivery struct {
	ID          int64     `json:"id"`
	GUID        string    `json:"guid"`
	DeliveredAt time.Time `json:"delivered_at"`
	Redelivery  bool      `json:"redelivery"`
	// StatusCode is the answer's code, 0 when none came (a timeout).
	StatusCode int    `json:"status_code"`
	Event      string `json:"event"`
}

// ServerFailed reports whether the attempt got no answer or a server error:
// the failures a redelivery can fix. A 4xx is bex refusing the delivery itself.
func (d HookDelivery) ServerFailed() bool {
	return d.StatusCode == 0 || d.StatusCode >= http.StatusInternalServerError
}

// ListHookDeliveries returns the App's delivery attempts made at or after
// since, newest first, following GitHub's cursor pages until one reaches back
// past since. Not pagedGet: that walk has no early stop, one header for every
// page (a JWT lasts 9 minutes) and the 30 s, 100-page inventory bounds.
func (c *Client) ListHookDeliveries(ctx context.Context, since time.Time) ([]HookDelivery, error) {
	url := fmt.Sprintf("%s/app/hook/deliveries?per_page=%d", c.baseURL, hookDeliveriesPerPage)
	seen := map[string]struct{}{url: {}}
	var out []HookDelivery
	for page := 0; ; page++ {
		if page == maxHookDeliveryPages {
			return nil, errHookDeliveriesBound
		}
		resp, body, err := c.appCall(ctx, http.MethodGet, url, maxHookDeliveriesPageSize)
		if err != nil {
			return nil, fmt.Errorf("github: list webhook deliveries: %w", err)
		}
		if resp.StatusCode != http.StatusOK {
			return nil, hookError(resp, body)
		}
		var batch []HookDelivery
		if err := json.Unmarshal(body, &batch); err != nil {
			return nil, fmt.Errorf("github: decode webhook deliveries: %w", err)
		}
		for _, d := range batch {
			if !d.DeliveredAt.Before(since) {
				out = append(out, d)
			}
		}
		next := nextLink(resp.Header.Get("Link"))
		if len(batch) == 0 || batch[len(batch)-1].DeliveredAt.Before(since) || next == "" {
			return out, nil
		}
		if _, again := seen[next]; again || !sameOrigin(c.baseURL, next) {
			return nil, errHookDeliveriesBound
		}
		seen[next] = struct{}{}
		url = next
	}
}

// HookDeliveryPayload returns the body GitHub sent in one delivery attempt.
func (c *Client) HookDeliveryPayload(ctx context.Context, deliveryID int64) ([]byte, error) {
	resp, body, err := c.appCall(ctx, http.MethodGet, fmt.Sprintf("%s/app/hook/deliveries/%d", c.baseURL, deliveryID), maxHookPayloadBytes)
	if err != nil {
		return nil, fmt.Errorf("github: get webhook delivery: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, hookError(resp, body)
	}
	var out struct {
		Request struct {
			Payload json.RawMessage `json:"payload"`
		} `json:"request"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, fmt.Errorf("github: decode webhook delivery: %w", err)
	}
	return out.Request.Payload, nil
}

// RedeliverHookDelivery asks GitHub to send a delivery attempt again. GitHub
// answers 202 and makes the attempt on its own time.
func (c *Client) RedeliverHookDelivery(ctx context.Context, deliveryID int64) error {
	resp, body, err := c.appCall(ctx, http.MethodPost, fmt.Sprintf("%s/app/hook/deliveries/%d/attempts", c.baseURL, deliveryID), maxHookAnswerBytes)
	if err != nil {
		return fmt.Errorf("github: redeliver webhook delivery: %w", err)
	}
	if resp.StatusCode != http.StatusAccepted {
		return hookError(resp, body)
	}
	return nil
}

// appCall makes one bodiless request authenticated as the App and reads at
// most limit bytes of its answer.
func (c *Client) appCall(ctx context.Context, method, url string, limit int64) (*http.Response, []byte, error) {
	appTok, err := c.appJWT()
	if err != nil {
		return nil, nil, err
	}
	req, err := http.NewRequestWithContext(ctx, method, url, nil)
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("Authorization", "Bearer "+appTok)
	req.Header.Set("Accept", acceptHeader)
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, nil, err
	}
	if int64(len(body)) > limit {
		return nil, nil, fmt.Errorf("answer over %d bytes", limit)
	}
	return resp, body, nil
}

// hookError names GitHub's refusal, keeping the *APIError beneath it.
func hookError(resp *http.Response, body []byte) error {
	apiErr := newAPIError(resp, body)
	switch {
	case apiErr.RateLimited:
		return apiErr
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return fmt.Errorf("%w: %w", ErrAppJWTRefused, apiErr)
	case resp.StatusCode == http.StatusNotFound:
		return fmt.Errorf("%w: %w", ErrHookDeliveryGone, apiErr)
	case resp.StatusCode == http.StatusBadRequest || resp.StatusCode == http.StatusUnprocessableEntity:
		return fmt.Errorf("%w: %w", ErrHookDeliveryTooOld, apiErr)
	}
	return apiErr
}
