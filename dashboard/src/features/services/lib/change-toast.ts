import { toast } from "sonner";
import type { Translate } from "@/common/hooks/use-translations";
import { refusalSentence } from "@/common/lib/graphql-error";
import type { DeployChoice } from "@/features/services/lib/deploy-choices";

/** Render's warnings stay until dismissed (`autoDismiss: false`). */
export const UNTIL_DISMISSED = {
  duration: Infinity,
  closeButton: true,
} as const;

/**
 * Render's toast after a change to a service or build source whose choice may
 * start a deploy or build: a link or unlink (`Epe`, `Ope`, w4/777) and an
 * Environment save (`Rce`, w4/793), in its `index` chunk. `title` says what
 * changed ("Linked shared to this web service.", "Updated environment
 * variables for this web service.").
 *
 * - `refusal` set: the change stood but bex-api refused the deploy or build
 *   the choice asked for ("" when it gave no reason). Render warns, until
 *   dismissed, "We weren't able to trigger a <deploy|build>. <reason>",
 *   "deploy" when the choice's label names neither.
 * - Otherwise Render's success toast, with "Triggering a <deploy|build>."
 *   when `triggers` names what the change started.
 */
export function toastChange(
  t: Translate,
  title: string,
  triggers: DeployChoice["triggers"],
  refusal: string | null,
) {
  if (refusal != null) {
    toast.warning(title, {
      description: t(
        triggers === "build"
          ? "envGroups.buildNotTriggered"
          : "envGroups.deployNotTriggered",
        { reason: refusalSentence(refusal) },
      ).trim(),
      ...UNTIL_DISMISSED,
    });
    return;
  }
  toast.success(title, {
    description: triggers
      ? t(
          triggers === "build"
            ? "envGroups.triggeringBuild"
            : "envGroups.triggeringDeploy",
        )
      : undefined,
  });
}
