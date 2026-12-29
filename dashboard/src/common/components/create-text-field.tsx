import { useId, type ReactNode } from "react";
import {
  CREATE_INPUT_CLASS,
  CreateField,
} from "@/common/components/create-form";
import {
  GATED_INPUT_CLASS,
  GatedControl,
} from "@/common/components/gated-control";
import { ShellCommandTextarea } from "@/common/components/shell-command-textarea";
import { Input } from "@/common/components/ui/input";
import { cn } from "@/common/lib/utils/utils";

/** CREATE_INPUT_CLASS's heights for a {@link ShellCommandTextarea}'s one line. */
export const CREATE_COMMAND_CLASS =
  "[--field-height:--spacing(11)] sm:[--field-height:--spacing(9)]";

/**
 * A create page's text input row (create-form.tsx), in a module of its own:
 * the loading frames bring create-form.tsx into the entry chunk, and no frame
 * draws this row. `description` is the row's standing copy in the label
 * column; `hint` is copy that follows the value (a schedule preview, a
 * required-field reminder) and sits under the input, where `error` replaces
 * it. The input names whichever applies to assistive technology. A `gated`
 * row is Render's GatedInput: the input disabled, with a lock inside its
 * right edge whose tooltip carries the reason (w1/285).
 */
export function CreateTextField({
  id,
  label,
  value,
  onChange,
  placeholder,
  description,
  hint,
  error,
  optional,
  required,
  mono = false,
  command = false,
  gated,
  valuePrefix,
}: {
  id: string;
  label: string;
  value: string;
  onChange: (value: string) => void;
  placeholder?: string;
  description?: ReactNode;
  hint?: string;
  error?: string;
  optional?: boolean;
  required?: boolean;
  /** Paths and schedules read in the monospace face, as on Render. */
  mono?: boolean;
  /** A shell command: monospace too, and it keeps its line breaks. */
  command?: boolean;
  /** Why the field is locked, as its lock's tooltip; the input is disabled. */
  gated?: ReactNode;
  /** Display-only prompt prefix before the input (e.g. "$" or "app/ $"). */
  valuePrefix?: string;
}) {
  const descriptionId = useId();
  const noteId = useId();
  const describedBy =
    [description ? descriptionId : null, error || hint ? noteId : null]
      .filter(Boolean)
      .join(" ") || undefined;
  const TextControl = command ? ShellCommandTextarea : Input;
  const severalLines = command && value.includes("\n");
  const input = (
    <GatedControl message={gated}>
      <TextControl
        id={id}
        value={value}
        onChange={(event) => onChange(event.target.value)}
        placeholder={placeholder}
        disabled={gated != null}
        autoComplete="off"
        aria-invalid={Boolean(error)}
        aria-describedby={describedBy}
        className={cn(
          command ? CREATE_COMMAND_CLASS : CREATE_INPUT_CLASS,
          mono && "font-mono",
          valuePrefix && "flex-1",
          gated != null && GATED_INPUT_CLASS,
        )}
      />
    </GatedControl>
  );
  return (
    <CreateField
      label={label}
      htmlFor={id}
      optional={optional}
      required={required}
      description={description}
      descriptionId={descriptionId}
    >
      {valuePrefix ? (
        <div className="flex flex-wrap items-center gap-2 sm:flex-nowrap">
          <code
            className={cn(
              "text-muted-foreground shrink-0 font-mono text-sm break-all sm:break-normal",
              severalLines && "mt-3 self-start sm:mt-2",
            )}
          >
            {valuePrefix}
          </code>
          {input}
        </div>
      ) : (
        input
      )}
      {error ? (
        <p id={noteId} className="text-destructive text-sm" role="alert">
          {error}
        </p>
      ) : hint ? (
        <p id={noteId} className="text-muted-foreground text-sm">
          {hint}
        </p>
      ) : null}
    </CreateField>
  );
}
