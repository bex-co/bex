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

import type { UiText } from "@ory/client-fetch";
import { storeOryFlow } from "@/common/hooks/use-ory-flow";
import { csrfToken } from "@/common/lib/ory/csrf-token";
import { oryErrorInfo, oryFlowError } from "@/common/lib/ory/errors";
import { createFrontendApi } from "@/common/lib/ory/frontend";
import { endBrowserSession } from "@/common/lib/ory/logout";

export type SetPasswordResult =
  | { status: "done" }
  /** The session is too old for Kratos to take a password from it. */
  | { status: "expired" }
  /** Kratos's own reason, or null when it gave none. */
  | { status: "refused"; message: UiText | null };

/** Kratos: the new password must be different from the old one. */
const SAME_PASSWORD = 4000039;

/**
 * Sets the signed-in person's first password with Kratos's settings flow, then
 * signs the same session in with it, a refresh no one sees. That records
 * `password` as one of the session's sign-in methods, as if the person had
 * signed in with it: `passwordSetupRequired` reads it to know the step is done,
 * and bex-api for a workspace that asks for a password sign-in.
 *
 * Trying again after only the second half failed works: Kratos then says the
 * password is the one already set, so only the sign-in is left.
 */
export async function setPassword(
  email: string,
  password: string,
): Promise<SetPasswordResult> {
  const api = createFrontendApi();
  try {
    const flow = await api.createBrowserSettingsFlow();
    await api.updateSettingsFlow({
      flow: flow.id,
      updateSettingsFlowBody: {
        method: "password",
        password,
        csrf_token: csrfToken(flow),
      },
    });
  } catch (err) {
    const { id } = await oryErrorInfo(err);
    if (id === "session_refresh_required") return { status: "expired" };
    const message = await oryFlowError(err);
    if (message?.id !== SAME_PASSWORD) return { status: "refused", message };
  }
  try {
    const flow = await api.createBrowserLoginFlow({ refresh: true });
    await api.updateLoginFlow({
      flow: flow.id,
      updateLoginFlowBody: {
        method: "password",
        identifier: email,
        password,
        csrf_token: csrfToken(flow) ?? "",
      },
    });
  } catch (err) {
    return { status: "refused", message: await oryFlowError(err) };
  }
  return { status: "done" };
}

/**
 * Lets the person confirm the email again when the session is too old to take
 * a password: signs it out, which account recovery needs, and mails a recovery
 * code. The forgot-password page then asks for that code and Kratos goes on to
 * the password. When the code cannot be sent, that page starts at the email.
 */
export async function confirmEmailAgain(email: string): Promise<void> {
  await endBrowserSession();
  try {
    const api = createFrontendApi();
    const flow = await api.createBrowserRecoveryFlow();
    await api.updateRecoveryFlow({
      flow: flow.id,
      updateRecoveryFlowBody: {
        method: "code",
        email,
        csrf_token: csrfToken(flow),
      },
    });
    storeOryFlow("recovery", flow.id);
  } catch {
    // The page starts a recovery of its own.
  }
}
