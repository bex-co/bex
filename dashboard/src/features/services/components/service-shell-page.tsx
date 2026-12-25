import { useState } from "react";
import { ServiceTabDescription } from "@/features/services/components/service-tab-description";
import { Link } from "@tanstack/react-router";
import { KeyRound, SquareTerminal } from "lucide-react";
import { CopyTooltipButton } from "@/common/components/copy-tooltip-button";
import { Button } from "@/common/components/ui/button";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/common/components/ui/card";
import { PageSections } from "@/common/components/page-sections";
import { EmailText } from "@/common/components/email-address";
import { useTranslations } from "@/common/hooks/use-translations";
import { SshHelpMessage } from "@/features/services/components/ssh-help-message";
import { RequiresSshKey } from "@/features/ssh-keys/components/requires-ssh-key";
import { useServer } from "@/features/services/hooks/use-server";
import {
  awaitsFirstRelease,
  isCronShellEligible,
  isReleasedServiceOffline,
  sshRemedy,
  type SshRemedy,
} from "@/features/services/lib/ssh-remedy";
import { WebShellPanel } from "@/features/services/components/web-shell-panel";
import { WebShellSkeleton } from "@/features/services/components/service-shell-skeleton";
import { ShellRefusal } from "@/features/services/components/shell-refusal";
import {
  ShellHeader,
  ShellLinePending,
  ShellReasonLine,
  type ShellHeaderReason,
  type SshHeaderReason,
} from "@/features/services/components/shell-header";
import { ShellSampleTerminal } from "@/features/services/components/shell-sample-terminal";
import { ServiceUpgradeDialog } from "@/features/services/components/service-upgrade-dialog";
import { opensShellUpgradeDialog } from "@/features/services/lib/free-upgrade";
import { useShellGate } from "@/features/services/hooks/use-shell-gate";
import {
  useShellInstance,
  type ShellInstance,
} from "@/features/services/hooks/use-shell-instance";
import { shellPath, sshCommand } from "@/features/services/lib/shell-instance";
import { shellSections } from "@/features/services/lib/shell-sections";
import type { ActionGate } from "@/features/capabilities/lib/resource-actions";

// A cron job's Shell has no instances to pick from: each terminal opens its own
// temporary one (w6/m1001), so the picker has nothing to show.
const CRON_SHELL_INSTANCE: ShellInstance = {
  instances: [],
  selected: null,
  named: null,
  select: () => {},
  drop: () => {},
  refresh: () => {},
};

/** What the shell decision lets the header's line say. */
type SshLineAnswer =
  /** The `ssh` command, or the add-key line. */
  | "command"
  /** The sentence alone: the verb would refuse the caller. */
  | "refused"
  /** No instance runs yet: Render's reason follows the sentence. */
  | "undeployed";

// Native SSH is refused by the same rule as the Web Shell, so the line names
// no command when the decision refuses: denied or blocked (a state the verb
// would refuse). Unavailable keeps it, as it is only text.
function sshLineAnswer(gate: ActionGate): SshLineAnswer {
  if (gate.kind === "blocked" && gate.precondition === "no_running_instance") {
    return "undeployed";
  }
  return gate.kind === "denied" || gate.kind === "blocked"
    ? "refused"
    : "command";
}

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
  const cron = service?.type === "cron_job";
  const eligible = cron
    ? isCronShellEligible(service)
    : Boolean(service?.sshAddress);
  // A Free service opens Render's upgrade dialog over a sample terminal
  // (w1/m693), suspended or not: one whose instances run Free, whatever plan
  // waits for its next deploy (w5/m928).
  const upgrade = opensShellUpgradeDialog(service);
  // No release has gone live, so the shell decision will refuse (w1/201).
  const unreleased = eligible && awaitsFirstRelease(service);
  const sshServiceReason: SshHeaderReason | null = cron
    ? null
    : unreleased
      ? "services.shellHeaderRedeploy"
      : eligible && isReleasedServiceOffline(service)
        ? "services.shellHeaderOffline"
        : null;
  const serviceReason: ShellHeaderReason | null =
    cron && unreleased ? "services.shellHeaderCronRedeploy" : sshServiceReason;
  // A suspended service says exactly why, and links to that remedy.
  const remedyFor = service && !eligible ? sshRemedy(service) : null;
  const remedy = remedyFor?.action ? remedyFor : null;
  // Render names the permission before the plan, so a Free service asks for
  // the decision too.
  const shell = useShellGate(eligible || upgrade ? serviceId : null);
  // Null until the decision's first answer, while the line waits; a routine
  // re-check keeps the last.
  const [sshAnswer, setSshAnswer] = useState<SshLineAnswer | null>(null);
  if (shell.gate.kind !== "checking") {
    const answer = sshLineAnswer(shell.gate);
    if (answer !== sshAnswer) setSshAnswer(answer);
  }
  const serviceInstance = useShellInstance({
    serviceId,
    param,
    skip: !eligible || cron,
    announce: shell.gate.kind === "ready",
    onParamChange: onInstanceChange,
  });
  const instance = cron ? CRON_SHELL_INSTANCE : serviceInstance;
  // The command names the instance on screen, so it waits for the list that
  // says which, as the terminal does, and is drawn once (w1/250).
  const command =
    service?.sshAddress && instance.instances
      ? sshCommand(service.sshAddress, instance.named)
      : null;

  // The status messages share an introduction while access and keys load.
  // A cron job has no SSH: its header line is Render's sentence alone once
  // released, or the cron-shell redeploy guidance before its first release
  // (never promising SSH access, w38/m1053).
  const cronRedeploy =
    cron &&
    (sshAnswer === "undeployed" ||
      (unreleased && sshAnswer !== null && sshAnswer !== "refused"));
  const sshLine = cron ? (
    cronRedeploy ? (
      t("services.shellHeaderCronRedeploy", {
        intro: t("services.shellHeaderWithoutSsh"),
      })
    ) : (
      t("services.shellHeaderWithoutSsh")
    )
  ) : (
    <ShellSshLine
      command={command}
      answer={sshAnswer ?? (sshServiceReason ? "refused" : null)}
      serviceReason={sshServiceReason}
      returnTo={shellPath(serviceId, instance.named)}
    />
  );

  const denied = shell.gate.kind === "denied";
  return (
    <div className="space-y-6">
      <PageSections
        sections={shellSections(
          service || !loading ? { eligible, upgrade } : null,
        )}
        draw={{
          description: (
            <ServiceTabDescription>
              {t("services.shellDescription")}
            </ServiceTabDescription>
          ),
          "sample-terminal": denied ? (
            // Render draws its header over the refusal, with no command.
            <>
              <ShellHeader>{t("services.shellHeaderWithoutSsh")}</ShellHeader>
              <ShellRefusal refusal={shell} sample />
            </>
          ) : (
            <ShellSampleTerminal serviceId={serviceId} />
          ),
          "ssh-connection": (
            <ShellUnavailableCard serviceId={serviceId} remedy={remedy} />
          ),
          "web-terminal": eligible ? (
            <>
              <ShellHeader>
                {serviceReason ? (
                  <ShellReasonLine reason={serviceReason}>
                    {sshLine}
                  </ShellReasonLine>
                ) : (
                  sshLine
                )}
              </ShellHeader>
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
                ephemeral={cron}
              />
            </>
          ) : (
            <WebShellSkeleton maximized={maximized} />
          ),
        }}
      />
      {/* Opens once the decision allows the caller, so a refused one never
          sees it come and go. */}
      {!upgrade || denied || shell.gate.kind === "checking" ? null : (
        <ServiceUpgradeDialog serviceId={serviceId} feature="shell" />
      )}
    </div>
  );
}

