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

package main

import (
	"context"
	"log"

	"github.com/bex-co/bex/lego/backend/internal/billing"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// startupPass declares work bex-api does once after each start, unlike a
// worker, which runs until bex-api stops. It is permanent or one-time.
type startupPass struct {
	// permanent says what keeps making the work a permanent pass does.
	permanent string
	// deletedBy is the open board item (wN/mN or wN/NNN) that deletes a
	// one-time pass, and doneWhen the check that shows nothing is left for it.
	// scripts/pm-board-validate.py refuses an item that is closed or missing.
	deletedBy, doneWhen string
}

// startupPasses is every pass startPass may start, by name.
var startupPasses = map[string]startupPass{
	"billing trust backfill": {permanent: "a paid invoice whose invoice.paid webhook never arrived is counted at the next start"},
	"placement repair":       {permanent: "a Postgres or Key Value joins an environment in two writes, so a bex-api that stops between them leaves it in a project with no environment"},
}

// startPass runs the named entry of startupPasses in the background, so
// startup never waits on it. A failure is logged and retried on the next
// start, which makes every pass idempotent.
func startPass(ctx context.Context, name string, run func(context.Context) error) {
	go func() {
		if err := run(ctx); err != nil {
			log.Printf("bex-api: %s failed (retrying next start): %v", name, err)
		}
	}()
}

// backfillBillingTrust counts the paid invoices the invoice.paid webhook never
// recorded (billing.Trust.Backfill), on one replica at a time.
func backfillBillingTrust(ctx context.Context, st *store.PGStore, stripeClient *billing.StripeClient, trust *billing.Trust) error {
	_, err := st.RunExclusive(ctx, "billing:trust-backfill", func(ctx context.Context) error {
		const limit = 500
		mappings, err := st.ListBillingProviderMappings(ctx, stripeClient.ExpectedLivemode(), limit)
		if err != nil {
			return err
		}
		if len(mappings) == limit {
			log.Printf("bex-api: billing trust backfill reads only the first %d billing mappings", limit)
		}
		counted, err := trust.Backfill(ctx, mappings, stripeClient)
		log.Printf("bex-api: billing trust backfill: counted %d paid invoices across %d workspaces", counted, len(mappings))
		return err
	})
	return err
}
