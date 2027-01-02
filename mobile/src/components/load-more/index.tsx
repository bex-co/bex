import { useState } from "react";
import { StyleSheet, View, type StyleProp, type ViewStyle } from "react-native";
import { Button } from "@/components/button";
import { Label } from "@/components/label";
import { useAnnounced } from "@/common/hooks/use-announced";
import { useTranslations } from "@/common/hooks/use-translations";
import { fontSizes, space, useTheme } from "@/common/theme";

/**
 * The button below a list that reads the entries after the last one. When they
 * could not be read it says so, and stays to try again.
 */
export function LoadMore({
  label,
  loading,
  disabled,
  load,
  style,
}: {
  label: string;
  loading: boolean;
  disabled?: boolean;
  load: () => Promise<void>;
  style?: StyleProp<ViewStyle>;
}) {
  const { t } = useTranslations();
  const theme = useTheme().colorTheme;
  const [failed, setFailed] = useState(false);
  useAnnounced([failed && t("common.olderNotLoaded")]);

  function press() {
    setFailed(false);
    load().catch(() => setFailed(true));
  }

  return (
    <View style={[styles.container, style]}>
      {failed ? (
        <Label
          accessibilityRole="alert"
          style={[styles.failed, { color: theme.warning }]}
        >
          {t("common.olderNotLoaded")}
        </Label>
      ) : null}
      <Button
        type="outline"
        loading={loading}
        disabled={disabled}
        onPress={press}
        accessibilityLabel={label}
      >
        {label}
      </Button>
    </View>
  );
}

const styles = StyleSheet.create({
  container: { gap: space.sm },
  failed: { fontSize: fontSizes.sm },
});
