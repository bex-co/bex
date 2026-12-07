import type { ApolloClient, DocumentNode } from "@apollo/client";
import { toast } from "sonner";
import {
  DatabasesDocument,
  EnvironmentsDocument,
  KeyValuesDocument,
  SandboxGroupsDocument,
  ServicesDocument,
} from "@/graphql/definitions";

/**
 * The workspace lists an environment or project delete removes rows from: its
 * services, databases, key value stores, and non-default sandbox groups go
 * with it (w4/m264, w6/m290, w22/044).
 */
export const DELETED_RESOURCE_QUERIES = [
  ServicesDocument,
  DatabasesDocument,
  KeyValuesDocument,
  SandboxGroupsDocument,
];

/**
 * Wait for every read of these queries that is IN FLIGHT, issuing none: one
 * that started before a write would otherwise land after it with the old
 * answer. Each result is settled on its own, since the aggregate promise
 * rejects on the first failure while others may still be writing.
 */
export async function settleInFlight(
  client: ApolloClient,
  documents: DocumentNode[],
) {
  const reads = client.refetchQueries({
    include: documents,
    onQueryUpdated: (query) =>
      query.getCurrentResult().loading ? query.refetch() : false,
  });
  reads.catch(() => undefined); // each result is settled below
  await Promise.allSettled(reads.results);
}

/**
 * Re-read a project's environments after a write so the list shows it — a
 * create (w4/231) or a membership change (w4/263).
 *
 * A named refetchQueries dedupes onto an Environments read already in flight,
 * one that may have started before the write and so answers with the
 * pre-write list. So: first let those reads settle, then read this project's
 * list network-only, with queryDeduplication off so it can't join an older
 * read. Its answer is authoritative and reaches every useEnvironments
 * consumer through the cache; its failure touches no watcher, so the rows on
 * screen stay (the use-rename-project precedent, w4/m186).
 */
export async function refreshEnvironments(
  client: ApolloClient,
  projectId: string,
) {
  await settleInFlight(client, [EnvironmentsDocument]);
  await client.query({
    query: EnvironmentsDocument,
    variables: { projectId },
    fetchPolicy: "network-only",
    context: { queryDeduplication: false },
  });
}

/**
 * After a committed write, refresh the project's environments and toast the
 * outcome. The write already happened: a failed refresh is never a failed
 * write — it warns, and its retry re-reads without writing again.
 */
export function publishEnvironments(
  client: ApolloClient,
  projectId: string,
  messages: { succeeded: string; refreshFailed: string; tryAgain: string },
): Promise<void> {
  const attempt = async () => {
    try {
      await refreshEnvironments(client, projectId);
    } catch {
      toast.warning(messages.refreshFailed, {
        action: { label: messages.tryAgain, onClick: () => void attempt() },
      });
      return;
    }
    toast.success(messages.succeeded);
  };
  return attempt();
}
