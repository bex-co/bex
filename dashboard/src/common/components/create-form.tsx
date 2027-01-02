import {
  createContext,
  use,
  useId,
  useState,
  type ComponentProps,
  type ReactNode,
} from "react";
import { useNavigate } from "@tanstack/react-router";
import { ArrowUpRight, ChevronDown, Loader2 } from "lucide-react";
import {
  Alert,
  AlertDescription,
  AlertTitle,
} from "@/common/components/ui/alert";
import { Button } from "@/common/components/ui/button";
import { Label } from "@/common/components/ui/label";
import { HydrationFieldset } from "@/common/components/hydration-fieldset";
import {
  Select,
  SelectContent,
  SelectTrigger,
  SelectValue,
} from "@/common/components/ui/select";
import { ReservedText } from "@/common/components/reserved-skeleton";
import { Skeleton, SkeletonSpan } from "@/common/components/ui/skeleton";
import { Switch } from "@/common/components/ui/switch";
import type { ComputePlanTier } from "@/common/components/compute-plan-list";
import { useTranslations } from "@/common/hooks/use-translations";
import { isEnterPress } from "@/common/lib/confirm-on-enter";
import type { CreateHeld } from "@/common/lib/create-held";
import { goToField } from "@/common/lib/go-to-field";
import { planPriceLabel } from "@/common/lib/plan-list";
import { cn } from "@/common/lib/utils/utils";
import {
  formatInstanceCPU,
  formatInstanceMemory,
} from "@/features/services/lib/instance-type";
import { upgradePlanTarget } from "@/features/workspaces/lib/update-plan";

/**
 * Render's create-page template, shared by every bex create page (services,
 * Postgres, Key Value, Blueprints): one field per row — the label, an
 * "Optional" mark and a one-line description in the left third, the control
 * in the right two thirds — stacked when the body column is narrow (live
 * captures of render.com/web/new, /new/database, /new/redis, 2026-11-21).
 * Rows measure the page body's container, not the viewport, so an open
 * sidebar at 768 px stacks them too.
 */
export function CreateFields({ children }: { children: ReactNode }) {
  return (
    <HydrationFieldset>
      <div className="space-y-8">{children}</div>
    </HydrationFieldset>
  );
}

/** Whether the form's submit is under way. */
const SendingContext = createContext(false);

/**
 * The form around a create page's frame: Enter in a field presses the action
 * bar's button (w3-routine/351), as on Render. That button is off from the
 * press until `onSubmit` settles, which is once the page it opens has loaded,
 * so what costs money is made once. A field inside `ownEnter` keeps its Enter.
 * A press that `admits` refuses, as `useCreatePress`'s does while a field is
 * empty or wrong, sends nothing and leaves the button on.
 *
 * It adds no box, so the frame stays the layout's own.
 */
export function CreateForm({
  admits,
  onSubmit,
  children,
}: {
  admits?: (form: HTMLFormElement) => boolean;
  onSubmit: () => Promise<void>;
  children: ReactNode;
}) {
  const [sending, setSending] = useState(false);
  return (
    // eslint-disable-next-line jsx-a11y-x/no-noninteractive-element-interactions -- the form only leaves Enter to the fields that keep it
    <form
      noValidate
      className="contents"
      onKeyDown={(event) => {
        if (
          isEnterPress(event) &&
          event.target instanceof HTMLInputElement &&
          event.target.closest("[data-own-enter]")
        ) {
          event.preventDefault();
        }
      }}
      onSubmit={(event) => {
        event.preventDefault();
        if (admits && !admits(event.currentTarget)) return;
        setSending(true);
        void onSubmit().finally(() => setSending(false));
      }}
    >
      <SendingContext value={sending}>{children}</SendingContext>
    </form>
  );
}

/** The button that submits the `CreateForm` around it: off, with a spinner,
 *  while that is under way. */
export function CreateSubmitButton({
  busy = false,
  disabled,
  children,
  ...props
}: ComponentProps<typeof Button> & {
  /** The create is under way by another sign than the form's. */
  busy?: boolean;
}) {
  const working = use(SendingContext) || busy;
  return (
    <Button type="submit" disabled={disabled || working} {...props}>
      {working ? <Loader2 className="animate-spin" /> : null}
      {children}
    </Button>
  );
}

/** The row grid: label column beside control column from `@2xl` up. */
export const CREATE_FIELD_GRID_CLASS =
  "grid gap-x-10 gap-y-2 @2xl:grid-cols-[minmax(0,1fr)_minmax(0,2fr)]";