/** Why the service has no shell. A message, not a workspace: it keeps a
 *  reading measure instead of a card stretched half empty across a wide
 *  screen. */
function ShellUnavailableCard({
  serviceId,
  remedy,
}: {
  serviceId: string;
  /** What gives the service a shell: its plan or its suspension, not an SSH
   *  key (w4/143). Null when nothing the caller can do would. */
  remedy: SshRemedy | null;
}) {
  const { t } = useTranslations();
  return (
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
          <Button asChild variant="outline" size="sm">
            <Link
              to={
                remedy.action.path === "plan"
                  ? "/services/$serviceId/compute"
                  : "/services/$serviceId/settings"
              }
              params={{ serviceId }}
              hash={remedy.action.path === "settings" ? "suspend" : undefined}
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
  );
}

/**
 * The header's one line, as Render's (w1/198): Render's placeholder bar
 * while the shell decision, the caller's SSH keys or the instance list are
 * unknown; then "SSH command:" and the command, on the instance the picker shows
 * (w1/m691), with its copy button; or "Run commands inside your service
 * without setting up SSH.", followed, for a caller with no key, by
 * Render's link to add one, which comes back here (`returnTo`). A caller
 * the decision refuses reads that sentence alone (w4/726), except one who may
 * use the shell but has no running instance yet: Render's reason follows, the
 * missing key first, else to redeploy (w1/251). The command is Render's
 * `CopyableText` (w1/250): the text and its copy button in one box, which
 * moves under the label where the two don't fit on a line, and wraps inside
 * itself where it alone doesn't.
 */
function ShellSshLine({
  command,
  answer,
  serviceReason,
  returnTo,
}: {
  /** Null until the instance list says which instance it names. */
  command: string | null;
  /** Null until the shell decision first answers. */
  answer: SshLineAnswer | null;
  serviceReason: SshHeaderReason | null;
  returnTo: string;
}) {
  const { t } = useTranslations();
  if (answer === null) return <ShellLinePending />;
  const sentence = <>{t("services.shellHeaderWithoutSsh")}</>;
  if (answer === "refused") return sentence;
  const reason =
    answer === "undeployed" ? "services.shellHeaderRedeploy" : serviceReason;
  return (
    <RequiresSshKey
      surface="service-shell"
      // With no running instance the sentence is already on screen (w1/201),
      // so it stays while the keys load.
      pending={reason ? sentence : <ShellLinePending />}
      fallback={
        <SshHelpMessage
          reason="services.shellHeaderNeedsKey"
          returnTo={returnTo}
          surface="service-shell"
          includeIntro
        />
      }
    >
      {reason ? (
        <SshHelpMessage reason={reason} includeIntro />
      ) : command === null ? (
        <ShellLinePending />
      ) : (
        <>
          {t("services.shellHeaderCommand")}{" "}
          <span className="inline-flex max-w-full items-center gap-0.5 align-top">
            {/* A step smaller on a phone under 384 px, so a command naming
                an instance still fits one line under the label. */}
            <code className="text-foreground min-w-0 font-mono text-xs leading-5 wrap-anywhere @max-[22rem]:text-[11px]">
              {/* `ssh srv-…@ssh.<region>.bex.co` reads as an address. */}
              <EmailText>{command}</EmailText>
            </code>
            <CopyTooltipButton
              value={command}
              errorText={t("services.sshCopyError")}
            />
          </span>
        </>
      )}
    </RequiresSshKey>
  );
}
