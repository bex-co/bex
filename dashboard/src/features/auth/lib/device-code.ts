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

import { useIsHydrated } from "@/common/hooks/use-is-hydrated";
import type { DeviceView } from "@/common/server-fn/hydra-device";

const KEY = "bex.auth.device-code";

/** The device page's address for one code. */
export function devicePath({ userCode, challenge }: DeviceView): string {
  return `/auth/device?user_code=${encodeURIComponent(userCode)}&device_challenge=${encodeURIComponent(challenge)}`;
}

/**
 * The code of the device login this tab is going through. The device page
 * leaves it for the consent page to show beside the account, because Hydra
 * masks it in the consent request. For display only: nothing is granted by it.
 */
export function stashDeviceCode(code: string): void {
  try {
    sessionStorage.setItem(KEY, code);
  } catch {
    // Without storage the consent page asks without the code.
  }
}

function stashedDeviceCode(): string | null {
  try {
    return sessionStorage.getItem(KEY);
  } catch {
    return null;
  }
}

/** That code: null when the tab holds none, undefined until the page's script
 * runs, since only the tab knows it. */
export function useDeviceCode(): string | null | undefined {
  return useIsHydrated() ? stashedDeviceCode() : undefined;
}
