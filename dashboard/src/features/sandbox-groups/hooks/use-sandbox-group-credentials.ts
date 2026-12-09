import { useCallback } from "react";
import { useMutation, useQuery } from "@apollo/client/react";
import {
  CreateSandboxGroupCredentialDocument,
  DeleteSandboxGroupCredentialDocument,
  RestoreSandboxGroupCredentialDocument,
  SandboxGroupCredentialsDocument,
  SandboxGroupCredentialVersionsDocument,
  UpdateSandboxGroupCredentialDocument,
  type CreateSandboxGroupCredentialInput,
  type SandboxGroupCredentialFieldsFragment,
  type SandboxGroupCredentialVersionFieldsFragment,
  type UpdateSandboxGroupCredentialInput,
} from "@/graphql/definitions";
import { useTranslations } from "@/common/hooks/use-translations";
import {
  hasGraphQLErrorCode,
  mutationErrorMessage,
} from "@/common/lib/graphql-error";
import { useWorkspace } from "@/features/workspaces/context/hooks";

export type SandboxGroupCredential = SandboxGroupCredentialFieldsFragment;
export type SandboxGroupCredentialVersion =
  SandboxGroupCredentialVersionFieldsFragment;

const CODE_EXISTS = "SANDBOX_CREDENTIAL_ALREADY_EXISTS";
const CODE_BUSY = "SANDBOX_CREDENTIAL_CONFLICT";
const CODE_UNAVAILABLE = "SANDBOX_CREDENTIALS_UNAVAILABLE";
const CODE_VERSION_NOT_FOUND = "SANDBOX_CREDENTIAL_VERSION_NOT_FOUND";

export function useSandboxGroupCredentials(
  sandboxGroupId: string,
  ownerId?: string | null,
) {
  const { currentWorkspaceId } = useWorkspace();
  const effectiveOwnerId = ownerId ?? currentWorkspaceId;
  const { data, loading, error, refetch } = useQuery(
    SandboxGroupCredentialsDocument,
    {
      variables: {
        sandboxGroupId,
        ownerId: effectiveOwnerId ?? undefined,
      },
      skip: !sandboxGroupId,
      fetchPolicy: "cache-and-network",
      errorPolicy: "all",
    },
  );

  const credentials: SandboxGroupCredential[] =
    data?.sandboxGroupCredentials ?? [];

  return {
    credentials,
    loading: loading && data === undefined,
    error,
    unavailable: hasGraphQLErrorCode(error, CODE_UNAVAILABLE),
    refetch,
  };
}

export function useSandboxGroupCredentialVersions(
  sandboxGroupId: string,
  credentialId: string | null,
  ownerId?: string | null,
) {
  const { currentWorkspaceId } = useWorkspace();
  const effectiveOwnerId = ownerId ?? currentWorkspaceId;
  const { data, loading, error, refetch } = useQuery(
    SandboxGroupCredentialVersionsDocument,
    {
      variables: {
        sandboxGroupId,
        id: credentialId ?? "",
        ownerId: effectiveOwnerId ?? undefined,
      },
      skip: !sandboxGroupId || !credentialId,
      fetchPolicy: "network-only",
      errorPolicy: "all",
    },
  );

  const versions: SandboxGroupCredentialVersion[] =
    data?.sandboxGroupCredentialVersions ?? [];

  return {
    versions,
    loading: loading && data === undefined,
    error,
    refetch,
  };
}

/**
 * The credential writes, each answering null when it landed or the reason it
 * did not, which the dialog that asked shows in place, as Render's do
 * (w6/m865): a refusal bex names in the reader's language, else the server's
 * own reason, else Render's fallback for that write.
 */
export function useSandboxGroupCredentialMutations(
  sandboxGroupId: string,
  ownerId?: string | null,
) {
  const { t } = useTranslations();
  const { currentWorkspaceId } = useWorkspace();
  const owner = ownerId ?? currentWorkspaceId ?? undefined;

  const [createMut] = useMutation(CreateSandboxGroupCredentialDocument);
  const [updateMut] = useMutation(UpdateSandboxGroupCredentialDocument);
  const [deleteMut] = useMutation(DeleteSandboxGroupCredentialDocument);
  const [restoreMut] = useMutation(RestoreSandboxGroupCredentialDocument);

  const failure = useCallback(
    (err: unknown, fallback: string, credentialId: string): string => {
      if (hasGraphQLErrorCode(err, CODE_EXISTS)) {
        return t("sandboxGroups.credErrorExists", { id: credentialId });
      }
      if (hasGraphQLErrorCode(err, CODE_BUSY)) {
        return t("sandboxGroups.credErrorBusy");
      }
      if (hasGraphQLErrorCode(err, CODE_UNAVAILABLE)) {
        return t("sandboxGroups.credErrorUnavailable");
      }
      if (hasGraphQLErrorCode(err, CODE_VERSION_NOT_FOUND)) {
        return t("sandboxGroups.credErrorVersionNotFound");
      }
      return mutationErrorMessage(err, fallback);
    },
    [t],
  );

  /** Runs one write: null once the server acknowledged it, else why not. */
  const attempt = useCallback(
    async (
      credentialId: string,
      fallbackKey: string,
      write: () => Promise<boolean>,
    ): Promise<string | null> => {
      try {
        if (!(await write())) throw new Error("the write was not acknowledged");
        return null;
      } catch (err) {
        return failure(err, t(fallbackKey), credentialId);
      }
    },
    [failure, t],
  );

  const createCredential = useCallback(
    (input: CreateSandboxGroupCredentialInput) =>
      attempt(input.id, "sandboxGroups.credSaveError", async () => {
        const { data } = await createMut({
          variables: { sandboxGroupId, input, ownerId: owner },
        });
        return !!data?.createSandboxGroupCredential;
      }),
    [attempt, createMut, owner, sandboxGroupId],
  );

  const updateCredential = useCallback(
    (id: string, input: UpdateSandboxGroupCredentialInput) =>
      attempt(id, "sandboxGroups.credSaveError", async () => {
        const { data } = await updateMut({
          variables: { sandboxGroupId, id, input, ownerId: owner },
        });
        return !!data?.updateSandboxGroupCredential;
      }),
    [attempt, owner, sandboxGroupId, updateMut],
  );

  const deleteCredential = useCallback(
    (id: string) =>
      attempt(id, "sandboxGroups.credDeleteError", async () => {
        const { data } = await deleteMut({
          variables: { sandboxGroupId, id, ownerId: owner },
        });
        return !!data?.deleteSandboxGroupCredential;
      }),
    [attempt, deleteMut, owner, sandboxGroupId],
  );

  const restoreCredential = useCallback(
    (id: string, versionId: number) =>
      attempt(id, "sandboxGroups.credRestoreError", async () => {
        const { data } = await restoreMut({
          variables: { sandboxGroupId, id, versionId, ownerId: owner },
        });
        return !!data?.restoreSandboxGroupCredential;
      }),
    [attempt, owner, restoreMut, sandboxGroupId],
  );

  return {
    createCredential,
    updateCredential,
    deleteCredential,
    restoreCredential,
  };
}