export function CreateField({
  label,
  htmlFor,
  optional = false,
  description,
  descriptionId,
  ownEnter,
  children,
}: {
  label: ReactNode;
  /** The control the label names; omit for a group of controls. */
  htmlFor?: string;
  optional?: boolean;
  description?: ReactNode;
  /** The description's id, for the control's `aria-describedby`. */
  descriptionId?: string;
  /** Enter in these fields does not submit the page: a search, a source to
   *  look up, a list being filled in. */
  ownEnter?: boolean;
  children: ReactNode;
}) {
  const { t } = useTranslations();
  return (
    <div className={CREATE_FIELD_GRID_CLASS} data-own-enter={ownEnter}>
      <div className="min-w-0 space-y-1">
        <div className="flex flex-wrap items-baseline gap-x-2">
          {htmlFor ? (
            <Label htmlFor={htmlFor}>{label}</Label>
          ) : (
            <p className="text-sm leading-none font-medium">{label}</p>
          )}
          {optional ? (
            <span className="text-muted-foreground text-sm">
              {t("common.createOptional")}
            </span>
          ) : null}
        </div>
        {description ? (
          <div
            id={descriptionId}
            className="text-muted-foreground max-w-prose text-sm"
          >
            {description}
          </div>
        ) : null}
      </div>
      <div className="min-w-0 space-y-2">{children}</div>
    </div>
  );
}

/** Inputs on a create page: a 44 px touch target on a phone, the
 *  dashboard's 36 px from `sm` up. */
export const CREATE_INPUT_CLASS = "h-11 sm:h-9";

/** A create row's Switch: the 32×18 control keeps its look, its tap target
 *  grows to 44 px through an invisible ring (the button's own ::after). */
export function CreateSwitch({
  className,
  ...props
}: ComponentProps<typeof Switch>) {
  return (
    // Radix adds a hidden checkbox after the switch, before hydration and in a
    // form, which then took the column's gap onto the switch's line: the row
    // shrank 4 px on a phone once the checkbox went (w1/190). An inline box of
    // their own keeps that line as the switch alone lays it out.
    <span className="inline-flex">
      <Switch
        {...props}
        className={cn(
          "relative after:absolute after:-inset-3 after:content-['']",
          className,
        )}
      />
    </span>
  );
}

/** A create page's select trigger, at the same heights: the trigger sizes
 *  itself through `data-[size=default]:h-9`, which a plain height loses to. */
const CREATE_SELECT_HEIGHT_CLASS =
  "data-[size=default]:h-11 sm:data-[size=default]:h-9";
export const CREATE_SELECT_CLASS = `w-full ${CREATE_SELECT_HEIGHT_CLASS}`;

/** A select row; `children` are its `SelectItem`s. */
export function CreateSelectField({
  id,
  label,
  description,
  optional,
  value,
  onValueChange,
  disabled = false,
  children,
}: {
  id: string;
  label: string;
  description?: ReactNode;
  optional?: boolean;
  value: string;
  onValueChange: (value: string) => void;
  /** Locks the choice. */
  disabled?: boolean;
  children: ReactNode;
}) {
  return (
    <CreateField
      label={label}
      htmlFor={id}
      optional={optional}
      description={description}
    >
      {/* Its own box: Radix adds a hidden native <select> beside the trigger,
          before hydration and in a form, which must not take the row's gap. */}
      <div>
        <Select value={value} onValueChange={onValueChange} disabled={disabled}>
          <SelectTrigger id={id} className={CREATE_SELECT_CLASS}>
            <SelectValue />
          </SelectTrigger>
          <SelectContent>{children}</SelectContent>
        </Select>
      </div>
    </CreateField>
  );
}

/** The Project row's two selects, ready and pending. */
export const PROJECT_SELECTS_GRID_CLASS =
  "grid grid-cols-1 items-center gap-2 @2xl:grid-cols-[minmax(0,1fr)_auto_minmax(0,1fr)]";

/**
 * A full-width card inside the form, for a group with its own table or list
 * (Render's Environment Variables card).
 */
export function CreateSection({
  title,
  description,
  ownEnter,
  children,
}: {
  title: string;
  description?: ReactNode;
  /** As `CreateField`'s. */
  ownEnter?: boolean;
  children: ReactNode;
}) {
  const titleId = useId();
  return (
    <section
      data-own-enter={ownEnter}
      aria-labelledby={titleId}
      className="space-y-4 rounded-lg border p-4 sm:p-6"
    >
      <div className="space-y-1">
        <h2 id={titleId} className="text-base font-semibold">
          {title}
        </h2>
        {description ? (
          <div className="text-muted-foreground max-w-prose text-sm">
            {description}
          </div>
        ) : null}
      </div>
      {children}
    </section>
  );
}

