import type { ReactNode } from "react";
import { TriangleAlert } from "lucide-react";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/common/components/ui/dialog";

/**
 * Render's small warning dialog in its Workspace Settings Security section: a
 * critical warning icon, then a heading and a sentence, centred and balanced,
 * over a footer of buttons, and no corner close: the footer has Close. The
 * reminder limit (w1/m647) and the precondition before turning a login
 * requirement on (w1/m755) are both drawn with it.
 */
export function WarningNoticeDialog({
  open,
  onOpenChange,
  title,
  description,
  children,
  footer,
}: {
  open: boolean;
  onOpenChange: (next: boolean) => void;
  title: string;
  description: string;
  /** Anything between the sentence and the footer, such as a failure line. */
  children?: ReactNode;
  footer: ReactNode;
}) {
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-sm" showCloseButton={false}>
        <DialogHeader className="items-center text-center text-balance sm:text-center">
          <TriangleAlert
            aria-hidden="true"
            className="text-destructive size-6"
          />
          <DialogTitle>{title}</DialogTitle>
          <DialogDescription>{description}</DialogDescription>
        </DialogHeader>
        {children}
        <DialogFooter>{footer}</DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
