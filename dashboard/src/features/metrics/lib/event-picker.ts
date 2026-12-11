// Render's events picker on a Metrics page (`serviceEventsPicker-*.js` over
// the tree picker in `filterPickerSearch-*.js`, read 2026-12-11), as pure
// logic: which items a search shows, and what each checkbox does to the pick.
// A Postgres's page uses it since w37/m1007; a service's picker (w37/020)
// takes the same items with its own list.

/** One event type in the picker. */
export interface EventPickerItem {
  /** Render's id, what `et` names. */
  id: string;
  /** Its group, or null for one Render lists outside any group. */
  group: string | null;
  /** The translation key of its label. */
  labelKey: string;
  /** Render's search keywords for it, in English as Render has them. */
  keywords?: readonly string[];
}

/** A checkbox standing for several: checked, unchecked or indeterminate. */
export function checkboxState(
  picked: number,
  total: number,
): boolean | "indeterminate" {
  if (picked === 0) return false;
  return picked === total ? true : "indeterminate";
}

/** Render's keyword match starts at three letters (`E=3`). */
const KEYWORD_MIN = 3;

/**
 * The items a search shows: those whose id, label or group label holds the
 * query, and from three letters those with a keyword starting with it or
 * holding it after a space, as Render's tree picker matches. An empty query
 * shows every item.
 */
export function searchEventPickerItems<T extends EventPickerItem>(
  items: readonly T[],
  query: string,
  label: (item: T) => string,
  groupLabel: (group: string) => string,
): readonly T[] {
  const needle = query.trim().toLocaleLowerCase();
  if (!needle) return items;
  return items.filter((item) => {
    const fields = [
      item.id,
      label(item),
      item.group === null ? "" : groupLabel(item.group),
    ];
    if (fields.some((f) => f.toLocaleLowerCase().includes(needle))) {
      return true;
    }
    if (needle.length < KEYWORD_MIN) return false;
    return (item.keywords ?? []).some((keyword) => {
      const k = keyword.toLocaleLowerCase();
      return k.startsWith(needle) || k.includes(` ${needle}`);
    });
  });
}

/**
 * "All events": a click while any type is picked clears every type, else it
 * picks every one.
 */
export function toggleAllEvents(
  picked: readonly string[],
  all: readonly string[],
): string[] {
  return picked.length > 0 ? [] : [...all];
}

/**
 * A group's checkbox: a click clears the group's shown types when any of them
 * is picked, else it picks them all.
 */
export function toggleEventGroup(
  picked: readonly string[],
  group: readonly string[],
): string[] {
  return group.some((id) => picked.includes(id))
    ? picked.filter((id) => !group.includes(id))
    : [...new Set([...picked, ...group])];
}

/** One type's checkbox. */
export function toggleEventType(
  picked: readonly string[],
  id: string,
): string[] {
  return picked.includes(id) ? picked.filter((p) => p !== id) : [...picked, id];
}
