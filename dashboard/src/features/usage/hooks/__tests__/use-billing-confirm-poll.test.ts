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

import { act, renderHook } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { RESOURCE_POLL_INTERVAL_MS } from "@/common/lib/polling";
import {
  BILLING_CONFIRM_POLL_MS,
  BILLING_CONFIRM_WINDOW_MS,
  useBillingConfirmPoll,
} from "../use-billing-confirm-poll";

beforeEach(() => {
  vi.useFakeTimers();
});

afterEach(() => {
  vi.useRealTimers();
});

// w22/101: each billing readiness read waits on Stripe, so a surface waiting
// on a card reads it every 2 s only while a binding is pending.
describe("useBillingConfirmPoll", () => {
  it("reads at the 25 s baseline while nothing is pending", () => {
    const { result } = renderHook(() => useBillingConfirmPoll());
    expect(result.current.pollInterval).toBe(RESOURCE_POLL_INTERVAL_MS);
    act(() => vi.advanceTimersByTime(BILLING_CONFIRM_WINDOW_MS * 2));
    expect(result.current.pollInterval).toBe(RESOURCE_POLL_INTERVAL_MS);
  });

  it("reads every 2 s from a Checkout return until the window closes", () => {
    const { result } = renderHook(() => useBillingConfirmPoll(true));
    expect(result.current.pollInterval).toBe(BILLING_CONFIRM_POLL_MS);
    act(() => vi.advanceTimersByTime(BILLING_CONFIRM_WINDOW_MS - 1));
    expect(result.current.pollInterval).toBe(BILLING_CONFIRM_POLL_MS);
    act(() => vi.advanceTimersByTime(1));
    expect(result.current.pollInterval).toBe(RESOURCE_POLL_INTERVAL_MS);
  });

  it("starts the window when Checkout opens, and a second open restarts it", () => {
    const { result } = renderHook(() => useBillingConfirmPoll());
    act(() => result.current.startConfirming());
    expect(result.current.pollInterval).toBe(BILLING_CONFIRM_POLL_MS);

    act(() => vi.advanceTimersByTime(BILLING_CONFIRM_WINDOW_MS - 60_000));
    act(() => result.current.startConfirming());
    // The first open's window would have closed here; the second's has not.
    act(() => vi.advanceTimersByTime(60_000));
    expect(result.current.pollInterval).toBe(BILLING_CONFIRM_POLL_MS);

    act(() => vi.advanceTimersByTime(BILLING_CONFIRM_WINDOW_MS - 60_000));
    expect(result.current.pollInterval).toBe(RESOURCE_POLL_INTERVAL_MS);

    // And a later open starts a fresh one.
    act(() => result.current.startConfirming());
    expect(result.current.pollInterval).toBe(BILLING_CONFIRM_POLL_MS);
  });
});
