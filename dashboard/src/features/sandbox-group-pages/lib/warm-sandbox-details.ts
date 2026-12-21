import type { ApolloClient } from "@apollo/client";
import { SandboxGroupDocument } from "@/graphql/definitions";

/** A sandbox id as a drawer's `?sandbox=` carries it. */
export const SANDBOX_ID = /^sbx-[0-9a-v]{20}$/;

/**
 * Reads an open drawer's sandbox into the cache useSandboxDetails reads (the
 * same document and variables), for the group page's route loader on a
 * direct load (w1/m757 t009). The SSR pass dehydrates it, so the drawer paints
 * the sandbox itself instead of a frame drawn before anyone knows whether it
 * ended: an ended sandbox's Logs tab opens on its run, whose wider range and
 * Edit custom range took the toolbar a row taller at 390 px than the frame's
 * Live tail, and moved the log panel 44 px down when the read landed.
 *
 * The drawer reads with its group's owner, so this does too: the group read
 * is the layout loader's own (by id alone, shared in flight), and a link from
 * another of the user's workspaces warms the workspace the layout then
 * selects (w1/227).
 */
export async function warmSandboxDetails(
  client: Pick<ApolloClient, "query">,
  id: string,
  sandboxGroupId: string,
): Promise<void> {
  try {
    const { data } = await client.query({
      query: SandboxGroupDocument,
      variables: { id: sandboxGroupId },
      fetchPolicy: "cache-first",
      errorPolicy: "all",
    });
    const ownerId = data?.sandboxGroup?.ownerId;
    if (!ownerId) return;
    const { SandboxDetailsDocument } =
      await import("@/graphql/documents/SandboxDetailsDocument");
    await client.query({
      query: SandboxDetailsDocument,
      variables: { id, ownerId },
      fetchPolicy: "network-only",
      errorPolicy: "all",
    });
  } catch {
    // The drawer reads it itself.
  }
}
