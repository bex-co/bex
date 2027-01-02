import { en } from "../translations/en";
import type { Translate } from "./vocabulary";

/**
 * Where a resource runs, in the chosen language, as on the dashboard
 * (docs/ADR128-regions-and-data-centers.md D7). A data center this app does not
 * know keeps the server's English name. The API's `region` is a Render name
 * kept for Render's tools, and no place: no screen shows it.
 */
export function dataCenterName(
  t: Translate,
  dataCenter: { id: string; name: string } | null | undefined,
): string | undefined {
  if (!dataCenter) return undefined;
  return Object.hasOwn(en.dataCenter.names, dataCenter.id)
    ? t(`dataCenter.names.${dataCenter.id}`)
    : dataCenter.name;
}
