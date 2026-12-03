import { useQuery } from "@apollo/client/react";
import {
  SessionHasGoogleLoginDocument,
  UserOtpEnabledDocument,
} from "@/graphql/definitions";
import type { WorkspaceLoginRequirement } from "@/common/apollo/auth-error-link";

/**
 * Whether the signed-in admin meets `requirement` themselves, asked before
 * Workspace Settings offers to turn it on (w1/m755), as Render's Security
 * section asks: `user { otpEnabled }` for 2FA, `session { hasGoogleLogin }`
 * for Google login, each `network-only` and read only while `enabled` (an
 * admin's switch that can be turned on). bex-api answers each from the
 * setter's own lock-out guard.
 *
 * Null while the read has not answered, or when it failed: the switch then
 * opens the confirmation and lets the server's guard decide, where Render
 * opens its precondition dialog, because a wrong "no" would stop an admin
 * who meets the requirement.
 */
export function useOwnLoginRequirement(
  requirement: WorkspaceLoginRequirement,
  enabled: boolean,
): boolean | null {
  const user = useQuery(UserOtpEnabledDocument, {
    skip: !enabled || requirement !== "twoFactor",
    fetchPolicy: "network-only",
  });
  const session = useQuery(SessionHasGoogleLoginDocument, {
    skip: !enabled || requirement !== "googleLogin",
    fetchPolicy: "network-only",
  });
  if (!enabled) return null;
  return requirement === "twoFactor"
    ? (user.data?.user?.otpEnabled ?? null)
    : (session.data?.session?.hasGoogleLogin ?? null);
}
