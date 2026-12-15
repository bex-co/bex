import {
  useCallback,
  useEffect,
  useEffectEvent,
  useMemo,
  useRef,
  useState,
  type Dispatch,
  type SetStateAction,
} from "react";
import { useCopyToClipboard } from "@/common/hooks/use-copy-to-clipboard";
import { useTranslations } from "@/common/hooks/use-translations";
import type { LogLineListHandle } from "../components/log-line-list";
import { logDisplaySetting, type LogDisplay } from "../lib/log-display";
import { logOrderSetting } from "../lib/log-order";
import { LOG_SCROLL_STEPS, type LogOrder } from "../lib/log-rows";
import { compareLogTimestamps } from "../lib/map";
import type { LogLine } from "../types";

/** What one log explorer's toolbar, options and shortcuts drive (w3/m509). */
export interface LogExplorer {
  /** Options ▸ Order by (w3/089) and Display (w3/088): each one choice for
   *  every explorer, kept across visits. */
  order: LogOrder;
  setOrder: (order: LogOrder) => void;
  display: LogDisplay;
  setDisplay: (display: LogDisplay) => void;
  maximized: boolean;
  setMaximized: Dispatch<SetStateAction<boolean>>;
  /** Options ▸ Copy logs: every line shown, to the clipboard. */
  copy: () => void;
  /** Options ▸ Clear logs and `Shift+L` (w3/092): set only while the tail
   *  is live, so the item and the key are offered exactly then. */
  clear?: () => void;
}

// Where a key belongs to something else: a menu, list box, dialog, tab list,
// slider or radio group moves its own focus with these keys.
const OWNS_ITS_KEYS =
  '[role="menu"], [role="menubar"], [role="listbox"], [role="dialog"], [role="alertdialog"], [role="tablist"], [role="slider"], [role="radiogroup"], [role="grid"]';
// Where a key is typed text.
const TYPING =
  'input, textarea, select, [contenteditable]:not([contenteditable="false"]), [role="textbox"], [role="combobox"], [role="searchbox"]';
// The keys the explorer answers, lowercased.
const SHORTCUT_KEYS = new Set([
  "/",
  "m",
  "home",
  "end",
  "escape",
  "c",
  "l",
  ...[...LOG_SCROLL_STEPS.keys()].map((key) => key.toLowerCase()),
]);
// A modal open over the page, wherever focus has gone.
const OPEN_MODAL =
  '[role="dialog"][data-state="open"], [role="alertdialog"][data-state="open"]';

/**
 * One log explorer's display options and Render's keyboard shortcuts
 * (render.com/docs/logging): `/` focuses search, `M` toggles full screen and
 * `Esc` leaves it, `Home`/`End` jump to the list's top and bottom, the arrow
 * and Page keys scroll it (Render's 50px and 200px, while nothing on the
 * page has focus; the focused list scrolls itself), `⌘/Ctrl ⇧ C` copies
 * every line shown, and `Shift+L` clears a live tail's lines (`clear` is
 * only given while the tail is live). No shortcut fires while the reader
 * types in a field, nor while a menu, dialog or other widget that moves its
 * own focus has it; `Esc` alone still leaves full screen from a field.
 */
