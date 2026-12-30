import { useEffect, useRef, useState } from "react";
import {
  AccessibilityInfo,
  ActivityIndicator,
  StyleSheet,
  View,
} from "react-native";
import { useIsFocused } from "expo-router";
import { Text } from "@/components/text";
import { Button } from "@/components/button";
import { useTranslations } from "@/common/hooks/use-translations";
import { space, useTheme } from "@/common/theme";
import { SafeActionExecutor, type SafeActionOutcome } from "./executor";
import {
  confirmSafeAction,
  createSafeActionIntent,
  type SafeActionIntent,
  type SafeActionTarget,
} from "./model";
import type { SafeActionDefinition } from "./registry";
import { SafeActionConfirmationDialog } from "./safe-action-dialog";
import { useActionAccess } from "./use-action-access";
import {
  SafeActionFeedbackView,
  type SafeActionFeedbackMessages,
} from "./safe-action-feedback";

export type MobileActionRunResult =
  | { status: "success" }
  | { status: "accepted_unverified" }
  | {
      status: "confirmation_required";
      source: "server";
      confirmation: string;
    }
  | { status: "busy" | "not_allowed" }
  | { status: "timeout" }
  | { status: "error"; error: unknown };

export type MobileActionOption = {
  key: string;
  definition: SafeActionDefinition;
  target: SafeActionTarget;
  label: string;
  /** Already-localized: what else the action changes, said before confirming. */
  warning?: string;
  /**
   * Already-localized reason a PERMITTED action cannot run right now (the
   * server projection's blocking precondition). The option renders disabled
   * with this explanation instead of being absent. Denied actions stay
   * absent — never disabled-with-reason.
   */
  disabledReason?: string;
  /** The decision is being re-read: shown as it was, but not runnable. */
  checking?: boolean;
  /**
   * Calls `accepted` once the server takes the action, when the result is
   * still to come: the dialog closes and the page shows progress instead.
   */
  run: (
    serverConfirmation?: string,
    retryIdentity?: string,
    accepted?: () => void,
  ) => Promise<MobileActionRunResult>;
};

let retrySequence = 0;
function mobileRetryIdentity(): string {
  retrySequence += 1;
  return `mobile-${Date.now().toString(36)}-${retrySequence.toString(36)}`;
}

