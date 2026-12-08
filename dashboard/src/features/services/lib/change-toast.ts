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
 * What a change starts, as its toast names it: a deploy or a build of the
 * service or build source changed (Render's `bt`), or a deploy of each
 * service an environment group is linked to (`Lt`, w4/801).
 */
export type ChangeTriggers = DeployChoice["triggers"] | "linkedDeploys";

const TRIGGERING = {
  deploy: "envGroups.triggeringDeploy",
  build: "envGroups.triggeringBuild",
  linkedDeploys: "envGroups.triggeringLinkedDeploys",
} as const;

const NOT_TRIGGERED = {
  deploy: "envGroups.deployNotTriggered",
  build: "envGroups.buildNotTriggered",
  linkedDeploys: "envGroups.linkedDeploysNotTriggered",
} as const;

/**
 * Render's toast after a change whose choice may start a deploy or build: a
 * link or unlink (`Epe`, `Ope`, w4/777) and a service's or build source's
 * Environment save (`Rce`, w4/793), in its `index` chunk, and an environment
 * group's save (`Lt` in `VariablesActionButtons`, w4/801). `title` says what
 * changed ("Linked shared to this web service.", "Updated environment
 * variables for this environment group.").
 *
 * - `refusal` set: the change stood but bex-api refused the deploy or build
 *   the choice asked for ("" when it gave no reason). Render warns, until
 *   dismissed, "We weren't able to trigger a <deploy|build>. <reason>",
 *   "deploy" when the choice's label names neither, or for a group "We
 *   weren't able to trigger one or more deploys. <reason>".
 * - Otherwise Render's success toast, with "Triggering a <deploy|build>."
 *   (a group's "Triggering a deploy for each linked resource.") when
 *   `triggers` names what the change started.
 */
export function toastChange(
  t: Translate,
  title: string,
  triggers: ChangeTriggers,
  refusal: string | null,
) {
  if (refusal != null) {
    toast.warning(title, {
      description: t(NOT_TRIGGERED[triggers ?? "deploy"], {
        reason: refusalSentence(refusal),
      }).trim(),
      ...UNTIL_DISMISSED,
    });
    return;
  }
  toast.success(title, {
    description: triggers ? t(TRIGGERING[triggers]) : undefined,
  });
}
