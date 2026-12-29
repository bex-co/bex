import { useCallback } from "react";
import { useApolloClient, useMutation, useQuery } from "@apollo/client/react";
import { useKeptAnswer } from "@/common/hooks/use-last-answer";
import { toast } from "sonner";
import {
  DatabaseIpAllowListDocument,
  DatabaseCredentialConnectionsDocument,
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
import {
  hasGraphQLErrorCode,
  isNotFoundError,
} from "@/common/lib/graphql-error";
import { UNTIL_DISMISSED } from "@/common/lib/outcome-unknown-toast";
import { adminOnlyErrorMessage } from "@/features/capabilities/lib/admin-only";
import {
  reservedRoleMessageKey,
  reservedRoleOwner,
} from "@/features/databases/lib/identifiers";
import type { DatabaseCredentialView } from "@/features/databases/types";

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
 * connection info, never echoed. The list is polled; its open connections are
 * read once, and again after a create or a delete, because bex-api connects to
 * the database to count them (w6/470).
 */
export function useDatabaseCredentials(id: string) {
  const { t } = useTranslations();
  const client = useApolloClient();
  const credentialsQuery = useKeptAnswer(
    useQuery(DatabaseCredentialsDocument, {
      variables: { id },
      ...LIST_POLLING,
    }),
  );
  const connectionsQuery = useQuery(DatabaseCredentialConnectionsDocument, {
    variables: { id },
    // The cache holds one `databaseCredentials` for both queries, so each poll
    // of the list would take the counts out of it.
    fetchPolicy: "no-cache",
    errorPolicy: "none",
    // The database can take 5 s to answer: the list must not wait in its batch.
    context: { unbatched: true },
    // Tells a new credential's count still being read from an unknown one.
    notifyOnNetworkStatusChange: true,
  });
  const [createCredentialMut, { loading: creatingCredential }] = useMutation(
    CreateDatabaseCredentialDocument,
  );
  const [deleteCredentialMut, { loading: deletingCredential }] = useMutation(
    DeleteDatabaseCredentialDocument,
  );

  const credentialsRead = credentialsQuery.data?.databaseCredentials != null;
  const counted = connectionsQuery.error
    ? undefined
    : connectionsQuery.data?.databaseCredentials;
  const credentials = (
    credentialsQuery.data?.databaseCredentials ?? []
  ).flatMap((c): DatabaseCredentialView[] =>
    c?.username
      ? [
          {
            username: c.username,
            default: c.default,
            createdAt: c.createdAt,
            openConnections:
              counted?.find((row) => row?.username === c.username)
                ?.openConnections ??
              (connectionsQuery.loading ? undefined : null),
          },
        ]
      : [],
  );

  const { refetch: refetchConnections } = connectionsQuery;
  const recountConnections = useCallback(() => {
    // A failed count is the query's error, which the table shows as a dash.
    refetchConnections().catch(() => undefined);
  }, [refetchConnections]);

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
   * the confirmation, with no toast.
   */
  const createCredential = useCallback(
    async (name: string): Promise<string | null> => {
      try {
        const res = await createCredentialMut({
          variables: { id, username: name },
        });
        storeCredentials(res.data?.createDatabaseCredential);
        recountConnections();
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
    [createCredentialMut, storeCredentials, recountConnections, id, t],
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
        recountConnections();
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
    [deleteCredentialMut, storeCredentials, recountConnections, id, t],
  );

  return {
    credentials,
    // Every Postgres has its default credential, so an unread list is one
    // row the card can preview, not an empty list (w4/681).
    credentialsPending: credentialsQuery.loading && !credentialsRead,
    /** No read has answered: the list is unknown, not empty. */
    credentialsUnread: !credentialsQuery.loading && !credentialsRead,
    /**
     * bex-api answers a suspended database's list with Render's bare not
     * found (w6/472), before the page's own read may say it is suspended.
     */
    credentialsUntilReady: isNotFoundError(credentialsQuery.error),
    creatingCredential,
    deletingCredential,
    createCredential,
    deleteCredential,
  };
}
