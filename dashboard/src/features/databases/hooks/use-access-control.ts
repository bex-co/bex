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
import { adminOnlyErrorMessage } from "@/features/capabilities/lib/admin-only";
import {
  reservedRoleMessageKey,
  reservedRoleOwner,
} from "@/features/databases/lib/identifiers";

/**
 * Reads + edits a database's access controls: the external-endpoint IP allowlist
 * and Render's credentials (w5/m265 — a new credential becomes the default and
 * its password is read through the connection info, never echoed). Every
 * mutation refetches its list so the panel reflects the operator. On a
 * suspended database a new default applies only after a resume, so the toast
 * does not send the user to the connection info yet (w34-routine/598).
 */
export function useAccessControl(id: string, suspended: boolean) {
  const { t } = useTranslations();
  const client = useApolloClient();

  const allowListQuery = useKeptAnswer(
    useQuery(DatabaseIpAllowListDocument, {
      variables: { id },
      fetchPolicy: "cache-and-network",
      errorPolicy: "none",
      pollInterval: RESOURCE_POLL_INTERVAL_MS,
      skipPollAttempt: skipPollWhenHidden,
    }),
  );
  const credentialsQuery = useKeptAnswer(
    useQuery(DatabaseCredentialsDocument, {
      variables: { id },
      fetchPolicy: "cache-and-network",
      errorPolicy: "none",
      pollInterval: RESOURCE_POLL_INTERVAL_MS,
      skipPollAttempt: skipPollWhenHidden,
    }),
  );
  const [setAllowListMut, { loading: savingAllowList }] = useMutation(
    SetDatabaseIpAllowListDocument,
  );
  const [createCredentialMut, { loading: creatingCredential }] = useMutation(
    CreateDatabaseCredentialDocument,
  );
  const [deleteCredentialMut, { loading: deletingCredential }] = useMutation(
    DeleteDatabaseCredentialDocument,
  );

  // Entries, not bare CIDRs: each carries the operator-facing description a
  // human gave it, which persists end to end (w4/m24).
  const {
    resource: database,
    allowList,
    pending: allowListPending,
  } = useAllowListRead(
    id,
    allowListQuery.data?.database,
    allowListQuery.loading,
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

  const createCredential = useCallback(
    async (name: string): Promise<boolean> => {
      try {
        const res = await createCredentialMut({
          variables: { id, username: name },
        });
        storeCredentials(res.data?.createDatabaseCredential);
        toast.success(
          t(
            suspended
              ? "databases.accessCredentialCreatedSuspended"
              : "databases.accessCredentialCreated",
            { name },
          ),
        );
        return true;
      } catch (e) {
        toast.error(
          hasGraphQLErrorCode(e, "POSTGRES_IDENTIFIER_RESERVED")
            ? t(
                reservedRoleMessageKey[
                  reservedRoleOwner(name, "credential") ?? "postgres"
                ],
                { name },
              )
            : adminOnlyErrorMessage(e, t("databases.accessCredentialError"), t),
        );
        return false;
      }
    },
    [createCredentialMut, storeCredentials, id, suspended, t],
  );

  /** True once the credential is gone; a failure is toasted. */
  const deleteCredential = useCallback(
    async (name: string): Promise<boolean> => {
      try {
        const res = await deleteCredentialMut({
          variables: { id, username: name },
        });
        storeCredentials(res.data?.deleteDatabaseCredential);
        toast.success(t("databases.accessCredentialDeleted", { name }));
        return true;
      } catch (err) {
        toast.error(
          adminOnlyErrorMessage(
            err,
            t("databases.accessCredentialDeleteError", { name }),
            t,
          ),
        );
        return false;
      }
    },
    [deleteCredentialMut, storeCredentials, id, t],
  );

  return {
    /** Null until a read has answered; an empty list is `[]`. */
    allowList,
    isPublic: database?.public,
    // The environment whose inbound IP rules also apply (w4/m710).
    environmentId: database?.environmentId ?? null,
    // The page's database read settles before this panel's own allowlist
    // read, which is batched with the slower insight queries. Until it lands
    // the list is unknown, not empty (w4/m315).
    allowListPending,
    retryAllowList: () => void allowListQuery.refetch(),
    credentials,
    // Every Postgres has its default credential, so an unread list is one
    // row the panel can preview, not an empty list (w4/681).
    credentialsPending:
      credentialsQuery.loading &&
      credentialsQuery.data?.databaseCredentials == null,
    loading: allowListQuery.loading || credentialsQuery.loading,
    savingAllowList,
    creatingCredential,
    deletingCredential,
    saveAllowList,
    createCredential,
    deleteCredential,
  };
}
