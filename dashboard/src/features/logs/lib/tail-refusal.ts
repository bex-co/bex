import type { Translate } from "@/common/hooks/use-translations";

/** bex-api's answer to a live tail it will not serve. */
export interface TailRefusal {
  status: number;
  /** The server's own words, "" when it sent none. */
  message: string;
}

/**
 * Why bex-api answered a subscription with no stream, or null when trying
 * again may mend it: a 408, a 429, a 5xx, a failed request, or a stream after
 * all. An `EventSource` hides that answer, so this asks the same URL once more
 * and drops the stream if one opens.
 */
export async function readTailRefusal(
  url: string,
  signal: AbortSignal,
): Promise<TailRefusal | null> {
  try {
    const response = await fetch(url, {
      credentials: "include",
      headers: { Accept: "text/event-stream" },
      cache: "no-store",
      signal,
    });
    const { status } = response;
    if (status < 400 || status >= 500 || status === 408 || status === 429) {
      await response.body?.cancel();
      return null;
    }
    const body: unknown = await response.json().catch(() => null);
    const message = (body as { message?: unknown } | null)?.message;
    return { status, message: typeof message === "string" ? message : "" };
  } catch {
    return null;
  }
}

/** What a view says over a tail that dropped: it is reconnecting, or why it
 *  stopped, in a failed log read's words (`logReadFailure`) where it has them. */
export function streamDisconnectedText(
  refusal: TailRefusal | undefined,
  t: Translate,
): string {
  if (!refusal) return t("logs.disconnected");
  const reason =
    refusal.status === 403
      ? t("logs.errorForbidden")
      : refusal.status === 404
        ? t("logs.errorNotFound")
        : refusal.message || t("logs.errorBody");
  return t("logs.tailRefused", { reason });
}
