import type { ReactNode } from "react";
import { Lock } from "lucide-react";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/common/components/ui/tooltip";
import { useTranslations } from "@/common/hooks/use-translations";

/** The gated input's own padding, which keeps its text clear of the lock. */
export const GATED_INPUT_CLASS = "pr-9";

/**
 * Render's GatedInput around an input (w1/m1126, w1/285): the lock sits inside
 * the input's right edge, and its tooltip (on hover, or on focus from the
 * keyboard) carries the reason. The input is the caller's, drawn disabled and
 * with {@link GATED_INPUT_CLASS}. Without a message the input renders as is.
 * Settings' rows and the create form's fields share it, as Render's do.
 */
export function GatedControl({
  message,
  children,
}: {
  message: ReactNode;
  children: ReactNode;
}) {
  const { t } = useTranslations();
  if (message == null) return <>{children}</>;
  return (
    <div className="relative min-w-0 flex-1" data-gated-input="">
      {children}
      <Tooltip>
        <TooltipTrigger
          type="button"
          aria-label={t("services.gatedFeature")}
          className="text-foreground focus-visible:outline-ring absolute inset-y-0 right-3 my-auto flex size-5 items-center justify-center rounded-sm focus-visible:outline-2 focus-visible:outline-offset-2"
        >
          <Lock aria-hidden="true" className="size-4" />
        </TooltipTrigger>
        <TooltipContent side="left" className="max-w-60 text-center">
          {message}
        </TooltipContent>
      </Tooltip>
    </div>
  );
}
