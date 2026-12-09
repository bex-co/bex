import {
  useId,
  useState,
  type ComponentProps,
  type FocusEvent,
  type PointerEvent,
} from "react";
import { Check, Copy } from "lucide-react";
import { Button } from "@/common/components/ui/button";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/common/components/ui/tooltip";
import { useCopyToClipboard } from "@/common/hooks/use-copy-to-clipboard";
import { useTranslations } from "@/common/hooks/use-translations";
import { cn } from "@/common/lib/utils/utils";

type CopyTooltipButtonProps = {
  value: string;
  /** The accessible purpose of this specific copy control. */
  label?: string;
  layout?: "inline" | "standalone" | "timestamp";
  side?: ComponentProps<typeof TooltipContent>["side"];
  /** Keep feedback in the current tooltip or popover's dismissal layer. */
  withinOverlay?: boolean;
  onCopy?: () => void;
  showConfirmation?: boolean;
  /** Feedback when the clipboard refuses the write. */
  errorText: string;
};

/**
 * Render's copy control (`CopyableText`, docs/render-artifacts/shell-page.md
 * § The header): a small icon button whose tooltip says "Copy", and "Copied!"
 * for 2 s after a click, with no toast. It sits in a line of text, as the
 * Shell's `ssh` command does: Render's 24 px box takes only the line's 20 px,
 * and the touch rule leaves it so, since its hit area is already 44 px.
 */
export function CopyTooltipButton({
  value,
  label,
  layout = "inline",
  side,
  withinOverlay = false,
  onCopy,
  showConfirmation = true,
  errorText,
}: CopyTooltipButtonProps) {
  const { t } = useTranslations();
  const { copied, copy } = useCopyToClipboard({ errorText });
  // Radix closes a tooltip on its trigger's click, so "Copied!" holds it open.
  const [hovered, setHovered] = useState(false);
  const [focused, setFocused] = useState(false);
  const hintId = useId();
  const title = t("common.copy");
  const copiedTitle = t("common.copied");
  const confirming = copied && showConfirmation;
  const feedback = confirming ? (
    <>
      {copiedTitle}
      <Check aria-hidden className="size-3" />
    </>
  ) : (
    title
  );
  const timestamp = layout === "timestamp";
  const embedded = withinOverlay || timestamp;
  const inline = layout === "inline";
  const showHint = confirming || hovered || focused;
  const embeddedEvents = embedded
    ? {
        "aria-describedby": showHint ? hintId : undefined,
        onPointerEnter: (event: PointerEvent<HTMLButtonElement>) =>
          setHovered(event.pointerType !== "touch"),
        onPointerLeave: () => setHovered(false),
        onFocus: (event: FocusEvent<HTMLButtonElement>) =>
          setFocused(event.currentTarget.matches(":focus-visible")),
        onBlur: () => setFocused(false),
      }
    : {};
  const trigger = {
    type: "button" as const,
    onClick: () => {
      onCopy?.();
      void copy(value);
    },
    "aria-label": label ?? title,
    ...embeddedEvents,
  };
  const button = timestamp ? (
    <button
      {...trigger}
      className="relative -my-0.5 inline-flex size-5 shrink-0 items-center justify-center rounded-sm text-background/70 after:absolute after:-inset-1 after:content-[''] hover:bg-background/15 hover:text-background focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
    >
      <Copy aria-hidden className="size-3" />
    </button>
  ) : (
    <Button
      {...trigger}
      variant="ghost"
      size="icon-sm"
      // The pseudo-element expands the hit area without moving the button.
      className={cn(
        "relative after:absolute after:content-['']",
        inline ? "-my-0.5 size-6 after:-inset-2.5" : "after:-inset-1.5",
      )}
      data-touch-exempt={inline ? "" : undefined}
    >
      <Copy aria-hidden />
    </Button>
  );

  return (
    <>
      {embedded ? (
        // Keep the parent interactive, including Escape to close its layer.
        <span
          className="relative inline-flex shrink-0"
          data-copy-confirmed={(timestamp && confirming) || undefined}
        >
          {button}
          {showHint ? (
            <span
              id={hintId}
              role="tooltip"
              className={cn(
                "pointer-events-none absolute right-0 bottom-full z-10 mb-1 flex items-center gap-1.5 rounded-md px-2 py-1 font-sans text-xs whitespace-nowrap shadow-sm",
                timestamp
                  ? "bg-background text-foreground"
                  : "bg-foreground text-background",
                timestamp &&
                  !confirming &&
                  "group-has-[[data-copy-confirmed]]/timestamp:hidden",
              )}
            >
              {feedback}
            </span>
          ) : null}
        </span>
      ) : (
        <Tooltip open={copied || hovered} onOpenChange={setHovered}>
          <TooltipTrigger asChild>{button}</TooltipTrigger>
          <TooltipContent side={side} className="flex items-center gap-1.5">
            {feedback}
          </TooltipContent>
        </Tooltip>
      )}
      {/* The tooltip's change is not announced, so this says it. */}
      <span aria-live="polite" aria-atomic="true" className="sr-only">
        {copied ? copiedTitle : ""}
      </span>
    </>
  );
}
