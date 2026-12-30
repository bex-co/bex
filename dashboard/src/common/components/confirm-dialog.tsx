import {
  type ReactNode,
  type RefObject,
  useEffect,
  useRef,
  useState,
} from "react";
import { X } from "lucide-react";

import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
  AlertDialogTrigger,
} from "@/common/components/ui/alert-dialog";
import { Input } from "@/common/components/ui/input";
import { Label } from "@/common/components/ui/label";
import { SudoPrompt } from "@/common/components/sudo-command-field";
import { useTranslations } from "@/common/hooks/use-translations";
import {
  confirmOnEnter,
  PhraseFieldContext,
} from "@/common/lib/confirm-on-enter";
import { sudoCommandMatches } from "@/common/lib/sudo-command";
import { cn } from "@/common/lib/utils/utils.ts";

/**
 * The dashboard's one confirm dialog (w1/m89).
 *
 * Before this existed, 27 files re-spelled the same header/description/
 * cancel/confirm JSX, so any improvement to the shape — a pending spinner, a
 * consistent destructive variant, an aria fix — had to land 27 times or land
 * inconsistently. In practice it landed inconsistently.
 *
 * The API is taken from the call sites that exist, not from the ones that would
 * be tidy. Three shapes are in real use and all three are supported here:
 *
 *   1. **Uncontrolled** — pass `trigger`; the dialog owns its own open state.
 *      This is the common table-row / toolbar-button case.
 *   2. **Controlled** — pass `open` + `onOpenChange`; the caller drives it from
 *      a selection (a snapshot row, a delivery row) where the trigger and the
 *      dialog are far apart in the tree. A caller may pass BOTH — a trigger to
 *      open it, and controlled state so it can close itself once its action
 *      resolves.
 *   3. **Phrase-gated** — additionally pass `phrase`; confirm stays disabled
 *      until the user types it exactly. For actions that destroy data and leave
 *      no second signal that they happened. The field, or a SudoCommandField
 *      passed as children, has the focus when the dialog opens, and Enter in it
 *      presses confirm.
 *
 * `ProtectedConfirmationDialog` stays separate: its phrase is issued by the
 * server and it is part of an API handshake, not a local are-you-sure.
 */
export interface ConfirmDialogProps {
  /** Uncontrolled: the element that opens the dialog. Omit when controlling it. */
  trigger?: ReactNode;
  /** Controlled: current open state. Omit when passing `trigger`. */
  open?: boolean;
  onOpenChange?: (next: boolean) => void;
  title: string;
  description: ReactNode;
  /**
   * Confirm button label. A node, not a string: several sites swap in a
   * spinner + text while their action is in flight.
   */
  confirmLabel: ReactNode;
  /** Cancel label; defaults to the shared `common.cancel`. */
  cancelLabel?: string;
  /** Accessible label for an optional corner dismissal button. */
  closeButtonLabel?: string;
  onConfirm: () => void;
  /**
   * Runs when the user dismisses via Cancel. Some sites need it — a navigation
   * blocker has to be reset, not merely left alone.
   */
  onCancel?: () => void;
  /** Styles confirm as destructive. Default true — nearly every caller is one. */
  destructive?: boolean;
  /**
   * An action is in flight: confirm is disabled, and so is cancel — dismissing
   * mid-flight would hide an operation that is still going to happen.
   */
  pending?: boolean;
  /**
   * When set, confirm is disabled until the user types this string, extra
   * spaces aside (sudoCommandMatches).
   * The value is shown in the prompt so it can be read and copied.
   */
  phrase?: string;
  /** A warning between the title and the description. */
  notice?: ReactNode;
  /** Extra content between the description and the footer. */
  children?: ReactNode;
  /**
   * Gates confirm on the caller's own condition — for sites that render their
   * own confirmation control (a shared SudoCommandField, say) instead of using
   * `phrase`. Distinct from `pending`, which means an action is in flight.
   */
  confirmDisabled?: boolean;
  /** Extra classes on the dialog surface, e.g. a scroll cap for tall content. */
  contentClassName?: string;
  /** Extra classes on the title, e.g. a scroll cap for one that quotes a value. */
  titleClassName?: string;
  /**
   * Keep the dialog open after confirm. Radix closes on AlertDialogAction by
   * default, which is right for an action that either succeeds or reports
   * elsewhere — but wrong for one whose failure re-prompts *in this dialog*.
   * The service delete is that case: a protected environment answers
   * `confirmation_required` with a server-issued phrase the user must then
   * type here, so closing would discard the prompt it just asked for. A caller
   * passing false owns closing (usually by navigating away on success).
   */
  closeOnConfirm?: boolean;
  /**
   * Where focus returns on close when the caller opened the dialog from an
   * element Radix never saw (controlled, no `trigger`). Defaults to the
   * element focused when the dialog opened (w4/408).
   */
  returnFocusRef?: RefObject<HTMLElement | null>;
}

