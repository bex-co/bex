import { cn } from "@/common/lib/utils/utils";
import { useState } from "react";
import { ExternalLink, Pencil } from "lucide-react";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectSeparator,
  SelectTrigger,
  SelectValue,
} from "@/common/components/ui/select.tsx";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogForm,
  DialogHeader,
  DialogTitle,
} from "@/common/components/ui/dialog.tsx";
import { Button } from "@/common/components/ui/button.tsx";
import { Input } from "@/common/components/ui/input.tsx";
import { Label } from "@/common/components/ui/label.tsx";
import { useCustomWindow } from "@/features/metrics/hooks/use-custom-window";
import {
  CUSTOM_RANGE_CLASS,
  RANGE_LABEL_KEYS,
  RANGE_PRESETS,
  RANGE_SELECT_WIDTH_CLASS,
  boundFloorMs,
  isCustomRange,
  makeCustomRange,
  parseRangePreset,
  presetWithinBound,
  rangeToSearch,
  type RangeBound,
  type RangePreset,
  type RangeSelection,
} from "@/features/metrics/lib/range";
import { useTranslations } from "@/common/hooks/use-translations";
import { formatMediumDateTime } from "@/common/lib/format";
import { searchHref } from "@/features/logs/lib/log-search";

// The "Custom" dropdown value — a sentinel that opens the date-time picker
// instead of applying a preset (w5/m56).
const CUSTOM = "custom";
// The Live tail entry's value (Render's `timeRange` spelling, w3/m537).
const LIVE_TAIL = "live";

/**
 * A log explorer's Live tail entry (w3/m537): Render's range list starts with
 * it. The explorer owns what it means; Metrics never passes one.
 */
export interface LiveTailOption {
  label: string;
  /** Live tail is the explorer's range: the picker shows it as picked. */
  selected: boolean;
  /** Where bex's tail cannot run, the entry is disabled… */
  disabled?: boolean;
  /** …and described by the id of the visible text saying why. */
  describedBy?: string;
  onSelect: () => void;
}

export interface RangeSelectProps {
  range: RangeSelection;
  onRangeChange: (range: RangeSelection) => void;
  /** Overrides the default "Time range" accessible label (e.g. the Logs bar). */
  ariaLabel?: string;
  /**
   * How far back the range may reach: wider presets are disabled, a custom
   * start before the floor is refused, and the hint is shown under the
   * presets and in the picker.
   */
  bound?: RangeBound;
  /** Extra trigger classes from a host row (e.g. the Metrics filters,
   *  which share their row's width on a phone). */
  triggerClassName?: string;
  /** A log explorer's Live tail, listed first; `range` is ignored while it
   *  is picked. */
  liveTail?: LiveTailOption;
  /** The relative presets listed, Metrics' ladder unless a log explorer
   *  passes Render's log ranges (w3/100). */
  presets?: RangePreset[];
  /**
   * A link the custom range picker offers for the window it holds, opening
   * in a new tab while the window is valid: a log explorer's Open in metrics
   * (w4/m884) and a Metrics page's Open in logs (w4/818), Render's
   * `renderFooterLink`.
   */
  customLink?: CustomRangeLink;
}

/**
 * A custom range picker's link: `path` on the window the picker holds, as
 * `range=custom&rangeStart&rangeEnd`, which every bex Logs and Metrics page
 * reads.
 */
export interface CustomRangeLink {
  label: string;
  path: string;
}

/**
 * Render's single time-range dropdown (captured live 2026-07-17, w5/m42;
 * "Last 30 days" + "Custom" added w5/m56) — shared by the Metrics toolbar and
 * the log explorers, which list Render's log ranges instead (w3/100). Picking
 * "Custom" opens an absolute start/end picker; every relative preset applies
 * immediately. Re-picking the already-selected "Custom" is a no-op for a
 * controlled Select (Radix only fires onValueChange on a change), so an active
 * custom window gets its own "Edit custom range" action (w4/245).
 */
