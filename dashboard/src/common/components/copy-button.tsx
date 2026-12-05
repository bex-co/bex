import { Check, Copy } from "lucide-react";
import { Button } from "@/common/components/ui/button";
import { useCopyToClipboard } from "@/common/hooks/use-copy-to-clipboard";
import { cn } from "@/common/lib/utils/utils";

export interface CopyButtonProps {
  value: string;
  label: string;
  successText: string;
  errorText: string;
  /**
   * It sits in a line of text, as the Shell's `ssh` command does (w1/198):
   * its 32 px box takes only the line's 20 px, and the touch rule leaves it
   * at 32 px, since its hit area is already 44 px.
   */
  inline?: boolean;
}

/**
 * A compact copy-to-clipboard icon button with a 2s "copied" tick. Shared by
 * any feature that needs to copy a value to the clipboard (connection
 * strings, API-key secrets, …); callers supply their own i18n'd toast text
 * rather than this component owning a translation namespace.
 */
export function CopyButton({
  value,
  label,
  successText,
  errorText,
  inline = false,
}: CopyButtonProps) {
  const { copied, copy } = useCopyToClipboard({ successText, errorText });

  return (
    <Button
      variant="ghost"
      size="icon-sm"
      // The ::after widens the hit area to 44px without moving anything.
      className={cn(
        "relative after:absolute after:-inset-1.5 after:content-['']",
        inline && "-my-1.5",
      )}
      data-touch-exempt={inline ? "" : undefined}
      onClick={() => void copy(value)}
      aria-label={label}
    >
      {copied ? <Check className="text-green-600" /> : <Copy />}
    </Button>
  );
}
