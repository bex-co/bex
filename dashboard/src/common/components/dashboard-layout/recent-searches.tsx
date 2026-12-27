import { useId, useLayoutEffect, useRef } from "react";
import { History, Search, X } from "lucide-react";
import { Button } from "@/common/components/ui/button";
import { useTranslations } from "@/common/hooks/use-translations";
import { focusSearchField, recentKeys, recentRows } from "./search-focus";
import { ResultLink, type ResultTarget } from "./search-result-item";
import type { useRecentSearches } from "./use-recent-searches";

/**
 * What the search shows before anything is typed, as on Render: the names of
 * the results opened last, or a placeholder. A name that is one resource's
 * alone links to it; any other searches for it again.
 *
 * The rows are a plain list that takes focus, not cmdk options: each holds a
 * second control, which an option may not.
 */
export function RecentSearches({
  recent: { names, remember, forget, clear },
  targetOf,
  onOpenHere,
  onSearch,
}: {
  recent: ReturnType<typeof useRecentSearches>;
  /** Where the one resource of a name is, or nothing. */
  targetOf: (name: string) => ResultTarget | undefined;
  onOpenHere: () => void;
  onSearch: (name: string) => void;
}) {
  const { t } = useTranslations();
  const heading = useId();
  if (names.length === 0) {
    return (
      <div className="flex flex-col items-center gap-3 py-12 text-sm text-muted-foreground">
        <Search aria-hidden="true" className="size-8 opacity-50" />
        {t("common.topbarSearchAnything")}
      </div>
    );
  }

  /** Focus on a × that goes away moves to the next row's, or the last one's,
   *  or the search field; a pointer never took it from the field. */
  function remove(name: string, button: HTMLElement) {
    if (button === document.activeElement) {
      const others = recentRows(button).filter(
        (row) => !row.parentElement?.contains(button),
      );
      const next = others[Math.min(names.indexOf(name), others.length - 1)];
      const nextRemove = next?.parentElement?.querySelector<HTMLElement>(
        "[data-forget-search]",
      );
      if (nextRemove) nextRemove.focus();
      else focusSearchField(button);
    }
    forget(name);
  }

  return (
    <div>
      <div className="flex items-center justify-between gap-2 px-4 pt-2 pb-1">
        <h3 id={heading} className="text-xs font-medium text-muted-foreground">
          {t("common.topbarSearchRecent")}
        </h3>
        <Button
          variant="ghost"
          size="sm"
          onKeyDown={recentKeys}
          onClick={(event) => {
            focusSearchField(event.currentTarget);
            clear();
          }}
        >
          {t("common.topbarSearchClearRecent")}
        </Button>
      </div>
      <ul
        aria-labelledby={heading}
        className="max-h-[300px] overflow-y-auto px-2 pb-2"
      >
        {names.map((name) => (
          <li key={name} className="flex items-center gap-1">
            <RecentRow
              name={name}
              target={targetOf(name)}
              onOpen={() => remember(name)}
              onOpenHere={onOpenHere}
              onSearch={() => onSearch(name)}
            />
            <Button
              variant="ghost"
              size="icon-sm"
              data-forget-search=""
              aria-label={t("common.topbarSearchForget", { name })}
              onKeyDown={recentKeys}
              onMouseDown={(event) => event.preventDefault()}
              onClick={(event) => remove(name, event.currentTarget)}
            >
              <X />
            </Button>
          </li>
        ))}
      </ul>
    </div>
  );
}

/** A recent search: a link where it leads to one resource, else a button. */
function RecentRow({
  name,
  target,
  onOpen,
  onOpenHere,
  onSearch,
}: {
  name: string;
  target: ResultTarget | undefined;
  onOpen: () => void;
  onOpenHere: () => void;
  onSearch: () => void;
}) {
  const row = useRef<HTMLElement | null>(null);
  const hadFocus = useRef(false);
  const isLink = target !== undefined;
  // The button becomes a link once the lists are read, and takes the focus
  // along.
  useLayoutEffect(() => {
    if (hadFocus.current) row.current?.focus();
  }, [isLink]);

  const shared = {
    ref: (element: HTMLElement | null) => {
      row.current = element;
    },
    "data-recent-search": "",
    onKeyDown: recentKeys,
    onFocus: () => {
      hadFocus.current = true;
    },
    onBlur: () => {
      hadFocus.current = false;
    },
    className:
      "flex min-w-0 flex-1 cursor-pointer items-center gap-2 rounded-sm px-2 py-3 text-left text-sm hover:bg-accent hover:text-accent-foreground focus-visible:bg-accent focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring",
    children: (
      <>
        <History
          aria-hidden="true"
          className="size-4 shrink-0 text-muted-foreground"
        />
        <span className="truncate" title={name}>
          {name}
        </span>
      </>
    ),
  };
  return target ? (
    <ResultLink
      {...shared}
      target={target}
      onOpen={onOpen}
      onOpenHere={onOpenHere}
    />
  ) : (
    <button
      {...shared}
      type="button"
      onClick={(event) => {
        focusSearchField(event.currentTarget);
        onOpen();
        onSearch();
      }}
    />
  );
}