/**
 * Below `sm` the footer stacks its buttons at the dialog's width, so a long
 * label (a translated "Require email and password", say) wraps onto a second
 * line there instead of widening the dialog past the screen.
 */
const FOOTER_BUTTON_WRAPS =
  "max-sm:h-auto max-sm:min-h-9 max-sm:whitespace-normal";

/** The button of the menu `item` is in, which Radix names the menu after. */
function menuButtonOf(item: HTMLElement): HTMLElement | null {
  const label = item.closest("[role=menu]")?.getAttribute("aria-labelledby");
  return label ? document.getElementById(label) : null;
}

export function ConfirmDialog({
  trigger,
  open,
  onOpenChange,
  title,
  description,
  confirmLabel,
  cancelLabel,
  closeButtonLabel,
  onConfirm,
  onCancel,
  destructive = true,
  pending = false,
  phrase,
  notice,
  children,
  confirmDisabled = false,
  contentClassName,
  titleClassName,
  closeOnConfirm = true,
  returnFocusRef,
}: ConfirmDialogProps) {
  const { t } = useTranslations();
  const [typed, setTyped] = useState("");
  const confirmRef = useRef<HTMLButtonElement>(null);
  // The button's own path, so a disabled confirm stays one: a click on a
  // disabled button does nothing.
  const pressConfirm = () => confirmRef.current?.click();
  const phraseFieldRef = useRef<HTMLInputElement>(null);

  // Focus return for the controlled-without-trigger shape (w4/408): Radix
  // restores focus only to its own Trigger, so a dialog opened from the
  // caller's own button would drop focus to <body> on close. Remember the
  // opener as the dialog opens and hand focus back to it (or to
  // returnFocusRef, or to the button of the menu it was in) unless it has left
  // the page — a successful Delete that navigates away keeps normal navigation
  // focus. A menu closes as its item opens the dialog, and may replace the item
  // while it fades out, so its button is looked up here, not on close (w6/492).
  const openersRef = useRef<(HTMLElement | null)[]>([]);
  useEffect(() => {
    if (open || trigger !== undefined) return;
    // While closed, remember the last element the user focused: activating
    // it (click or Enter) is what opens the dialog, and its focusin lands
    // before Radix moves focus inside. Capturing at open time would read
    // the dialog's own first control instead.
    const remember = () => {
      const active = document.activeElement;
      if (active instanceof HTMLElement && active !== document.body) {
        openersRef.current = [active, menuButtonOf(active)];
      }
    };
    document.addEventListener("focusin", remember);
    return () => document.removeEventListener("focusin", remember);
  }, [open, trigger]);

  const handleCloseAutoFocus = (event: Event) => {
    if (trigger !== undefined) return; // Radix restores to its Trigger.
    event.preventDefault();
    const openers = [returnFocusRef?.current, ...openersRef.current];
    // Before the focus moves: the opener is remembered again as it does, for
    // the next time it is pressed.
    openersRef.current = [];
    openers.find((target) => target?.isConnected)?.focus();
  };
  // Render's phrase field has `autoFocus`, so the user can type at once
  // (w6/492). That attribute is not enough here: when a dropdown menu opens the
  // dialog, the closing menu still traps focus, takes it back, and Cancel gets
  // it (w1/292).
  const handleOpenAutoFocus = (event: Event) => {
    if (!phraseFieldRef.current) return; // Radix focuses Cancel.
    event.preventDefault();
    phraseFieldRef.current.focus();
  };
  const gateOpen = phrase === undefined || sudoCommandMatches(typed, phrase);

  // Clearing on close means reopening never starts pre-armed with a phrase
  // typed for a previous — possibly different — target. A caller that closes
  // the dialog itself never reaches handleOpenChange.
  if (open === false && typed) setTyped("");
  const handleOpenChange = (next: boolean) => {
    if (!next) setTyped("");
    onOpenChange?.(next);
  };

  const body = (
    <AlertDialogContent
      className={contentClassName}
      onOpenAutoFocus={handleOpenAutoFocus}
      onCloseAutoFocus={handleCloseAutoFocus}
    >
      {closeButtonLabel && (
        <AlertDialogCancel
          aria-label={closeButtonLabel}
          variant="ghost"
          size="icon"
          className="absolute end-2 top-2 size-11 text-muted-foreground"
          disabled={pending}
          onClick={onCancel}
        >
          <X aria-hidden="true" />
        </AlertDialogCancel>
      )}
      <AlertDialogHeader>
        <AlertDialogTitle
          className={cn(closeButtonLabel && "pe-8 max-sm:ps-8", titleClassName)}
        >
          {title}
        </AlertDialogTitle>
        {notice}
        <AlertDialogDescription>{description}</AlertDialogDescription>
      </AlertDialogHeader>
      <PhraseFieldContext value={{ pressConfirm, fieldRef: phraseFieldRef }}>
        {children}
      </PhraseFieldContext>
      {phrase !== undefined ? (
        <div className="space-y-2">
          {/* `block`: a label is a flex row, which would lay the prompt and
              the phrase out as columns. */}
          <Label
            htmlFor="confirm-dialog-phrase"
            className="block leading-normal font-normal text-muted-foreground"
          >
            <SudoPrompt
              promptKey="common.confirmPhrasePrompt"
              phrase={phrase}
            />
          </Label>
          <Input
            ref={phraseFieldRef}
            id="confirm-dialog-phrase"
            // The phrase doubles as the placeholder so it is visible in the
            // field itself, not only in the label above it.
            placeholder={phrase}
            value={typed}
            onChange={(e) => setTyped(e.target.value)}
            onKeyDown={(e) => confirmOnEnter(e, pressConfirm)}
            autoComplete="off"
            // A phone's keyboard would start the command with a capital.
            autoCapitalize="none"
            spellCheck={false}
            className="font-mono"
          />
        </div>
      ) : null}
      <AlertDialogFooter>
        <AlertDialogCancel
          disabled={pending}
          onClick={onCancel}
          className={FOOTER_BUTTON_WRAPS}
        >
          {cancelLabel ?? t("common.cancel")}
        </AlertDialogCancel>
        <AlertDialogAction
          ref={confirmRef}
          disabled={pending || confirmDisabled || !gateOpen}
          className={cn(
            FOOTER_BUTTON_WRAPS,
            destructive &&
              "bg-destructive text-white hover:bg-destructive/90 focus-visible:outline-destructive",
          )}
          onClick={(event) => {
            // A closed dialog fades out on screen, where a second click or
            // Enter must not confirm again.
            if (event.currentTarget.closest("[data-state=closed]")) return;
            // preventDefault stops Radix's close-on-action so a re-prompting
            // caller keeps its dialog; the default path is unchanged.
            if (!closeOnConfirm) event.preventDefault();
            onConfirm();
            if (closeOnConfirm) setTyped("");
          }}
        >
          {confirmLabel}
        </AlertDialogAction>
      </AlertDialogFooter>
    </AlertDialogContent>
  );

  // One path serves all three shapes. `open={undefined}` leaves Radix
  // uncontrolled, which is exactly what the trigger-only case wants — and
  // several sites are BOTH: a trigger that opens the dialog plus controlled
  // state, so the caller can close it itself once its action resolves.
  return (
    <AlertDialog open={open} onOpenChange={handleOpenChange}>
      {trigger !== undefined ? (
        <AlertDialogTrigger asChild>{trigger}</AlertDialogTrigger>
      ) : null}
      {body}
    </AlertDialog>
  );
}
