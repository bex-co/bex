import { useCallback } from "react";
import { useMutation, useQuery } from "@apollo/client/react";
import {
  SendWorkspaceTwoFactorRemindersDocument,
  WorkspaceNonCompliantMembersDocument,
} from "@/graphql/definitions";
import type { WorkspaceLoginRequirement } from "@/common/apollo/auth-error-link";
import {
  graphQLErrorCodes,
  isOutcomeUnknownError,
} from "@/common/lib/graphql-error";
import { LOGIN_REQUIREMENT_ENUM } from "@/features/workspaces/lib/login-requirements";
import type { LoginRequirementMemberView } from "@/features/workspaces/types";

/**
 * The read behind the notice under an enforced requirement (w1/m647): still
 * reading, could not read (shown as nothing, never as "All members"), or the
 * members who do not meet it right now, empty when every member meets it.
 */
type NonCompliantMembersState =
  | { status: "loading" }
  | { status: "error" }
  | { status: "ready"; members: readonly LoginRequirementMemberView[] };

/**
 * Who in the workspace does not meet `requirement` right now, through
 * bex-api's admin-only `workspaceNonCompliantMembers`, read only while
 * `enabled` (an admin's card of an enforced requirement). A cached answer
 * shows at once and is refreshed, so a return visit draws no placeholder.
 */
export function useWorkspaceNonCompliantMembers(
  workspaceId: string,
  requirement: WorkspaceLoginRequirement,
  enabled: boolean,
): NonCompliantMembersState {
  const { data, error } = useQuery(WorkspaceNonCompliantMembersDocument, {
    variables: {
      workspaceId,
      requirement: LOGIN_REQUIREMENT_ENUM[requirement],
    },
    skip: !enabled,
    fetchPolicy: "cache-and-network",
  });
  const members = data?.workspaceNonCompliantMembers;
  if (members) return { status: "ready", members };
  if (error) return { status: "error" };
  return { status: "loading" };
}

/** The daily limit's code: reminders already went out today (UTC). */
const REMINDER_LIMIT_CODE = "WORKSPACE_2FA_REMINDER_LIMIT";

/** What one Send reminders came to. */
type ReminderOutcome = "sent" | "limit" | "unknown" | "error";

/**
 * Render's Send reminders (w1/m647): bex-api's
 * `sendWorkspaceTwoFactorReminders`, at most one batch per workspace per UTC
 * day, which answers `limit` once today's batch has gone.
 */
export function useSendTwoFactorReminders(workspaceId: string): {
  send: () => Promise<ReminderOutcome>;
  sending: boolean;
} {
  const [mutate, { loading }] = useMutation(
    SendWorkspaceTwoFactorRemindersDocument,
  );
  const send = useCallback(async (): Promise<ReminderOutcome> => {
    try {
      await mutate({ variables: { workspaceId } });
      return "sent";
    } catch (err) {
      if (graphQLErrorCodes(err).includes(REMINDER_LIMIT_CODE)) return "limit";
      return isOutcomeUnknownError(err) ? "unknown" : "error";
    }
  }, [mutate, workspaceId]);
  return { send, sending: loading };
}
