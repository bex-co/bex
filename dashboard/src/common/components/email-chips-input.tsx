import { useRef, type ClipboardEvent, type KeyboardEvent } from "react";
import { RemovableChip } from "@/common/components/removable-chip";
import { useTranslations } from "@/common/hooks/use-translations";
import {
  addEmails,
  EMAIL_SEPARATORS,
  isValidEmail,
  splitEmails,
} from "@/common/lib/utils/email";
import { cn } from "@/common/lib/utils/utils";

export interface EmailChipsInputProps {
  /** The text input's id, which the field's `<Label htmlFor>` names. */
  id: string;
  /** The committed addresses, one chip each. */
  emails: readonly string[];
  onEmailsChange: (emails: string[]) => void;
  /** The text typed after the last chip, not yet an address. */
  draft: string;
  onDraftChange: (draft: string) => void;
  placeholder?: string;
  /** The field carries an error (its malformed chips are marked either way). */
  invalid?: boolean;
  describedBy?: string;
}

/**
 * Render's invite field: several addresses in one input, each a chip. Typed
 * or pasted text splits into chips at commas and whitespace; Enter (or a
 * comma) makes the typed text a chip, and leaving the field does too.
 * Backspace in an empty input takes the last chip back. A malformed address
 * stays a chip, marked in red and said to be invalid, for the user to remove
 * or fix; the caller decides what that blocks.
 *
 * The parent owns the chips and the typed text, so its Send can take the text
 * not yet committed (`addEmails(emails, splitEmails(draft))`).
 */
export function EmailChipsInput({
  id,
  emails,
  onEmailsChange,
  draft,
  onDraftChange,
  placeholder,
  invalid = false,
  describedBy,
}: EmailChipsInputProps) {
  const { t } = useTranslations();
  const inputRef = useRef<HTMLInputElement>(null);
  const anyMalformed = emails.some((email) => !isValidEmail(email));

  function commit(added: string[], rest = "") {
    if (added.length > 0) onEmailsChange(addEmails(emails, added));
    onDraftChange(rest);
  }

  function onChange(value: string) {
    // A typed comma or space ends an address; what follows stays typed.
    if (!EMAIL_SEPARATORS.test(value)) {
      onDraftChange(value);
      return;
    }
    const parts = value.split(EMAIL_SEPARATORS);
    const rest = parts.pop() ?? "";
    commit(parts.filter(Boolean), rest);
  }

  function onPaste(event: ClipboardEvent<HTMLInputElement>) {
    const pasted = event.clipboardData.getData("text");
    if (!EMAIL_SEPARATORS.test(pasted.trim())) return;
    // A pasted list is every address at once, the last one too.
    event.preventDefault();
    commit(splitEmails(`${draft} ${pasted}`));
  }

  function onKeyDown(event: KeyboardEvent<HTMLInputElement>) {
    if (event.nativeEvent.isComposing) return;
    if (event.key === "Enter" && draft.trim() !== "") {
      // The typed text becomes a chip; with nothing typed, Enter submits.
      event.preventDefault();
      commit(splitEmails(draft));
    } else if (event.key === "Backspace" && draft === "" && emails.length) {
      onEmailsChange(emails.slice(0, -1));
    }
  }

  function remove(email: string) {
    onEmailsChange(emails.filter((other) => other !== email));
    // Its button goes with it, so the focus goes back to the input.
    inputRef.current?.focus();
  }

  return (
    <div
      role="presentation"
      className={cn(
        "flex min-h-9 w-full min-w-0 cursor-text flex-wrap items-center gap-1 rounded-md border border-muted-foreground/70 bg-transparent px-2 py-1 shadow-xs transition-[color,box-shadow] focus-within:border-ring focus-within:ring-2 focus-within:ring-ring dark:bg-input/30",
        (invalid || anyMalformed) && "border-destructive",
      )}
      onMouseDown={(event) => {
        // Anywhere on the field that is not a control focuses the input.
        if (event.target !== event.currentTarget) return;
        event.preventDefault();
        inputRef.current?.focus();
      }}
    >
      {emails.map((email) => {
        const malformed = !isValidEmail(email);
        return (
          <RemovableChip
            key={email}
            className={cn(
              "py-1",
              malformed &&
                "border-destructive bg-destructive/10 text-destructive",
            )}
            removeLabel={t("common.emailChipRemove", { email })}
            onRemove={() => remove(email)}
          >
            {email}
            {malformed ? (
              <span className="sr-only"> {t("common.emailChipInvalid")}</span>
            ) : null}
          </RemovableChip>
        );
      })}
      <input
        ref={inputRef}
        id={id}
        type="text"
        inputMode="email"
        value={draft}
        placeholder={emails.length === 0 ? placeholder : undefined}
        autoComplete="off"
        autoCapitalize="none"
        spellCheck={false}
        aria-invalid={invalid || anyMalformed}
        aria-describedby={describedBy}
        className="min-w-24 flex-1 bg-transparent px-1 py-0.5 text-base outline-none placeholder:text-muted-foreground md:text-sm"
        onChange={(event) => onChange(event.target.value)}
        onPaste={onPaste}
        onKeyDown={onKeyDown}
        onBlur={() => {
          if (draft.trim() !== "") commit(splitEmails(draft));
        }}
      />
    </div>
  );
}
