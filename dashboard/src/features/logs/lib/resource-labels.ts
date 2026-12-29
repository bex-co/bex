import { shownName } from "@/common/lib/utils/shown-name";
import { blueprintResourceHref } from "@/features/blueprints/lib/resource-href";
import type { LogResource } from "../types";

/**
 * How a project view's log line names its resource (w3/m505): Render's colored
 * dot and `[name]`, the name linking to the resource's own page (`null` for a
 * type with no page).
 */
export interface LogResourceLabel {
  id: string;
  name: string;
  href: string | null;
}

/** The labels of the resources a page read, keyed by id. */
export function resourceLabels(
  resources: readonly LogResource[] | undefined,
): ReadonlyMap<string, LogResourceLabel> {
  const out = new Map<string, LogResourceLabel>();
  for (const r of resources ?? []) {
    out.set(r.id, {
      id: r.id,
      name: shownName(r.name, r.id),
      // An empty service type is a web service from before types were stored.
      href: blueprintResourceHref(r.type || "web_service", r.id),
    });
  }
  return out;
}
