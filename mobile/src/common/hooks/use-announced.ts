import { useContext, useEffect, useRef } from "react";
import { AccessibilityInfo } from "react-native";
import { useIsFocused } from "expo-router";
import { CoveredContext } from "@/components/covered";

/**
 * How long a text is there before it is said. When a page changes, TalkBack goes
 * to another button first, and what it says of that cuts off what it was saying.
 * And what is gone by then was no news: an error of a page that is just back in
 * view and reads again, or of one that another screen replaces.
 */
const SAID_AFTER_MS = 1_000;

/**
 * Has a screen reader say each text that comes while the page is in view, once.
 * The role `alert` alone says nothing, and iOS has no live region. What the page
 * opens with is not said, because a person finds it on the way through: pass
 * null until the page has it. What comes while another page or a cover is in
 * front is said once this page is in view again, if it is still there.
 *
 * Not for a screen that takes the place of another one and begins with its
 * message (`AuthStateScreen`): a screen reader goes to that by itself.
 */
export function useAnnounced(
  texts: readonly (string | false | null | undefined)[] | null,
): void {
  const covered = useContext(CoveredContext);
  const inView = useIsFocused() && !covered;
  const shown =
    inView && texts
      ? JSON.stringify([...new Set(texts.flatMap((text) => text || []))])
      : null;
  /** Null until the page has what it opens with. */
  const said = useRef<string[] | null>(null);
  useEffect(() => {
    if (shown === null) return;
    const now: string[] = JSON.parse(shown);
    const before = said.current ?? now;
    // What is gone is said again when it comes again.
    said.current = now.filter((text) => before.includes(text));
    const added = now.filter((text) => !before.includes(text));
    if (!added.length) return;
    const timer = setTimeout(() => {
      said.current = now;
      AccessibilityInfo.announceForAccessibility(added.join(" "));
    }, SAID_AFTER_MS);
    return () => clearTimeout(timer);
  }, [shown]);
}
