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
  /** The edit, or the time between two, the flips belong to. */
  session: number;
  /** The lists Show more or Show less flipped. */
  lists: readonly EnvListKind[];
  /** The list the last click made compact, which then comes back into view. */
  showLess: EnvListKind | null;
}

/**
 * Both lists' heights. A list is compact out of Edit and in full in it; Show
 * more or Show less flips that until the edit starts or ends (`session`, the
 * editor's, moves at both). One Edit opens both of bex's lists where Render
 * edits each on its own, so leaving it brings back the first list that turns
 * compact.
 */
export function useCompactEnvLists(
  session: number,
  editing: boolean,
  rows: Record<EnvListKind, number>,
): Record<EnvListKind, CompactEnvList> {
  const envID = useId();
  const filesID = useId();
  const [flipped, setFlipped] = useState<Flipped>({
    session,
    lists: [],
    showLess: null,
  });
  const wasEditing = useRef(editing);
  const seenFlip = useRef(flipped);
  const firstLong: EnvListKind | null =
    rows.env >= COMPACT_LIST_MIN_ROWS
      ? "env"
      : rows.files >= COMPACT_LIST_MIN_ROWS
        ? "files"
        : null;

  // After the commit that made a list compact, so a list under another that
  // shrank in the same step is measured where it now sits.
  useEffect(() => {
    const left = wasEditing.current && !editing;
    const clicked = seenFlip.current !== flipped ? flipped.showLess : null;
    wasEditing.current = editing;
    seenFlip.current = flipped;
    const target = left ? firstLong : clicked;
    const list = target
      ? document.getElementById(target === "env" ? envID : filesID)
      : null;
    if (list) bringListBack(list);
  }, [editing, flipped, firstLong, envID, filesID]);

  const list = (kind: EnvListKind): CompactEnvList => {
    const flippedHere =
      flipped.session === session && flipped.lists.includes(kind);
    const full = editing !== flippedHere;
    const long = rows[kind] >= COMPACT_LIST_MIN_ROWS;
    return {
      id: kind === "env" ? envID : filesID,
      long,
      capped: long && !full,
      toggle: () =>
        setFlipped((current) => {
          const lists = current.session === session ? current.lists : [];
          return {
            session,
            lists: lists.includes(kind)
              ? lists.filter((other) => other !== kind)
              : [...lists, kind],
            showLess: full ? kind : null,
          };
        }),
    };
  };
  return { env: list("env"), files: list("files") };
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
