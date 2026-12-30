import { useEffect, useId, useRef, useState, type KeyboardEvent } from "react";
import { ExternalLink, Search, X } from "lucide-react";
import { useTranslations } from "@/common/hooks/use-translations";
import { instanceIdForSlug, instanceSlug } from "@/common/lib/instance-slug";
import { cn } from "@/common/lib/utils/utils";
import type { en } from "@/i18n";
import {
  parseSearchOperators,
  trailingSearchField,
  SEARCH_FIELD_EXAMPLES,
  SEARCH_FIELD_NAMES,
} from "../lib/log-search-operators";
import {
  STRUCTURED_FILTER_KEYS,
  type LogFilters,
  type StructuredFilterKey,
} from "../types";

/** bex's logging docs' search syntax section, as Render's "Syntax tips" opens
 *  its own. */
export const LOG_SYNTAX_DOCS_URL =
  "https://bex.co/docs/platform/logging#wildcards-and-regular-expressions";

/** A chip being typed: its field and the value typed so far. */
interface Editing {
  field: StructuredFilterKey;
  draft: string;
}

interface LogSearchBoxProps {
  /** Remount on external navigation to replace even an unsubmitted draft. */
  filters: Pick<LogFilters, "text" | StructuredFilterKey>;
  /** A chip edit, or the text and all supported operators together on Enter. */
  onCommit: (
    patch: Partial<Pick<LogFilters, "text" | StructuredFilterKey>>,
  ) => void;
  /** The fields "Add a filter" offers, in Render's order (`searchFields`). */
  fields: readonly StructuredFilterKey[];
  /** Each field's known values, listed under its chip while it is edited. */
  values?: Partial<Record<StructuredFilterKey, readonly string[]>>;
  /** The service the explorer reads, whose instance a typed slug names
   *  (`instanceIdForSlug`); absent where it reads several. */
  resource?: string;
  /** Example values in place of Render's (a service's own host names). */
  examples?: Partial<Record<StructuredFilterKey, string>>;
  /** Told which field's chip is being typed (null once none is), for a
   *  caller that reads that field's values only then. */
  onEditField?: (key: StructuredFilterKey | null) => void;
  /** The text box, which the explorer's `/` focuses. */
  inputRef?: (input: HTMLInputElement | null) => void;
  disabled?: boolean;
  placeholder: string;
  className?: string;
  /** The box's height, as the explorer's other controls have it. */
  heightClassName?: string;
}

/**
 * A log explorer's search box, as Render's (`log-filters-*.js`): focusing it
 * opens "Add a filter", the fields its log type carries with Render's
 * example values, narrowed by the typed text, with a "Syntax tips" link.
 * ↑/↓ move through it and Enter picks one; typing a field's name and `:`
 * picks it too. A picked field becomes a chip in the box whose value is
 * typed or picked from "Common filter values", and Enter sets it. A chip's
 * ✕, or Backspace in an empty box or an empty chip, removes it. Each chip is
 * the structured filter the explorer already keeps (and its URL carries), so
 * a filter set anywhere else shows here too. Esc leaves the box, and Tab
 * closes the menu as the focus moves on.
 */
