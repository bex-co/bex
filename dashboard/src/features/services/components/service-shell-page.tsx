import { useState } from "react";
import { ServiceTabDescription } from "@/features/services/components/service-tab-description";
import { Link } from "@tanstack/react-router";
import { KeyRound, SquareTerminal } from "lucide-react";
import { CopyButton } from "@/common/components/copy-button";
import { Button } from "@/common/components/ui/button";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/common/components/ui/card";
import { ServiceShellCardsSkeleton } from "@/common/components/route-skeletons";
import { useTranslations } from "@/common/hooks/use-translations";
import { withNodes } from "@/common/lib/i18n-placeholder";
import { AddSshKeyLink } from "@/features/ssh-keys/components/add-ssh-key-cta";
import { RequiresSshKey } from "@/features/ssh-keys/components/requires-ssh-key";
import { useServer } from "@/features/services/hooks/use-server";
import {
  awaitsFirstRelease,
  sshRemedy,
} from "@/features/services/lib/ssh-remedy";
import { WebShellPanel } from "@/features/services/components/web-shell-panel";
import { ShellRefusal } from "@/features/services/components/shell-refusal";
import {
  ShellHeader,
  ShellLinePending,
} from "@/features/services/components/shell-header";
import { ShellSampleTerminal } from "@/features/services/components/shell-sample-terminal";
import { ServiceUpgradeDialog } from "@/features/services/components/service-upgrade-dialog";
import { opensUpgradeDialog } from "@/features/services/lib/free-upgrade";
import { useShellGate } from "@/features/services/hooks/use-shell-gate";
import { useShellInstance } from "@/features/services/hooks/use-shell-instance";
import { shellPath, sshCommand } from "@/features/services/lib/shell-instance";

/**
 * Render's Shell page: the "Web Shell" header, whose one line holds the
 * copy-ready `ssh` command, above the in-browser terminal (w2/m55, w1/198,
 * docs/ADR035-ssh.md § Browser Web Shell). The terminal streams only over the
 * isolated gateway's authenticated WebSocket, gated by a short-lived
 * can_operate exec ticket — no SSH private key or Kubernetes exec credential
 * ever reaches the browser, and bex-api never gains pods/exec. `sshAddress`
 * presence is the eligibility signal both paths share (paid, non-suspended
 * web/private/worker with the gateway configured).
 * Who may use them is the service's shell decision (w4/726): a caller it
 * refuses, such as a Developer in a protected environment, reads why in the
 * terminal's place, and the header's line names no command, before any
 * connection. A Free service follows Render's order instead (w1/m693): a
 * caller the decision refuses reads why under the header, and anyone else
 * gets Render's upgrade dialog over a sample terminal. bex-api refuses its
 * shell ticket either way. Before a service's first release goes live the
 * decision can only refuse (no_running_instance, or the caller's own
 * denial), so the page draws the refusal's shape from the service's read
 * while it waits, as its frames do (w1/201).
 * The terminal's box fills the window, and Maximize gives it all of it,
 * kept in `?mode=maximize` (w1/m763).
 */
