import { useQuery } from "@apollo/client/react";
import { DocumentsDocument, type DocumentsQuery } from "@/graphql/definitions";
import { PRIMED_WORKSPACE_READ } from "@/common/lib/fetch-policy";
import { useWorkspace } from "@/features/workspaces/context/hooks";

export type OfferedDocument = DocumentsQuery["documents"][number];

const NONE: readonly OfferedDocument[] = [];

/**
 * The documents bex offers (w4/m1211). The page's loader primes the read; the
 * Help menu and the search read it once and keep the answer, since only a
 * release of bex-api changes it.
 */
export function useDocuments() {
  const { currentWorkspaceId } = useWorkspace();
  const skip = currentWorkspaceId == null;
  const { data, loading, error, refetch } = useQuery(DocumentsDocument, {
    variables: { ownerId: currentWorkspaceId ?? "" },
    skip,
    ...PRIMED_WORKSPACE_READ,
  });
  return {
    documents: data?.documents ?? NONE,
    loading: skip || loading,
    error: data ? undefined : error,
    refetch,
  };
}