export function useLogExplorer({
  clear,
  initialMaximized = false,
}: { clear?: () => void; initialMaximized?: boolean } = {}): {
  explorer: LogExplorer;
  /** Attach the explorer's line list (LogLineList's `handleRef`), for
   *  Home/End, the scroll keys and Copy logs. */
  attachList: (handle: LogLineListHandle | null) => void;
  /** Attach the explorer's search box (its `ref`), which `/` focuses. */
  attachSearch: (input: HTMLInputElement | null) => void;
} {
  const { t } = useTranslations();
  const order = logOrderSetting.useValue();
  const display = logDisplaySetting.useValue();
  const [maximized, setMaximized] = useState(initialMaximized);
  // Callback refs, not ref objects, go to the caller, and beside the
  // explorer rather than in it: an object carrying a ref reads as one to the
  // compiler, and every field of it with it.
  const listRef = useRef<LogLineListHandle | null>(null);
  const searchRef = useRef<HTMLInputElement | null>(null);
  const attachList = useCallback((handle: LogLineListHandle | null) => {
    listRef.current = handle;
  }, []);
  const attachSearch = useCallback((input: HTMLInputElement | null) => {
    searchRef.current = input;
  }, []);
  const { copy: write } = useCopyToClipboard({
    successText: t("logs.copied"),
    errorText: t("logs.copyFailed"),
  });
  const copy = useCallback(() => {
    const text = listRef.current?.text();
    if (text) void write(text);
  }, [write]);

  // The latest state and callbacks, read by one listener per explorer.
  const onKeyDown = useEffectEvent((event: KeyboardEvent) => {
    const key = event.key.toLowerCase();
    // Every other key, typing included, is not the explorer's.
    if (!SHORTCUT_KEYS.has(key)) return;
    if (event.defaultPrevented || event.isComposing) return;
    const target = event.target instanceof Element ? event.target : null;
    if (target?.closest(OWNS_ITS_KEYS) || document.querySelector(OPEN_MODAL))
      return;
    const modified = event.metaKey || event.ctrlKey || event.altKey;
    const step = LOG_SCROLL_STEPS.get(event.key);
    if (step !== undefined) {
      // As Render's: only from the page itself, so a focused control keeps
      // its own arrows, and Shift keeps the browser's.
      const focused = document.activeElement;
      if (event.shiftKey || modified || !listRef.current) return;
      if (focused && focused !== document.body) return;
      event.preventDefault();
      listRef.current.scrollBy(step);
      return;
    }
    if (key === "escape") {
      if (!modified && maximized) {
        event.preventDefault();
        setMaximized(false);
      }
      return;
    }
    if (target?.closest(TYPING)) return;
    if ((event.metaKey || event.ctrlKey) && event.shiftKey && key === "c") {
      if (event.altKey) return;
      event.preventDefault();
      copy();
      return;
    }
    if (modified) return;
    if (key === "/") {
      event.preventDefault();
      searchRef.current?.focus();
    } else if (key === "m") {
      event.preventDefault();
      setMaximized((value) => !value);
    } else if (key === "home" || key === "end") {
      if (!listRef.current) return;
      event.preventDefault();
      listRef.current.jump(key === "home" ? "top" : "bottom");
    } else if (key === "l" && event.shiftKey && clear) {
      event.preventDefault();
      clear();
    }
  });
  useEffect(() => {
    const listener = (event: KeyboardEvent) => onKeyDown(event);
    window.addEventListener("keydown", listener);
    return () => window.removeEventListener("keydown", listener);
  }, []);

  const explorer = useMemo(
    () => ({
      order,
      setOrder: logOrderSetting.write,
      display,
      setDisplay: logDisplaySetting.write,
      maximized,
      setMaximized,
      copy,
      clear,
    }),
    [order, display, maximized, copy, clear],
  );
  return { explorer, attachList, attachSearch };
}

/**
 * Live tail's `Shift+L` (Render: "Clear logs (live tail view only)"): hides
 * every line shown so far. A new record can share the last line's timestamp.
 * `restore`, pausing the tail or changing the filters
 * (`readerKey`) ends it, and the lines come back.
 */
export function useClearedLines<T extends Pick<LogLine, "key" | "timestamp">>(
  lines: T[],
  live: boolean,
  readerKey: string,
) {
  const [cut, setCut] = useState<{
    at: string;
    keys: Set<string>;
    reader: string;
  } | null>(null);
  const active = cut !== null && live && cut.reader === readerKey;
  if (cut && !active) setCut(null);
  // mergeLogLines sorts by time, but ties can come back in a different
  // order. A line without a timestamp stays beside the preceding line.
  const shown = useMemo(() => {
    if (!active) return lines;
    const visible: T[] = [];
    for (let i = lines.length - 1; i >= 0; i--) {
      const line = lines[i];
      if (
        compareLogTimestamps(line.timestamp, cut.at) < 0 &&
        Number.isFinite(Date.parse(line.timestamp))
      )
        break;
      if (!cut.keys.has(line.key)) visible.push(line);
    }
    return visible.reverse();
  }, [lines, active, cut]);
  const clear = useCallback(() => {
    // Only the last instant and its unstamped neighbors need identities.
    let at = "";
    const keys = new Set<string>();
    for (let i = lines.length - 1; i >= 0; i--) {
      const { timestamp, key } = lines[i];
      if (Number.isFinite(Date.parse(timestamp))) {
        if (at && compareLogTimestamps(timestamp, at) < 0) break;
        at = timestamp;
      }
      keys.add(key);
    }
    if (keys.size) setCut({ at, keys, reader: readerKey });
  }, [lines, readerKey]);
  const restore = useCallback(() => setCut(null), []);
  // Only a live tail clears: the explorer offers Options ▸ Clear logs and
  // `Shift+L` while this is set.
  return {
    lines: shown,
    cleared: active,
    clear: live ? clear : undefined,
    restore,
  };
}
