import { useQuery } from "@apollo/client/react";
import {
  SessionHasGoogleLoginDocument,
  UserOtpEnabledDocument,
} from "@/graphql/definitions";
import type { WorkspaceLoginRequirement } from "@/common/apollo/auth-error-link";

/**
 * Whether the signed-in person meets `requirement` themselves, in Render's own
 * reads: `user { otpEnabled }` for 2FA, `session { hasGoogleLogin }` for
 * Google login, each `network-only` and read only while `enabled`. bex-api
 * answers each from the setter's own lock-out guard. Workspace Settings asks
 * before offering to turn one on (w1/m755), and the 2FA setup reminder before
 * showing (w1/259).
 *
 * Null while the read has not answered, or when it failed, so a wrong "no" is
 * never assumed: the switch then opens the confirmation and lets the server's
 * guard decide (Render opens its precondition dialog), and the reminder stays
 * away.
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
