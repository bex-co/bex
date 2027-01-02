import { useEffect } from "react";
import { goToField } from "@/common/lib/go-to-field";

/**
 * Takes the customer to the field that bex-api refused: what names `errorId`
 * as its reason. Once for each `refused`, which is a new object for each
 * refusal, so the same value refused twice takes the focus twice.
 */
export function useGoToRefused(refused: object | null, errorId: string) {
  useEffect(() => {
    if (!refused) return;
    goToField(
      document.querySelector<HTMLElement>(`[aria-describedby~="${errorId}"]`),
    );
  }, [refused, errorId]);
}
