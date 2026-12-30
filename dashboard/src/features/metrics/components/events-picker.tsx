import { Fragment, useRef, useState, type Ref } from "react";
import { ChevronDown, ListFilter } from "lucide-react";
import { Badge } from "@/common/components/ui/badge";
import { Button } from "@/common/components/ui/button";
import { Checkbox } from "@/common/components/ui/checkbox";
import { Input } from "@/common/components/ui/input";
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from "@/common/components/ui/popover";
import { useTranslations } from "@/common/hooks/use-translations";
import { cn } from "@/common/lib/utils/utils";
import {
  checkboxState,
  searchEventPickerItems,
  toggleAllEvents,
  toggleEventGroup,
  toggleEventType,
  type EventPickerItem,
} from "@/features/metrics/lib/event-picker";

// An option row: a 44px target on a touch layout.
const OPTION_CLASS =
  "flex cursor-pointer items-center gap-3 rounded-md px-2 py-1.5 text-sm hover:bg-muted/50 max-lg:min-h-11 pointer-coarse:min-h-11";

/**
 * Render's events picker on a Metrics toolbar (w37/m1007, w37/020): a button
 * reading its label ("Events" on Postgres, "Filter events" on services) with
 * the count of picked types, opening a 400-pixel menu at its bottom right with
 * a search box, "All events", and each group's checkbox, collapse button and
 * types (plus ungrouped items where `group === null`). The items come in the
 * order the menu lists them.
 */
export function EventsPicker({
  items,
  picked,
  onChange,
  groupLabel,
  label: labelProp,
  triggerRef,
}: {
  items: readonly EventPickerItem[];
  picked: readonly string[];
  onChange: (picked: string[]) => void;
  /** A group's translated name. */
  groupLabel: (group: string) => string;
  /** Trigger and menu accessible label; defaults to Postgres's "Events". */
  label?: string;
  triggerRef?: Ref<HTMLButtonElement>;
}) {
  const { t } = useTranslations();
  const [query, setQuery] = useState("");
  const box = useRef<HTMLInputElement>(null);
  const [collapsed, setCollapsed] = useState<ReadonlySet<string>>(new Set());
  const label = (item: EventPickerItem) => t(item.labelKey);
  const shown = searchEventPickerItems(items, query, label, groupLabel);
  const groups = new Map<string | null, EventPickerItem[]>();
  for (const item of shown) {
    const members = groups.get(item.group);
    if (members) members.push(item);
    else groups.set(item.group, [item]);
  }
  const searching = query.trim() !== "";
  const all = items.map((item) => item.id);
  const allState = checkboxState(picked.length, all.length);
  const title = labelProp ?? t("metrics.eventsPicker");

  const itemRows = (group: readonly EventPickerItem[]) =>
    group.map((item) => (
      <li key={item.id}>
        <label className={OPTION_CLASS}>
          <Checkbox
            checked={picked.includes(item.id)}
            onCheckedChange={() => onChange(toggleEventType(picked, item.id))}
            aria-label={label(item)}
          />
          {label(item)}
        </label>
      </li>
    ));

  return (
    <Popover>
      <PopoverTrigger asChild>
        <Button
          ref={triggerRef}
          variant="outline"
          size="sm"
          className="font-normal max-lg:min-w-11 pointer-coarse:min-w-11"
        >
          <ListFilter aria-hidden="true" />
          <span className="max-sm:sr-only">{title}</span>{" "}
          <Badge variant="secondary" className="max-sm:hidden">
            {picked.length}
          </Badge>
        </Button>
      </PopoverTrigger>
      <PopoverContent
        align="end"
        collisionPadding={8}
        aria-label={title}
        className="w-[400px] max-w-[calc(100vw-1rem)] p-0 max-sm:w-[300px]"
      >
        <div className="space-y-3 border-b p-4">
          <Input
            ref={box}
            type="search"
            value={query}
            onChange={(event) => {
              const next = event.target.value;
              setQuery(next);
              // A search opens the groups it matches, as Render's.
              if (next.trim()) setCollapsed(new Set());
            }}
            placeholder={t("metrics.eventsPickerSearch")}
            aria-label={t("metrics.eventsPickerSearch")}
            autoComplete="off"
          />
          <label className={cn(OPTION_CLASS, "font-semibold")}>
            <Checkbox
              checked={allState}
              onCheckedChange={() => onChange(toggleAllEvents(picked, all))}
              aria-label={t("metrics.eventsFilterAll")}
            />
            {t("metrics.eventsFilterAll")}
          </label>
        </div>
        {groups.size > 0 ? (
          <ul className="h-[21.5rem] max-h-[50vh] overflow-y-auto p-2">
            {[...groups].map(([group, members]) => {
              if (group === null) {
                return (
                  <Fragment key="__ungrouped__">{itemRows(members)}</Fragment>
                );
              }
              const name = groupLabel(group);
              const ids = members.map((item) => item.id);
              const open = searching || !collapsed.has(group);
              const listId = `events-picker-${group}`;
              return (
                <li key={group}>
                  <span className="flex items-center justify-between">
                    <label className={cn(OPTION_CLASS, "flex-1")}>
                      <Checkbox
                        checked={checkboxState(
                          ids.filter((id) => picked.includes(id)).length,
                          ids.length,
                        )}
                        onCheckedChange={() =>
                          onChange(toggleEventGroup(picked, ids))
                        }
                        aria-label={name}
                      />
                      <span className="flex items-center gap-2">
                        {name}
                        {!open && (
                          <Badge variant="secondary">{members.length}</Badge>
                        )}
                      </span>
                    </label>
                    <Button
                      variant="ghost"
                      size="icon-sm"
                      aria-expanded={open}
                      aria-controls={listId}
                      aria-label={t(
                        open
                          ? "metrics.eventsPickerHideGroup"
                          : "metrics.eventsPickerShowGroup",
                        { group: name },
                      )}
                      onClick={() =>
                        setCollapsed((current) => {
                          const next = new Set(current);
                          if (next.has(group)) next.delete(group);
                          else next.add(group);
                          return next;
                        })
                      }
                    >
                      <ChevronDown
                        aria-hidden="true"
                        className={cn("transition", open && "rotate-180")}
                      />
                    </Button>
                  </span>
                  <ul id={listId} className="ps-6" hidden={!open}>
                    {itemRows(members)}
                  </ul>
                </li>
              );
            })}
          </ul>
        ) : (
          <div className="flex h-[21.5rem] max-h-[50vh] items-center justify-center gap-2 text-sm text-muted-foreground">
            <span className="font-medium">
              {t("metrics.eventsPickerNoMatches")}
            </span>
            <Button
              variant="link"
              size="sm"
              className="h-auto p-0"
              onClick={() => {
                setQuery("");
                box.current?.focus();
              }}
            >
              {t("metrics.eventsPickerResetSearch")}
            </Button>
          </div>
        )}
      </PopoverContent>
    </Popover>
  );
}
