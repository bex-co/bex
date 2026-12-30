import type { RefObject } from "react";
import { Search, X } from "lucide-react";
import { Button } from "@/common/components/ui/button";
import { Input } from "@/common/components/ui/input";
import { useTranslations } from "@/common/hooks/use-translations";
import { cn } from "@/common/lib/utils/utils";

/**
 * A search box with, once it has text, a button that clears it. That button
 * goes with the text, so it puts the keyboard back in the box
 * (w3-routine/338). A Reset search elsewhere on the page does the same with
 * the `ref` it shares; `yarn lint` refuses one that only empties the text.
 */
export function SearchField({
  ref,
  value,
  onChange,
  label,
  disabled,
  className,
}: {
  ref: RefObject<HTMLInputElement | null>;
  value: string;
  onChange: (value: string) => void;
  /** The box's name, shown while it is empty. */
  label: string;
  disabled?: boolean;
  className?: string;
}) {
  const { t } = useTranslations();
  return (
    <div className="relative">
      <Search
        aria-hidden="true"
        className="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-muted-foreground"
      />
      <Input
        ref={ref}
        type="search"
        value={value}
        disabled={disabled}
        onChange={(event) => onChange(event.target.value)}
        placeholder={label}
        aria-label={label}
        className={cn(
          "truncate pr-10 pl-9 [&::-webkit-search-cancel-button]:hidden",
          className,
        )}
      />
      {value ? (
        <Button
          type="button"
          variant="ghost"
          size="icon"
          disabled={disabled}
          aria-label={t("common.clearSearch")}
          className="absolute top-1/2 right-1 size-8 -translate-y-1/2 pointer-coarse:size-10"
          onClick={() => {
            onChange("");
            ref.current?.focus();
          }}
        >
          <X />
        </Button>
      ) : null}
    </div>
  );
}
