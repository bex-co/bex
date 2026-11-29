import { createFileRoute } from "@tanstack/react-router";
import { KeyValuePlanSkeleton } from "@/common/components/route-skeletons";
import { KeyValuePlanPage } from "@/features/keyvalue/pages/key-value-plan-page";

/**
 * A Key Value instance's full-page plan chooser, Render's `/r/<id>/plan`
 * (w3/127, docs/render-artifacts/key-value.md § Pages). No sidebar entry and
 * no head of its own: Render's title map names `/plan` null, so the instance's
 * `<name> ・ Key Value` title stays (as cron's `/plan`, w3/105).
 */
export const Route = createFileRoute("/keyvalue/$keyValueId/plan")({
  component: KeyValuePlanPage,
  pendingComponent: KeyValuePlanSkeleton,
});
