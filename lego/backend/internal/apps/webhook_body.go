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
	"bytes"
	"errors"
	"io"

	"golang.org/x/sync/semaphore"
)

// webhook_body.go reads a git delivery's body whole (w2/m1207). GitHub sends
// payloads of up to 25 MB and delivers nothing larger
// (docs.github.com/en/webhooks/webhook-events-and-payloads), and the body is
// read before its signature can be checked, so an unauthenticated caller can
// send one too. The bytes of large bodies therefore come out of one budget
// per bex-api, shared with the inbox worker's claimed bodies: a body that
// finds no room is answered 503, which GitHub records as a failure the
// redelivery pass sends again (webhook_redelivery.go).

const (
	// MaxWebhookBody is the git webhook's body cap: GitHub's 25 MB, read as
	// MiB, so every payload GitHub sends fits. A longer body is answered 413.
	MaxWebhookBody = 25 << 20
	// smallWebhookBody is the body read without the budget, so an ordinary
	// push never waits for room.
	smallWebhookBody = 1 << 20
	// webhookBodyBudget is how many bytes of large bodies one bex-api holds at
	// once: two of GitHub's largest payloads. It counts the body's buffer;
	// decoding the body and the store's copies of it come on top, which is why
	// it is two. One 25 MB body read into two growing buffers added 75 to 103
	// MiB of heap against bex-api's 512 MiB limit and 215 MiB daily peak
	// (2026-12-25); a body is now read into one.
	webhookBodyBudget = 64 << 20
)

var (
	errWebhookBodyTooLarge = errors.New("webhook body over the cap")
	errWebhookBodyNoRoom   = errors.New("no room in the webhook body budget")
)

// readWebhookBody reads a body of at most MaxWebhookBody bytes, whose sender
// declared it (-1: unknown). A buffer past smallWebhookBody takes its bytes
// from budget before it is allocated: a declared length's all at once, and an
// undeclared body that outgrows smallWebhookBody the cap's, so no large buffer
// is copied uncounted. release gives them back, whatever the outcome; the
// server's read deadline bounds how long a slow sender holds them.
func readWebhookBody(r io.Reader, declared int64, budget *semaphore.Weighted) (body []byte, release func(), err error) {
	b := &budgetedBody{budget: budget}
	if declared > MaxWebhookBody {
		return nil, b.release, errWebhookBodyTooLarge
	}
	size := int64(bytes.MinRead)
	if declared >= 0 {
		size = declared + 1 // the byte past the body reads its end
	}
	if err := b.grow(size); err != nil {
		return nil, b.release, err
	}
	for {
		n, err := r.Read(b.buf[len(b.buf):cap(b.buf)])
		b.buf = b.buf[:len(b.buf)+n]
		switch {
		case len(b.buf) > MaxWebhookBody:
			return nil, b.release, errWebhookBodyTooLarge
		case err == io.EOF:
			return b.buf, b.release, nil
		case err != nil:
			return nil, b.release, err
		}
		if len(b.buf) == cap(b.buf) {
			next := int64(MaxWebhookBody + 1)
			if cap(b.buf) <= smallWebhookBody {
				next = min(2*int64(cap(b.buf)), smallWebhookBody+1)
			}
			if err := b.grow(next); err != nil {
				return nil, b.release, err
			}
		}
	}
}

// budgetedBody is a body being read and the budget bytes its buffer holds.
type budgetedBody struct {
	budget *semaphore.Weighted
	buf    []byte
	held   int64
}

// grow moves the body into a buffer of n bytes. One of a small body and the
// byte that reads its end is free; a larger one holds all n bytes.
func (b *budgetedBody) grow(n int64) error {
	if n > smallWebhookBody+1 {
		if !b.budget.TryAcquire(n - b.held) {
			return errWebhookBodyNoRoom
		}
		b.held = n
	}
	b.buf = append(make([]byte, 0, n), b.buf...)
	return nil
}

func (b *budgetedBody) release() {
	b.buf = nil
	if b.held > 0 {
		b.budget.Release(b.held)
		b.held = 0
	}
}
