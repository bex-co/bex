import { useState } from "react";
import { Check, Copy } from "lucide-react";
import { Button } from "@/common/components/ui/button";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/common/components/ui/tooltip";
import { useCopyToClipboard } from "@/common/hooks/use-copy-to-clipboard";
import { useTranslations } from "@/common/hooks/use-translations";

/**
 * Render's copy control (`CopyableText`, docs/render-artifacts/shell-page.md
 * § The header): a small icon button whose tooltip says "Copy", and "Copied!"
 * for 2 s after a click, with no toast. It sits in a line of text, as the
 * Shell's `ssh` command does: Render's 24 px box takes only the line's 20 px,
 * and the touch rule leaves it so, since its hit area is already 44 px.
 */
export function CopyTooltipButton({
  value,
  errorText,
}: {
  value: string;
  /** Toast when the clipboard refuses the write. */
  errorText: string;
}) {
  const { t } = useTranslations();
  const { copied, copy } = useCopyToClipboard({ errorText });
  // Radix closes a tooltip on its trigger's click, so "Copied!" holds it open.
  const [hovered, setHovered] = useState(false);

  return (
    <>
      <Tooltip open={copied || hovered} onOpenChange={setHovered}>
        <TooltipTrigger asChild>
          <Button
            variant="ghost"
            size="icon-sm"
            // The ::after widens the hit area to 44px without moving anything.
            className="relative -my-0.5 size-6 after:absolute after:-inset-2.5 after:content-['']"
            data-touch-exempt=""
            onClick={() => void copy(value)}
            aria-label={t("common.copy")}
          >
            <Copy aria-hidden />
          </Button>
        </TooltipTrigger>
        <TooltipContent className="flex items-center gap-1.5">
          {copied ? (
            <>
              {t("common.copied")}
              <Check aria-hidden className="size-3" />
            </>
          ) : (
            t("common.copy")
          )}
        </TooltipContent>
      </Tooltip>
      {/* The tooltip's change is not announced, so this says it. */}
      <span role="status" className="sr-only">
        {copied ? t("common.copied") : ""}
      </span>
    </>
  );
}