/**
 * Render's collapsed "Advanced" card: the settings most services never
 * change. `forceOpen` opens it while a field inside is marked, so what the
 * form waits for is never folded away. It stays open once the field is right,
 * with the customer still in it.
 */
export function CreateAdvanced({
  children,
  forceOpen = false,
}: {
  children: ReactNode;
  forceOpen?: boolean;
}) {
  const { t } = useTranslations();
  const [open, setOpen] = useState(false);
  if (forceOpen && !open) setOpen(true);
  const contentId = useId();
  return (
    <section className="rounded-lg border">
      <h2>
        <button
          type="button"
          aria-expanded={open}
          aria-controls={contentId}
          onClick={() => setOpen(!open)}
          className={cn(
            "flex min-h-12 w-full items-center gap-2 rounded-lg px-4 text-left text-base font-semibold transition-colors",
            "hover:bg-muted/60 focus-visible:outline-ring focus-visible:outline-2 focus-visible:outline-offset-2",
            open && "bg-muted/60 rounded-b-none",
          )}
        >
          <ChevronDown
            aria-hidden
            className={cn(
              "size-4 shrink-0 transition-transform motion-reduce:transition-none",
              !open && "-rotate-90",
            )}
          />
          {t("common.createAdvanced")}
        </button>
      </h2>
      {open ? (
        <div id={contentId} className="space-y-8 border-t p-4 sm:p-6">
          {children}
        </div>
      ) : null}
    </section>
  );
}

/** Words in the action bar that take the user, and focus, to the field they are
 *  about. */
export function GoToFieldButton({
  id,
  fieldId,
  children,
}: {
  id?: string;
  fieldId: string;
  children: ReactNode;
}) {
  return (
    <button
      type="button"
      id={id}
      // The text keeps its line; the tap target reaches 44 px.
      className="text-muted-foreground hover:text-foreground focus-visible:outline-ring relative rounded-sm text-left underline decoration-dotted underline-offset-4 after:absolute after:inset-x-0 after:-inset-y-3 after:content-[''] focus-visible:outline-2 focus-visible:outline-offset-2"
      onClick={() => goToField(document.getElementById(fieldId))}
    >
      {children}
    </button>
  );
}

/**
 * The sticky action bar under every create page (PageFrame's `footer`):
 * the type-specific submit first, Cancel, then what the choice costs, as on
 * Render. Its submit runs the `CreateForm` around it, and nothing outside one.
 *
 * Submit can be pressed while a field is empty or wrong. Once it was, and until
 * the last one is right, `errors` is Render's line above the buttons, where it
 * moves none of them. What is no field to fill in, as an image still being
 * checked, holds Submit: `canSubmit` is false and `blocked` says why in words.
 */
export function CreateActionBar({
  submitLabel,
  canSubmit,
  busy,
  cancelLabel,
  onCancel,
  summary,
  blocked,
  reserve,
  errors,
}: {
  submitLabel: string;
  canSubmit: boolean;
  busy: boolean;
  cancelLabel: string;
  onCancel: () => void;
  summary?: ReactNode;
  blocked?: CreateHeld | null;
  /** The reason a check that reruns on edits gives while it runs (the image
   *  check, the Blueprint review): its line stays, inkless, once the check
   *  frees Submit, so at phone width, where the reason wraps onto a line of
   *  its own, Submit does not move each time the check answers. */
  reserve?: string | null;
  errors?: string | null;
}) {
  const reasonId = useId();
  const working = use(SendingContext) || busy;
  const held = canSubmit || working ? null : blocked;
  const blockedReason = held?.reason;
  const blockedFieldId = held?.fieldId;
  const reserved = blockedReason ? null : reserve;
  const shownSummary = held?.forSummary ? null : summary;
  return (
    <HydrationFieldset>
      {errors && !held && !working ? (
        <p role="alert" className="text-destructive mb-2 text-sm">
          {errors}
        </p>
      ) : null}
      <div className="flex flex-wrap items-center gap-x-3 gap-y-2">
        <CreateSubmitButton
          size="lg"
          className="h-11 px-5 sm:h-10"
          disabled={!canSubmit}
          busy={busy}
          aria-describedby={blockedReason ? reasonId : undefined}
        >
          {submitLabel}
        </CreateSubmitButton>
        <Button
          variant="outline"
          size="lg"
          className="h-11 sm:h-10"
          onClick={onCancel}
          disabled={working}
        >
          {cancelLabel}
        </Button>
        {/* What the choice costs, then — beside it, where the eye already is
            — why Submit is held. */}
        {shownSummary || blockedReason || reserved ? (
          <div className="flex min-w-0 flex-wrap items-baseline gap-x-3 gap-y-0.5 text-sm">
            {shownSummary}
            {blockedReason && blockedFieldId ? (
              <GoToFieldButton id={reasonId} fieldId={blockedFieldId}>
                {blockedReason}
              </GoToFieldButton>
            ) : blockedReason ? (
              <p
                id={reasonId}
                className={cn(
                  "text-muted-foreground",
                  held?.forSummary && PLAN_SUMMARY_LOADING_WIDTH,
                )}
              >
                {blockedReason}
              </p>
            ) : reserved ? (
              <span aria-hidden className="invisible">
                {reserved}
              </span>
            ) : null}
          </div>
        ) : null}
      </div>
    </HydrationFieldset>
  );
}

