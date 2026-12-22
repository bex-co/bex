import { ServerDocument } from "@/graphql/definitions";
import type { RouterContext } from "@/common/types/router-context";
import {
  NO_PERMISSION_CARD_ACTIONS,
  serviceSettingsSections,
} from "./settings-sections";

/**
 * Reads a service's action decisions before its Settings page mounts, where
 * the page has a section they can turn into Render's no-permission card
 * (w1/302): a card is far shorter than the rows, so one that arrived after the
 * page would move every section below it. cache-first: the service header's
 * checks keep the answer current, and the page asks again itself. Best effort:
 * without an answer the page draws the rows held until its own.
 */
export async function prefetchServiceSettings(
  client: RouterContext["client"],
  serviceId: string,
): Promise<void> {
  try {
    // The service layout's loader reads it too.
    const { data } = await client.query({
      query: ServerDocument,
      variables: { id: serviceId },
      fetchPolicy: "cache-first",
      errorPolicy: "all",
    });
    const service = data?.server;
    if (!service?.id || !service.ownerId || !service.type) return;
    const decided = serviceSettingsSections({
      type: service.type,
      repo: service.repo,
    }).some((section) => NO_PERMISSION_CARD_ACTIONS[section]);
    if (!decided) return;
    const { ServerActionsDocument } =
      await import("@/graphql/documents/ServerActionsDocument");
    await client.query({
      query: ServerActionsDocument,
      variables: { id: service.id, ownerId: service.ownerId },
      fetchPolicy: "cache-first",
      errorPolicy: "none",
    });
  } catch {
    // The page's own check answers, or says it could not.
  }
}
