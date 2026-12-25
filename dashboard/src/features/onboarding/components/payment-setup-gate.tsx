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

import { useQuery } from "@apollo/client/react";
import { useLocation } from "@tanstack/react-router";
import { useRootContext } from "@/common/hooks/use-root-context";
import { isWorkspaceAliasPath } from "@/common/lib/render-alias";
import { BillingReadinessDocument } from "@/graphql/definitions";
import { useWorkspace } from "@/features/workspaces/context/hooks";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { signedInByRecovery } from "../lib/password-setup";
import { paymentSetupGateBlocks, paymentSetupPath } from "../lib/payment-setup";
import { useWallRedirect } from "../hooks/use-wall-redirect";

/** Account Settings, by both names a finished recovery can land on. */
const ACCOUNT_SETTINGS_PATHS = ["/settings", "/auth/reset-password"];

/**
 * The payment wall's backstop for every chrome (authenticated, in-app) route
 * (ADR075 D7, revised 2026-08-29): a workspace the `all` gate still refuses
 * cannot use the product, so its billing manager is sent to `/setup/payment`
 * with the current href as the guarded `next`. The sign-up flow lands on the
 * wall directly (verification success → wall), so this only catches the user
 * who left the wall and came back — a later sign-in, another device, a
 * bookmarked deep link.
 *
 * Fail-open by construction: the redirect fires only on the server's
 * definitive `paymentMethodOnboardingRequired: true`. A loading, errored
 * (a non-manager's 403), or forbidden read renders the page as usual — the
 * API's 402 + interception dialog remain the gate for those callers.
 *
 * Reads the same query + variables as the wall and the billing page, so one
 * normalized cache entry serves all three; `cache-first` means a bound
 * workspace costs nothing after its first read.
 *
 * Asks only once capabilities confirm the caller manages billing
 * (w36/m1148): a Viewer's, Contributor's or Developer's read is a refused,
 * audited Stripe lookup, and the gate could not send them to the wall anyway.
 * A billing manager in a workspace that still needs a card waits one
 * capability round trip longer for the redirect; while capabilities are
 * checking or unavailable, the page renders, as the gate always fails open.
 *
 * Someone "forgot password" just signed in keeps Account Settings, where they
 * choose the new password (ADR012 §11), with or without a card. `/w/<id>` is
 * let through too: it selects another workspace, which this one's missing card
 * must not prevent. Every other page still sends them to the wall.
 */
export function PaymentSetupGate({ children }: { children: React.ReactNode }) {
  const { currentWorkspaceId } = useWorkspace();
  const { session } = useRootContext();
  const onAccountSettings = useLocation({
    select: ({ pathname }) => ACCOUNT_SETTINGS_PATHS.includes(pathname),
  });
  const choosingPassword = onAccountSettings && signedInByRecovery(session);
  const switchingWorkspace = useLocation({
    select: ({ pathname }) => isWorkspaceAliasPath(pathname),
  });
  const capabilities = useCapabilities();
  const billingForbidden =
    capabilities.loaded && !capabilities.canManageBilling;
  const { data } = useQuery(BillingReadinessDocument, {
    variables: { workspaceId: currentWorkspaceId ?? "" },
    skip:
      currentWorkspaceId == null ||
      !capabilities.loaded ||
      !capabilities.canManageBilling,
    fetchPolicy: "cache-first",
    errorPolicy: "all",
  });
  const blocked =
    !choosingPassword &&
    !switchingWorkspace &&
    paymentSetupGateBlocks({
      onboardingRequired:
        data?.workspaceBillingReadiness?.paymentMethodOnboardingRequired,
      billingForbidden,
    });

  useWallRedirect(blocked, paymentSetupPath);

  // Paint nothing while the redirect is in flight: the page underneath would
  // otherwise fire its own queries and flash for one frame.
  if (blocked) return null;
  return children;
}
