import { outcomeUnknownMessage } from "@/common/lib/graphql-error";

/** A revoke that was neither refused nor confirmed: it may have gone through. */
class RevokeUnconfirmedError extends Error {}

/**
 * Posts a revoke to one of the dashboard's own server routes
 * (`/api/connected-agents`, `/api/sessions`), and throws unless it went
 * through. They answer 504 when nobody knows.
 */
export async function postRevoke(url: string, body: object): Promise<void> {
  const res = await fetch(url, {
    method: "POST",
    headers: { "content-type": "application/json" },
    body: JSON.stringify(body),
  });
  if (res.status === 504) throw new RevokeUnconfirmedError();
  if (!res.ok) throw new Error("revoke failed");
}

/** What a failed revoke's toast says: `refused`, unless nobody knows. */
export function revokeFailure(err: unknown, refused: string): string {
  return err instanceof RevokeUnconfirmedError
    ? outcomeUnknownMessage()
    : refused;
}
