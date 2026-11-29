import { useQuery } from "@apollo/client/react";
import { PRIMED_FETCH_POLICY } from "@/common/lib/fetch-policy";
import { skipPollWhenHidden, useConvergingPoll } from "@/common/lib/polling";
import { useWorkspace } from "@/features/workspaces/context/hooks";
import {
  FirstServiceCreationCompletedDocument,
  ProjectsDocument,
} from "@/graphql/definitions";

/**
 * Whether the next resource is the workspace's first: it never created a
 * service, a Postgres or a Key Value, and has no project. Its create forms
 * then leave out their Project row and create it in "My project" /
 * "Production" (`useFirstProject`), as Render's do (w1/m686). The forms and
 * their loading frames both read this, so a frame draws the row only where its
 * form has one.
 *
 * False until the first answer, when that read failed and there is none, and
 * when the projects cannot be read: the row shows and no project is made. A
 * failed poll keeps the last answer. A project list still loading counts as
 * none, as on Render; `useFirstProject` reads both again before it makes
 * anything.
 */
export function useFirstResource({
  poll = false,
}: {
  /** Notice a first resource made elsewhere (a Blueprint, the CLI, a
   *  teammate). The shell's copy polls for all of them, and only until there
   *  is one. */
  poll?: boolean;
} = {}): boolean {
  const { currentWorkspaceId } = useWorkspace();
  const ownerId = currentWorkspaceId ?? "";
  const { data, startPolling, stopPolling } = useQuery(
    FirstServiceCreationCompletedDocument,
    {
      variables: { ownerId },
      skip: currentWorkspaceId == null,
      fetchPolicy: PRIMED_FETCH_POLICY,
      skipPollAttempt: skipPollWhenHidden,
    },
  );
  const neverCreated = data?.firstServiceCreationCompleted === false;
  const projects = useQuery(ProjectsDocument, {
    variables: { ownerId },
    skip: !neverCreated,
    fetchPolicy: PRIMED_FETCH_POLICY,
  });
  const first =
    neverCreated && !projects.error && !projects.data?.projects?.length;
  // With a project, no new answer could change `first`.
  useConvergingPoll(startPolling, stopPolling, false, poll && first);
  return first;
}
