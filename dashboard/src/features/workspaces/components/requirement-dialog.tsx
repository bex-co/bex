import { useRef, type ReactNode } from "react";
import {
  Dialog,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/common/components/ui/dialog";
import { Skeleton } from "@/common/components/ui/skeleton";
import { WorkspaceAvatar } from "@/features/avatars/components/avatar";

/** What a row of a requirement dialog names: a workspace, or on an org's own
 *  pages the org. */
export interface RequirementTeam {
  id: string;
  name: string;
  avatarURL?: string | null;
}

/**
 * The modal Render shows when a team requires something of the account
 * (w1/219, w1/259, Render's `index` chunk): `max-w-xl` with no corner close,
 * the requirement's icon over a centred heading, the body, then the footer.
 * Escape and the backdrop call `onDismiss`.
 *
 * Render's modal focuses its first control, which is always in the footer;
 * Radix would skip a link and land on the button after it, which Enter would
 * then press.
 */
export function RequirementDialog({
  testId,
  open = true,
  icon,
  title,
  onDismiss,
  footer,
  children,
}: {
  testId: string;
  open?: boolean;
  icon: ReactNode;
  title: string;
  onDismiss: () => void;
  footer: ReactNode;
  children: ReactNode;
}) {
  const footerRef = useRef<HTMLDivElement>(null);
  return (
    <Dialog
      open={open}
      onOpenChange={(next) => {
        if (!next) onDismiss();
      }}
    >
      <DialogContent
        data-testid={testId}
        className="sm:max-w-xl"
        showCloseButton={false}
        onOpenAutoFocus={(event) => {
          event.preventDefault();
          footerRef.current?.querySelector<HTMLElement>("a, button")?.focus();
        }}
      >
        <DialogHeader className="items-center text-center text-balance sm:text-center">
          <div
            aria-hidden="true"
            data-slot="requirement-icon"
            className="mt-2 flex size-8 items-center justify-center text-primary"
          >
            {icon}
          </div>
          <DialogTitle className="mt-2 leading-snug">{title}</DialogTitle>
        </DialogHeader>
        {children}
        <DialogFooter
          ref={footerRef}
          className="sm:[&>:first-child:not(:only-child)]:mr-auto"
        >
          {footer}
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

/**
 * The bordered list naming who requires it, each as its avatar and name. A
 * team still loading (`null`) holds its row's place with a placeholder. A
 * long list scrolls in itself, so the footer stays on screen.
 */
export function RequirementTeams({
  teams,
}: {
  teams: readonly (RequirementTeam | null)[];
}) {
  return (
    <ul className="max-h-[30vh] min-w-0 divide-y overflow-y-auto rounded-lg border">
      {teams.map((team) => (
        <li
          key={team?.id ?? "pending"}
          className="flex min-w-0 items-center gap-2 p-3"
        >
          {team ? (
            <>
              <WorkspaceAvatar
                id={team.id}
                name={team.name}
                imageURL={team.avatarURL}
              />
              <span className="min-w-0 truncate text-sm">{team.name}</span>
            </>
          ) : (
            <>
              <Skeleton className="size-6 shrink-0 rounded-full" />
              <Skeleton className="h-4 w-32 max-w-full" />
            </>
          )}
        </li>
      ))}
    </ul>
  );
}