export function LogSearchBox({
  onCommit,
  filters,
  fields,
  values,
  resource,
  examples,
  onEditField,
  inputRef,
  disabled,
  placeholder,
  className,
  heightClassName = "min-h-8",
}: LogSearchBoxProps) {
  const { t } = useTranslations();
  const id = useId();
  const menuId = `${id}-fields`;
  const valuesId = `${id}-values`;
  const textRef = useRef<HTMLInputElement | null>(null);
  const chipRef = useRef<HTMLInputElement | null>(null);
  const [text, setText] = useState(filters.text);
  const [menuOpen, setMenuOpen] = useState(false);
  const [highlight, setHighlight] = useState(-1);
  const [editing, setEditing] = useState<Editing | null>(null);
  const [valueHighlight, setValueHighlight] = useState(-1);
  // The chip being typed as the latest event left it, ahead of the render
  // that shows it: a key settling it and the blur that follows must settle it
  // once.
  const editingNow = useRef<Editing | null>(null);
  const edit = (next: Editing | null) => {
    editingNow.current = next;
    setEditing(next);
    setValueHighlight(-1);
  };
  // The chips in the order they were added, as Render's keep them.
  const [order, setOrder] = useState<StructuredFilterKey[]>([]);

  const active = STRUCTURED_FILTER_KEYS.filter((key) => filters[key] !== "");
  const chips = [
    ...order.filter((key) => active.includes(key)),
    ...active.filter((key) => !order.includes(key)),
  ];
  // A field just picked is a chip still waiting for its value.
  if (editing && !chips.includes(editing.field)) chips.push(editing.field);

  const offered = fields.filter((key) => !chips.includes(key));
  const query = text.trim().toLowerCase();
  const items = offered.filter((key) =>
    SEARCH_FIELD_NAMES[key].includes(query),
  );
  const showMenu = menuOpen && !editing && items.length > 0;
  const example = (key: StructuredFilterKey) =>
    examples?.[key] || SEARCH_FIELD_EXAMPLES[key];

  const known = editing ? (values?.[editing.field] ?? []) : [];
  const valueQuery = editing?.draft.trim().toLowerCase() ?? "";
  const valueItems = known.filter((value) =>
    value.toLowerCase().includes(valueQuery),
  );

  const editingField = editing?.field ?? null;
  useEffect(() => {
    if (!editingField) return;
    chipRef.current?.focus();
    onEditField?.(editingField);
    return () => onEditField?.(null);
  }, [editingField, onEditField]);

  const setTextRef = (node: HTMLInputElement | null) => {
    textRef.current = node;
    inputRef?.(node);
  };
  const display = (key: StructuredFilterKey, value: string) =>
    key === "instance" ? instanceSlug(value) : value;
  // A typed `instance:` slug is sent as the id it names (w6/353).
  const instanceId = (value: string) =>
    instanceIdForSlug(value, { resource, known: values?.instance });
  const closeMenu = () => {
    setMenuOpen(false);
    setHighlight(-1);
  };

  const pickField = (field: StructuredFilterKey, rest: string) => {
    if (rest !== text) setText(rest);
    edit({ field, draft: "" });
    closeMenu();
  };
  // Sets the chip being typed to `value` (what was typed when absent); an
  // empty value removes it. `refocus` takes the keyboard back to the text.
  const settleChip = (value?: string, refocus = false) => {
    const current = editingNow.current;
    if (!current) return;
    const { field } = current;
    const typed = (value ?? current.draft).trim();
    const next = field === "instance" ? instanceId(typed) : typed;
    edit(null);
    if (next !== filters[field]) onCommit({ [field]: next });
    if (next) {
      setOrder((keys) => [...keys.filter((key) => key !== field), field]);
    }
    if (refocus) textRef.current?.focus();
  };
  const removeChip = (field: StructuredFilterKey) => {
    if (editingNow.current?.field === field) edit(null);
    if (filters[field] !== "") onCommit({ [field]: "" });
    textRef.current?.focus();
  };

  const onTextKeyDown = (event: KeyboardEvent<HTMLInputElement>) => {
    if (event.nativeEvent.isComposing || event.keyCode === 229) return;
    const arrow = event.key === "ArrowDown" || event.key === "ArrowUp";
    const modified =
      event.shiftKey || event.metaKey || event.altKey || event.ctrlKey;
    if (!arrow || (!modified && items.length > 0)) {
      if (arrow || event.key === "Enter") {
        event.preventDefault();
        event.stopPropagation();
      }
      if (arrow) {
        setHighlight(wrapIndex(highlight, event.key, items.length));
      } else if (event.key === "Enter") {
        if (modified || event.repeat) return;
        const item = items[highlight];
        if (item) {
          pickField(item, text);
        } else {
          const parsed = parseSearchOperators(text, fields);
          setText(parsed.text);
          closeMenu();
          const patch = { text: parsed.text, ...parsed.filters };
          if (patch.instance !== undefined) {
            patch.instance = instanceId(patch.instance);
          }
          onCommit(patch);
        }
        return;
      } else if (
        event.key === ":" &&
        event.currentTarget.selectionStart === text.length
      ) {
        const picked = trailingSearchField(text, offered);
        if (picked) {
          event.preventDefault();
          pickField(picked.field, picked.rest);
          return;
        }
      }
    }
    if (event.key === "Backspace" && text === "" && chips.length > 0) {
      removeChip(chips[chips.length - 1]);
    }
    if (event.key === "Escape") {
      // The box's own: it closes, and full screen stays (Render's).
      event.preventDefault();
      closeMenu();
      textRef.current?.blur();
    } else if (event.key === "Tab") {
      // Render's box closes its menu and lets the focus move on, past it.
      closeMenu();
    } else {
      setMenuOpen(true);
    }
  };

  const onChipKeyDown = (event: KeyboardEvent<HTMLInputElement>) => {
    const current = editingNow.current;
    if (!current) return;
    if (event.nativeEvent.isComposing || event.keyCode === 229) return;
    const arrow = event.key === "ArrowDown" || event.key === "ArrowUp";
    if (arrow && valueItems.length > 0) {
      event.preventDefault();
      setValueHighlight(
        wrapIndex(valueHighlight, event.key, valueItems.length),
      );
    } else if (event.key === "Enter") {
      event.preventDefault();
      event.stopPropagation();
      settleChip(valueItems[valueHighlight], true);
    } else if (event.key === "Backspace" && current.draft === "") {
      event.preventDefault();
      removeChip(current.field);
    } else if (event.key === "Escape") {
      // Leaves the chip as it was.
      event.preventDefault();
      edit(null);
      textRef.current?.focus();
    }
  };

  return (
    <div
      data-log-search=""
      className={cn("relative min-w-48 flex-1 max-sm:min-w-0", className)}
      onBlur={(event) => {
        // Focus leaving the box (from its Syntax tips too) closes its menu.
        if (!event.currentTarget.contains(event.relatedTarget as Node | null)) {
          closeMenu();
        }
      }}
    >
      {/* A click anywhere in the box but a chip types in it. */}
      {/* eslint-disable-next-line jsx-a11y-x/click-events-have-key-events,jsx-a11y-x/no-static-element-interactions -- the text box inside takes the keyboard */}
      <div
        // The box, not the fields in it, is a touch layout's 44px target
        // (style.css). Its padding leaves a line 24px in the 32px box.
        data-touch-box=""
        onClick={(event) => {
          if (event.target === event.currentTarget) textRef.current?.focus();
        }}
        className={cn(
          "border-muted-foreground/70 dark:bg-input/30 flex w-full flex-wrap items-center gap-1 rounded-md border bg-transparent py-[3px] pr-2 pl-8 shadow-xs transition-[color,box-shadow]",
          "focus-within:border-ring focus-within:ring-ring focus-within:ring-2",
          disabled && "pointer-events-none opacity-50",
          heightClassName,
        )}
      >
        {/* In the first line, so centred on it at any height and however many
            lines the chips take. It lies in the box's left padding: its
            margins and the gap after it cancel its width. */}
        <Search className="pointer-events-none mr-1 -ml-6 size-4 shrink-0 text-muted-foreground" />
        {chips.map((key) => {
          const name = SEARCH_FIELD_NAMES[key];
          const value = filters[key];
          return (
            <span
              key={key}
              data-log-search-chip=""
              // Never so wide that the empty text field after it (below)
              // needs a line of its own.
              className="inline-flex max-w-[calc(100%-2px)] min-w-0 items-center gap-0.5 rounded-sm bg-secondary pl-1.5 font-mono text-xs text-secondary-foreground"
            >
              {editing?.field === key ? (
                <label className="flex min-w-0 items-center">
                  {name}:
                  <input
                    ref={chipRef}
                    value={editing.draft}
                    aria-label={t("logs.filterValueLabel", { label: name })}
                    aria-autocomplete="list"
                    aria-controls={valuesId}
                    aria-activedescendant={
                      valueHighlight >= 0
                        ? `${valuesId}-${valueHighlight}`
                        : undefined
                    }
                    autoComplete="off"
                    spellCheck={false}
                    onChange={(event) =>
                      edit({ field: key, draft: event.target.value })
                    }
                    onKeyDown={onChipKeyDown}
                    // Focus leaving keeps what was typed.
                    onBlur={() => settleChip()}
                    className="ml-1 field-sizing-content max-w-60 min-w-3 bg-transparent py-0.5 outline-none"
                  />
                </label>
              ) : (
                <button
                  type="button"
                  title={`${name}: ${value}`}
                  onClick={() => edit({ field: key, draft: value })}
                  className="min-w-0 py-0.5 text-left"
                >
                  {/* Cut here, not on the button: a touch layout's hit area
                      reaches past the button (style.css). */}
                  <span className="block truncate">
                    {name}: {display(key, value)}
                  </span>
                </button>
              )}
              <button
                type="button"
                aria-label={t("logs.chipRemove", { label: name })}
                onClick={() => removeChip(key)}
                className="hover:bg-muted-foreground/20 shrink-0 rounded-sm p-1"
              >
                <X className="size-3" />
              </button>
            </span>
          );
        })}
        <input
          ref={setTextRef}
          enterKeyHint="search"
          value={text}
          // Uneditable until handlers attach: text typed into the server HTML
          // is wiped by hydration (w4/m219).
          disabled={disabled}
          placeholder={chips.length > 0 ? undefined : placeholder}
          aria-label={placeholder}
          aria-autocomplete="list"
          aria-controls={showMenu ? menuId : undefined}
          aria-activedescendant={
            showMenu && highlight >= 0 ? `${menuId}-${highlight}` : undefined
          }
          autoComplete="off"
          spellCheck={false}
          onChange={(event) => {
            setText(event.target.value);
            setHighlight(-1);
          }}
          onFocus={() => setMenuOpen(true)}
          onBlur={(event) => {
            // Into its menu (Syntax tips), the menu stays.
            const panel = document.getElementById(`${menuId}-panel`);
            if (!panel?.contains(event.relatedTarget as Node | null)) {
              closeMenu();
            }
          }}
          onKeyDown={onTextKeyDown}
          className={cn(
            "placeholder:text-muted-foreground h-6 bg-transparent text-base text-ellipsis outline-none md:text-sm",
            // After a chip there is no placeholder to show, so an empty field
            // is only a caret wide and stays on the chip's line. It grows with
            // its text, and takes the next line once that does not fit.
            chips.length > 0
              ? "field-sizing-content -mr-1 max-w-full min-w-0.5 flex-auto"
              : "min-w-[min(6rem,100%)] flex-1",
          )}
        />
      </div>
      {showMenu ? (
        <SuggestionMenu
          id={menuId}
          heading={t("logs.addFilter")}
          hint="logs.enterToAddFilter"
          highlight={highlight}
          onHighlight={setHighlight}
          onPick={(index) => pickField(items[index], text)}
          options={items.map((key) => ({
            key,
            label: `${SEARCH_FIELD_NAMES[key]}:`,
            detail: example(key),
          }))}
        />
      ) : null}
      {editing ? (
        <SuggestionMenu
          id={valuesId}
          heading={t("logs.commonFilterValues")}
          hint="logs.enterToSearch"
          highlight={valueHighlight}
          onHighlight={setValueHighlight}
          onPick={(index) => settleChip(valueItems[index], true)}
          options={valueItems.map((value) => ({
            key: value,
            label: display(editing.field, value),
          }))}
          // A field with no known values shows Render's examples instead;
          // values the typed text rules out show nothing.
          empty={known.length === 0 ? example(editing.field) : undefined}
        />
      ) : null}
    </div>
  );
}

