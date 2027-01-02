import { useState } from "react";
import { useGoToRefused } from "@/common/hooks/use-go-to-refused";

/** What a form sent and bex-api refused, since another one has the name. A
 *  new object for each refusal (`useGoToRefused`). */
export interface TakenName {
  name: string;
  /** The workspace it is taken in, where the form has a choice of one. */
  ownerId?: string;
}

/**
 * Whether the form still holds the name that the last submit was refused for,
 * which its field then says instead of a toast (w3-routine/402), as Render's
 * do. Each refusal takes the focus to the field. It holds no button: the next
 * press asks again, since the other one may be gone by then.
 */
export function useTakenName({
  refused,
  name,
  ownerId,
  errorId,
}: TakenName & {
  /** Null from the next submit on. */
  refused: TakenName | null;
  errorId: string;
}): boolean {
  // A dialog that opens again starts afresh: the page may keep the refusal.
  const [before] = useState(refused);
  const own = refused === before ? null : refused;
  useGoToRefused(own, errorId);
  return own !== null && own.name === name && own.ownerId === ownerId;
}