export function ServiceShellPage({
  serviceId,
  instance: param,
  onInstanceChange,
  maximized = false,
  onMaximizedChange,
}: {
  serviceId: string;
  /** The instance the URL names, by its id's last segment (w1/m691). */
  instance: string | undefined;
  /** Replaces the URL with the one naming this instance, or none. */
  onInstanceChange: (instance: string | undefined) => void;
  /** The URL says `?mode=maximize`. */
  maximized?: boolean;
  /** Replaces the URL with `mode` set or removed. */
  onMaximizedChange?: (maximized: boolean) => void;
}) {
  const { service, loading, refetch } = useServer(serviceId, { poll: false });
  const { t } = useTranslations();
  const eligible = Boolean(service?.sshAddress);
  // A Free service opens Render's upgrade dialog over a sample terminal
  // (w1/m693), suspended or not.
  const upgrade = opensUpgradeDialog(service);
  const unavailable = !eligible && (service !== null || !loading);
  // No release has gone live, so the shell decision will refuse (w1/201).
  const unreleased = eligible && awaitsFirstRelease(service);
  // A suspended service says exactly why, and links to that remedy.
  const remedyFor = unavailable && service ? sshRemedy(service) : null;
  const remedy = remedyFor?.action ? remedyFor : null;
  // Render names the permission before the plan, so a Free service asks for
  // the decision too.
  const shell = useShellGate(eligible || upgrade ? serviceId : null);
  // Native SSH is refused by the same rule, so the header's line names no
  // command when the decision refuses: denied or blocked (a state the verb
  // would refuse); unavailable keeps it, as it is only text. Null until the
  // first answer, while the line waits; a routine re-check keeps the last.
  const [sshRefused, setSshRefused] = useState<boolean | null>(null);
  if (shell.gate.kind !== "checking") {
    const refused =
      shell.gate.kind === "denied" || shell.gate.kind === "blocked";
    if (refused !== sshRefused) setSshRefused(refused);
  }
  const instance = useShellInstance({
    serviceId,
    param,
    skip: !eligible,
    announce: shell.gate.kind === "ready",
    onParamChange: onInstanceChange,
  });
  const command = service?.sshAddress
    ? sshCommand(service.sshAddress, instance.named)
    : "";

  if (upgrade) {
    const denied = shell.gate.kind === "denied";
    return (
      <div className="space-y-6">
        <ServiceTabDescription>
          {t("services.shellDescription")}
        </ServiceTabDescription>
        {denied ? (
          // Render draws its header over the refusal, with no command.
          <Card>
            <ShellHeader>{t("services.shellHeaderWithoutSsh")}</ShellHeader>
            <CardContent>
              <ShellRefusal reason={shell.reason} sample />
            </CardContent>
          </Card>
        ) : (
          <ShellSampleTerminal serviceId={serviceId} />
        )}
        {/* Opens once the decision allows the caller, so a refused one never
            sees it come and go. */}
        {denied || shell.gate.kind === "checking" ? null : (
          <ServiceUpgradeDialog serviceId={serviceId} feature="shell" />
        )}
      </div>
    );
  }

  return (
    <div className="space-y-6">
      <ServiceTabDescription>
        {t("services.shellDescription")}
      </ServiceTabDescription>

      {loading && !service ? (
        <ServiceShellCardsSkeleton maximized={maximized} />
      ) : null}

      {eligible ? (
        // The terminal's box measures what follows it in this card.
        <Card data-shell-card="">
          <ShellHeader>
            <ShellSshLine
              command={command}
              refused={sshRefused ?? (unreleased || null)}
              returnTo={shellPath(serviceId, instance.named)}
            />
          </ShellHeader>
          <CardContent>
            <WebShellPanel
              serviceId={serviceId}
              instance={instance}
              shell={shell}
              maximized={maximized}
              onMaximizedChange={onMaximizedChange}
              onAccessEnded={() => {
                // Render's page draws what the service's state says, so a
                // suspension, a plan change or a refusal replaces the
                // terminal, as on a fresh load.
                void shell.refresh();
                refetch().catch(() => {});
              }}
              unreleased={unreleased}
            />
          </CardContent>
        </Card>
      ) : null}

      {unavailable ? (
        // A message, not a workspace: it keeps a reading measure instead of a
        // card stretched half empty across a wide screen.
        <Card className="max-w-3xl">
          <CardHeader>
            <CardTitle className="flex items-center gap-2">
              <SquareTerminal className="size-4" />
              {t("services.shellUnavailableTitle")}
            </CardTitle>
            <CardDescription>
              {remedy ? t(remedy.reason) : t("services.shellUnavailableBody")}
            </CardDescription>
          </CardHeader>
          <CardContent>
            {remedy?.action ? (
              // The fix for this service is its plan or its suspension, not
              // an SSH key (w4/143).
              <Button asChild variant="outline" size="sm">
                <Link
                  to={
                    remedy.action.path === "plan"
                      ? "/services/$serviceId/compute"
                      : "/services/$serviceId/settings"
                  }
                  params={{ serviceId }}
                  hash={
                    remedy.action.path === "settings" ? "suspend" : undefined
                  }
                >
                  {t(remedy.action.label)}
                </Link>
              </Button>
            ) : (
              <Button asChild variant="outline" size="sm">
                <Link to="/settings" hash="ssh-public-keys">
                  <KeyRound />
                  {t("services.shellManageKeys")}
                </Link>
              </Button>
            )}
          </CardContent>
        </Card>
      ) : null}
    </div>
  );
}

/**
 * The header's one line, as Render's (w1/198): Render's placeholder bar
 * while the shell decision or the caller's SSH keys are unknown; then
 * "SSH command:" and the command, on the instance the picker shows
 * (w1/m691), with its copy button; or "Run commands inside your service
 * without setting up SSH.", followed, for a caller with no key, by
 * Render's link to add one, which comes back here (`returnTo`). A caller
 * the decision refuses reads that sentence alone (w4/726). The command
 * keeps one line at every width, scrolling sideways inside itself on a
 * phone, so the line is as tall as the bar.
 */
function ShellSshLine({
  command,
  refused,
  returnTo,
}: {
  command: string;
  /** The shell decision refuses the caller; null until it answers. */
  refused: boolean | null;
  returnTo: string;
}) {
  const { t } = useTranslations();
  if (refused === null) return <ShellLinePending />;
  if (refused) return <>{t("services.shellHeaderWithoutSsh")}</>;
  return (
    <RequiresSshKey
      surface="service-shell"
      pending={<ShellLinePending />}
      fallback={withNodes(
        {
          link: (
            <AddSshKeyLink
              returnTo={returnTo}
              surface="service-shell"
              className="text-foreground underline underline-offset-2"
            >
              {t("services.shellHeaderAddKeyLink")}
            </AddSshKeyLink>
          ),
        },
        (values) => t("services.shellHeaderNeedsKey", values),
      )}
    >
      <div className="flex h-5 min-w-0 items-center gap-1.5">
        <span className="shrink-0">{t("services.shellHeaderCommand")}</span>
        <code className="text-foreground scrollbar-none min-w-0 overflow-x-auto font-mono text-xs whitespace-nowrap">
          {command}
        </code>
        <CopyButton
          inline
          value={command}
          label={t("common.copyField", { field: t("services.shellCommand") })}
          successText={t("services.sshCopied")}
          errorText={t("services.sshCopyError")}
        />
      </div>
    </RequiresSshKey>
  );
}
