import { useState } from "react";
import { useMutation, useQuery } from "@apollo/client/react";
import { toast } from "sonner";
import {
  SetWorkspaceEmailDocument,
  WorkspaceEmailDocument,
} from "@/graphql/definitions";
import { useTranslations } from "@/common/hooks/use-translations";
import { mutationErrorMessage } from "@/common/lib/graphql-error";

/**
 * A workspace's email (w39/m6), null while it cannot be read. The mutation
 * answers the normalized Workspace, so the field needs no refetch.
 */
export function useWorkspaceEmail(workspaceId: string) {
  const { t } = useTranslations();
  const { data, loading } = useQuery(WorkspaceEmailDocument, {
    variables: { id: workspaceId },
    errorPolicy: "all",
  });
  const [mutate] = useMutation(SetWorkspaceEmailDocument);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  /** Resolves true on success. */
  async function save(email: string) {
    setBusy(true);
    setError(null);
    try {
      await mutate({ variables: { id: workspaceId, email } });
      toast.success(t("workspaces.emailSaved", { email }));
      return true;
    } catch (err) {
      setError(mutationErrorMessage(err, t("workspaces.emailError")));
      return false;
    } finally {
      setBusy(false);
    }
  }

  return {
    email: data?.workspace?.email ?? null,
    loading: loading && !data?.workspace,
    busy,
    error,
    clearError: () => setError(null),
    save,
  };
}