/** A create the workspace's plan refused: bex-api's message, and the way to
 *  a bigger plan when one would allow it. */
export function CreateCapLimitAlert({
  title,
  message,
  upgradeLabel,
  showUpgrade = true,
}: {
  title: string;
  message: string;
  upgradeLabel: string;
  showUpgrade?: boolean;
}) {
  const navigate = useNavigate();
  return (
    <Alert variant="destructive">
      <AlertTitle>{title}</AlertTitle>
      <AlertDescription className="flex flex-col gap-2">
        <span>{message}</span>
        {showUpgrade ? (
          <Button
            variant="outline"
            size="sm"
            className="self-start"
            onClick={() =>
              // Pro lifts Hobby's caps.
              void navigate(upgradePlanTarget("pro"))
            }
          >
            <ArrowUpRight className="size-3.5" />
            {upgradeLabel}
          </Button>
        ) : null}
      </AlertDescription>
    </Alert>
  );
}

/** As wide as "$0.00/month  0.1 CPU  128 MB RAM", so what stands in its place
 *  wraps under the buttons exactly as it will. */
const PLAN_SUMMARY_LOADING_WIDTH = "w-60";

/** The plan a create page's action bar prices: Render's "$7 / month
 *  0.5 CPU 512 MB RAM". */
export function PlanSummary({
  plan,
  runTimePricing = false,
  loading = false,
  reserved = false,
  total,
  children,
}: {
  plan:
    | Pick<ComputePlanTier, "cpu" | "memory" | "monthlyUsd" | "usdPerMinute">
    | undefined;
  runTimePricing?: boolean;
  /** The catalog is still loading: hold the summary's place, so the bar's
   *  height does not change when the price arrives. */
  loading?: boolean;
  /** A loading frame's summary: the plan's words, inkless under a bar, so the
   *  reason beside them wraps as it will on the ready bar (w1/190). */
  reserved?: boolean;
  /** What the form costs in all, already worded, where more than the plan has
   *  a price (New Postgres's storage and standby). */
  total?: string;
  /** Figures after the RAM: New Postgres's storage. */
  children?: ReactNode;
}) {
  const { t } = useTranslations();
  if (!plan) {
    return loading ? (
      <span aria-hidden className="flex h-5 items-center">
        <Skeleton className={cn("h-3.5", PLAN_SUMMARY_LOADING_WIDTH)} />
      </span>
    ) : null;
  }
  const price = total ?? planPriceLabel(plan, runTimePricing, t);
  const ink = reserved ? "invisible" : undefined;
  return (
    <span
      aria-hidden={reserved || undefined}
      className={cn(
        "text-muted-foreground flex flex-wrap items-baseline gap-x-3 gap-y-1",
        reserved && "relative",
      )}
    >
      {price ? (
        <span className={cn("text-foreground font-semibold tabular-nums", ink)}>
          {price}
        </span>
      ) : null}
      <span className={ink}>{formatInstanceCPU(plan.cpu)}</span>
      <span className={ink}>{formatInstanceMemory(plan.memory)} RAM</span>
      {children}
      {reserved ? <SkeletonSpan /> : null}
    </span>
  );
}

/**
 * A create row's pending shape (route skeletons): the label line, its
 * description lines, and the control — an input by default. With the row's
 * own `label` and `description` it is the ready row with its words reserved,
 * so it wraps as that row will at this width and in this language (w1/m684);
 * `descriptionLines` only guesses.
 */
