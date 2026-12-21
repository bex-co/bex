import { useEffect, useState } from "react";
import { useQuery } from "@apollo/client/react";
import {
  SignedOutOrganizationInviteDocument,
  SignedOutWorkspaceInviteDocument,
} from "@/graphql/definitions";
import {
  type PendingInvite,
  peekPendingInvite,
} from "@/common/lib/invite-token";

/** bex-api answers the invite previews to a request that presents no
 * credential (w10/m1207), so this one sends no cookie: a stale session cookie
 * would take it through the auth gate instead. Unbatched, so the omission
 * stays its own. */
const SIGNED_OUT = { credentials: "omit", unbatched: true } as const;

/**
 * The name of the workspace or organization the invite pending in this tab
 * is for, which the signed-out sign-up and sign-in pages read as Render's
 * read teamInvite(code) and orgInvite(code) (w10/m1207). Null while it
 * loads, with nothing pending, and when the preview refuses the token or
 * fails: the page then reads as usual. The token stays in the tab either
 * way, so after sign-up the dashboard home answers a dead link as it does
 * signed in: Render's expired dialog for a lapsed invite, nothing for an
 * unknown or used one.
 */
export function useSignedOutInviteName(): string | null {
  const [invite, setInvite] = useState<PendingInvite | null>(null);
  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect -- The tab's sessionStorage exists only after hydration.
    setInvite(peekPendingInvite());
  }, []);
  const token = invite?.token ?? "";
  const workspace = useQuery(SignedOutWorkspaceInviteDocument, {
    variables: { token },
    skip: invite?.kind !== "workspace",
    fetchPolicy: "no-cache",
    context: SIGNED_OUT,
  });
  const organization = useQuery(SignedOutOrganizationInviteDocument, {
    variables: { token },
    skip: invite?.kind !== "organization",
    fetchPolicy: "no-cache",
    context: SIGNED_OUT,
  });
  return (
    workspace.data?.workspaceInvitePreview?.workspaceName ||
    organization.data?.organizationInvitePreview?.organizationName ||
    null
  );
}
