import type { en } from "@/i18n";
import { ownValue } from "@/common/lib/own-value";

/**
 * Where a resource runs, as bex-api serves it (GraphQL `DataCenter`,
 * docs/ADR128-regions-and-data-centers.md). Every Render region a resource
 * names maps to one; the dashboard shows the data center, not the region
 * (w10/m1021).
 */
export interface DataCenterRef {
  id: string;
  name: string;
}

/**
 * The catalog's data center ids (lego/types/datacenters) mapped to their
 * display names in the dashboard language. The API names a data center in
 * English; an id this dashboard does not know shows that name, so a new
 * catalog row appears without a dashboard release.
 */
const DATA_CENTER_LABEL: Record<string, keyof typeof en> = {
  fsn1: "common.dataCenterFsn1",
};

/** A data center's display name, "Falkenstein, Germany" in English. */
export function dataCenterLabel(
  dataCenter: DataCenterRef,
  t: (key: keyof typeof en) => string,
): string {
  const key = ownValue(DATA_CENTER_LABEL, dataCenter.id);
  return key ? t(key) : dataCenter.name;
}

/** The wire's `dataCenter` as a view keeps it, without its `__typename`. */
export function toDataCenterRef(
  dataCenter: { id: string; name: string } | null | undefined,
): DataCenterRef | null {
  return dataCenter ? { id: dataCenter.id, name: dataCenter.name } : null;
}
