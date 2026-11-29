import { useQuery } from "@apollo/client/react";
import { BlueprintFileContentsDocument } from "@/graphql/definitions";
import { useCapabilityGate } from "@/features/capabilities/hooks/use-capability-gate";

export interface UseBlueprintFileAtCommitParams {
  blueprintId: string;
  ownerId?: string | null;
  repo: string;
  branch?: string | null;
  path?: string | null;
  commitId?: string | null;
  /** Skip the network read when there are no located line errors to highlight. */
  enabled: boolean;
}

/**
 * Fetch a Blueprint's YAML contents at a sync's commit SHA (falling back to
 * branch HEAD when `commitId` is absent), gated on `can_view_sensitive` so
 * viewers without sensitive-read access degrade cleanly to the error list
 * without firing a forbidden request (w3/m719, Render's `blueprintContents`).
 */
export function useBlueprintFileAtCommit({
  blueprintId,
  ownerId,
  repo,
  branch,
  path,
  commitId,
  enabled,
}: UseBlueprintFileAtCommitParams): {
  manifest: string | null;
  loading: boolean;
} {
  const gate = useCapabilityGate("canViewSensitive");
  const trimmedCommit = commitId?.trim() || undefined;
  const trimmedBranch = branch?.trim() || undefined;
  const skip = !enabled || !repo.trim() || gate.denied;

  const { data, loading } = useQuery(BlueprintFileContentsDocument, {
    variables: {
      repo,
      branch: trimmedBranch,
      path: path?.trim() || undefined,
      ownerId: ownerId || undefined,
      blueprintId: blueprintId || undefined,
      commitId: trimmedCommit,
    },
    skip,
    fetchPolicy: "cache-and-network",
    errorPolicy: "all",
  });

  if (skip) {
    return { manifest: null, loading: false };
  }
  const preview = data?.blueprintPreview;
  const manifest =
    preview?.found && preview.manifest ? preview.manifest : null;
  return { manifest, loading: loading && manifest === null };
}
