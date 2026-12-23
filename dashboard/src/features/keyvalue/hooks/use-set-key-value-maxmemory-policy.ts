import { useCallback } from "react";
import { useApolloClient, useMutation, useQuery } from "@apollo/client/react";
import { useKeptAnswer } from "@/common/hooks/use-last-answer";
import { toast } from "sonner";
import {
  KeyValueMaxmemoryPolicyDocument,
  SetKeyValueMaxmemoryPolicyDocument,
} from "@/graphql/definitions";
import { useTranslations } from "@/common/hooks/use-translations";
import { mutationErrorMessage } from "@/common/lib/graphql-error";
import { maxmemoryPolicyToUi } from "@/features/keyvalue/lib/labels";
import { settleKeyValueDetailReads } from "@/features/keyvalue/lib/settle-detail-reads";

export interface UseSetKeyValueMaxmemoryPolicyResult {
  /** The store's current eviction policy, or "" until the read resolves. */
  policy: string;
  /** True while the current policy is still being read. */
  loading: boolean;
  /** True while a change is in flight. */
  saving: boolean;
  /** Persist a new policy; resolves true on success, false on failure. */
  save: (policy: string) => Promise<boolean>;
}

/**
 * Reads + edits a Key Value store's maxmemory (eviction) policy — the detail
 * page's Maxmemory Policy control, mirroring useKeyValueNetworking (a focused
 * read paired with its setter, refetching on save so the card reflects what the
 * operator will apply). The setter rides `setKeyValueMaxmemoryPolicy`, the
 * GraphQL mirror of the REST PATCH's maxmemoryPolicy field (w7/m45); the policy
 * is already updatable on every programmatic surface, so this only closes the
 * dashboard gap (w7/007).
 */
export function useSetKeyValueMaxmemoryPolicy(
  id: string,
  onSaved?: () => void,
): UseSetKeyValueMaxmemoryPolicyResult {
  const { t } = useTranslations();
  const client = useApolloClient();

  const policyQuery = useKeptAnswer(
    useQuery(KeyValueMaxmemoryPolicyDocument, {
      variables: { id },
      fetchPolicy: "cache-and-network",
      errorPolicy: "none",
    }),
  );
  const [setPolicyMut, { loading: saving }] = useMutation(
    SetKeyValueMaxmemoryPolicyDocument,
  );

  // Normalize the API's underscored read onto the UI's hyphen vocabulary so the
  // selector shows the saved policy instead of a blank (w4/046). The read-only
  // display, the edit draft, the cancel/reset baseline, and the dirty check all
  // read this one value, so they stay consistent.
  const policy = maxmemoryPolicyToUi(
    policyQuery.data?.keyValue?.maxmemoryPolicy ?? "",
  );

  const save = useCallback(
    async (next: string): Promise<boolean> => {
      try {
        const result = await setPolicyMut({
          variables: { id, maxmemoryPolicy: next },
        });
        await settleKeyValueDetailReads(client, id);
        const saved = result.data?.setKeyValueMaxmemoryPolicy;
        if (saved) {
          client.writeQuery({
            query: KeyValueMaxmemoryPolicyDocument,
            variables: { id },
            data: { keyValue: saved },
          });
        }
        toast.success(t("keyvalue.maxmemorySuccess", { policy: next }));
        void policyQuery.refetch();
        onSaved?.();
        return true;
      } catch (err) {
        toast.error(mutationErrorMessage(err, t("keyvalue.maxmemoryError")));
        return false;
      }
    },
    [onSaved, setPolicyMut, policyQuery, client, id, t],
  );

  return { policy, loading: policyQuery.loading, saving, save };
}
