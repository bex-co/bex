import { useMemo } from "react";
import { useQuery } from "@apollo/client/react";
import { BlueprintsDocument } from "@/graphql/definitions";
import type { BlueprintView } from "@/features/blueprints/types";
import { toBlueprintView } from "@/features/blueprints/lib/views";
import { nonNull } from "@/common/lib/non-null";
import { useWorkspace } from "@/features/workspaces/context/hooks";

/**
 * The workspace's Blueprints as Apollo's cache already holds them, without a
 * request (w36/m1149): a Blueprint's breadcrumb names itself from the list
 * while its own read loads, and reads the list only once its switcher is
 * wanted. Empty until some read of the list lands; the watch draws it again
 * when one does.
 */
export function useCachedBlueprints(): BlueprintView[] {
  const { currentWorkspaceId } = useWorkspace();
  const { data } = useQuery(BlueprintsDocument, {
    variables: { ownerId: currentWorkspaceId },
    skip: currentWorkspaceId == null,
    fetchPolicy: "cache-only",
  });
  return useMemo(
    () => (data?.blueprints ?? []).filter(nonNull).map(toBlueprintView),
    [data],
  );
}
