import {
  useCallback,
  useEffect,
  useId,
  useRef,
  useState,
  type HTMLAttributes,
  type HTMLInputTypeAttribute,
  type KeyboardEvent,
  type ReactNode,
  type RefObject,
} from "react";
import { Loader2, Pencil } from "lucide-react";
import { Badge } from "@/common/components/ui/badge";
import { Button } from "@/common/components/ui/button";
import { Input } from "@/common/components/ui/input";
import { ShellCommandTextarea } from "@/common/components/shell-command-textarea";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/common/components/ui/select";
import { ConfirmDialog } from "@/common/components/confirm-dialog";
import { Combobox, type ComboboxOption } from "@/common/components/ui/combobox";
import {
  GATED_INPUT_CLASS,
  GatedControl,
} from "@/common/components/gated-control";
import { isEnterPress } from "@/common/lib/confirm-on-enter";
import { cn } from "@/common/lib/utils/utils";
import { useFocusNext } from "@/common/hooks/use-focus-next";
import { useTranslations } from "@/common/hooks/use-translations";
import { useUnsavedChangesWarning } from "@/common/providers/unsaved-changes-context";
import {
  PencilSpacer,
  READ_MODE_CLASS,
} from "@/features/services/components/editable-field-row-preview";
import { commandText } from "@/features/services/lib/command-text";

export interface EditableFieldSelectOption {
  value: string;
  label: string;
  /** Shown under the label in the open list, never in the closed select. */
  description?: string;
}

/**
 * Select variant: a dialog a choice opens before it is saved, as Render's
 * Edge Caching opens "Enable edge caching?" when the picker leaves None
 * (w1/m1127). Confirm keeps the choice for Save; Cancel or Escape puts the
 * previous choice back.
 */
export interface EditableFieldDraftConfirm {
  /** Whether moving the draft from `from` to `to` opens the dialog. */
  opens: (from: string, to: string) => boolean;
  title: string;
  body: ReactNode;
  /** Block content under the body, such as a heading and a list. */
  note?: ReactNode;
  confirmLabel: string;
}

/** Confirm dialog shown before {@link EditableFieldRow} persists a change —
 *  used by rebuild-affecting fields (Branch, Root Directory, commands). */
export interface EditableFieldConfirm {
  /** Dialog title, given the value about to be saved (its empty stand-in when blank). */
  title: (value: string) => string;
  body: ReactNode;
  /** Stand-in used in the title when the draft is empty (e.g. "the repository root"). */
  emptyValue?: string;
}

