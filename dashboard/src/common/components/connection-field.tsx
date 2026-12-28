import type { ReactNode } from "react";
import { CopyButton } from "@/common/components/copy-button";
import { useTranslations } from "@/common/hooks/use-translations";

export interface ConnectionFieldProps {
  label: string;
  value: string;
  copiedText: string;
  copyErrorText: string;
  /** Accessible name for the copy control. Defaults to "Copy {label}". */
  copyLabel?: string;
  /** What the row shows, when it differs from what Copy copies (a masked secret). */
  displayValue?: string;
}

/**
 * A labeled, monospace, horizontally-scrollable connection string + copy
 * button — the row shape shared by every datastore's connection-info panel
 * (databases, Key Value, …). Doesn't own a translation namespace (like
 * `CopyButton`): callers supply their own feature's copy/error text.
 */
export function ConnectionField({
  label,
  value,
  copiedText,
  copyErrorText,
  copyLabel,
  displayValue = value,
}: ConnectionFieldProps) {
  const { t } = useTranslations();
  return (
    <div className="space-y-1">
      <div className="flex items-center justify-between gap-2">
        <span className="text-sm font-medium">{label}</span>
        <CopyButton
          value={value}
          label={copyLabel ?? t("common.copyField", { field: label })}
          successText={copiedText}
          errorText={copyErrorText}
        />
      </div>
      <div className="overflow-x-auto rounded-md border bg-muted px-3 py-2">
        <code className="font-mono text-xs whitespace-pre">
          {displayValue || "—"}
        </code>
      </div>
    </div>
  );
}

/** A connection field with no value to copy, only a note saying why. */
export function ConnectionFieldNote({
  label,
  note,
}: {
  label: string;
  note: ReactNode;
}) {
  return (
    <div className="space-y-1">
      <span className="text-sm font-medium">{label}</span>
      <p className="text-sm text-muted-foreground">{note}</p>
    </div>
  );
}
