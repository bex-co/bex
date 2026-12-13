import type { ReactNode } from "react";
import { Skeleton } from "@/common/components/ui/skeleton";
import { useTranslations } from "@/common/hooks/use-translations";

/**
 * The Shell's header, as Render's (`useSSHAddress`, docs/render-artifacts/
 * shell-page.md § The header): a bare "Web Shell" heading over one line, above
 * the terminal's frame, with no card around them (w1/198, w1/250). The page
 * passes the line; the loading frames pass `ShellLinePending`, as Render's
 * frame does. The `ssh` command wraps as Render's does, so a header too narrow
 * to hold it on one line (under 32rem) always keeps two, and nothing under it
 * moves when the command arrives. It imports no xterm.js and no query, so the
 * frames can draw it.
 */
export function ShellHeader({ children }: { children: ReactNode }) {
  const { t } = useTranslations();
  return (
    <header className="@container mb-4 space-y-1">
      <h2 className="font-semibold">{t("services.shellWebTitle")}</h2>
      <div className="text-muted-foreground min-h-5 text-sm @max-lg:min-h-10">
        {children}
      </div>
    </header>
  );
}

/**
 * Render's placeholder for the line (`h-4 w-96 max-w-full`) while what it
 * says is unknown, on the line's first 20 px.
 */
export function ShellLinePending() {
  return (
    <div data-shell-line="pending" className="flex h-5 items-center">
      <Skeleton className="h-4 w-full max-w-96" />
    </div>
  );
}

export type SshHeaderReason =
  | "services.shellHeaderRedeploy"
  | "services.shellHeaderOffline";

export type ShellHeaderReason =
  | SshHeaderReason
  | "services.shellHeaderCronRedeploy";

/** Reserve the height of the surface's applicable header status messages. */
export function ShellReasonLine({
  children,
  reason,
}: {
  children: ReactNode;
  reason: ShellHeaderReason;
}) {
  const { t } = useTranslations();
  const intro = t("services.shellHeaderWithoutSsh");
  const longer =
    reason === "services.shellHeaderCronRedeploy"
      ? [t(reason, { intro })]
      : [
          t("services.shellHeaderNeedsKey", {
            intro,
            link: t("services.shellHeaderAddKeyLink"),
          }),
          t(reason, { intro, link: "SSH" }),
        ];
  return (
    <div className="grid grid-cols-1 *:col-start-1 *:row-start-1">
      {longer.map((line) => (
        <div key={line} aria-hidden className="invisible">
          {line}
        </div>
      ))}
      <div data-shell-line="shown" className="self-start">
        {children}
      </div>
    </div>
  );
}
