import { useRef, useState } from "react";
import { Eye, EyeOff, Sparkles } from "lucide-react";
import { Button } from "@/common/components/ui/button";
import { Input } from "@/common/components/ui/input";
import { useTranslations } from "@/common/hooks/use-translations";
import { cn } from "@/common/lib/utils/utils";
import { generateEnvValue } from "@/features/services/lib/generate-env-value";

export interface BlueprintSecretInputProps {
  id: string;
  /** Accessible name context for the Generate and Show/Hide controls. */
  fieldLabel: string;
  value: string;
  onChange: (value: string) => void;
  required?: boolean;
  disabled?: boolean;
  className?: string;
}

/**
 * Render-parity Blueprint `sync: false` input (w6/196): reveals the value in
 * monospace plaintext while focused or hovered, masks to bullets when blurred
 * and unhovered, offers an explicit Show/Hide toggle for touch and keyboard
 * users once populated, and shows a Generate button while empty.
 */
export function BlueprintSecretInput({
  id,
  fieldLabel,
  value,
  onChange,
  required,
  disabled,
  className,
}: BlueprintSecretInputProps) {
  const { t } = useTranslations();
  const [focused, setFocused] = useState(false);
  const [hovered, setHovered] = useState(false);
  const [pinnedVisible, setPinnedVisible] = useState(false);
  // Touch taps fire synthetic mouseenter events that can stick after blur;
  // track recent touch input so hover-reveal stays mouse/pen only.
  const lastTouchRef = useRef(false);

  const isEmpty = value === "";
  const pinned = !isEmpty && pinnedVisible;
  const revealed = focused || hovered || pinned;

  function handleChange(next: string) {
    if (next === "") setPinnedVisible(false);
    onChange(next);
  }

  return (
    <div className={cn("flex min-w-0 items-center gap-1.5", className)}>
      <Input
        id={id}
        type={revealed ? "text" : "password"}
        autoComplete="off"
        spellCheck={false}
        required={required}
        disabled={disabled}
        className="min-w-0 flex-1 font-mono"
        value={value}
        onChange={(e) => handleChange(e.target.value)}
        onFocus={() => setFocused(true)}
        onBlur={() => {
          setFocused(false);
          setHovered(false);
        }}
        onTouchStart={() => {
          lastTouchRef.current = true;
          setHovered(false);
        }}
        onPointerEnter={(e) => {
          if (e.pointerType === "touch") return;
          lastTouchRef.current = false;
          setHovered(true);
        }}
        onPointerLeave={() => setHovered(false)}
        onMouseEnter={() => {
          if (!lastTouchRef.current) setHovered(true);
        }}
        onMouseLeave={() => setHovered(false)}
      />
      {isEmpty ? (
        <Button
          type="button"
          variant="outline"
          size="sm"
          className="h-9 shrink-0"
          disabled={disabled}
          aria-label={t("blueprints.promptGenerateFor", { key: fieldLabel })}
          onClick={() => onChange(generateEnvValue())}
        >
          <Sparkles className="size-3.5" aria-hidden="true" />
          <span>{t("blueprints.promptGenerate")}</span>
        </Button>
      ) : (
        <Button
          type="button"
          variant="outline"
          size="icon"
          className="shrink-0"
          disabled={disabled}
          aria-label={t(
            pinned
              ? "blueprints.promptHideValue"
              : "blueprints.promptShowValue",
            { key: fieldLabel },
          )}
          aria-controls={id}
          aria-pressed={pinned}
          onClick={() => setPinnedVisible((prev) => !prev)}
        >
          {pinned ? (
            <EyeOff className="size-4" aria-hidden="true" />
          ) : (
            <Eye className="size-4" aria-hidden="true" />
          )}
        </Button>
      )}
    </div>
  );
}