export function RangeSelect({
  range,
  onRangeChange,
  ariaLabel,
  bound,
  triggerClassName,
  liveTail,
  presets = RANGE_PRESETS,
  customLink,
}: RangeSelectProps) {
  const { t } = useTranslations();
  const custom = !liveTail?.selected && isCustomRange(range);
  const customWindow = useCustomWindow(custom ? range : null);
  // The trigger's label. Its own children, not the text Radix copies from the
  // picked item one render later: the trigger is as wide as its label, so it
  // would draw narrow and then grow (w3-routine/306).
  const label = liveTail?.selected
    ? liveTail.label
    : isCustomRange(range)
      ? (customWindow ?? t("metrics.rangeCustom"))
      : t(RANGE_LABEL_KEYS[range.id]);
  const [pickerOpen, setPickerOpen] = useState(false);
  // Seeded when the picker opens (in the handler, not an effect) so it prefills
  // the active custom range, else the last 24 hours.
  const [draft, setDraft] = useState<RangeDraft>(EMPTY_DRAFT);

  function openPicker() {
    const now = new Date();
    const startAt = isCustomRange(range)
      ? new Date(range.startTime)
      : new Date(now.getTime() - 24 * 60 * 60 * 1000);
    const endAt = isCustomRange(range) ? new Date(range.endTime) : now;
    const start = toLocalInput(startAt);
    const end = toLocalInput(endAt);
    setDraft({
      start,
      end,
      seed: {
        start,
        end,
        startIso: startAt.toISOString(),
        endIso: endAt.toISOString(),
      },
    });
    setPickerOpen(true);
  }

  return (
    <>
      <Select
        value={liveTail?.selected ? LIVE_TAIL : range.id}
        onValueChange={(v) => {
          if (v === CUSTOM) {
            openPicker();
            return;
          }
          if (v === LIVE_TAIL) {
            liveTail?.onSelect();
            return;
          }
          const preset = parseRangePreset(v);
          if (preset) onRangeChange(preset);
        }}
      >
        <SelectTrigger
          size="sm"
          className={cn(
            RANGE_SELECT_WIDTH_CLASS,
            triggerClassName,
            custom && CUSTOM_RANGE_CLASS,
          )}
          aria-label={ariaLabel ?? t("metrics.rangeLabel")}
          title={customWindow ?? undefined}
        >
          <SelectValue>
            <span
              className={cn(
                "truncate",
                custom &&
                  "max-sm:text-left max-sm:leading-tight max-sm:text-balance max-sm:whitespace-normal",
              )}
            >
              {label}
            </span>
          </SelectValue>
        </SelectTrigger>
        <SelectContent>
          {liveTail ? (
            <>
              <SelectItem
                value={LIVE_TAIL}
                disabled={liveTail.disabled}
                aria-describedby={
                  liveTail.disabled ? liveTail.describedBy : undefined
                }
              >
                {liveTail.label}
              </SelectItem>
              <SelectSeparator />
            </>
          ) : null}
          {presets.map((preset) => (
            <SelectItem
              key={preset.id}
              value={preset.id}
              disabled={!presetWithinBound(preset, bound)}
            >
              {t(RANGE_LABEL_KEYS[preset.id])}
            </SelectItem>
          ))}
          <SelectSeparator />
          <SelectItem value={CUSTOM}>{t("metrics.rangeCustom")}</SelectItem>
          {bound?.hint ? (
            <>
              <SelectSeparator />
              <p className="max-w-64 px-2 py-1.5 text-xs text-muted-foreground">
                {bound.hint}
              </p>
            </>
          ) : null}
        </SelectContent>
      </Select>

      {custom && (
        <Button size="sm" variant="outline" onClick={openPicker}>
          <Pencil aria-hidden="true" />
          {t("metrics.rangeCustomEdit")}
        </Button>
      )}

      <CustomRangeDialog
        open={pickerOpen}
        onOpenChange={setPickerOpen}
        draft={draft}
        onDraftChange={setDraft}
        bound={bound}
        link={customLink}
        onApply={(custom) => {
          onRangeChange(custom);
          setPickerOpen(false);
        }}
      />
    </>
  );
}

// The dialog's two local wall-time fields, plus what they were seeded with:
// a field still equal to its seed applies its original instant exactly, so an
// unchanged Apply never moves an accepted bound (w4/328 — the minute-only
// fields turned 18:28:10.123–18:28:50.987 into an empty, refused window).
interface RangeDraft {
  start: string;
  end: string;
  seed: { start: string; end: string; startIso: string; endIso: string } | null;
}

const EMPTY_DRAFT: RangeDraft = { start: "", end: "", seed: null };

// The window the dialog's fields hold, or why they hold none.
function draftRange(draft: RangeDraft) {
  const seed = draft.seed;
  return makeCustomRange(
    seed && draft.start === seed.start
      ? seed.startIso
      : fromLocalInput(draft.start),
    seed && draft.end === seed.end ? seed.endIso : fromLocalInput(draft.end),
  );
}