export interface EditableFieldRowProps {
  /** Field label; also the input's default accessible name. */
  label: string;
  /** Help text under the label; also the control's accessible description. */
  hint?: ReactNode;
  /** Renders an "Optional" badge beside the label. */
  optional?: boolean;
  /** Current persisted value; the input resets here and dirty-compares against it. */
  value: string;
  /** aria-label for the pencil Edit button (required — a11y + tests key off it).
   *  The input/select takes its accessible name from `label`. */
  editLabel: string;
  /** The pencil, for a caller that closes the row itself and then puts the
   *  keyboard back there. */
  editRef?: RefObject<HTMLButtonElement | null>;
  placeholder?: string;
  /** The text input's type, such as `email`, which opens a phone's email
   *  keyboard. Not for a `command`, whose control is a textarea. */
  type?: HTMLInputTypeAttribute;
  /** The keyboard a phone opens for the text control, such as `url`. */
  inputMode?: HTMLAttributes<HTMLInputElement>["inputMode"];
  /** Monospace input text for paths / schedules. */
  mono?: boolean;
  /**
   * The value is a shell command: drawn in a {@link ShellCommandTextarea},
   * which keeps its line breaks, and saved verbatim ({@link commandText}).
   */
  command?: boolean;
  busy?: boolean;
  /** When true, the field is not editable: the input stays disabled and the
   *  pencil is hidden (e.g. a field the caller's role cannot change). */
  disabled?: boolean;
  /** Why the field is disabled — shown as a muted line beneath the row so a
   *  member whose role can't edit it learns why instead of hitting a 403 on
   *  save (w9/m84). Only rendered when `disabled` is also true. */
  disabledReason?: ReactNode;
  /**
   * Render's GatedInput (w1/m1126): the field is disabled, with a lock inside
   * its right edge whose tooltip says why, such as a paid-only field on a
   * Free plan. Text input only.
   */
  gated?: ReactNode;
  /** Present ⇒ render a disabled Select instead of an Input (the select variant). */
  options?: readonly EditableFieldSelectOption[];
  /**
   * Present ⇒ render a searchable Combobox (typeahead over these options, with
   * free-text fallback) instead of an Input — the combobox variant used by the
   * Branch row (w5/m54). An empty list degrades to plain free-text entry.
   */
  comboboxOptions?: readonly ComboboxOption[];
  /** Display-only prefix shown before the value (e.g. "app/ $"); never saved. */
  valuePrefix?: string;
  /**
   * Maps the draft to the value that is dirty-compared and saved (default:
   * trim, or commandText for a `command`). Pass the identity, or a field's own
   * policy, where surrounding whitespace is meaningful or normalized in onSave.
   */
  normalize?: (draft: string) => string;
  /** Whether the change counts as savable; default `normalized !== value`.
   *  Receives the normalized draft — the same value `onSave` gets. */
  dirty?: (normalized: string) => boolean;
  /** Return an error to block save and show it inline; null ⇒ valid. Receives
   *  the raw draft (before normalization). */
  validate?: (draft: string) => string | null;
  /** While true (e.g. an async uniqueness check is debouncing or in flight),
   *  Save stays held without locking the input so typing continues (w3/140). */
  validating?: boolean;
  /** Called with the live draft while editing, and with `null` when edit mode
   *  closes (Cancel or successful Save). */
  onDraftChange?: (draft: string | null) => void;
  /** Optional human-readable description of the shown value (the draft while
   *  editing, else the persisted value), rendered as a muted line beneath the
   *  row — e.g. a cron schedule's "Every 5 minutes". Return null for no line. */
  describe?: (value: string) => ReactNode | null;
  /** Confirm dialog shown before onSave for rebuild-affecting fields. */
  confirm?: EditableFieldConfirm;
  /** Select variant: a dialog some choices open before Save. */
  confirmDraft?: EditableFieldDraftConfirm;
  /** Called when Edit is pressed, e.g. to start loading the combobox's
   *  options only once they are needed. */
  onEdit?: () => void;
  /**
   * Why the last save failed, shown under the field while it is edited, as
   * Render's Edge Caching shows it. The caller clears it on the next save and
   * when onDraftChange reports null.
   */
  saveError?: string | null;
  /** Persist the (normalized) draft; return true on success to leave edit mode. */
  onSave: (value: string) => Promise<boolean>;
}

const trimDraft = (draft: string) => draft.trim();

/**
 * Render's settings edit-in-place row (w5/m50): the field's current value always
 * lives in a real, disabled input (or select), drawn at full contrast until the
 * pencil is pressed. A pencil Edit button
 * enables and focuses that same control and swaps the pencil for Cancel + "Save
 * changes", Save staying disabled until the draft actually differs. Cancel (and
 * Escape) restores the value and the disabled state; an open list takes the
 * first Escape and closes (w4/250, w3-routine/395). Cancel and a finished save
 * return the keyboard to the pencil, a refused save to the control (w4/293,
 * w3-routine/331). Rebuild-affecting fields
 * pass a `confirm` dialog that runs — and can be dismissed — before onSave fires.
 *
 * One component, three variants: pass `options` for the select variant (the
 * Notifications and Auto-Deploy rows), `comboboxOptions` for the searchable
 * combobox variant (the Branch row, w5/m54), otherwise a text input, which
 * `command` draws as a textarea.
 */

