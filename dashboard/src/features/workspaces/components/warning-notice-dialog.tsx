import type { ReactNode, RefObject } from "react";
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
 * over a footer of buttons. The reminder limit (w1/m647) and the
 * precondition before turning a login requirement on (w1/m755) both use it.
 */
export function WarningNoticeDialog({
  open,
  onOpenChange,
  title,
  description,
  closeButtonLabel,
  returnFocusRef,
  children,
  footer,
}: {
  open: boolean;
  onOpenChange: (next: boolean) => void;
  title: string;
  description: string;
  closeButtonLabel?: string;
  /** Where the focus goes on close, in place of the control that opened the
   *  dialog, for one that has gone by then. */
  returnFocusRef?: RefObject<HTMLElement | null>;
  /** Anything between the sentence and the footer, such as a failure line. */
  children?: ReactNode;
  footer: ReactNode;
}) {
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent
        className="sm:max-w-sm"
        showCloseButton={closeButtonLabel !== undefined}
        closeButtonLabel={closeButtonLabel}
        onCloseAutoFocus={(event) => {
          if (!returnFocusRef?.current) return;
          event.preventDefault();
          returnFocusRef.current.focus();
        }}
      >
        <DialogHeader className="items-center text-center text-balance sm:text-center">
          <TriangleAlert
            aria-hidden="true"
            className="text-destructive size-6"
          />
          <DialogTitle className="px-0">{title}</DialogTitle>
          <DialogDescription>{description}</DialogDescription>
        </DialogHeader>
        {children}
        <DialogFooter>{footer}</DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
