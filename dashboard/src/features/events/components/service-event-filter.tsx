import { useMemo, useRef, useState, type Ref } from "react";
import { ListFilter } from "lucide-react";
import { cn } from "@/common/lib/utils/utils";
import { MOBILE_BREAKPOINT } from "@/common/hooks/use-mobile";
import { Button } from "@/common/components/ui/button";
import { Checkbox } from "@/common/components/ui/checkbox";
import { Input } from "@/common/components/ui/input";
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from "@/common/components/ui/popover";
import { useTranslations } from "@/common/hooks/use-translations";
import {
  SERVICE_EVENT_GROUPS,
  serviceEventFilterLabelKey,
} from "@/features/events/service-event-catalog";
import { checkboxState } from "@/features/metrics/lib/event-picker";

// Group key for feed types this build has no catalog entry for.
const UNCATALOGUED_GROUP = "other";

// An uncatalogued option is labelled by its raw wire type, not by the generic
// fallback the feed row uses: ip_allow_list_changed already maps to that string
// deliberately, so reusing it here would produce two identical, unidentifiable
// checkboxes. Module-level so the memoized group list keeps a stable dep set.
function optionLabel(
  t: (key: string) => string,
  groupKey: string,
  type: string,
): string {
  return groupKey === UNCATALOGUED_GROUP
    ? type
    : t(serviceEventFilterLabelKey(type));
}

// The filter tracks HIDDEN types, not selected ones (w6/m122). With a selected
// set, "everything" had to be enumerated from the catalog, so a type the backend
// emits but the catalog does not list was excluded by the default itself — and,
// because the option list comes from the same catalog, no user action could
// re-admit it. An exclusion set inverts that: the default (empty) shows
// everything the API returned, and only a type the user actively unchecks
// disappears. `extraTypes` carries the types present in the current feed that
// the catalog does not know, so they are controllable as well as visible.
// An option row: a 44px target on a touch layout, which the popover (portalled
// outside the page's touch region) has to size itself.
const OPTION_CLASS =
  "flex cursor-pointer items-center gap-3 rounded-md px-2 py-1.5 text-sm hover:bg-muted/50 max-lg:min-h-11 pointer-coarse:min-h-11";

