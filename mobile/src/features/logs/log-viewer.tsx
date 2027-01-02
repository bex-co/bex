import {
  Fragment,
  memo,
  useEffect,
  useLayoutEffect,
  useMemo,
  useState,
} from "react";
import { FlatList, Keyboard, Pressable, StyleSheet, View } from "react-native";
import { Text } from "@/components/text";
import { TextInput } from "@/components/text-input";
import { useLargeText } from "@/common/hooks/window-fit";
import { useAnnounced } from "@/common/hooks/use-announced";
import { useTranslations } from "@/common/hooks/use-translations";
import {
  fonts,
  fontSizes,
  gutter,
  monoMinFontSize,
  space,
  useTheme,
} from "@/common/theme";
import type { OnMissing } from "@/features/resources/missing-resource";
import type { ColorTheme } from "@/types/theme-props";
import { ansiSpanStyle, needsAnsiParse, parseAnsi } from "./ansi";
import { LogList } from "./log-list";
import { LogSession } from "./log-session";
import { logTypes } from "./log-types";
import { requestLead } from "./request-line";
import {
  isInvalidSearch,
  operatorNames,
  searchFields,
  searchFilters,
} from "./search-operators";
import type { LogFilters, LogLine, LogType } from "./types";
import { useLogSession } from "./use-log-session";

const SEARCH_DELAY_MS = 300;

export function LogViewer({
  resource,
  session,
  initialType = "all",
  offered = logTypes(null),
  requests = true,
  instances = true,
  onMissing,
}: {
  resource: string;
  session: LogSession;
  initialType?: LogType | "all";
  /** The types of lines the service can have. */
  offered?: readonly LogType[];
  /** Whether the service has request lines to read. */
  requests?: boolean;
  /** Whether its lines name an instance. */
  instances?: boolean;
  /** Told once bex-api has no such service, also one deleted while in view. */
  onMissing?: OnMissing;
}) {
  const { t, formatLogTime } = useTranslations();
  const theme = useTheme().colorTheme;
  // Beside a large-text time the message would have no room left.
  const stacked = useLargeText();
  const types = useMemo(() => ["all", ...offered] as const, [offered]);
  const [picked, setPicked] = useState<LogType | "all" | null>(null);
  const selectedType = picked && types.includes(picked) ? picked : initialType;
  const [text, setText] = useState("");
  const typed = text.trim();
  const [searched, setSearched] = useState("");
  useEffect(() => {
    if (typed === searched) return;
    const timer = setTimeout(() => setSearched(typed), SEARCH_DELAY_MS);
    return () => clearTimeout(timer);
  }, [typed, searched]);
  const fields = useMemo(
    () =>
      searchFields({
        requests:
          requests && (selectedType === "all" || selectedType === "request"),
        // A build line names no instance.
        instances: instances && selectedType !== "build",
      }),
    [requests, instances, selectedType],
  );
  const filters = useMemo<LogFilters>(
    () => ({
      resource,
      types: selectedType === "all" ? undefined : [selectedType],
      ...searchFilters(searched, resource, fields),
      direction: "backward",
      limit: 100,
    }),
    [resource, selectedType, searched, fields],
  );
  const state = useLogSession(session, filters);
  const missing = state.error?.code === "not_found";
  useLayoutEffect(() => {
    if (missing) onMissing?.(resource);
  }, [missing, onMissing, resource]);
  const errorText =
    state.error &&
    t(
      state.error.code === "store_unavailable"
        ? "logs.storeUnavailable"
        : isInvalidSearch(state.error)
          ? "logs.invalidSearch"
          : "logs.unavailable",
    );
  // A stream that was cut mostly follows again at the first try, and each try
  // shows no error until it fails: said once, from the second try on.
  const reconnecting = state.phase !== "error" && state.reconnectAttempt > 0;
  useAnnounced([
    state.skipped && t("logs.skipped"),
    reconnecting
      ? state.reconnectAttempt > 1 && t("logs.unavailable")
      : errorText,
  ]);
  const example = fields.includes("path") ? "path:/orders*" : "level:error";
  const noMatch = () => {
    const parts = [
      t("logs.emptySearch"),
      t("logs.searchHelp", { fields: operatorNames(fields), example }),
    ];
    if (requests && !fields.includes("path"))
      parts.push(t("logs.searchRequests", { type: t("logs.type.request") }));
    return parts.join("\n\n");
  };

  return (
    <View style={[styles.root, { backgroundColor: theme.background }]}>
      <View style={styles.filters}>
        <TextInput
          accessibilityLabel={t("logs.searchLabel")}
          placeholder={t("logs.searchPlaceholder", { example })}
          placeholderTextColor={theme.mutedForeground}
          value={text}
          onChangeText={(value) => {
            setText(value);
            if (!value.trim()) setSearched("");
          }}
          autoCapitalize="none"
          autoCorrect={false}
          style={[
            styles.search,
            {
              backgroundColor: theme.card,
              borderColor: theme.border,
              color: theme.foreground,
            },
          ]}
        />
        <FlatList
          horizontal
          showsHorizontalScrollIndicator={false}
          keyboardShouldPersistTaps="handled"
          data={types}
          keyExtractor={(item) => item}
          contentContainerStyle={styles.typeRow}
          renderItem={({ item }) => {
            const selected = item === selectedType;
            return (
              <Pressable
                accessibilityRole="button"
                accessibilityState={{ selected }}
                accessibilityLabel={t(`logs.type.${item}`)}
                onPress={() => {
                  setPicked(item);
                  setSearched(typed);
                  // It covers the lines.
                  Keyboard.dismiss();
                }}
                style={[
                  styles.typeChip,
                  {
                    backgroundColor: selected ? theme.primaryMuted : theme.card,
                    borderColor: selected ? theme.primary : theme.border,
                  },
                ]}
              >
                <Text
                  style={{ color: selected ? theme.primary : theme.foreground }}
                >
                  {t(`logs.type.${item}`)}
                </Text>
              </Pressable>
            );
          }}
        />
      </View>

      <View
        style={[
          styles.status,
          stacked && styles.statusWrapped,
          { borderColor: theme.border },
        ]}
      >
        <Text
          style={[
            !stacked && styles.statusBeside,
            { color: theme.mutedForeground },
          ]}
        >
          {state.updating ? t("logs.updating") : t(`logs.phase.${state.phase}`)}
        </Text>
        <Pressable
          accessibilityRole="button"
          accessibilityLabel={state.paused ? t("logs.follow") : t("logs.pause")}
          onPress={() => session.setPaused(!state.paused)}
          style={[styles.followButton, { borderColor: theme.border }]}
        >
          <Text style={{ color: theme.primary }}>
            {state.paused
              ? `${t("logs.follow")}${state.unseen > 0 ? ` (${state.unseen})` : ""}`
              : t("logs.pause")}
          </Text>
        </Pressable>
      </View>

      {state.skipped ? (
        <Text style={[styles.notice, { color: theme.mutedForeground }]}>
          {t("logs.skipped")}
        </Text>
      ) : null}

      {errorText ? (
        <Text
          accessibilityRole="alert"
          style={[styles.notice, { color: theme.error }]}
        >
          {errorText}
        </Text>
      ) : null}

      <LogList
        key={state.results}
        session={session}
        lines={state.lines}
        paused={state.paused}
        renderLine={(line) => (
          <LogRow
            line={line}
            formatTime={formatLogTime}
            theme={theme}
            stacked={stacked}
          />
        )}
        empty={
          !state.error && state.phase !== "catching_up" ? (
            <Text style={[styles.empty, { color: theme.mutedForeground }]}>
              {searched ? noMatch() : t("logs.empty")}
            </Text>
          ) : null
        }
        style={state.updating && styles.updating}
      />
    </View>
  );
}

