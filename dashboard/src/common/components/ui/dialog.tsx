"use client";

import * as React from "react";
import * as DialogPrimitive from "@radix-ui/react-dialog";
import { XIcon } from "lucide-react";

import { cn } from "@/common/lib/utils/utils.ts";
import { openerOf } from "@/common/lib/dialog-openers";
import { keepOpenForToast } from "@/common/lib/keep-open-for-toast";
import { useTranslations } from "@/common/hooks/use-translations";

function Dialog({
  ...props
}: React.ComponentProps<typeof DialogPrimitive.Root>) {
  return <DialogPrimitive.Root data-slot="dialog" {...props} />;
}

function DialogTrigger({
  ...props
}: React.ComponentProps<typeof DialogPrimitive.Trigger>) {
  return <DialogPrimitive.Trigger data-slot="dialog-trigger" {...props} />;
}

function DialogPortal({
  ...props
}: React.ComponentProps<typeof DialogPrimitive.Portal>) {
  return <DialogPrimitive.Portal data-slot="dialog-portal" {...props} />;
}

function DialogClose({
  ...props
}: React.ComponentProps<typeof DialogPrimitive.Close>) {
  return <DialogPrimitive.Close data-slot="dialog-close" {...props} />;
}

function DialogOverlay({
  className,
  ...props
}: React.ComponentProps<typeof DialogPrimitive.Overlay>) {
  return (
    <DialogPrimitive.Overlay
      data-slot="dialog-overlay"
      className={cn(
        "data-[state=open]:animate-in data-[state=closed]:animate-out data-[state=closed]:fade-out-0 data-[state=open]:fade-in-0 fixed inset-0 z-50 bg-black/50 dark:bg-black/70",
        className,
      )}
      {...props}
    />
  );
}

// Whether the DialogContent around a title draws the ✕ over its first line.
const CloseButtonContext = React.createContext(false);

function DialogContent({
  className,
  children,
  showCloseButton = true,
  closeButtonLabel,
  onOpenAutoFocus,
  onCloseAutoFocus,
  onInteractOutside,
  ...props
}: React.ComponentProps<typeof DialogPrimitive.Content> & {
  showCloseButton?: boolean;
  closeButtonLabel?: string;
}) {
  const { t } = useTranslations();
  const handleCloseAutoFocus = (event: Event) => {
    onCloseAutoFocus?.(event);
    if (event.defaultPrevented) return;
    const opener = openerOf(event.target);
    if (!opener) return;
    event.preventDefault();
    opener.focus();
  };
  return (
    <DialogPortal data-slot="dialog-portal">
      <DialogOverlay />
      <DialogPrimitive.Content
        data-slot="dialog-content"
        className={cn(
          "bg-background dark:bg-popover data-[state=open]:animate-in data-[state=closed]:animate-out data-[state=closed]:fade-out-0 data-[state=open]:fade-in-0 data-[state=closed]:zoom-out-95 data-[state=open]:zoom-in-95 fixed top-[50%] left-[50%] z-50 grid w-full max-w-[calc(100%-2rem)] max-h-[90vh] translate-x-[-50%] translate-y-[-50%] gap-4 rounded-lg border p-6 shadow-lg duration-200 overflow-y-auto sm:max-w-lg",
          className,
        )}
        onOpenAutoFocus={onOpenAutoFocus}
        onCloseAutoFocus={handleCloseAutoFocus}
        onInteractOutside={(event) => {
          onInteractOutside?.(event);
          keepOpenForToast(event);
        }}
        {...props}
      >
        <CloseButtonContext.Provider value={showCloseButton}>
          {children}
        </CloseButtonContext.Provider>
        {/* The icon is 16 px; its ::after grows the target to 44 px without
            moving anything (WCAG 2.5.8). */}
        {showCloseButton && (
          <DialogPrimitive.Close
            data-slot="dialog-close"
            // The buttons' focus ring at full strength, set off from the glyph
            // by the dialog's own surface: at the icon's 70% opacity the ring
            // fell under 3:1.
            className="ring-offset-background dark:ring-offset-popover focus-visible:ring-ring focus-visible:ring-offset-2 data-[state=open]:bg-accent data-[state=open]:text-muted-foreground absolute top-4 right-4 rounded-xs opacity-70 transition-opacity after:absolute after:-inset-3.5 after:content-[''] hover:opacity-100 focus-visible:opacity-100 focus-visible:ring-[3px] focus:outline-hidden disabled:pointer-events-none cursor-pointer [&_svg]:pointer-events-none [&_svg]:shrink-0 [&_svg:not([class*='size-'])]:size-4"
          >
            <XIcon />
            <span className="sr-only">
              {closeButtonLabel ?? t("common.close")}
            </span>
          </DialogPrimitive.Close>
        )}
      </DialogPrimitive.Content>
    </DialogPortal>
  );
}

/**
 * The form of a dialog with fields: Enter in a field does what the submit
 * button does, and nothing while that button is off (w3-routine/344). It adds
 * no box, so what is in it lies in the DialogContent's own grid. React passes a
 * `submit` through the portal to what opened the dialog, so it ends here: a
 * form there would submit too. Lay a Select's field out with a gap, not
 * `space-y`: in a form Radix adds a hidden twin after its trigger, and
 * `space-y` then leaves room below it.
 */
function DialogForm({
  onSubmit,
  children,
}: {
  onSubmit: () => void;
  children: React.ReactNode;
}) {
  return (
    <form
      noValidate
      className="contents"
      onSubmit={(event) => {
        event.preventDefault();
        event.stopPropagation();
        onSubmit();
      }}
    >
      {children}
    </form>
  );
}

function DialogHeader({ className, ...props }: React.ComponentProps<"div">) {
  return (
    <div
      data-slot="dialog-header"
      className={cn("flex flex-col gap-2 text-center sm:text-left", className)}
      {...props}
    />
  );
}

function DialogFooter({ className, ...props }: React.ComponentProps<"div">) {
  return (
    <div
      data-slot="dialog-footer"
      className={cn(
        "flex flex-col-reverse gap-2 sm:flex-row sm:justify-end",
        className,
      )}
      {...props}
    />
  );
}

function DialogTitle({
  className,
  ...props
}: React.ComponentProps<typeof DialogPrimitive.Title>) {
  const besideCloseButton = React.useContext(CloseButtonContext);
  return (
    <DialogPrimitive.Title
      data-slot="dialog-title"
      className={cn(
        "text-lg leading-snug font-semibold",
        // Clear of the ✕: on both sides while the header centers the title. A
        // title under an icon of its own needs none (`px-0`), and one that is
        // never centered none on the left (`pl-0`).
        besideCloseButton && "px-6 sm:pl-0",
        className,
      )}
      {...props}
    />
  );
}

function DialogDescription({
  className,
  ...props
}: React.ComponentProps<typeof DialogPrimitive.Description>) {
  return (
    <DialogPrimitive.Description
      data-slot="dialog-description"
      className={cn("text-muted-foreground text-sm", className)}
      {...props}
    />
  );
}

export {
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogForm,
  DialogHeader,
  DialogOverlay,
  DialogPortal,
  DialogTitle,
  DialogTrigger,
};
