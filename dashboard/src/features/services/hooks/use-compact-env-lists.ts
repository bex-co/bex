import { useEffect, useId, useRef, useState } from "react";
import { pageScroller } from "@/common/lib/page-layout";

/**
 * Render's compact environment lists (w1/178), as its dashboard bundle draws
 * them (chunk `VariablesActionButtons`, list component `yr`, read 2026-12-04):
 * a list of `COMPACT_LIST_MIN_ROWS` rows or more scrolls in a 490px box under
 * its column labels, with Show more / Show less under it. Edit opens it in
 * full; leaving Edit, by Save or Cancel, makes it compact again and brings it
 * back into view, as Show less does.
 */

/** Render's `gr`: from this many rows a list starts compact. */
export const COMPACT_LIST_MIN_ROWS = 10;
/**
 * Render's `_r`: Show less and leaving Edit put the list's top this far below
 * the top of what scrolls (here the page's scroller, there the window).
 */
const LIST_TOP_OFFSET_PX = 200;

export type EnvListKind = "env" | "files";

export interface CompactEnvList {
  /** The list's element id: what Show less and leaving Edit scroll to. */
  id: string;
  /** Long enough to be compact: the list offers Show more / Show less. */
  long: boolean;
  /** The rows scroll in Render's box. */
  capped: boolean;
  toggle: () => void;
}

interface Flipped {
  /** The edit, or the time between two, the flip belongs to. */
  session: number;
  /** Whether Show more or Show less flipped the default height for this session. */
  flipped: boolean;
  /** True when the last click made the list compact, which brings it back into view. */
  showLess: boolean;
}

/**
 * One card's list height. A list is compact out of Edit and in full in it;
 * Show more or Show less flips that until this card's edit starts or ends
 * (`session` moves at both). Leaving Edit compacts the list and brings it back
 * into view when it is long, matching Render's per-card `yr` list (w1/178,
 * w35/m1085).
 */
export function useCompactEnvList(
  session: number,
  editing: boolean,
  rows: number,
): CompactEnvList {
  const id = useId();
  const [flipped, setFlipped] = useState<Flipped>({
    session,
    flipped: false,
    showLess: false,
  });
  const wasEditing = useRef(editing);
  const seenFlip = useRef(flipped);
  const long = rows >= COMPACT_LIST_MIN_ROWS;

  // After the commit that made the list compact, so it is measured where it
  // now sits.
  useEffect(() => {
    const left = wasEditing.current && !editing;
    const clicked = seenFlip.current !== flipped && flipped.showLess;
    wasEditing.current = editing;
    seenFlip.current = flipped;
    if ((left && long) || clicked) {
      const list = document.getElementById(id);
      if (list) bringListBack(list);
    }
  }, [editing, flipped, long, id]);

  const flippedHere = flipped.session === session && flipped.flipped;
  const full = editing !== flippedHere;
  return {
    id,
    long,
    capped: long && !full,
    toggle: () =>
      setFlipped((current) => {
        const wasFlipped = current.session === session && current.flipped;
        return {
          session,
          flipped: !wasFlipped,
          showLess: full,
        };
      }),
  };
}

/**
 * Both read-only lists' heights for a linked environment group table, where
 * neither list enters Edit.
 */
export function useCompactEnvLists(
  session: number,
  editing: boolean,
  rows: Record<EnvListKind, number>,
): Record<EnvListKind, CompactEnvList> {
  return {
    env: useCompactEnvList(session, editing, rows.env),
    files: useCompactEnvList(session, editing, rows.files),
  };
}

/** Render's `window.scrollTo` to the list's top less 200px, at once. */
function bringListBack(list: HTMLElement) {
  const top = list.getBoundingClientRect().top - LIST_TOP_OFFSET_PX;
  const scroller = pageScroller(list);
  if (scroller) {
    scroller.scrollTo({
      top: top - scroller.getBoundingClientRect().top + scroller.scrollTop,
      behavior: "instant",
    });
  } else {
    window.scrollTo({ top: top + window.scrollY, behavior: "instant" });
  }
}
