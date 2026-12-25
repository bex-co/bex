import { StyleSheet, View } from "react-native";
import { Label } from "@/components/label";
import { DashboardCard } from "@/components/dashboard-card";
import { useLargeText } from "@/common/hooks/window-fit";
import { fontSizes, fontWeights, space, useTheme } from "@/common/theme";
import {
  buildUsageGlance,
  type UsageCoverageState,
  type UsageGlance,
  type UsageSummaryWire,
} from "./usage-glance";

export type UsageGlanceCopy = {
  title: string;
  states: Record<UsageCoverageState, string>;
  meter: (kind: string) => string;
  amount: (kind: string, total: number) => string;
  empty: string;
  noEvidence: string;
  through: (timestamp: string) => string;
  degraded: (sources: UsageGlance["degradedSources"]) => string;
  refreshUnavailable: string;
};

/**
 * Presentational read-only card. The owner screen owns the Apollo query and
 * passes its successful (possibly cached) payload so refresh failures cannot
 * erase previously observed totals. Copy is injected by that screen to keep
 * this feature compatible with the shared translation catalog.
 */
export function UsageGlanceCard({
  summary,
  unavailable = false,
  copy,
}: {
  summary: UsageSummaryWire | null | undefined;
  unavailable?: boolean;
  copy: UsageGlanceCopy;
}) {
  const theme = useTheme().colorTheme;
  const largeText = useLargeText();
  const glance = buildUsageGlance({ summary, unavailable });
  const stateColor =
    glance.state === "unavailable"
      ? theme.error
      : glance.state === "partial" ||
          glance.state === "unknown" ||
          glance.refreshUnavailable
        ? theme.warning
        : theme.mutedForeground;

  return (
    <DashboardCard title={copy.title}>
      <View style={[styles.stateRow, largeText && styles.stacked]}>
        <Label style={[styles.period, { color: theme.foreground }]}>
          {glance.period ?? "—"}
        </Label>
        <Label style={[styles.state, { color: stateColor }]}>
          {copy.states[glance.state]}
        </Label>
      </View>

      {glance.totals.length ? (
        <View>
          {glance.totals.map((row) => (
            <View
              key={row.kind}
              style={[
                styles.totalRow,
                largeText && styles.stacked,
                { borderTopColor: theme.border },
              ]}
            >
              <Label
                style={[
                  styles.label,
                  !largeText && styles.labelBeside,
                  { color: theme.mutedForeground },
                ]}
              >
                {copy.meter(row.kind)}
              </Label>
              <Label style={[styles.value, { color: theme.foreground }]}>
                {copy.amount(row.kind, row.total)}
              </Label>
            </View>
          ))}
        </View>
      ) : (
        <Label style={[styles.note, { color: theme.mutedForeground }]}>
          {glance.state === "healthy-empty" ? copy.empty : copy.noEvidence}
        </Label>
      )}

      {glance.through ? (
        <Label style={[styles.note, { color: theme.mutedForeground }]}>
          {copy.through(glance.through)}
        </Label>
      ) : null}
      {glance.degradedSources.length ? (
        <Label style={[styles.note, { color: theme.warning }]}>
          {copy.degraded(glance.degradedSources)}
        </Label>
      ) : null}
      {glance.refreshUnavailable ? (
        <Label
          accessibilityRole="alert"
          style={[styles.note, { color: theme.warning }]}
        >
          {copy.refreshUnavailable}
        </Label>
      ) : null}
    </DashboardCard>
  );
}

const styles = StyleSheet.create({
  stateRow: {
    flexDirection: "row",
    alignItems: "center",
    justifyContent: "space-between",
    gap: space.md,
    paddingBottom: space.sm,
  },
  period: { fontSize: fontSizes.md, fontWeight: fontWeights.medium },
  state: { fontSize: fontSizes.sm, fontWeight: fontWeights.medium },
  totalRow: {
    minHeight: 44,
    flexDirection: "row",
    alignItems: "center",
    justifyContent: "space-between",
    gap: space.md,
    borderTopWidth: StyleSheet.hairlineWidth,
    paddingVertical: space.sm,
  },
  stacked: {
    flexDirection: "column",
    alignItems: "flex-start",
    gap: space.xxs,
  },
  label: { fontSize: fontSizes.sm },
  labelBeside: { flex: 1 },
  value: { fontSize: fontSizes.md, fontWeight: fontWeights.medium },
  note: { fontSize: fontSizes.xs, marginTop: space.sm },
});