// eslint-disable-next-line complexity -- one row, three variants, as above: the score counts each variant's render conditions
export function EditableFieldRow({
  label,
  hint,
  optional = false,
  value,
  editLabel,
  editRef,
  placeholder,
  type,
  inputMode,
  mono = false,
  command = false,
  busy = false,
  disabled: disabledProp = false,
  disabledReason,
  gated,
  options,
  comboboxOptions,
  valuePrefix,
  normalize = command ? commandText : trimDraft,
  dirty,
  validate,
  validating = false,
  onDraftChange,
  describe,
  confirm,
  confirmDraft,
  onEdit,
  saveError = null,
  onSave,
}: EditableFieldRowProps) {
  const { t } = useTranslations();
  const id = useId();
  const [editing, setEditing] = useState(false);
  const [draft, setDraft] = useState(value);
  const [confirming, setConfirming] = useState(false);
  const [confirmingDraft, setConfirmingDraft] = useState(false);
  // The choice confirmDraft's Cancel puts back; cleared by its Confirm, which
  // runs before the dialog reports itself closed.
  const draftBeforeConfirmRef = useRef<string | null>(null);
  const [saving, setSaving] = useState(false);
  const inputRef = useRef<HTMLInputElement & HTMLTextAreaElement>(null);
  const triggerRef = useRef<HTMLButtonElement>(null);
  const comboboxRef = useRef<HTMLDivElement>(null);
  const ownEditRef = useRef<HTMLButtonElement>(null);
  const editButtonRef = editRef ?? ownEditRef;
  const focusNext = useFocusNext();
  const disabled = disabledProp || gated != null;
  const editable = !disabled;
  // The disabled control always shows the persisted value; the draft only
  // exists while editing (seeded on Edit), so an external value update never
  // clobbers an in-progress edit.
  const shown = editing ? draft : value;

  const variant = options ? "select" : comboboxOptions ? "combobox" : "input";
  const control = useCallback(
    () =>
      variant === "select"
        ? triggerRef.current
        : variant === "combobox"
          ? (comboboxRef.current?.querySelector("input") ?? null)
          : inputRef.current,
    [variant],
  );

  // Focus (and select, for inputs) the control once editing enables it.
  useEffect(() => {
    if (!editing) return;
    const opened = control();
    opened?.focus();
    if (opened && !(opened instanceof HTMLButtonElement)) opened.select();
  }, [editing, control]);

  // An input left alone shows its start again; a textarea stays where the
  // typing scrolled it.
  useEffect(() => {
    if (editing || !inputRef.current) return;
    inputRef.current.scrollTop = 0;
    inputRef.current.scrollLeft = 0;
  }, [editing]);

  const normalized = normalize(draft);
  const validationError = editing ? (validate?.(draft) ?? null) : null;
  // A draft that cannot be saved explains itself before the last save does.
  const fieldError = validationError ?? (editing ? saveError : null);
  const description =
    validationError === null ? (describe?.(shown) ?? null) : null;
  const showsReason = disabled && disabledReason != null;
  // Every line the row shows about its control describes that control, in
  // the order they read (w22/170): the hint, the value's description, the
  // error and why the row is disabled.
  const hintId = `${id}-hint`;
  const descriptionId = `${id}-description`;
  const errorId = `${id}-error`;
  const reasonId = `${id}-reason`;
  const describedBy =
    [
      hint != null && hintId,
      description != null && descriptionId,
      fieldError !== null && errorId,
      showsReason && reasonId,
    ]
      .filter(Boolean)
      .join(" ") || undefined;
  const fieldProps = {
    "aria-invalid": fieldError !== null || undefined,
    "aria-describedby": describedBy,
  };
  const isDirty = dirty ? dirty(normalized) : normalized !== value;
  const canSave = isDirty && validationError === null && !validating;

  // An open row with a change it has not saved, and is not saving, holds a
  // navigation to another path with Render's Discard unsaved changes? (w3/118);
  // Keep editing returns to this control.
  useUnsavedChangesWarning(
    editing && isDirty && !busy && !saving,
    label,
    control,
  );

  function updateDraft(next: string) {
    setDraft(next);
    onDraftChange?.(next);
  }

  function chooseOption(next: string) {
    if (confirmDraft?.opens(draft, next)) {
      draftBeforeConfirmRef.current = draft;
      setConfirmingDraft(true);
    }
    updateDraft(next);
  }

  function closeDraftConfirm(open: boolean) {
    setConfirmingDraft(open);
    const previous = draftBeforeConfirmRef.current;
    if (open || previous === null) return;
    draftBeforeConfirmRef.current = null;
    updateDraft(previous);
  }

  function startEdit() {
    setDraft(value);
    setEditing(true);
    onEdit?.();
    onDraftChange?.(value);
  }

  function cancel() {
    setDraft(value);
    setEditing(false);
    onDraftChange?.(null);
    focusNext(() => editButtonRef.current);
  }

  /** An open list closes on its own Escape and leaves the row open. */
  function cancelOnEscape(event: KeyboardEvent) {
    if (event.key !== "Escape" || event.defaultPrevented || !editing || busy) {
      return;
    }
    event.preventDefault();
    cancel();
  }

  async function persist() {
    setConfirming(false);
    setSaving(true);
    const ok = await onSave(normalized).finally(() => setSaving(false));
    // A refused save goes back to the control, which its error describes.
    focusNext(() => (ok ? editButtonRef.current : control()));
    if (ok) {
      setEditing(false);
      onDraftChange?.(null);
    }
  }

  function requestSave() {
    if (!canSave) return;
    if (confirm) setConfirming(true);
    else void persist();
  }

  // The shared disabled look (half opacity) made a saved "Dockerfile" read
  // like the "e.g. backend" placeholders beside it; a row that cannot be
  // edited at all keeps that look.
  const readMode = !editing && !disabled && !busy;
  const readModeClass = readMode ? READ_MODE_CLASS : undefined;
  // While editing, the control takes the row's first line below `sm`.
  const editingLineClass = editing && "basis-full sm:basis-0";
  const TextControl = command ? ShellCommandTextarea : Input;
  const severalLines = command && shown.includes("\n");
  return (
    <div className="space-y-2">
      <div>
        <div className="flex items-center gap-2 text-sm font-medium">
          {label}
          {optional && (
            <Badge variant="outline" className="text-xs font-normal">
              {t("services.editRowOptional")}
            </Badge>
          )}
        </div>
        {hint != null && (
          <div id={hintId} className="text-muted-foreground mt-1 text-sm">
            {hint}
          </div>
        )}
      </div>

      <div
        className={cn(
          "flex items-center gap-2",
          severalLines && "items-start",
          // A long select label must not push the actions off a narrow
          // screen: the select wraps its label (w4/251). While editing, every
          // control takes the whole first line below `sm`, with a value
          // prefix on its own line above it, so Cancel/Save wrap beneath it:
          // beside both actions a prefixed input collapsed to its padding
          // (w4/323), and a plain one to about 40px in German and Russian,
          // whose labels are the longest (w1/231).
          (options || editing) && "flex-wrap sm:flex-nowrap",
        )}
      >
        {/* The value prefix (e.g. "app/ $") only makes sense before a text
            input, never a select. */}
        {!options && valuePrefix && (
          <code
            className={cn(
              "text-muted-foreground shrink-0 font-mono text-sm",
              editing && "basis-full break-all sm:basis-auto",
              // Beside the first line, where the prompt belongs.
              severalLines && (editing ? "sm:mt-3 lg:mt-2" : "mt-3 lg:mt-2"),
            )}
          >
            {valuePrefix}
          </code>
        )}
        {comboboxOptions ? (
          <div
            ref={comboboxRef}
            role="presentation"
            className={cn("flex-1", editingLineClass)}
            onKeyDown={cancelOnEscape}
          >
            <Combobox
              options={comboboxOptions}
              value={shown}
              onValueChange={updateDraft}
              disabled={disabled || !editing || busy}
              allowCustom
              ariaLabel={label}
              ariaDescribedBy={describedBy}
              ariaInvalid={fieldError !== null}
              placeholder={placeholder}
              className={cn(mono && "font-mono text-sm", readModeClass)}
            />
          </div>
        ) : options ? (
          <Select
            value={shown}
            disabled={disabled || !editing || busy}
            onValueChange={chooseOption}
          >
            <SelectTrigger
              ref={triggerRef}
              size="sm"
              aria-label={label}
              {...fieldProps}
              className={cn(
                "min-h-8 min-w-0 flex-1 text-left whitespace-normal data-[size=sm]:h-auto *:data-[slot=select-value]:line-clamp-none",
                editingLineClass,
                readModeClass,
              )}
              // A closed trigger cancels like the Input; an open popup
              // refocuses here once it has closed (w4/250).
              onKeyDown={cancelOnEscape}
            >
              {/* An option's description stays in the open list. */}
              <SelectValue>
                {options.find((option) => option.value === shown)?.label}
              </SelectValue>
            </SelectTrigger>
            <SelectContent
              className={cn(
                "max-w-(--radix-select-content-available-width)",
                // Descriptions wrap under the field rather than widen the
                // list past it.
                options.some((option) => option.description) &&
                  "w-(--radix-select-trigger-width)",
              )}
            >
              {options.map((option) => (
                <SelectItem
                  key={option.value}
                  value={option.value}
                  className="whitespace-normal"
                >
                  {option.description ? (
                    <span className="flex flex-col items-start">
                      {option.label}
                      <span className="text-muted-foreground text-xs">
                        {option.description}
                      </span>
                    </span>
                  ) : (
                    option.label
                  )}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        ) : (
          <GatedControl message={gated}>
            <TextControl
              ref={inputRef}
              value={shown}
              disabled={disabled || !editing || busy}
              aria-label={label}
              {...fieldProps}
              placeholder={placeholder}
              type={type}
              inputMode={inputMode}
              autoComplete="off"
              className={cn(
                "flex-1",
                editingLineClass,
                (mono || command) && "font-mono text-sm",
                // The 44 px a touch layout gives every control on a service's
                // page (style.css), with the command's line centred in it.
                command &&
                  "max-lg:[--field-height:--spacing(11)] pointer-coarse:[--field-height:--spacing(11)]",
                readModeClass,
                gated != null && GATED_INPUT_CLASS,
              )}
              onChange={(event) => updateDraft(event.target.value)}
              onKeyDown={(event) => {
                // Shift+Enter adds a line to a command.
                if (isEnterPress(event) && !(command && event.shiftKey)) {
                  event.preventDefault();
                  requestSave();
                }
                cancelOnEscape(event);
              }}
            />
          </GatedControl>
        )}

        {editing ? (
          <>
            <Button variant="ghost" size="sm" disabled={busy} onClick={cancel}>
              {t("services.editRowCancel")}
            </Button>
            <Button size="sm" disabled={busy || !canSave} onClick={requestSave}>
              {busy && <Loader2 className="animate-spin" />}
              {t("services.editRowSave")}
            </Button>
          </>
        ) : editable ? (
          <Button
            ref={editButtonRef}
            size="icon"
            variant="ghost"
            aria-label={editLabel}
            onClick={startEdit}
          >
            <Pencil />
          </Button>
        ) : (
          <PencilSpacer />
        )}
      </div>

      {description != null && (
        <p id={descriptionId} className="text-muted-foreground text-sm">
          {description}
        </p>
      )}

      {fieldError !== null && (
        <p id={errorId} role="alert" className="text-destructive text-sm">
          {fieldError}
        </p>
      )}

      {showsReason && (
        <p
          id={reasonId}
          data-slot="editable-field-reason"
          className="text-muted-foreground text-sm"
        >
          {disabledReason}
        </p>
      )}

      {confirmDraft && (
        <ConfirmDialog
          open={confirmingDraft}
          onOpenChange={closeDraftConfirm}
          title={confirmDraft.title}
          description={confirmDraft.body}
          cancelLabel={t("services.editRowCancel")}
          confirmLabel={confirmDraft.confirmLabel}
          destructive={false}
          // The option chosen left with the list.
          returnFocusRef={triggerRef}
          onConfirm={() => {
            draftBeforeConfirmRef.current = null;
          }}
        >
          {confirmDraft.note}
        </ConfirmDialog>
      )}

      {confirm && (
        <ConfirmDialog
          open={confirming}
          onOpenChange={(open) => setConfirming(open)}
          title={confirm.title(normalized || confirm.emptyValue || "")}
          description={confirm.body}
          cancelLabel={t("services.editRowCancel")}
          confirmLabel={t("services.editRowSave")}
          // Saving an edit is the primary action, not a destructive one.
          destructive={false}
          // The title quotes the full new value, and a valid command may run
          // to thousands of characters: cap the dialog to the viewport and
          // scroll inside it so Save/Cancel stay reachable on mobile (w4/219).
          contentClassName="max-h-[85dvh] overflow-y-auto [overflow-wrap:anywhere]"
          // The title scrolls first, so the buttons under it stay on screen.
          titleClassName={cn(
            "max-h-[40dvh] overflow-y-auto whitespace-pre-wrap",
            severalLines && "text-left",
          )}
          // Back once the save is done; until then the button that was pressed.
          returnFocusRef={editButtonRef}
          onConfirm={() => void persist()}
        />
      )}
    </div>
  );
}
