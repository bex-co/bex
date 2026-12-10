import { useState, type KeyboardEvent } from "react";
import { Check, ChevronDown, X } from "lucide-react";
import { Button } from "@/common/components/ui/button";
import {
  Command,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
  CommandSeparator,
} from "@/common/components/ui/command";
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from "@/common/components/ui/popover";
import { useTranslations } from "@/common/hooks/use-translations";
import { cn } from "@/common/lib/utils/utils";

export interface MetricsMultiSelectProps<T extends string> {
  /** The filter's name on its button and its menu ("Status Code"). */
  label: string;
  /** The values picked, in the order they were picked. */
  value: readonly T[];
  onChange: (value: T[]) => void;
  /** What the menu offers; the filter box narrows them as it is typed in. */
  options: readonly T[];
  /**
   * Values listed before the options and left as the server sent them: the
   * filter box does not narrow them (Render's Path suggestions).
   */
  suggestions?: readonly T[];
  /** The button's value while none is picked. */
  allLabel: string;
  filterPlaceholder: string;
  /** What the menu says when it has nothing to list. */
  emptyText: string;
  /** A caption over the options not picked ("Most common"). */
  caption?: string;
  /** How a value reads in the menu and on the button. */
  formatOption?: (value: T) => string;
  /** Called with the filter box's text as it changes. */
  onSearch?: (text: string) => void;
  /**
   * Enter picks the typed text when no listed value matches it: only for a
   * filter whose values are any string.
   */
  allowCustom?: boolean;
  onOpenChange?: (open: boolean) => void;
  /** Values read in a monospace face, as Render's codes, hosts and paths do. */
  mono?: boolean;
  /** The button opens no menu: Render's Host and Path below Pro (w37/m924). */
  disabled?: boolean;
  /** The id of what describes a disabled filter, for a screen reader. */
  describedBy?: string;
  className?: string;
}

/**
 * Render's metrics multi-select (its metrics chunk's `Xe`, read 2026-12-09):
 * the button names the filter and the value picked, All while none is, or
 * how many. Its menu has a filter box over the list, then Clear filters and
 * the values picked, the caption, any suggestions and the other values the
 * filter matches, or the empty text. Picking a value keeps the menu open;
 * Clear filters picks none and closes it. With `allowCustom`, Enter on text no
 * listed value matches picks the text itself (Render's Path `onAdd`).
 */
export function MetricsMultiSelect<T extends string>({
  label,
  value,
  onChange,
  options,
  suggestions = [],
  allLabel,
  filterPlaceholder,
  emptyText,
  caption,
  formatOption = (option) => option,
  onSearch,
  allowCustom = false,
  onOpenChange,
  mono = false,
  disabled = false,
  describedBy,
  className,
}: MetricsMultiSelectProps<T>) {
  const { t } = useTranslations();
  const [open, setOpen] = useState(false);
  const [filter, setFilter] = useState("");
  const typed = filter.trim();
  const needle = typed.toLowerCase();
  const picked =
    value.length === 0
      ? allLabel
      : value.length === 1
        ? formatOption(value[0])
        : String(value.length);
  const others = options.filter(
    (option) =>
      !value.includes(option) &&
      formatOption(option).toLowerCase().includes(needle),
  );
  const suggested = suggestions.filter(
    (suggestion) =>
      !value.includes(suggestion) && !options.includes(suggestion),
  );
  const listed = [...suggested, ...others];
  const noMatch = typed !== "" && others.length === 0;

  const search = (text: string) => {
    setFilter(text);
    onSearch?.(text);
  };
  const setMenuOpen = (next: boolean) => {
    setOpen(next);
    if (!next) search("");
    onOpenChange?.(next);
  };
  const toggle = (option: T) =>
    onChange(
      value.includes(option)
        ? value.filter((other) => other !== option)
        : [...value, option],
    );
  const onKeyDown = (event: KeyboardEvent) => {
    if (
      allowCustom &&
      event.key === "Enter" &&
      typed !== "" &&
      ![...value, ...others].some(
        (option) => formatOption(option).toLowerCase() === needle,
      )
    ) {
      // Before cmdk would pick the highlighted value instead.
      event.preventDefault();
      // allowCustom is typed for string-valued filters alone.
      const custom = typed as T;
      if (!value.includes(custom)) onChange([...value, custom]);
      search("");
    }
  };
  const item = (option: T) => {
    const checked = value.includes(option);
    return (
      <CommandItem
        key={option}
        value={option}
        aria-checked={checked}
        onSelect={() => toggle(option)}
      >
        <Check className={checked ? undefined : "invisible"} />
        <span className={cn("min-w-0 break-all", mono && "font-mono")}>
          {formatOption(option)}
        </span>
      </CommandItem>
    );
  };

  return (
    <Popover open={open} onOpenChange={setMenuOpen}>
      <PopoverTrigger asChild>
        <Button
          variant="outline"
          size="sm"
          className={cn("justify-between gap-2 font-normal", className)}
          disabled={disabled}
          aria-describedby={describedBy}
          aria-label={`${label}: ${picked}`}
          title={value.length === 1 ? picked : undefined}
        >
          <span className="text-muted-foreground">{label}</span>
          <span
            className={cn(
              "min-w-0 truncate",
              mono && value.length === 1 && "font-mono",
            )}
          >
            {picked}
          </span>
          <ChevronDown className="opacity-50" />
        </Button>
      </PopoverTrigger>
      <PopoverContent align="start" aria-label={label} className="w-80 p-0">
        <Command shouldFilter={false} label={label} onKeyDown={onKeyDown}>
          <CommandInput
            value={filter}
            onValueChange={search}
            placeholder={filterPlaceholder}
          />
          <CommandList label={label}>
            {value.length > 0 ? (
              <>
                <CommandGroup>
                  <CommandItem
                    // Not a value: the menu's own action.
                    value={"\u0000clear"}
                    onSelect={() => {
                      onChange([]);
                      setMenuOpen(false);
                    }}
                  >
                    <X />
                    {t("logs.clearFilters")}
                  </CommandItem>
                  {value.map(item)}
                </CommandGroup>
                <CommandSeparator />
              </>
            ) : null}
            {caption && !noMatch ? (
              <p className="px-3 pt-2 pb-1 text-xs text-muted-foreground">
                {caption}
              </p>
            ) : null}
            {listed.length > 0 ? (
              <CommandGroup>{listed.map(item)}</CommandGroup>
            ) : (
              <p className="px-3 py-2 text-center text-sm">{emptyText}</p>
            )}
          </CommandList>
        </Command>
      </PopoverContent>
    </Popover>
  );
}