/** Memoized, so a new line does not redraw and parse the ones on screen. */
const LogRow = memo(function LogRow({
  line,
  formatTime,
  theme,
  stacked,
}: {
  line: LogLine;
  formatTime: (timestamp: string) => string;
  theme: ColorTheme;
  stacked: boolean;
}) {
  return (
    <View
      style={[
        styles.line,
        stacked && styles.lineStacked,
        { borderBottomColor: theme.border },
      ]}
    >
      <Text style={[styles.time, { color: theme.mutedForeground }]}>
        {formatTime(line.timestamp)}
      </Text>
      <Text
        selectable
        style={[
          styles.message,
          !stacked && styles.messageBeside,
          { color: theme.foreground },
        ]}
      >
        {requestLead(line)}
        <LogMessage message={line.message} isDark={theme.isDark} />
      </Text>
    </View>
  );
});

function LogMessage({ message, isDark }: { message: string; isDark: boolean }) {
  if (!needsAnsiParse(message)) return <>{message}</>;
  return (
    <>
      {parseAnsi(message).map((span, index) => {
        const style = ansiSpanStyle(span, isDark);
        return style ? (
          <Text key={index} style={style}>
            {span.text}
          </Text>
        ) : (
          <Fragment key={index}>{span.text}</Fragment>
        );
      })}
    </>
  );
}

export function createLogViewerSession(
  transport: ConstructorParameters<typeof LogSession>[0],
): LogSession {
  return new LogSession(transport, 500);
}

const styles = StyleSheet.create({
  root: { flex: 1 },
  filters: { paddingHorizontal: gutter, gap: space.sm },
  search: {
    minHeight: 44,
    borderWidth: StyleSheet.hairlineWidth,
    borderRadius: space.sm,
    paddingHorizontal: space.md,
    fontSize: fontSizes.md,
  },
  typeRow: { gap: space.sm, paddingBottom: space.sm },
  typeChip: {
    minHeight: 36,
    justifyContent: "center",
    borderRadius: 18,
    borderWidth: StyleSheet.hairlineWidth,
    paddingHorizontal: space.md,
  },
  status: {
    minHeight: 44,
    marginHorizontal: gutter,
    borderTopWidth: StyleSheet.hairlineWidth,
    flexDirection: "row",
    alignItems: "center",
    justifyContent: "space-between",
    columnGap: space.md,
  },
  // A long message goes under the button, which it could push off the screen.
  statusWrapped: {
    flexWrap: "wrap-reverse",
    rowGap: space.xs,
    paddingVertical: space.xs,
  },
  statusBeside: { flex: 1 },
  followButton: {
    flexShrink: 1,
    minHeight: 36,
    justifyContent: "center",
    borderRadius: 18,
    borderWidth: StyleSheet.hairlineWidth,
    paddingHorizontal: space.md,
  },
  notice: { paddingHorizontal: gutter, paddingVertical: space.sm },
  updating: { opacity: 0.5 },
  empty: { padding: gutter, textAlign: "center" },
  line: {
    flexDirection: "row",
    gap: space.md,
    paddingHorizontal: gutter,
    paddingVertical: space.sm,
    borderBottomWidth: StyleSheet.hairlineWidth,
  },
  lineStacked: { flexDirection: "column", gap: 0 },
  // As wide as its text: a fixed width wraps when the font or its size changes.
  time: {
    flexShrink: 0,
    fontFamily: fonts.mono,
    fontSize: monoMinFontSize,
    lineHeight: 20,
  },
  messageBeside: { flex: 1 },
  message: {
    fontFamily: fonts.mono,
    fontSize: monoMinFontSize,
    lineHeight: 20,
  },
});
