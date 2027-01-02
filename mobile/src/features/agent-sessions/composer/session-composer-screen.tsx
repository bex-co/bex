import { ScreenToolbar } from "@/components/screen-toolbar";
import { useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { randomUUID } from "expo-crypto";
import { useMutation, useQuery } from "@apollo/client/react";
import {
  ActivityIndicator,
  KeyboardAvoidingView,
  Linking,
  Pressable,
  ScrollView,
  StyleSheet,
  View,
  type StyleProp,
  type ViewStyle,
} from "react-native";
import { Text } from "@/components/text";
import { TextInput } from "@/components/text-input";
import { SafeAreaView } from "@/components/safe-area-view";
import { Icon } from "@/components/icon";
import { Button } from "@/components/button";
import { DashboardCard } from "@/components/dashboard-card";
import { Label } from "@/components/label";
import { Modal } from "@/components/modal";
import { Picker } from "@/components/picker";
import { SearchableListModal } from "@/components/searchable-list";
import {
  SafeActionConfirmationDialog,
  SafeActionFeedbackView,
  defineSafeAction,
  useSafeAction,
  type SafeActionFeedbackMessages,
} from "@/components/safe-action";
import { useAuth } from "@/features/auth/auth-provider";
import { useWorkspace } from "@/features/workspaces/workspace-provider";
import { refetchUnlessSkipped } from "@/common/apollo/refetch-unless-skipped";
import { useLastAnswer } from "@/common/apollo/use-last-answer";
import {
  useForegroundPollInterval,
  useScreenRecovery,
} from "@/common/hooks/use-recovery";
import { useAnnounced } from "@/common/hooks/use-announced";
import { usePageOpened } from "@/common/hooks/use-page-opened";
import { useTranslations } from "@/common/hooks/use-translations";
import { FILLS_ROW, useShortWindow } from "@/common/hooks/window-fit";
import { useCapabilities } from "@/features/capabilities/capabilities-provider";
import { useAccessReturn } from "@/features/capabilities/use-access-return";
import { useHeldAccess } from "@/features/capabilities/use-held-access";
import { openPage } from "@/features/navigation/open-page";
import {
  fontSizes,
  fontWeights,
  gutter,
  space,
  useTheme,
} from "@/common/theme";
import type { ColorTheme } from "@/types/theme-props";
import {
  MobileAgentReposDocument,
  MobileAgentSessionCapabilitiesDocument,
  MobileCreateAgentSessionDocument,
} from "@/generated-graphql";
import {
  buildCreateVariables,
  canSubmit,
  keyedCreate,
  modelControl,
  sentChoice,
  shortModel,
  templateControl,
  templateLabel,
  type ComposerFields,
  type KeyedCreateVariables,
} from "./compose";
import {
  loadRepoFrequency,
  rankRepos,
  recordRepoUse,
  repoFrequencyKey,
  type RepoFrequency,
} from "./repo-frequency";
import { isGitHubUrl } from "../detail/github-links";

const createAgentSession = defineSafeAction(
  "create-agent-session",
  "agent-session",
);

// Only open an https://github.com/ target, never an arbitrary URL a readiness
// payload might smuggle in (shared guard with the detail draft-PR link).
function openGitHub(url: string | null | undefined): void {
  if (isGitHubUrl(url)) void Linking.openURL(url!);
}

// The bare repo name (last path segment) for the compact pill; the full
// owner/name still submits and drives selection.
function shortRepo(full: string): string {
  const parts = full.split("/");
  return parts[parts.length - 1] || full;
}

// The most that fits the fixed height of a pill.
const PILL_MAX_SCALE = 1.6;
// The most that leaves the task a line above the keyboard.
const NOTE_MAX_SCALE = 1.3;

type OpenPicker = "repo" | "agent" | "model" | "sandbox" | null;

export function SessionComposer({ onClose }: { onClose: () => void }) {
  const { t, language } = useTranslations();
  const theme = useTheme().colorTheme;
  const shortWindow = useShortWindow();
  const { selected } = useWorkspace();
  const ownerId = selected?.id ?? "";
  const { state: auth } = useAuth();
  const sessionId = auth.status === "signedIn" ? auth.session.sessionId : "";
  const repoUses = repoFrequencyKey(sessionId, ownerId);

  // The setup needs can_operate, the repository list can_create. An open
  // composer keeps both answers, and its text, while access is checked again.
  const operate = useHeldAccess("can_operate");
  const create = useHeldAccess("can_create");
  const inView = useForegroundPollInterval() > 0;
  const capabilities = useQuery(MobileAgentSessionCapabilitiesDocument, {
    variables: { ownerId },
    skip: !selected || !operate.open,
    fetchPolicy: "cache-and-network",
    errorPolicy: "all",
  });
  const repos = useQuery(MobileAgentReposDocument, {
    variables: { ownerId },
    skip: !selected || !create.open,
    fetchPolicy: "cache-and-network",
    errorPolicy: "all",
  });
  const refreshSetup = () =>
    refetchUnlessSkipped(!operate.active, () => capabilities.refetch());
  const refreshRepos = () =>
    refetchUnlessSkipped(!create.active, () => repos.refetch());
  const recovery = useScreenRecovery({
    query: capabilities,
    attempt: async () =>
      void (await Promise.all([refreshSetup(), refreshRepos()])),
  });
  useAccessReturn(operate, inView, refreshSetup);
  useAccessReturn(create, inView, refreshRepos);
  const access = useCapabilities();
  const readAgain = () => {
    // Nothing is read until access is confirmed, and the page that says so is
    // behind this one.
    if (!operate.active || !create.active) void access.retry();
    void recovery.manualRetry();
  };
  const readingAgain = recovery.pulling || access.rechecking;
  const [createSession] = useMutation(MobileCreateAgentSessionDocument);

  // A failed re-read must not take the form away.
  const setup = useLastAnswer(capabilities);
  const repoRead = useLastAnswer(repos);
  const caps = setup.data?.agentSessionCapabilities;
  const agents = caps?.agents ?? [];
  const ready = caps?.ready ?? false;
  const enabled = caps?.enabled ?? false;

  const [fields, setFields] = useState<ComposerFields>({
    repo: "",
    prompt: "",
    agent: "",
    model: "",
    template: "",
  });
  const [agentTouched, setAgentTouched] = useState(false);
  const [createdId, setCreatedId] = useState<string | null>(null);
  const [openPicker, setOpenPicker] = useState<OpenPicker>(null);
  // Null until the stored uses are read.
  const [repoFreq, setRepoFreq] = useState<RepoFrequency | null>(null);
  const set = (patch: Partial<ComposerFields>) =>
    setFields((prev) => ({ ...prev, ...patch }));
  // iOS cannot take down a modal together with the list that is open on it.
  usePageOpened(() => {
    if (!fields.prompt && openPicker === null) onClose();
  });

  const readRepos = repoRead.data?.repos;
  const repoNames = useMemo(
    () => (readRepos ?? []).flatMap((repo) => repo?.fullName ?? []),
    [readRepos],
  );

  // Select a repo by name (shared by the quick pills and the full picker).
  // The working branch is derived from the task at submit (bex-agent/*).
  const selectRepo = (fullName: string) => {
    set({ repo: fullName });
  };

  // Load this workspace's recorded repo usage for the quick-select pills.
  useEffect(() => {
    let active = true;
    void loadRepoFrequency(repoUses).then((freq) => {
      if (active) setRepoFreq(freq);
    });
    return () => {
      active = false;
    };
  }, [repoUses]);

  // Up to four most-used repos (recency breaks ties), filled from the list so
  // the row is useful before any history exists.
  const quickRepos = useMemo(
    () => (repoFreq ? rankRepos(repoFreq, repoNames, 4) : []),
    [repoFreq, repoNames],
  );

  // Prefill the most used repo and the first agent so the composer is a
  // single "ask + send" flow; both remain one tap away from a different pick,
  // which is never replaced.
  useEffect(() => {
    if (!ready) return;
    setFields((prev) => {
      let next = prev;
      if (!prev.repo && quickRepos.length) {
        next = { ...next, repo: quickRepos[0] };
      }
      if (!prev.agent && agents.length) {
        next = { ...next, agent: agents[0].id };
      }
      return next;
    });
  }, [ready, quickRepos, agents]);

  const modelChoice = modelControl(
    agents.find((a) => a.id === fields.agent),
    fields.model,
  );
  // The sandbox the session runs on (w10/m519): the workspace default until
  // another listed template is picked. Every name and size is the read's.
  const sandboxChoice = templateControl(caps, fields.template);
  const sandboxLabel = (name: string) =>
    templateLabel(name, caps?.templates ?? [], language, (parts) =>
      t("agentSessions.composer.sandboxOption", parts),
    );

  const lastCreate = useRef<KeyedCreateVariables | null>(null);
  const submit = useSafeAction<{ id: string }>({
    operation: async () => {
      lastCreate.current = keyedCreate(
        lastCreate.current,
        buildCreateVariables(ownerId, {
          ...fields,
          model: sentChoice(modelChoice),
          template: sentChoice(sandboxChoice),
        }),
        randomUUID,
      );
      const result = await createSession({ variables: lastCreate.current });
      const id = result.data?.createAgentSession?.id ?? null;
      if (!id) throw new Error("no session id");
      setCreatedId(id);
      void recordRepoUse(repoUses, fields.repo).then(setRepoFreq);
      return { data: { id } };
    },
  });

  const canGo =
    canSubmit({ fields, ready, submitting: submit.pending }) &&
    createdId === null;

  const onSubmit = () => {
    if (!canGo) return;
    submit.requestConfirmation(createAgentSession, {
      kind: "agent-session",
      id: fields.repo,
      label: fields.repo,
    });
  };

  const feedbackMessages: SafeActionFeedbackMessages = {
    success: t("safeActions.feedback.success"),
    "accepted-unverified": t("safeActions.feedback.acceptedUnverified"),
    "authorization-denied": t("safeActions.feedback.authorizationDenied"),
    conflict: t("safeActions.feedback.conflict"),
    "timeout-unknown": t("safeActions.feedback.timeoutUnknown"),
    "audit-pending": t("safeActions.feedback.auditPending"),
    "audit-unavailable": t("safeActions.feedback.auditUnavailable"),
    failed: t("safeActions.feedback.failed"),
    canceled: t("safeActions.feedback.canceled"),
  };

  const loadingCaps =
    !caps && !setup.error && (capabilities.loading || !operate.open);
  const composing = enabled && ready && !createdId;
  // Why there is no repository to choose; null while they are read, too.
  const noRepoNote =
    repoRead.error && !readRepos
      ? t("agentSessions.composer.reposError")
      : repoRead.data && repoNames.length === 0
        ? t("agentSessions.composer.noRepos")
        : null;
  const note =
    noRepoNote ??
    (setup.error || repoRead.error
      ? t("agentSessions.composer.refreshError")
      : null);

  // A failed create is said by the view that shows it.
  useAnnounced([
    createdId && t("agentSessions.composer.submitted"),
    !caps && !loadingCaps && t("agentSessions.composer.setupError"),
    composing && note,
  ]);

  const agentLabel = !agentTouched
    ? t("agentSessions.composer.agentAuto")
    : (agents.find((a) => a.id === fields.agent)?.label ??
      t("agentSessions.composer.agentAuto"));

  return (
    <Modal animationType="slide" onRequestClose={onClose}>
      <SafeAreaView
        style={[styles.safe, { backgroundColor: theme.background }]}
      >
        <ScreenToolbar
          title={t("agentSessions.composer.title")}
          left={
            <Pressable
              accessibilityRole="button"
              accessibilityLabel={t("agentSessions.composer.close")}
              onPress={onClose}
              hitSlop={8}
              style={styles.headerSide}
            >
              <Icon name="close" size={24} color={theme.foreground} />
            </Pressable>
          }
          right={
            composing ? (
              <Pressable
                accessibilityRole="button"
                accessibilityLabel={t("agentSessions.composer.submit")}
                accessibilityState={{ disabled: !canGo }}
                disabled={!canGo}
                onPress={onSubmit}
                hitSlop={8}
                style={[
                  styles.sendButton,
                  {
                    backgroundColor: canGo ? theme.primary : theme.border,
                  },
                ]}
              >
                <Icon
                  name="arrow-up"
                  size={22}
                  color={canGo ? theme.onPrimary : theme.mutedForeground}
                />
              </Pressable>
            ) : null
          }
        />

        {composing ? (
          <KeyboardAvoidingView style={styles.flex} behavior="padding">
            {/* Under the keyboard of a turned phone there is room beside the
                task only. */}
            <View style={[styles.flex, shortWindow && styles.beside]}>
              <TextInput
                value={fields.prompt}
                onChangeText={(prompt) => set({ prompt })}
                placeholder={t("agentSessions.composer.promptPlaceholder")}
                placeholderTextColor={theme.mutedForeground}
                multiline
                autoFocus
                style={[
                  styles.prompt,
                  shortWindow ? FILLS_ROW : styles.flex,
                  { color: theme.foreground },
                ]}
                textAlignVertical="top"
              />
              {note ? (
                <ReadNote
                  text={note}
                  reading={readingAgain}
                  onReadAgain={readAgain}
                  style={shortWindow && styles.noteBeside}
                />
              ) : null}
            </View>
            {/* The repository control below offers these too. */}
            {quickRepos.length > 1 && !shortWindow ? (
              <ScrollView
                horizontal
                showsHorizontalScrollIndicator={false}
                keyboardShouldPersistTaps="handled"
                style={styles.quickRow}
                contentContainerStyle={styles.quickRowContent}
              >
                {quickRepos.map((name) => {
                  const active = fields.repo === name;
                  return (
                    <Pressable
                      key={name}
                      accessibilityRole="button"
                      accessibilityState={{ selected: active }}
                      accessibilityLabel={name}
                      onPress={() => selectRepo(name)}
                      style={[
                        styles.quickChip,
                        {
                          borderColor: active ? theme.primary : theme.border,
                          backgroundColor: active
                            ? theme.primary
                            : "transparent",
                        },
                      ]}
                    >
                      <Label
                        maxScale={PILL_MAX_SCALE}
                        numberOfLines={1}
                        style={[
                          styles.quickChipText,
                          { color: active ? theme.white : theme.foreground },
                        ]}
                      >
                        {shortRepo(name)}
                      </Label>
                    </Pressable>
                  );
                })}
              </ScrollView>
            ) : null}
            <View style={styles.pillRow}>
              <Pill
                theme={theme}
                icon={
                  <View
                    style={[
                      styles.repoIcon,
                      { backgroundColor: theme.primary },
                    ]}
                  >
                    <Icon name="cube" size={12} color={theme.white} />
                  </View>
                }
                label={
                  fields.repo
                    ? shortRepo(fields.repo)
                    : t("agentSessions.composer.repo")
                }
                accessibilityLabel={t("agentSessions.composer.repo")}
                onPress={() => setOpenPicker("repo")}
                shrink
              />
              <Pill
                theme={theme}
                label={agentLabel}
                accessibilityLabel={t("agentSessions.composer.agent")}
                onPress={() => setOpenPicker("agent")}
              />
              {modelChoice.kind !== "none" ? (
                <Pill
                  theme={theme}
                  icon={
                    <Icon
                      name="hardware-chip-outline"
                      size={14}
                      color={theme.mutedForeground}
                    />
                  }
                  label={shortModel(modelChoice.value)}
                  accessibilityLabel={t("agentSessions.composer.model")}
                  accessibilityValue={modelChoice.value}
                  onPress={
                    modelChoice.kind === "pick"
                      ? () => setOpenPicker("model")
                      : undefined
                  }
                  shrink
                />
              ) : null}
              {sandboxChoice.kind !== "none" ? (
                <Pill
                  theme={theme}
                  icon={
                    <Icon
                      name="server-outline"
                      size={14}
                      color={theme.mutedForeground}
                    />
                  }
                  label={sandboxLabel(sandboxChoice.value)}
                  accessibilityLabel={t("agentSessions.composer.sandbox")}
                  onPress={
                    sandboxChoice.kind === "pick"
                      ? () => setOpenPicker("sandbox")
                      : undefined
                  }
                  shrink
                />
              ) : null}
            </View>
          </KeyboardAvoidingView>
        ) : (
          <ScrollView contentContainerStyle={styles.content}>
            {loadingCaps ? (
              <DashboardCard>
                <ActivityIndicator color={theme.primary} />
              </DashboardCard>
            ) : createdId ? (
              <DashboardCard>
                <Text
                  accessibilityRole="header"
                  style={[styles.title, { color: theme.foreground }]}
                >
                  {t("agentSessions.composer.submitted")}
                </Text>
                <Button
                  style={styles.cardAction}
                  onPress={() => {
                    onClose();
                    openPage(`/sessions/${createdId}`);
                  }}
                  accessibilityLabel={t("agentSessions.composer.openSession")}
                >
                  {t("agentSessions.composer.openSession")}
                </Button>
              </DashboardCard>
            ) : !caps ? (
              <DashboardCard>
                <Text
                  accessibilityRole="alert"
                  style={[styles.body, { color: theme.mutedForeground }]}
                >
                  {t("agentSessions.composer.setupError")}
                </Text>
                <Button
                  type="outline"
                  style={styles.cardAction}
                  onPress={readAgain}
                  loading={readingAgain}
                >
                  {t("auth.retry")}
                </Button>
              </DashboardCard>
            ) : (
              <DashboardCard>
                <Text
                  accessibilityRole="header"
                  style={[styles.title, { color: theme.foreground }]}
                >
                  {enabled
                    ? t("agentSessions.composer.setupTitle")
                    : t("agentSessions.composer.notEnabledTitle")}
                </Text>
                <Text style={[styles.body, { color: theme.mutedForeground }]}>
                  {!enabled
                    ? t("agentSessions.composer.notEnabled")
                    : !caps.github.connected
                      ? t("agentSessions.composer.needGithub")
                      : t("agentSessions.composer.needModelKey")}
                </Text>
                {!caps.github.connected && caps.github.installUrl ? (
                  <Button
                    type="outline"
                    style={styles.cardAction}
                    onPress={() => openGitHub(caps.github.installUrl)}
                    accessibilityLabel={t(
                      "agentSessions.composer.connectGithub",
                    )}
                  >
                    {t("agentSessions.composer.connectGithub")}
                  </Button>
                ) : null}
              </DashboardCard>
            )}
          </ScrollView>
        )}
      </SafeAreaView>

      <SearchableListModal
        visible={openPicker === "repo"}
        title={t("agentSessions.composer.repo")}
        searchPlaceholder={t("agentSessions.composer.searchRepo")}
        cancelLabel={t("agentSessions.composer.close")}
        emptyLabel={t("agentSessions.composer.searchEmpty")}
        items={repoNames.map((name) => ({ label: name, value: name }))}
        empty={
          noRepoNote ? (
            <ReadNote
              text={noRepoNote}
              reading={readingAgain}
              onReadAgain={readAgain}
            />
          ) : (
            <ActivityIndicator
              color={theme.primary}
              style={styles.readingRepos}
            />
          )
        }
        selectedValue={fields.repo}
        onSelect={(value) => {
          selectRepo(value);
          setOpenPicker(null);
        }}
        onCancel={() => setOpenPicker(null)}
      />
      <Picker
        visible={openPicker === "agent"}
        title={t("agentSessions.composer.agent")}
        items={agents.map((a) => ({ label: a.label, value: a.id }))}
        selectedValue={fields.agent}
        confirmButtonText={t("agentSessions.composer.pickerDone")}
        cancelButtonText={t("agentSessions.composer.pickerCancel")}
        onSelect={(item) => {
          // Another agent offers its own models: start on its default.
          set({ agent: item.value, model: "" });
          setAgentTouched(true);
          setOpenPicker(null);
        }}
        onCancel={() => setOpenPicker(null)}
      />
      {modelChoice.kind === "pick" ? (
        <Picker
          visible={openPicker === "model"}
          title={t("agentSessions.composer.model")}
          items={modelChoice.options.map((id) => ({
            label:
              id === modelChoice.default
                ? t("agentSessions.composer.modelDefault", { model: id })
                : id,
            value: id,
          }))}
          selectedValue={modelChoice.value}
          confirmButtonText={t("agentSessions.composer.pickerDone")}
          cancelButtonText={t("agentSessions.composer.pickerCancel")}
          onSelect={(item) => {
            set({ model: item.value });
            setOpenPicker(null);
          }}
          onCancel={() => setOpenPicker(null)}
        />
      ) : null}
      {sandboxChoice.kind === "pick" ? (
        <Picker
          visible={openPicker === "sandbox"}
          title={t("agentSessions.composer.sandbox")}
          items={sandboxChoice.options.map((name) => ({
            label:
              name === sandboxChoice.default
                ? t("agentSessions.composer.sandboxDefault", {
                    template: sandboxLabel(name),
                  })
                : sandboxLabel(name),
            value: name,
          }))}
          selectedValue={sandboxChoice.value}
          confirmButtonText={t("agentSessions.composer.pickerDone")}
          cancelButtonText={t("agentSessions.composer.pickerCancel")}
          onSelect={(item) => {
            set({ template: item.value });
            setOpenPicker(null);
          }}
          onCancel={() => setOpenPicker(null)}
        />
      ) : null}

      <SafeActionConfirmationDialog
        intent={submit.intent}
        pending={submit.pending}
        title={t("safeActions.title")}
        message={t("safeActions.message")}
        actionLabel={t("agentSessions.composer.submit")}
        workspaceLabel={t("workspace.current")}
        confirmLabel={t("safeActions.confirm")}
        cancelLabel={t("safeActions.cancel")}
        pendingLabel={t("safeActions.pending")}
        onConfirm={() => void submit.confirm()}
        onCancel={submit.dismissConfirmation}
      />
      <SafeActionFeedbackView
        // The card above says that the session was assigned.
        outcome={createdId ? null : submit.outcome}
        messages={feedbackMessages}
        retryLabel={t("safeActions.refreshFirst")}
        dismissLabel={t("safeActions.dismiss")}
        onRetry={() => undefined}
        onDismiss={submit.dismissOutcome}
      />
    </Modal>
  );
}

// What a read left to say, with the way to read again.
function ReadNote({
  text,
  reading,
  onReadAgain,
  style,
}: {
  text: string;
  reading: boolean;
  onReadAgain: () => void;
  style?: StyleProp<ViewStyle>;
}) {
  const { t } = useTranslations();
  const theme = useTheme().colorTheme;
  return (
    <View style={[styles.note, style]}>
      <Label
        accessibilityRole="alert"
        maxScale={NOTE_MAX_SCALE}
        style={[styles.noteText, { color: theme.warning }]}
      >
        {text}
      </Label>
      <Pressable
        accessibilityRole="button"
        accessibilityLabel={t("auth.retry")}
        accessibilityState={{ disabled: reading, busy: reading }}
        disabled={reading}
        onPress={onReadAgain}
        style={[styles.noteAction, reading && styles.noteBusy]}
      >
        <Label
          maxScale={NOTE_MAX_SCALE}
          style={[styles.noteActionText, { color: theme.primary }]}
        >
          {t("auth.retry")}
        </Label>
      </Pressable>
    </View>
  );
}

// A composer control: a pill that opens its picker, or, with no onPress, a
// read-only one showing a value that has no choice (a fixed model, a
// workspace's only sandbox template). Screen readers hear the control's name
// and then its value.
function Pill({
  theme,
  icon,
  label,
  accessibilityLabel,
  accessibilityValue = label,
  onPress,
  shrink,
}: {
  theme: ColorTheme;
  icon?: ReactNode;
  label: string;
  accessibilityLabel: string;
  accessibilityValue?: string;
  onPress?: () => void;
  shrink?: boolean;
}) {
  const a11y = {
    accessibilityLabel,
    accessibilityValue:
      accessibilityValue !== accessibilityLabel
        ? { text: accessibilityValue }
        : undefined,
  };
  const style = [
    styles.pill,
    shrink && styles.pillShrink,
    { borderColor: theme.border },
  ];
  const content = (
    <>
      {icon}
      <Label
        maxScale={PILL_MAX_SCALE}
        numberOfLines={1}
        style={[styles.pillText, { color: theme.foreground }]}
      >
        {label}
      </Label>
      {onPress ? (
        <Icon name="chevron-down" size={14} color={theme.mutedForeground} />
      ) : null}
    </>
  );
  return onPress ? (
    <Pressable
      accessibilityRole="button"
      {...a11y}
      onPress={onPress}
      style={style}
    >
      {content}
    </Pressable>
  ) : (
    <View accessible {...a11y} style={style}>
      {content}
    </View>
  );
}

const styles = StyleSheet.create({
  safe: { flex: 1 },
  flex: { flex: 1 },
  headerSide: {
    width: 44,
    minHeight: 44,
    justifyContent: "center",
    alignItems: "center",
  },
  sendButton: {
    width: 44,
    height: 44,
    borderRadius: 22,
    alignItems: "center",
    justifyContent: "center",
  },
  beside: { flexDirection: "row" },
  prompt: {
    padding: gutter,
    fontSize: fontSizes.lg,
  },
  note: {
    flexDirection: "row",
    alignItems: "center",
    gap: space.md,
    paddingHorizontal: gutter,
  },
  noteBeside: { width: "55%" },
  noteText: {
    flex: 1,
    fontSize: fontSizes.sm,
    lineHeight: fontSizes.sm * 1.5,
  },
  noteAction: { minHeight: 44, justifyContent: "center" },
  noteBusy: { opacity: 0.45 },
  noteActionText: { fontSize: fontSizes.md, fontWeight: fontWeights.medium },
  readingRepos: { paddingVertical: space.xl },
  quickRow: { flexGrow: 0, height: 48 },
  quickRowContent: {
    flexDirection: "row",
    alignItems: "center",
    gap: space.sm,
    paddingHorizontal: gutter,
  },
  quickChip: {
    height: 32,
    justifyContent: "center",
    borderWidth: StyleSheet.hairlineWidth,
    borderRadius: 16,
    paddingHorizontal: space.md,
  },
  quickChipText: { fontSize: fontSizes.sm, maxWidth: 160 },
  // Wraps rather than truncating when the controls outgrow a narrow phone.
  pillRow: {
    flexDirection: "row",
    flexWrap: "wrap",
    alignItems: "center",
    gap: space.sm,
    paddingHorizontal: gutter,
    paddingVertical: space.sm,
  },
  pill: {
    flexDirection: "row",
    alignItems: "center",
    alignSelf: "center",
    height: 40,
    flexShrink: 0,
    gap: space.xs,
    borderWidth: StyleSheet.hairlineWidth,
    borderRadius: 20,
    paddingHorizontal: space.md,
  },
  pillShrink: { flexShrink: 1 },
  pillText: { fontSize: fontSizes.sm, flexShrink: 1 },
  repoIcon: {
    width: 20,
    height: 20,
    borderRadius: 5,
    alignItems: "center",
    justifyContent: "center",
  },
  content: { padding: gutter, gap: space.md },
  title: { fontSize: fontSizes.md, fontWeight: fontWeights.medium },
  body: {
    fontSize: fontSizes.sm,
    lineHeight: fontSizes.sm * 1.5,
    marginVertical: space.xs,
  },
  cardAction: { marginTop: space.md },
});