/** Shared confirmation, single-flight, and honest-result surface for m4. */
export function SafeActionPanel({
  options,
  emptyMessage,
  feedbackMessages,
}: {
  options: MobileActionOption[];
  /** Replaces the "nothing available" line, e.g. when nobody could check. */
  emptyMessage?: string;
  feedbackMessages?: Partial<SafeActionFeedbackMessages>;
}) {
  const { t } = useTranslations();
  const theme = useTheme().colorTheme;
  const executor = useRef(new SafeActionExecutor()).current;
  const access = useActionAccess();
  const binding = useRef<string | null>(null);
  const optionsRef = useRef(options);
  optionsRef.current = options;
  const sequence = useRef(0);
  const viewSequence = sequence.current;
  const [selected, setSelected] = useState<MobileActionOption | null>(null);
  const [intent, setIntent] = useState<SafeActionIntent | null>(null);
  const [serverConfirmation, setServerConfirmation] = useState<string | null>(
    null,
  );
  const [pending, setPending] = useState(false);
  const [accepted, setAccepted] = useState(false);
  const [outcome, setOutcome] = useState<SafeActionOutcome<unknown> | null>(
    null,
  );

  useEffect(() => () => executor.cancelAll(), [executor]);

  function currentOption() {
    if (
      !selected ||
      !binding.current ||
      !access.isCurrent(binding.current, selected.definition.id)
    )
      return undefined;
    return optionsRef.current.find(
      (option) =>
        option.key === selected.key &&
        option.definition.id === selected.definition.id &&
        option.target.kind === selected.target.kind &&
        option.target.id === selected.target.id,
    );
  }

  function closeDialog() {
    sequence.current += 1;
    binding.current = null;
    setIntent(null);
    setSelected(null);
    setServerConfirmation(null);
  }

  // A result outlives the options it came from: the refresh that follows an
  // action changes them. Another identity, workspace or access generation
  // clears everything; a target that is gone only closes a dialog whose action
  // has not been sent.
  useEffect(() => {
    if (!selected || !binding.current) return;
    if (!access.isBound(binding.current)) {
      executor.cancelAll();
      closeDialog();
      setOutcome(null);
      setPending(false);
      setAccepted(false);
    } else if (intent && !pending && !currentOption()) {
      closeDialog();
    }
  });

  function request(option: MobileActionOption) {
    if (option.disabledReason !== undefined || option.checking) return;
    if (!access.isCurrent(access.key, option.definition.id)) return;
    binding.current = access.key;
    sequence.current += 1;
    setSelected({ ...option, target: Object.freeze({ ...option.target }) });
    setServerConfirmation(null);
    setOutcome(null);
    setIntent(
      createSafeActionIntent(
        option.definition,
        option.target,
        access.workspace,
        mobileRetryIdentity,
      ),
    );
  }

  async function confirm() {
    if (!selected || !intent || pending || viewSequence !== sequence.current)
      return;
    const option = currentOption();
    if (!option || option.checking) return;
    // The dialog keeps what the person confirmed while it is sent: the action
    // changes the state that the current text speaks of.
    setSelected({ ...option, target: selected.target });
    const confirmedBinding = binding.current;
    const confirmed = intent.confirmed ? intent : confirmSafeAction(intent);
    setIntent(confirmed);
    setPending(true);
    setAccepted(false);
    const startedSequence = sequence.current;
    try {
      const next = await executor.execute<MobileActionRunResult>(
        confirmed,
        async () => {
          if (
            !confirmedBinding ||
            !access.isCurrent(confirmedBinding, confirmed.actionId)
          ) {
            return { data: { status: "not_allowed" } };
          }
          const result = await option.run(
            serverConfirmation ?? undefined,
            confirmed.retryIdentity,
            () => {
              if (startedSequence !== sequence.current) return;
              setAccepted(true);
              setIntent(null);
            },
          );
          switch (result.status) {
            case "success":
            case "confirmation_required":
              return { data: result };
            case "accepted_unverified":
              return { data: result, feedback: "accepted-unverified" };
            case "timeout":
              throw Object.assign(new Error("action state remains unknown"), {
                name: "TimeoutError",
              });
            case "busy":
            case "not_allowed":
              throw Object.assign(new Error("resource state changed"), {
                statusCode: 409,
              });
            case "error":
              throw result.error;
          }
        },
      );
      if (
        viewSequence !== sequence.current ||
        !confirmedBinding ||
        !access.isBound(confirmedBinding)
      )
        return;
      if (next.status === "succeeded" && isServerConfirmation(next.data)) {
        setServerConfirmation(next.data.confirmation);
        setOutcome(null);
        setIntent(
          createSafeActionIntent(
            selected.definition,
            selected.target,
            intent.workspace,
            mobileRetryIdentity,
          ),
        );
        return;
      }
      setOutcome(next);
      setIntent(null);
    } finally {
      if (viewSequence === sequence.current) {
        setPending(false);
        setAccepted(false);
      }
    }
  }

  const messages: SafeActionFeedbackMessages = {
    success: t("safeActions.feedback.success"),
    "accepted-unverified": t("safeActions.feedback.acceptedUnverified"),
    "authorization-denied": t("safeActions.feedback.authorizationDenied"),
    conflict: t("safeActions.feedback.conflict"),
    "timeout-unknown": t("safeActions.feedback.timeoutUnknown"),
    "audit-pending": t("safeActions.feedback.auditPending"),
    "audit-unavailable": t("safeActions.feedback.auditUnavailable"),
    failed: t("safeActions.feedback.failed"),
    canceled: t("safeActions.feedback.canceled"),
    ...feedbackMessages,
  };

  useAnnouncedReasons(options);
  const blockedOption = options.find(
    (option) => !access.isCurrent(access.key, option.definition.id),
  );
  const blockedReason =
    blockedOption && access.reason(blockedOption.definition.id);
  return (
    <View style={styles.container}>
      {blockedReason ? (
        <Text
          accessibilityRole="alert"
          style={{ color: theme.mutedForeground }}
        >
          {t(blockedReason)}
        </Text>
      ) : null}
      <View style={styles.buttons}>
        {options.length ? (
          options.map((option) => (
            <View key={option.key} style={styles.button}>
              <Button
                type="outline"
                disabled={
                  pending ||
                  option.checking ||
                  option.disabledReason !== undefined ||
                  !access.isCurrent(access.key, option.definition.id)
                }
                accessibilityLabel={option.label}
                onPress={() => request(option)}
              >
                {option.label}
              </Button>
              {option.disabledReason ? (
                <Text
                  accessibilityRole="alert"
                  style={{ color: theme.mutedForeground }}
                >
                  {option.disabledReason}
                </Text>
              ) : null}
            </View>
          ))
        ) : (
          <Text style={{ color: theme.mutedForeground }}>
            {emptyMessage ?? t("safeActions.noneAvailable")}
          </Text>
        )}
      </View>
      <SafeActionConfirmationDialog
        intent={intent}
        pending={pending}
        checking={currentOption()?.checking ?? false}
        title={t("safeActions.title")}
        message={
          serverConfirmation
            ? t("safeActions.serverConfirmation", {
                confirmation: serverConfirmation,
              })
            : t("safeActions.message")
        }
        actionLabel={selected?.label ?? ""}
        warning={(pending ? selected : (currentOption() ?? selected))?.warning}
        workspaceLabel={t("workspace.current")}
        confirmLabel={t("safeActions.confirm")}
        cancelLabel={t("safeActions.cancel")}
        pendingLabel={t("safeActions.pending")}
        onConfirm={() => void confirm()}
        onCancel={closeDialog}
      />
      {accepted ? (
        <View accessibilityLiveRegion="polite" style={styles.progress}>
          <ActivityIndicator color={theme.primary} />
          <Text style={[styles.progressText, { color: theme.mutedForeground }]}>
            {t("safeActions.accepted")}
          </Text>
        </View>
      ) : null}
      <SafeActionFeedbackView
        outcome={outcome}
        messages={messages}
        retryLabel={t("safeActions.refreshFirst")}
        dismissLabel={t("safeActions.dismiss")}
        onRetry={() => undefined}
        onDismiss={() => setOutcome(null)}
      />
    </View>
  );
}

