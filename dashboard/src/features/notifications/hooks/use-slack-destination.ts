import { useCallback, useState } from "react";
import { useMutation } from "@apollo/client/react";
import {
  OwnerNotificationSettingsDocument,
  RemoveSlackAuthDocument,
  SlackAuthDocument,
} from "@/graphql/definitions";

export interface UseSlackDestinationResult {
  /** Sends the browser to Slack's consent screen; throws when it cannot. */
  connect: () => Promise<void>;
  /** Removes the workspace's Slack connection; throws when it cannot. */
  disconnect: () => Promise<void>;
  busy: boolean;
}

/**
 * Connect Slack and its undo for one workspace (w6/m1034): Render's `slackAuth`
 * and `removeSlackAuth`. Connecting leaves the page for Slack in the same tab
 * (the card holds no unsaved input worth a second tab) and Slack's answer comes
 * back through bex-api's callback, which redirects to Workspace Settings with
 * a result flag. A disconnect refetches the owner settings, so the card drops
 * the channel and every service page reads `slackEnabled: false`.
 */
export function useSlackDestination(
  ownerId: string,
): UseSlackDestinationResult {
  const [start, { loading: starting }] = useMutation(SlackAuthDocument);
  const [remove, { loading: removing }] = useMutation(RemoveSlackAuthDocument, {
    refetchQueries: [
      { query: OwnerNotificationSettingsDocument, variables: { ownerId } },
    ],
    awaitRefetchQueries: true,
  });
  const [leaving, setLeaving] = useState(false);

  const connect = useCallback(async () => {
    const result = await start({ variables: { ownerId } });
    const url = result.data?.slackAuth.authorizeUrl;
    if (!url) throw new Error("slackAuth returned no URL");
    setLeaving(true);
    window.location.assign(url);
  }, [start, ownerId]);

  const disconnect = useCallback(async () => {
    await remove({ variables: { ownerId } });
  }, [remove, ownerId]);

  return { connect, disconnect, busy: starting || removing || leaving };
}