/** The option ↑ or ↓ moves to from `index` (-1: none), wrapping round. */
function wrapIndex(index: number, key: string, length: number): number {
  const next = index + (key === "ArrowDown" ? 1 : -1);
  return next < 0 ? length - 1 : next >= length ? 0 : next;
}

/**
 * One of the box's menus, under it: a heading, options the box's own text
 * input moves through (it keeps the focus, and the menu takes no
 * pointer-down that would take it), and Render's footer, "Syntax tips" and
 * the keys.
 */
function SuggestionMenu({
  id,
  heading,
  hint,
  options,
  highlight,
  onHighlight,
  onPick,
  empty,
}: {
  id: string;
  heading: string;
  hint: "logs.enterToAddFilter" | "logs.enterToSearch";
  options: { key: string; label: string; detail?: string }[];
  highlight: number;
  onHighlight: (index: number) => void;
  onPick: (index: number) => void;
  empty?: string;
}) {
  const { t } = useTranslations();
  useEffect(() => {
    if (highlight < 0) return;
    document
      .getElementById(`${id}-${highlight}`)
      ?.scrollIntoView?.({ block: "nearest" });
  }, [id, highlight]);
  if (options.length === 0 && !empty) return null;
  return (
    // eslint-disable-next-line jsx-a11y-x/no-static-element-interactions -- keeps the focus in the box's input while a pointer picks
    <div
      id={`${id}-panel`}
      onMouseDown={(event) => event.preventDefault()}
      className="absolute inset-x-0 top-full z-50 mt-1 overflow-hidden rounded-md border bg-popover text-popover-foreground shadow-md"
    >
      <p
        id={`${id}-heading`}
        className="px-3 pt-3 pb-1 text-xs text-muted-foreground"
      >
        {heading}
      </p>
      {options.length > 0 ? (
        <ul
          id={id}
          role="listbox"
          aria-labelledby={`${id}-heading`}
          onMouseLeave={() => onHighlight(-1)}
          className="max-h-[400px] overflow-y-auto overscroll-contain pb-1"
        >
          {options.map((option, index) => (
            // The box's input moves through the options and picks one.
            // eslint-disable-next-line jsx-a11y-x/click-events-have-key-events
            <li
              key={option.key}
              id={`${id}-${index}`}
              role="option"
              aria-selected={index === highlight}
              tabIndex={-1}
              onClick={() => onPick(index)}
              onMouseEnter={() => onHighlight(index)}
              className={cn(
                "flex cursor-pointer items-center gap-2 px-3 py-1.5 text-sm",
                index === highlight && "bg-accent text-accent-foreground",
              )}
            >
              <span className="shrink-0 rounded-sm bg-muted px-1.5 py-0.5 font-mono text-xs">
                {option.label}
              </span>
              <span className="min-w-0 flex-1 truncate text-muted-foreground">
                {option.detail}
              </span>
              {index === highlight ? (
                <KeyHint message={hint} keys={["enter"]} />
              ) : null}
            </li>
          ))}
        </ul>
      ) : (
        <p
          id={id}
          className="px-3 py-3 text-center text-sm text-muted-foreground"
        >
          {empty}
        </p>
      )}
      <div className="flex h-9 items-center justify-between gap-2 border-t px-3 text-xs">
        <a
          href={LOG_SYNTAX_DOCS_URL}
          target="_blank"
          rel="noopener noreferrer"
          className="inline-flex items-center gap-1 rounded-xs text-primary underline-offset-2 hover:underline focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
        >
          {t("logs.syntaxTips")}
          <ExternalLink aria-hidden className="size-3" />
        </a>
        <KeyHint
          message="logs.arrowsToNavigate"
          keys={["↑", "↓"]}
          className="max-sm:hidden"
        />
      </div>
    </div>
  );
}

/** A hint naming keys, each drawn as a key cap (Render's "Press ⏎ to …"). */
function KeyHint({
  message,
  keys,
  className,
}: {
  message: keyof typeof en;
  keys: string[];
  className?: string;
}) {
  const { t } = useTranslations();
  const [before, after = ""] = t(message, { key: "\u0000" }).split("\u0000");
  return (
    <span
      className={cn(
        "flex shrink-0 items-center gap-1 text-xs text-muted-foreground",
        className,
      )}
    >
      {before}
      {keys.map((key) => (
        <kbd
          key={key}
          className="rounded-sm border bg-background px-1 font-sans text-[11px]"
        >
          {key}
        </kbd>
      ))}
      {after}
    </span>
  );
}