export function CreateFieldSkeleton({
  descriptionLines = 1,
  label,
  description,
  optional,
  children,
}: {
  descriptionLines?: number;
  label?: string;
  description?: ReactNode;
  optional?: boolean;
  children?: ReactNode;
}) {
  const control = children ?? (
    <Skeleton className={cn(CREATE_INPUT_CLASS, "w-full rounded-md")} />
  );
  if (label !== undefined) {
    return (
      <CreateField
        label={
          <span className="relative">
            <ReservedText>{label}</ReservedText>
          </span>
        }
        optional={optional}
        description={
          description === undefined ? undefined : (
            <span className="relative block">
              <ReservedText>{description}</ReservedText>
            </span>
          )
        }
      >
        {control}
      </CreateField>
    );
  }
  return (
    <div className={CREATE_FIELD_GRID_CLASS}>
      <div className="min-w-0 space-y-1">
        <div className="flex h-3.5 items-center">
          <Skeleton className="h-3.5 w-24" />
        </div>
        {Array.from({ length: descriptionLines }, (_, index) => (
          <div key={index} className="flex h-5 items-center">
            <Skeleton
              className={cn(
                "h-3.5",
                index === descriptionLines - 1 ? "w-3/5" : "w-full",
              )}
            />
          </div>
        ))}
      </div>
      <div className="min-w-0 space-y-2">{control}</div>
    </div>
  );
}

/** The collapsed Advanced card, pending: the ready card's box and bar, its
 *  title laid out inkless under a bar (w1/247). */
export function CreateAdvancedSkeleton() {
  const { t } = useTranslations();
  return (
    <div className="rounded-lg border">
      <div className="flex min-h-12 items-center gap-2 px-4 text-base font-semibold">
        <span className="size-4 shrink-0" />
        <span className="relative">
          <ReservedText>{t("common.createAdvanced")}</ReservedText>
        </span>
      </div>
    </div>
  );
}

/**
 * The slash between the Project row's selects, from @2xl. A frame draws the
 * same slash inkless (`reserved`), so its selects are as wide as the page's in
 * whatever font the slash is set (w1/197).
 */
export function ProjectSelectsSeparator({
  reserved = false,
}: {
  reserved?: boolean;
}) {
  return (
    <span
      aria-hidden
      data-slot="project-selects-separator"
      className={cn(
        "text-muted-foreground hidden px-1 @2xl:block",
        reserved && "invisible",
      )}
    >
      /
    </span>
  );
}

/** The shared Project row's selects, pending. */
export function ProjectSelectsSkeleton() {
  return (
    <div className={PROJECT_SELECTS_GRID_CLASS}>
      <Skeleton className={cn(CREATE_INPUT_CLASS, "w-full rounded-md")} />
      <ProjectSelectsSeparator reserved />
      <Skeleton className={cn(CREATE_INPUT_CLASS, "w-full rounded-md")} />
    </div>
  );
}

/** A Switch row's control, pending: the ready Switch's own inline 36×20 box,
 *  thumb included (it sets the box's baseline), so the line the box sits on,
 *  which sets the row's height on a phone, and a note under it fall where the
 *  ready ones do (w1/182). */
export function SwitchSkeleton() {
  return (
    <span
      aria-hidden
      className="relative inline-flex h-5 w-9 shrink-0 items-center border-2 border-transparent"
    >
      <span className="block size-4" />
      <SkeletonSpan className="rounded-full" />
    </span>
  );
}

/**
 * The action bar, pending: the ready bar's own buttons, disabled (the frame
 * is inert), its summary pending, and the reason the ready form opens with,
 * its words laid out inkless under a bar. The bar is pinned to the bottom of
 * the screen, and at phone width that reason wraps onto a line of its own, so
 * the frame's bar is as tall as the ready one only with the same words
 * (w1/190).
 */
export function CreateActionBarSkeleton({
  submitLabel,
  cancelLabel,
  summary,
  blocked,
}: {
  submitLabel: string;
  cancelLabel: string;
  /** The ready bar's summary, pending (`PlanSummary`'s `reserved`). */
  summary?: ReactNode;
  /** Why the ready form holds Submit when it opens, or null when it doesn't. */
  blocked: string | null;
}) {
  return (
    <CreateActionBar
      submitLabel={submitLabel}
      canSubmit={false}
      busy={false}
      cancelLabel={cancelLabel}
      onCancel={() => {}}
      summary={
        summary || blocked ? (
          <>
            {summary}
            {blocked ? (
              <span className="relative">
                <ReservedText>{blocked}</ReservedText>
              </span>
            ) : null}
          </>
        ) : undefined
      }
    />
  );
}
