import { StyleSheet, View } from "react-native";
import { DashboardCard } from "@/components/dashboard-card";
import { Label } from "@/components/label";
import { Text } from "@/components/text";
import { useLargeText } from "@/common/hooks/window-fit";
import { fonts, fontSizes, space, useTheme } from "@/common/theme";
import { StatusBadge } from "./status-badge";

export type OverviewDetail = {
  label: string;
  value: string | null | undefined;
  mono?: boolean;
};

/** The state of a service or a datastore, then the facts about it. */
export function OverviewCard({
  title,
  status,
  details,
}: {
  title: string;
  status: string;
  details: OverviewDetail[];
}) {
  const theme = useTheme().colorTheme;
  const largeText = useLargeText();
  return (
    <DashboardCard title={title}>
      <View style={styles.status}>
        <StatusBadge status={status} />
      </View>
      {details.map(({ label, value, mono }) => (
        <View
          key={label}
          style={[
            styles.detail,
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
            {label}
          </Label>
          <Text
            style={[
              styles.value,
              !largeText && styles.valueBeside,
              { color: theme.foreground },
              mono && { fontFamily: fonts.mono },
            ]}
          >
            {value || "—"}
          </Text>
        </View>
      ))}
    </DashboardCard>
  );
}

const styles = StyleSheet.create({
  status: { paddingBottom: space.md },
  detail: {
    flexDirection: "row",
    gap: space.md,
    borderTopWidth: StyleSheet.hairlineWidth,
    paddingVertical: space.sm,
  },
  stacked: { flexDirection: "column", gap: space.xxs },
  label: { fontSize: fontSizes.sm },
  labelBeside: { maxWidth: "45%" },
  value: { fontSize: fontSizes.sm },
  valueBeside: { flex: 1, textAlign: "right" },
});
