import { useCallback } from "react";
import { useApolloClient, useMutation, useQuery } from "@apollo/client/react";
import { useKeptAnswer } from "@/common/hooks/use-last-answer";
import { toast } from "sonner";
import {
  DatabaseIpAllowListDocument,
  DatabaseCredentialsDocument,
  type DatabaseCredentialsQuery,
  SetDatabaseIpAllowListDocument,
  CreateDatabaseCredentialDocument,
  DeleteDatabaseCredentialDocument,
} from "@/graphql/definitions";
import type { IPAllowListEntryDraft } from "@/common/lib/ip-allow-list";
import {
  RESOURCE_POLL_INTERVAL_MS,
  skipPollWhenHidden,
} from "@/common/lib/polling";
import { useAllowListRead } from "@/common/hooks/use-allow-list-read";
import { useTranslations } from "@/common/hooks/use-translations";
import { hasGraphQLErrorCode } from "@/common/lib/graphql-error";
import { UNTIL_DISMISSED } from "@/common/lib/outcome-unknown-toast";
import { adminOnlyErrorMessage } from "@/features/capabilities/lib/admin-only";
import {
  reservedRoleMessageKey,
  reservedRoleOwner,
} from "@/features/databases/lib/identifiers";

// A database's access controls, one hook per Info card (w6/m1096): the
// external-endpoint IP allowlist is Networking's, the credentials are
// Credential Rotation's. Each card reads and polls only its own list.

const LIST_POLLING = {
  fetchPolicy: "cache-and-network",
  errorPolicy: "none",
  pollInterval: RESOURCE_POLL_INTERVAL_MS,
  skipPollAttempt: skipPollWhenHidden,
} as const;

/**
 * Reads + edits a database's external-endpoint IP allowlist. Entries, not
 * bare CIDRs: each carries the operator-facing description a human gave it,
 * which persists end to end (w4/m24). A save refetches the list so the card
 * reflects the operator.
 */
export function useDatabaseAllowList(id: string) {
  const { t } = useTranslations();
  const allowListQuery = useKeptAnswer(
    useQuery(DatabaseIpAllowListDocument, {
      variables: { id },
      ...LIST_POLLING,
    }),
  );
  const [setAllowListMut, { loading: savingAllowList }] = useMutation(
    SetDatabaseIpAllowListDocument,
  );
  const {
    resource: database,
    allowList,
    pending: allowListPending,
  } = useAllowListRead(
    id,
    allowListQuery.data?.database,
    allowListQuery.loading,
  );

  const saveAllowList = useCallback(
    async (entries: IPAllowListEntryDraft[]): Promise<boolean> => {
      try {
        await setAllowListMut({ variables: { id, entries } });
        toast.success(t("databases.accessAllowListSaved"));
        void allowListQuery.refetch();
        return true;
      } catch (e) {
        toast.error(
          adminOnlyErrorMessage(e, t("databases.accessAllowListError"), t),
        );
        return false;
      }
    },
    [setAllowListMut, allowListQuery, id, t],
  );

  return {
    /** Null until a read has answered; an empty list is `[]`. */
    allowList,
    isPublic: database?.public,
    // The environment whose inbound IP rules also apply (w4/m710).
    environmentId: database?.environmentId ?? null,
    // The page's database read settles before this card's own allowlist
    // read, which is batched with the slower insight queries. Until it lands
    // the list is unknown, not empty (w4/m315).
    allowListPending,
    retryAllowList: () => void allowListQuery.refetch(),
    savingAllowList,
    saveAllowList,
  };
}

/**
 * Reads + edits a database's credentials, Render's (w5/m265): a new
 * credential becomes the default and its password is read through the
 * connection info, never echoed.
 */
export function useDatabaseCredentials(id: string, suspended: boolean) {
  const { t } = useTranslations();
  const client = useApolloClient();
  const credentialsQuery = useKeptAnswer(
    useQuery(DatabaseCredentialsDocument, {
      variables: { id },
      ...LIST_POLLING,
    }),
  );
  const [createCredentialMut, { loading: creatingCredential }] = useMutation(
    CreateDatabaseCredentialDocument,
  );
  const [deleteCredentialMut, { loading: deletingCredential }] = useMutation(
    DeleteDatabaseCredentialDocument,
  );

  const credentials = (credentialsQuery.data?.databaseCredentials ?? []).filter(
    (
      c,
    ): c is {
      __typename: "DatabaseCredential";
      username: string;
      default: boolean;
    } => !!c?.username,
  );

  // Each credential write answers the resulting list; store it as the query's
  // result instead of refetching.
  const storeCredentials = useCallback(
    (list: DatabaseCredentialsQuery["databaseCredentials"] | undefined) => {
      if (list)
        client.cache.writeQuery({
          query: DatabaseCredentialsDocument,
          variables: { id },
          data: { databaseCredentials: list },
        });
    },
    [client, id],
  );

  /**
   * Resolves null once created, else the refusal the dialog shows: Render's
   * sentence, unless bex-api says why (w6/446). As on Render the new row is
   * the confirmation, with no toast, except on a suspended database, where
   * connection info keeps the old default until a resume (w34-routine/598).
   */
  const createCredential = useCallback(
    async (name: string): Promise<string | null> => {
      try {
        const res = await createCredentialMut({
          variables: { id, username: name },
        });
        storeCredentials(res.data?.createDatabaseCredential);
        if (suspended) {
          toast.success(
            t("databases.accessCredentialCreatedSuspended", { name }),
          );
        }
        return null;
      } catch (e) {
        return hasGraphQLErrorCode(e, "POSTGRES_IDENTIFIER_RESERVED")
          ? t(
              reservedRoleMessageKey[
                reservedRoleOwner(name, "credential") ?? "postgres"
              ],
              { name },
            )
          : adminOnlyErrorMessage(e, t("databases.accessCredentialError"), t);
      }
    },
    [createCredentialMut, storeCredentials, id, suspended, t],
  );

  /**
   * Toasts how it went, as Render does: a failure stays until dismissed, in
   * Render's sentence unless bex-api says why (w6/447).
   */
  const deleteCredential = useCallback(
    async (name: string): Promise<void> => {
      try {
        const res = await deleteCredentialMut({
          variables: { id, username: name },
        });
        storeCredentials(res.data?.deleteDatabaseCredential);
        toast.success(t("databases.accessCredentialDeleted", { name }));
      } catch (err) {
        toast.error(
          adminOnlyErrorMessage(
            err,
            t("databases.accessCredentialDeleteError", { name }),
            t,
          ),
          UNTIL_DISMISSED,
        );
      }
    },
    [deleteCredentialMut, storeCredentials, id, t],
  );

  return {
    credentials,
    // Every Postgres has its default credential, so an unread list is one
    // row the card can preview, not an empty list (w4/681).
    credentialsPending:
      credentialsQuery.loading &&
      credentialsQuery.data?.databaseCredentials == null,
    creatingCredential,
    deletingCredential,
    createCredential,
    deleteCredential,
  };
}
