import { createDeferredMutation } from "@/common/apollo/deferred-mutation";

/** Join, in the invite dialogs every page can open. */
export const acceptWorkspaceInvite = createDeferredMutation(() =>
  import("@/graphql/documents/AcceptWorkspaceInviteDocument").then(
    (m) => m.AcceptWorkspaceInviteDocument,
  ),
);
export const acceptOrganizationInvite = createDeferredMutation(() =>
  import("@/graphql/documents/AcceptOrganizationInviteDocument").then(
    (m) => m.AcceptOrganizationInviteDocument,
  ),
);
