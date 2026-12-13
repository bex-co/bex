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

package webhooks

import (
	"errors"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

func TestListDeliveriesFilteredRefusesAnInvertedWindow(t *testing.T) {
	s, _ := newTestService()
	created, err := s.Create(t.Context(), CreateRequest{Name: "window", URL: "https://example.com/hook", EventTypes: []string{}, Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	early := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)
	_, err = s.ListDeliveriesFiltered(t.Context(), "", created.ID, DeliveryFilter{SentBefore: early, SentAfter: early.Add(time.Hour)})
	if !errors.Is(err, core.ErrBadRequest) || err.Error() != "bad request: sentAfter must be before or equal to sentBefore" {
		t.Fatalf("inverted = %v", err)
	}
	if _, err := s.ListDeliveriesFiltered(t.Context(), "", created.ID, DeliveryFilter{SentBefore: early, SentAfter: early}); err != nil {
		t.Fatalf("equal pair = %v, want valid", err)
	}
}
