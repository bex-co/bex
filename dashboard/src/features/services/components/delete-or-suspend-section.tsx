import { DeleteServiceRow } from "@/features/services/components/delete-service-row";
import { SuspendServiceRow } from "@/features/services/components/suspend-service-row";
import type { ServiceLifecycleControlProps } from "@/features/services/hooks/use-suspend-service-dialog";

/**
 * The last section of every service's Settings page, as on Render: a bare
 * button group, Delete <Type> then Suspend <Type> (or Resume <Type>), with no
 * card, heading or sentence; only the page's index names it "Delete or
 * suspend" (docs/render-artifacts/service-settings-page.md, w1/m1200). Each
 * button keeps its own dialog and its protected-environment guard.
 */
export function DeleteOrSuspendSection(props: ServiceLifecycleControlProps) {
  return (
    <div data-slot="delete-or-suspend" className="inline-flex flex-wrap gap-4">
      <DeleteServiceRow service={props.service} />
      <SuspendServiceRow {...props} />
    </div>
  );
}