function CustomRangeDialog({
  open,
  onOpenChange,
  draft,
  onDraftChange,
  bound,
  link,
  onApply,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  draft: RangeDraft;
  onDraftChange: (draft: RangeDraft) => void;
  bound?: RangeBound;
  link?: CustomRangeLink;
  onApply: (custom: RangeSelection) => void;
}) {
  const { t, i18n } = useTranslations();
  const [error, setError] = useState<string | null>(null);
  const held = link ? draftRange(draft) : undefined;
  const linkHref =
    link && typeof held === "object"
      ? searchHref(link.path, { ...rangeToSearch(held) })
      : null;

  function apply() {
    const made = draftRange(draft);
    if (typeof made === "string") {
      setError(
        made === "order"
          ? t("metrics.rangeCustomErrorOrder")
          : t("metrics.rangeCustomErrorTooLong"),
      );
      return;
    }
    const floor = bound ? boundFloorMs(bound, Date.now()) : undefined;
    if (floor !== undefined && Date.parse(made.startTime) < floor) {
      setError(
        t("metrics.rangeCustomErrorTooEarly", {
          date: formatMediumDateTime(floor, i18n.language),
        }),
      );
      return;
    }
    setError(null);
    onApply(made);
  }

  // Every close — Radix dismissal and the footer Cancel alike — drops the
  // warning, or reopening shows it beside the reseeded valid dates (w4/279).
  function changeOpen(next: boolean) {
    if (!next) setError(null);
    onOpenChange(next);
  }

  return (
    <Dialog open={open} onOpenChange={changeOpen}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t("metrics.rangeCustomTitle")}</DialogTitle>
          <DialogDescription>
            {t("metrics.rangeCustomDescription")}
          </DialogDescription>
        </DialogHeader>
        <DialogForm onSubmit={apply}>
          <div className="space-y-3">
            <div className="space-y-1.5">
              <Label htmlFor="range-custom-start">
                {t("metrics.rangeCustomStart")}
              </Label>
              <Input
                id="range-custom-start"
                type="datetime-local"
                step={inputStep(draft.start)}
                // Apply checks the sliding floor as it stands then.
                min={
                  bound?.notBeforeMs
                    ? toLocalInput(new Date(bound.notBeforeMs))
                    : undefined
                }
                value={draft.start}
                onChange={(e) =>
                  onDraftChange({ ...draft, start: e.target.value })
                }
              />
            </div>
            <div className="space-y-1.5">
              <Label htmlFor="range-custom-end">
                {t("metrics.rangeCustomEnd")}
              </Label>
              <Input
                id="range-custom-end"
                type="datetime-local"
                step={inputStep(draft.end)}
                value={draft.end}
                onChange={(e) =>
                  onDraftChange({ ...draft, end: e.target.value })
                }
              />
            </div>
            {bound?.hint ? (
              <p className="text-muted-foreground text-xs">{bound.hint}</p>
            ) : null}
            {error !== null && (
              // Form-level span over start+end (not a single-field validation) —
              // announce once; aria-describedby on one input would mis-associate
              // (m101/t012 sibling decision).
              <p className="text-destructive text-sm" role="alert">
                {error}
              </p>
            )}
          </div>
          <DialogFooter>
            {link && linkHref ? (
              // Render's footer link (w4/m884): the window the fields hold, in
              // a new tab, before Cancel and Apply.
              <a
                href={linkHref}
                target="_blank"
                rel="noopener noreferrer"
                className="inline-flex items-center gap-1 self-center text-sm font-medium underline-offset-4 hover:underline sm:mr-auto"
              >
                {link.label}
                <ExternalLink className="size-3.5" aria-hidden="true" />
              </a>
            ) : null}
            <Button
              type="button"
              variant="outline"
              onClick={() => changeOpen(false)}
            >
              {t("metrics.rangeCustomCancel")}
            </Button>
            <Button type="submit">{t("metrics.rangeCustomApply")}</Button>
          </DialogFooter>
        </DialogForm>
      </DialogContent>
    </Dialog>
  );
}

/** A Date → the local wall time a datetime-local input expects: `HH:mm`,
 *  extended with seconds and milliseconds only when the instant has them, so a
 *  whole-minute range looks as it always did and a precise one stays precise. */
function toLocalInput(date: Date): string {
  const pad = (n: number, width = 2) => String(n).padStart(width, "0");
  let time = `${pad(date.getHours())}:${pad(date.getMinutes())}`;
  if (date.getSeconds() || date.getMilliseconds()) {
    time += `:${pad(date.getSeconds())}`;
    if (date.getMilliseconds()) time += `.${pad(date.getMilliseconds(), 3)}`;
  }
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}T${time}`;
}

/** The input step that lets a datetime-local hold its value's precision (the
 *  default is 60 seconds); undefined keeps the minute picker for minute values. */
function inputStep(value: string): number | undefined {
  const seconds = value.split("T")[1]?.split(":")[2];
  if (seconds === undefined) return undefined;
  return seconds.includes(".") ? 0.001 : 1;
}

/** A datetime-local value (local wall time) → an ISO instant, or "" if blank. */
function fromLocalInput(value: string): string {
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? "" : date.toISOString();
}
