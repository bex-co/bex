import { useState } from "react";
import { flushSync } from "react-dom";
import { firstBlankEnvRow } from "@/features/services/lib/create-service-input";
import type { EnvVarEntry } from "@/features/services/hooks/use-create-service";

/**
 * Render's create forms refuse a variable row with no key beside other rows
 * once submitted: the key reads `Required` and the form scrolls to it
 * (w4/776). `admits()` is the first thing a create page's submit asks; it
 * answers false, and marks and focuses the first such Key field, when the
 * create must wait. From then on the editor marks every such row as it is
 * edited, as Render's form revalidates after a submit. `id` is the one the
 * page gives `CreateEnvVarEditor`. `blocking` says whether a row is marked
 * now, for a page that must open the card holding the editor.
 */
export function useBlankEnvRowCheck(id: string, rows: EnvVarEntry[]) {
  const [showRequired, setShowRequired] = useState(false);
  function admits(): boolean {
    const blank = firstBlankEnvRow(rows);
    if (blank < 0) return true;
    // Rendered before the focus, so a card the mark opens holds the field.
    flushSync(() => setShowRequired(true));
    const field = document.getElementById(`${id}-${blank}-key`);
    field?.scrollIntoView?.({ block: "center" });
    field?.focus({ preventScroll: true });
    return false;
  }
  return {
    showRequired,
    blocking: showRequired && firstBlankEnvRow(rows) >= 0,
    admits,
  };
}
