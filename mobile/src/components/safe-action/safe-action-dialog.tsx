import { NavigationBar } from "expo-navigation-bar";
import {
  ActivityIndicator,
  Pressable,
  ScrollView,
  StyleSheet,
  View,
} from "react-native";
import { SafeAreaView } from "react-native-safe-area-context";
import { CARD_INSET, Label } from "@/components/label";
import { Modal } from "@/components/modal";
import { Text } from "@/components/text";
import { usePageOpened } from "@/common/hooks/use-page-opened";
import { fontSizes, fontWeights, space, useTheme } from "@/common/theme";
import type { ColorTheme } from "@/types/theme-props";
import type { SafeActionIntent } from "./model";

export interface SafeActionConfirmationDialogProps {
  intent: SafeActionIntent | null;
  pending: boolean;
  /** The decisions behind the action are being re-read: wait to confirm. */
  checking?: boolean;
  title: string;
  message: string;
  actionLabel: string;
  /** What else the action changes. */
  warning?: string;
  /** The word for "Workspace", before the name of the intent's own. */
  workspaceLabel: string;
  confirmLabel: string;
  cancelLabel: string;
  pendingLabel: string;
  onConfirm: () => void;
  onCancel: () => void;
}

const stylesFor = (theme: ColorTheme) =>
  StyleSheet.create({
    overlay: {
      flex: 1,
      justifyContent: "center",
      padding: space.lg,
      backgroundColor: theme.overlay,
    },
    card: {
      flexShrink: 1,
      gap: space.md,
      padding: space.lg,
      borderRadius: space.md,
      backgroundColor: theme.card,
    },
    body: { flexGrow: 0 },
    bodyContent: { gap: space.md },
    title: {
      color: theme.foreground,
      fontSize: fontSizes.xl,
      fontWeight: fontWeights.medium,
    },
    message: { color: theme.mutedForeground, fontSize: fontSizes.md },
    binding: {
      gap: space.xs,
      padding: space.md,
      borderWidth: StyleSheet.hairlineWidth,
      borderColor: theme.border,
      borderRadius: space.sm,
      backgroundColor: theme.primaryMuted,
    },
    bindingText: {
      color: theme.foreground,
      fontSize: fontSizes.md,
      fontWeight: fontWeights.medium,
    },
    warning: {
      padding: space.md,
      borderWidth: 1,
      borderColor: theme.warning,
      borderRadius: space.sm,
    },
    warningText: { color: theme.foreground, fontSize: fontSizes.md },
    // Side by side while both texts fit on a line, else one below the other.
    buttons: { flexDirection: "row", flexWrap: "wrap", gap: space.sm },
    button: {
      flexGrow: 1,
      minWidth: "40%",
      minHeight: 44,
      alignItems: "center",
      justifyContent: "center",
      borderRadius: space.sm,
      borderWidth: 1,
      borderColor: theme.border,
    },
    confirm: { borderColor: theme.primary, backgroundColor: theme.primary },
    disabled: { opacity: 0.55 },
    cancelText: { color: theme.foreground, fontSize: fontSizes.lg },
    confirmText: { color: theme.white, fontSize: fontSizes.lg },
    pending: { flexDirection: "row", alignItems: "center", gap: space.sm },
  });

/**
 * Confirmation is visibly and structurally bound to action and target, and
 * names the workspace. The text scrolls when it does not fit, so large text
 * never puts a button out of reach.
 * A page that opens cancels it unless it is sending: its own page is then
 * covered and no longer checks the action, so it could not be confirmed.
 * All copy is supplied by the feature through translations.
 */
export function SafeActionConfirmationDialog({
  intent,
  pending,
  checking = false,
  title,
  message,
  actionLabel,
  warning,
  workspaceLabel,
  confirmLabel,
  cancelLabel,
  pendingLabel,
  onConfirm,
  onCancel,
}: SafeActionConfirmationDialogProps) {
  const theme = useTheme().colorTheme;
  const styles = stylesFor(theme);
  usePageOpened(() => {
    if (intent && !pending) onCancel();
  });
  if (!intent) return null;

  return (
    <Modal
      visible
      transparent
      animationType="fade"
      onRequestClose={pending ? undefined : onCancel}
    >
      {/* The overlay is dark in both schemes, and Android's buttons are over it. */}
      <NavigationBar style="light" />
      <SafeAreaView style={styles.overlay}>
        <View style={styles.card}>
          <ScrollView
            alwaysBounceVertical={false}
            style={styles.body}
            contentContainerStyle={styles.bodyContent}
            indicatorStyle={theme.isDark ? "white" : "default"}
          >
            <Label accessibilityRole="header" style={styles.title}>
              {title}
            </Label>
            <Text style={styles.message}>{message}</Text>
            <View style={styles.binding}>
              <Label
                inset={CARD_INSET + 2 * space.md}
                style={styles.bindingText}
              >
                {actionLabel}
              </Label>
              <Text style={styles.bindingText}>{intent.target.label}</Text>
              {intent.target.details?.map((line) => (
                <Text key={line} style={styles.message}>
                  {line}
                </Text>
              ))}
              <Text style={styles.message}>
                {`${workspaceLabel}: ${intent.workspace}`}
              </Text>
            </View>
            {warning ? (
              <View style={styles.warning}>
                <Text style={styles.warningText}>{warning}</Text>
              </View>
            ) : null}
          </ScrollView>
          <View style={styles.buttons}>
            <Pressable
              accessibilityRole="button"
              accessibilityLabel={cancelLabel}
              accessibilityState={{ disabled: pending }}
              disabled={pending}
              onPress={onCancel}
              style={[styles.button, pending && styles.disabled]}
            >
              <Label style={styles.cancelText}>{cancelLabel}</Label>
            </Pressable>
            <Pressable
              accessibilityRole="button"
              accessibilityLabel={pending ? pendingLabel : confirmLabel}
              accessibilityState={{
                busy: pending || checking,
                disabled: pending || checking,
              }}
              disabled={pending || checking}
              onPress={onConfirm}
              style={[
                styles.button,
                styles.confirm,
                (pending || checking) && styles.disabled,
              ]}
            >
              {pending ? (
                <View style={styles.pending}>
                  <ActivityIndicator color={theme.white} />
                  <Label style={styles.confirmText}>{pendingLabel}</Label>
                </View>
              ) : (
                <Label style={styles.confirmText}>{confirmLabel}</Label>
              )}
            </Pressable>
          </View>
        </View>
      </SafeAreaView>
    </Modal>
  );
}
