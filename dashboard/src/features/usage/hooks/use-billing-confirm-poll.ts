// Copyright 2026 Tian Pan
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

import { useCallback, useEffect, useState } from "react";
import { RESOURCE_POLL_INTERVAL_MS } from "@/common/lib/polling";

/** Billing readiness cadence while a card binding is pending. */
export const BILLING_CONFIRM_POLL_MS = 2_000;

/** How long a binding stays pending after Checkout opens or returns. */
export const BILLING_CONFIRM_WINDOW_MS = 10 * 60_000;

/**
 * The billing readiness cadence for a surface waiting on a card: the payment
 * wall (`/setup/payment`) and the payment-required dialog.
 *
 * Each readiness read waits on Stripe (about 0.19 s in bex-api), and a 2 s
 * poll on a wall left open before Checkout made readiness bex-api's busiest
 * GraphQL operation (w22/101). So both read at the resource baseline, and
 * every 2 s only for `BILLING_CONFIRM_WINDOW_MS` after a binding starts: when
 * Checkout returns to the wall with `?billing=success` (`pendingOnMount`), or
 * each time the dialog opens Checkout in a new tab (`startConfirming`, which
 * restarts the window). Stripe sends its `checkout.session.completed` webhook
 * as it redirects, so the marker normally lands within seconds. The bound
 * stops a tab left open on a refused card or a late webhook from reading
 * Stripe every 2 s for good; the baseline still shows the card within 25 s.
 */
export function useBillingConfirmPoll(pendingOnMount = false): {
  pollInterval: number;
  startConfirming: () => void;
} {
  // Each start bumps `started`; its window closes when its own timer copies
  // that count into `ended`, so a start inside an open window extends it.
  const [started, setStarted] = useState(pendingOnMount ? 1 : 0);
  const [ended, setEnded] = useState(0);
  useEffect(() => {
    if (started === ended) return;
    const timer = setTimeout(
      () => setEnded(started),
      BILLING_CONFIRM_WINDOW_MS,
    );
    return () => clearTimeout(timer);
  }, [started, ended]);
  const startConfirming = useCallback(() => setStarted((n) => n + 1), []);
  return {
    pollInterval:
      started === ended ? RESOURCE_POLL_INTERVAL_MS : BILLING_CONFIRM_POLL_MS,
    startConfirming,
  };
}
