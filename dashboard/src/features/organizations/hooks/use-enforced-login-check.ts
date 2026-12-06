import { useQuery } from "@apollo/client/react";
import {
  EnforcedLoginCheckDocument,
  type EnforcedLoginCheckQuery,
} from "@/graphql/definitions";
import {
  loginTypesOf,
  type LoginMethodSelection,
} from "@/features/organizations/lib/organization-login-methods";

export type EnforcedLoginCheck = EnforcedLoginCheckQuery["enforcedLoginCheck"];

/**
 * Who requiring `selection` would affect (Render's `Ot`, w1/m792):
 * `enforcedLoginCheck` with the selection's login types, `cache-and-network`,
 * read while the "Require …" dialog is open. Null until it answers someone,
 * so while the read is in flight, has failed or finds nobody the dialog
 * shows the plain description and no list, as Render's does; bex counts the
 * SSH keys its gate holds too.
 */
export function useEnforcedLoginCheck(
  organizationId: string,
  selection: LoginMethodSelection,
  open: boolean,
): EnforcedLoginCheck | null {
  const { data } = useQuery(EnforcedLoginCheckDocument, {
    variables: { organizationId, loginTypes: loginTypesOf(selection) },
    skip: !open,
    fetchPolicy: "cache-and-network",
  });
  const check = data?.enforcedLoginCheck;
  const affects =
    check &&
    (check.usersToReauth.length > 0 ||
      check.usersToDowngrade.length > 0 ||
      check.disabledApiTokens.length > 0 ||
      check.disabledSshKeys.length > 0);
  return affects ? check : null;
}
