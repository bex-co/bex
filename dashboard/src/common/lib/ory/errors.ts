import type { UiNode, UiText } from "@ory/client-fetch";

/**
 * Kratos answers a refused call with a machine-readable id — `session_aal2_required`,
 * `session_already_available`, `browser_location_change_required`, … — and that id,
 * not the HTTP status, is what tells the caller what to do next. The SDK throws the
 * raw `Response`, so every caller has to dig the id out of the body; this is the one
 * place that knows how.
 *
 * `redirect_browser_to` rides along because Kratos pairs it with the errors that mean
 * "this flow must continue somewhere else".
 *
 * Read via `clone()`: the body is single-use, and a caller may well look at the same
 * error twice (a retry cascade re-inspects the error it caught).
 */
export async function oryErrorInfo(
  err: unknown,
): Promise<{ id?: string; redirectBrowserTo?: string }> {
  const body = (await errorBody(err)) as {
    error?: { id?: string };
    redirect_browser_to?: string;
  } | null;
  return { id: body?.error?.id, redirectBrowserTo: body?.redirect_browser_to };
}

/** The error a refused submit's flow carries, on a field or on the form, or
 *  null when the answer is no flow. */
export async function oryFlowError(err: unknown): Promise<UiText | null> {
  const body = (await errorBody(err)) as {
    ui?: { nodes?: UiNode[]; messages?: UiText[] };
  } | null;
  const messages = [
    ...(body?.ui?.nodes ?? []).flatMap((node) => node.messages),
    ...(body?.ui?.messages ?? []),
  ];
  return messages.find(({ type }) => type === "error") ?? null;
}

async function errorBody(err: unknown): Promise<unknown> {
  const response = (err as { response?: Response } | null)?.response;
  if (!response) return null;
  try {
    return await response.clone().json();
  } catch {
    return null;
  }
}