/**
 * Says a reason that comes while the page is open: the role `alert` alone says
 * nothing. A live region would also read the reasons that a page opens with,
 * which are found on the way through it, and iOS has none.
 */
function useAnnouncedReasons(options: MobileActionOption[]) {
  // A page behind another one waits until it is in view.
  const inView = useIsFocused();
  const known = useRef<Set<string>>(null);
  useEffect(() => {
    if (!inView || !options.length) return;
    const reasons = new Set(
      options.flatMap(({ disabledReason }) => disabledReason ?? []),
    );
    const before = known.current;
    known.current = reasons;
    if (!before) return;
    // Once, also when it blocks several actions.
    const added = [...reasons].filter((reason) => !before.has(reason));
    if (added.length)
      AccessibilityInfo.announceForAccessibility(added.join(" "));
  });
}

function isServerConfirmation(
  result: MobileActionRunResult,
): result is Extract<
  MobileActionRunResult,
  { status: "confirmation_required" }
> {
  return result.status === "confirmation_required";
}

const styles = StyleSheet.create({
  container: { gap: space.md },
  buttons: { flexDirection: "row", flexWrap: "wrap", gap: space.sm },
  progress: { flexDirection: "row", alignItems: "center", gap: space.sm },
  progressText: { flexShrink: 1 },
  button: { minWidth: 132, flexGrow: 1, paddingHorizontal: space.sm },
});
