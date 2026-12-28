import { type Ref, useContext } from "react";
import { Input } from "@/common/components/ui/input";
import { Label } from "@/common/components/ui/label";
import { useTranslations } from "@/common/hooks/use-translations";
import type { en } from "@/i18n";
import {
  confirmOnEnter,
  PressConfirmContext,
} from "@/common/lib/confirm-on-enter";
import {
  aroundPlaceholder,
  PLACEHOLDER_SENTINEL,
} from "@/common/lib/i18n-placeholder";

export interface SudoCommandFieldProps {
  /** DOM id for the input (unique per dialog). */
  id: string;
  /** i18n key of a "Type {phrase} below to confirm." template. */
  promptKey: keyof typeof en;
  /** The exact sudo phrase the user must type, e.g. "sudo delete web service api". */
  phrase: string;
  value: string;
  onValueChange: (value: string) => void;
  inputClassName?: string;
  /** The input, for a dialog that focuses it on open. */
  inputRef?: Ref<HTMLInputElement>;
  /** Focus the input on mount, as a page given over to the phrase does. */
  autoFocus?: boolean;
  /** Keep "Sudo Command" for screen readers only, as Render's org
   *  Security dialogs do (w1/m792). */
  hideLabel?: boolean;
  /** The action it confirms cannot run, so there is nothing to type. */
  disabled?: boolean;
  /**
   * What Enter runs, under the confirm button's own conditions. Inside a
   * ConfirmDialog leave it out: Enter presses the dialog's confirm button.
   */
  onEnter?: () => void;
}

/**
 * Render's sudo type-to-confirm block (live capture:
 * docs/render-artifacts/workspace-lifecycle.md): the "Type <phrase> below to
 * confirm." instruction is ordinary body copy with the exact phrase in bold —
 * never the input's label — and the input itself is labeled "Sudo Command".
 * Every destructive typed-confirmation gate shares this component so the
 * dialogs stay identical across services, Postgres, Key Value, and workspaces.
 */
export function SudoCommandField({
  id,
  promptKey,
  phrase,
  value,
  onValueChange,
  inputClassName,
  inputRef,
  autoFocus,
  hideLabel,
  disabled,
  onEnter,
}: SudoCommandFieldProps) {
  const { t } = useTranslations();
  const pressConfirm = useContext(PressConfirmContext);
  return (
    <div className="space-y-2">
      <p className="text-sm text-muted-foreground">
        <SudoPrompt promptKey={promptKey} phrase={phrase} />
      </p>
      <Label htmlFor={id} className={hideLabel ? "sr-only" : undefined}>
        {t("common.sudoCommandLabel")}
      </Label>
      <Input
        ref={inputRef}
        id={id}
        value={value}
        onChange={(e) => onValueChange(e.target.value)}
        onKeyDown={(e) => confirmOnEnter(e, onEnter ?? pressConfirm)}
        autoComplete="off"
        autoFocus={autoFocus}
        placeholder={phrase}
        className={inputClassName}
        disabled={disabled}
      />
    </div>
  );
}

/**
 * The "Type <phrase> below to confirm." copy with the phrase in bold: the
 * field's instruction, and the text its loading frames reserve.
 */
export function SudoPrompt({
  promptKey,
  phrase,
}: {
  promptKey: keyof typeof en;
  phrase: string;
}) {
  const { t } = useTranslations();
  const [before, after] = aroundPlaceholder(
    t(promptKey, { phrase: PLACEHOLDER_SENTINEL }),
  );
  return (
    <>
      {before}
      <strong className="font-semibold text-foreground">{phrase}</strong>
      {after}
    </>
  );
}
