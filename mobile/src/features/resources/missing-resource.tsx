import { useLayoutEffect, useRef, useState, type ReactNode } from "react";
import { gql } from "@apollo/client";
import { useApolloClient } from "@apollo/client/react";
import { isUnavailableItemError } from "@/common/apollo/error-code";
import { AuthStateScreen } from "@/features/auth/auth-screen";
import { backToStatus } from "@/features/navigation/open-page";
import { useWorkspace } from "@/features/workspaces/workspace-provider";

export type OnMissing = (id: string) => void;

/**
 * Replaces an item's page with one "not found" screen once the page reports,
 * through `useWorkspaceItem`, that the workspace on screen has no such item.
 */
export function MissingResourceBoundary({
  id,
  titleKey,
  bodyKey,
  children,
}: {
  id: string;
  titleKey: string;
  bodyKey: string;
  children: (onMissing: OnMissing) => ReactNode;
}) {
  const [missingId, setMissingId] = useState<string | null>(null);
  // Unmounting the page ends its polls, so the answer stays on screen.
  if (missingId === id) {
    return (
      <AuthStateScreen
        titleKey={titleKey}
        bodyKey={bodyKey}
        actionKey="common.backToStatus"
        onAction={backToStatus}
      />
    );
  }
  return children(setMissingId);
}

/** What an item's page says at its top, by type. The list on Status stores it. */
const HEADER_FIELDS = {
  Service: "name displayName type runtime",
  Database: "name version",
  KeyValue: "name version",
  AgentSession: "",
};
type HeaderField = "name" | "displayName" | "type" | "runtime" | "version";
type Header<Item> = Pick<Item, Extract<keyof Item, HeaderField>>;

/**
 * `owned`: the item is known to belong to the workspace on screen. Nothing of it
 * may be shown, read or acted on before. bex-api answers an id from any
 * workspace the caller belongs to, so another workspace's item is reported
 * missing here, exactly as one that does not exist.
 *
 * `shown`: the item as it was last read. A read that failed has no data, and
 * must not take the page away, nor the result of an action on it.
 *
 * `header`: what the top of the page says of it. Until the item is read, that is
 * what the list that led here has stored, if the item is `owned`.
 */
export function useWorkspaceItem<
  Item extends { id: string | null; ownerId: string | null },
>({
  typename,
  id,
  item,
  error,
  onMissing,
}: {
  typename: "Service" | "Database" | "KeyValue" | "AgentSession";
  id: string;
  /** The page's own read: undefined before its answer, null for no item. */
  item: Item | null | undefined;
  error: unknown;
  onMissing: OnMissing;
}): {
  owned: boolean;
  shown: Item | undefined;
  header: Header<Item> | undefined;
} {
  const workspaceId = useWorkspace().selected?.id;
  const { cache } = useApolloClient();
  // The list that led here named the owner already: no wait for the item.
  const stored = item
    ? undefined
    : cache.readFragment<Header<Item> & { ownerId: string | null }>({
        id: cache.identify({ __typename: typename, id }),
        fragment: gql`fragment ${typename}Header on ${typename} {
          ownerId ${HEADER_FIELDS[typename]}
        }`,
      });
  const owner = item ? item.ownerId : stored?.ownerId;
  const missing =
    isUnavailableItemError(error) ||
    (item === null && !error) ||
    (workspaceId !== undefined && owner !== undefined && owner !== workspaceId);
  useLayoutEffect(() => {
    if (missing) onMissing(id);
  }, [missing, onMissing, id]);
  const last = useRef<Item | undefined>(undefined);
  if (item) last.current = item;
  const owned = !missing && owner !== undefined && owner === workspaceId;
  const shown = owned && last.current?.id === id ? last.current : undefined;
  return { owned, shown, header: (shown ?? (owned && stored)) || undefined };
}
