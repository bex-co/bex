import type { ReactElement, ReactNode } from "react";
import { cn } from "@/common/lib/utils/utils";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/common/components/ui/tooltip";

interface PermissionTooltipProps {
  /** The role reason to show; when falsy the child renders unwrapped (allowed). */
  reason?: ReactNode;
  /** Use the child itself as the trigger when it remains focusable (for example,
   *  an aria-disabled menu item). Disabled native buttons need the default
   *  focusable wrapper because they swallow pointer and focus events. */
  triggerAsChild?: boolean;
  /** The wrapping span's own classes, such as `min-w-0` for a control that
   *  gives way in a crowded row. */
  className?: string;
  children: ReactElement;
}

/**
 * Attaches a role-reason tooltip to a (typically disabled) control (w9/m84). A
 * disabled button swallows pointer events, so the hover/focus target is a
 * wrapping span rather than the child — that is what lets the reason surface on
 * a control the caller cannot use. When `reason` is falsy the child renders
 * unwrapped, so an allowed control keeps its normal markup and behavior.
 */
export function PermissionTooltip({
  reason,
  triggerAsChild = false,
  className,
  children,
}: PermissionTooltipProps) {
  if (!reason) return <>{children}</>;
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        {triggerAsChild ? (
          children
        ) : (
          // It takes the focus the disabled button cannot, so it draws the
          // shared Button's outline, 2 px off its edge (w3/113).
          <span
            className={cn(
              "inline-flex rounded-md focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring",
              className,
            )}
            // eslint-disable-next-line jsx-a11y-x/no-noninteractive-tabindex -- the wrapper is the tooltip's trigger, focusable so keyboard users can reach the reason a disabled control explains
            tabIndex={0}
          >
            {children}
          </span>
        )}
      </TooltipTrigger>
      {/* On a phone's width a long reason wraps instead of leaving the screen. */}
      <TooltipContent className="max-w-(--radix-tooltip-content-available-width)">
        {reason}
      </TooltipContent>
    </Tooltip>
  );
}