export function ServiceEventFilter({
  hidden,
  onChange,
  extraTypes = [],
  disabled = false,
  triggerRef,
}: {
  hidden: Set<string>;
  onChange: (next: Set<string>) => void;
  extraTypes?: string[];
  /** Nothing to filter yet: the feed's first page is still loading. */
  disabled?: boolean;
  triggerRef?: Ref<HTMLButtonElement>;
}) {
  const { t } = useTranslations();
  const allRef = useRef<HTMLButtonElement>(null);
  const [search, setSearch] = useState("");
  const needle = search.trim().toLowerCase();
  const groups = useMemo(
    () =>
      extraTypes.length > 0
        ? [
            ...SERVICE_EVENT_GROUPS,
            { key: UNCATALOGUED_GROUP, types: extraTypes },
          ]
        : SERVICE_EVENT_GROUPS,
    [extraTypes],
  );
  const allTypes = useMemo(
    () => [...new Set(groups.flatMap((group) => group.types))],
    [groups],
  );
  const visible = useMemo(
    () =>
      groups.flatMap((group) => {
        const groupLabel = t(`services.eventsFilterGroup.${group.key}`);
        if (groupLabel.toLowerCase().includes(needle)) return [group];
        const types = group.types.filter((type) => {
          const label = optionLabel(t, group.key, type);
          return (
            label.toLowerCase().includes(needle) ||
            type.toLowerCase().includes(needle)
          );
        });
        return types.length > 0 ? [{ ...group, types }] : [];
      }),
    [groups, needle, t],
  );
  const shownCount = allTypes.filter((type) => !hidden.has(type)).length;
  const allState = checkboxState(shownCount, allTypes.length);

  function setMany(types: string[], checked: boolean) {
    const next = new Set(hidden);
    for (const type of types) {
      if (checked) next.delete(type);
      else next.add(type);
    }
    onChange(next);
  }

  return (
    <Popover>
      <PopoverTrigger asChild>
        <Button
          ref={triggerRef}
          variant="outline"
          size="sm"
          disabled={disabled}
        >
          <ListFilter className="size-3.5" aria-hidden="true" />
          {hidden.size === 0
            ? t("services.eventsFilter")
            : t("services.eventsFilterSelected", { count: shownCount })}
        </Button>
      </PopoverTrigger>
      {/* One scroller: the panel's own height cap (shared PopoverContent),
          with the search and select-all pinned above the scrolling groups
          (w4/438). */}
      <PopoverContent
        align="end"
        // Clear of the screen's edges on a phone, where it can flip upward.
        collisionPadding={8}
        // On a touch screen or a phone, focus lands on the first option, not
        // the search field: focusing it would raise the keyboard over the
        // list just opened to tick. Search takes focus when tapped.
        onOpenAutoFocus={(event) => {
          if (
            window.matchMedia?.(
              `(pointer: coarse), (max-width: ${MOBILE_BREAKPOINT - 1}px)`,
            )?.matches
          ) {
            event.preventDefault();
            allRef.current?.focus();
          }
        }}
        aria-label={t("services.eventsFilter")}
        className="max-h-[min(30rem,var(--radix-popover-content-available-height))] w-80 p-0"
      >
        <div className="bg-popover sticky top-0 z-10 space-y-2 border-b p-3">
          <Input
            value={search}
            onChange={(event) => setSearch(event.target.value)}
            placeholder={t("services.eventsFilterSearch")}
            aria-label={t("services.eventsFilterSearch")}
            autoComplete="off"
          />
          <label className={cn(OPTION_CLASS, "font-medium")}>
            <Checkbox
              ref={allRef}
              checked={allState}
              onCheckedChange={() =>
                // Select-all clears the exclusion set outright rather than
                // enumerating the catalog, so it admits every type the feed
                // carries — including one this build has never heard of.
                onChange(allState === true ? new Set(allTypes) : new Set())
              }
              aria-label={t("services.eventsFilterAll")}
            />
            {t("services.eventsFilterAll")}
          </label>
        </div>
        <div className="space-y-4 p-3">
          {visible.map((group) => {
            const shown = group.types.filter((type) => !hidden.has(type));
            const state = checkboxState(shown.length, group.types.length);
            const groupLabel = t(`services.eventsFilterGroup.${group.key}`);
            return (
              <section key={group.key} aria-label={groupLabel}>
                <label className={cn(OPTION_CLASS, "font-semibold")}>
                  <Checkbox
                    checked={state}
                    onCheckedChange={() => setMany(group.types, state !== true)}
                    aria-label={groupLabel}
                  />
                  {groupLabel}
                </label>
                <div className="space-y-0.5 ps-6">
                  {group.types.map((type) => (
                    <label key={type} className={OPTION_CLASS}>
                      <Checkbox
                        checked={!hidden.has(type)}
                        onCheckedChange={(checked) =>
                          setMany([type], checked === true)
                        }
                        aria-label={optionLabel(t, group.key, type)}
                      />
                      {optionLabel(t, group.key, type)}
                    </label>
                  ))}
                </div>
              </section>
            );
          })}
          {visible.length === 0 ? (
            <p className="text-muted-foreground px-2 py-3 text-sm">
              {t("services.eventsFilterNoMatches")}
            </p>
          ) : null}
        </div>
        {/* More types below the panel's edge fade out rather than end
            flush, so the list reads as one that scrolls. */}
        <div
          aria-hidden
          className="from-popover pointer-events-none sticky bottom-0 -mt-6 h-6 bg-linear-to-t to-transparent"
        />
      </PopoverContent>
    </Popover>
  );
}
