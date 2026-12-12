import type { ReactNode } from "react";
import { useTranslations } from "@/common/hooks/use-translations";
import { dataCenterLabel } from "@/common/lib/data-center";
import { conjunctionList } from "@/common/lib/format/language";
import { withNodes } from "@/common/lib/i18n-placeholder";
import type { BlueprintRegion } from "@/features/blueprints/types";

/**
 * Where the regions a Blueprint plan's file names run (w10/m1021,
 * docs/ADR128-regions-and-data-centers.md): one line per data center the API
 * maps them to, "`region: oregon` and `virginia` in this file run in bex's data
 * center in Falkenstein, Germany." Nothing when the file names no region. The
 * file is accepted as it is; the line only says where its resources run.
 */
export function BlueprintRegionsNote({
  regions,
}: {
  regions: BlueprintRegion[] | undefined;
}) {
  const { t, i18n } = useTranslations();
  if (!regions?.length) return null;
  const byDataCenter = new Map<string, BlueprintRegion[]>();
  for (const r of regions) {
    const group = byDataCenter.get(r.dataCenter.id);
    if (group) group.push(r);
    else byDataCenter.set(r.dataCenter.id, [r]);
  }
  const list = conjunctionList(i18n.language);
  return [...byDataCenter.values()].map((group) => {
    // The first region reads as the file spells it, `region: oregon`.
    let first = true;
    const named: ReactNode[] = list
      .formatToParts(group.map((r) => r.region))
      .map((part, index) => {
        if (part.type !== "element") return part.value;
        const slug = first ? `region: ${part.value}` : part.value;
        first = false;
        return (
          <code
            key={index}
            className="rounded bg-muted px-1 py-0.5 font-mono text-xs"
          >
            {slug}
          </code>
        );
      });
    return (
      <p
        key={group[0].dataCenter.id}
        className="text-sm text-muted-foreground"
        data-testid="blueprint-regions-note"
      >
        {withNodes({ regions: named }, (values) =>
          t("blueprints.regionsDataCenter", {
            ...values,
            dataCenter: dataCenterLabel(group[0].dataCenter, t),
            count: group.length,
          }),
        )}
      </p>
    );
  });
}
