import { useState } from "react";
import { useNavigate } from "@tanstack/react-router";
import { isPaymentOnboardingCancelled } from "@/features/usage/context/payment-required-error";
import { AlertCircle, ArrowUpCircle, RotateCcw, Wrench } from "lucide-react";
import { toast } from "sonner";
import {
  Alert,
  AlertDescription,
  AlertTitle,
} from "@/common/components/ui/alert";
import { Button } from "@/common/components/ui/button";
import { useTranslations } from "@/common/hooks/use-translations";
import { useAgentSessionMutations } from "@/features/agent-sessions/hooks/use-agent-session-mutations";
import { agentSessionErrorMessage } from "@/features/agent-sessions/lib/errors";
import {
  stoppedAtSessionSpendLimit,
  formatPreciseUsd,
} from "@/features/agent-sessions/lib/spend-limit";
import {
  AGENT_SESSION_REPO_NOT_CONNECTED,
  agentSessionFailureReason,
  isSandboxCapacityFailure,
  isModelProviderFailure,
  isRepoSetupFailure,
  isTurnLimitFailure,
  sandboxStartFailureCause,
  turnLimitCause,
} from "@/features/agent-sessions/lib/mapper";
import type { AgentSessionView } from "@/features/agent-sessions/types";
import { REPO_ENVIRONMENTS_ANCHOR } from "@/features/agent-environment/lib/repo-environments";
import { upgradePlanTarget } from "@/features/workspaces/lib/update-plan";

/**
 * The codes whose cause the callout words itself, in the user's language: the
 * model mint's typed refusals (ADR091 D5, D10.3), a repository the workspace no
 * longer reaches (w9-routine/175) and a turn stopped because the member who
 * started it may start none any more (ADR047 D12).
 */
const FAILURE_COPY_KEYS: Record<string, string> = {
  AGENT_MODEL_SPEND_CAP_REACHED: "agentSessions.failureSpendCapReached",
  BILLING_BALANCE_DUE: "agentSessions.failureBalanceDue",
  [AGENT_SESSION_REPO_NOT_CONNECTED]: "agentSessions.failureRepoNotConnected",
  AGENT_SESSION_STARTER_LOST_ACCESS: "agentSessions.failureStarterLostAccess",
};

export interface FailureCalloutProps {
  session: AgentSessionView;
  /** Re-read the session once a retry redispatch converges (phase/turns change). */
  onRetried?: () => void;
}

/**
 * The inline failure callout for a `failed` session (w2/m64). It surfaces the
 * recorded reason — `failureReason`, else the lifecycle `status` where a
 * provisioning failure was stamped before w5/m80, else a generic fallback so the
 * callout is never empty or filled with noise (see `agentSessionFailureReason`)
 * — and offers a one-click **Retry** that re-runs the session's original task
 * through the steer (redispatch) mutation. A sandbox-capacity failure
 * (`isSandboxCapacityFailure`) leads with an **Upgrade plan** action instead,
 * and a failed repository setup step (ADR109 D5) keeps its recorded reason —
 * which names the step and its exit code — and leads to the repository's
 * environment in settings, where the step is fixed. A sandbox that did not
 * start (`SANDBOX_START_FAILED`, w10/m497) names its cause in a line above the
 * reason: the pool, the image, the runtime, the quota or the platform. It is
 * never a plan limit, so it offers no upgrade. A model provider's failure
 * (w9/m1195) shows the recorded sentence and, on an automation's session, says
 * that the schedule goes on. A turn that ended on a limit (w36/040) says so in
 * its heading and names the limit above the recorded sentence. A repository
 * the workspace no longer reaches (w9-routine/175) leads to its GitHub
 * settings.
 * Retry rides the same fast, accept-then-provision path, so the button releases
 * as soon as the new turn is accepted; the header refetch then surfaces the
 * redispatching phase. A review of a fork's pull request takes no second turn,
 * so it offers none; the note under the transcript says how to start another.
 */
export function FailureCallout({ session, onRetried }: FailureCalloutProps) {
  const { t, i18n } = useTranslations();
  const navigate = useNavigate();
  const { steer } = useAgentSessionMutations();
  const [retrying, setRetrying] = useState(false);

  if (session.phase !== "failed") return null;

  // A plan-limit refusal is fixed by upgrading, not by retrying into the same
  // wall — so lead with an Upgrade CTA (Retry stays for the "freed a sandbox"
  // case). Any other failure keeps the recorded reason + Retry.
  const capacity = isSandboxCapacityFailure(session);
  const setupFailed = isRepoSetupFailure(session);
  const atLimit = isTurnLimitFailure(session);
  const cause = sandboxStartFailureCause(session) ?? turnLimitCause(session);
  const repoLost =
    session.failureReasonCode === AGENT_SESSION_REPO_NOT_CONNECTED;
  const copyKey = FAILURE_COPY_KEYS[session.failureReasonCode ?? ""];
  // A session that hit its own maxSpendUSD ceiling names it, not the monthly cap.
  const reason = capacity
    ? t("agentSessions.capacityFailureBody")
    : stoppedAtSessionSpendLimit(session)
      ? t("agentSessions.failureSessionSpendLimitReached", {
          limit: formatPreciseUsd(session.maxSpendUSD ?? "", i18n.language),
        })
      : copyKey
        ? t(copyKey)
        : (agentSessionFailureReason(session) ??
          t("agentSessions.failureReasonFallback"));

  async function handleRetry() {
    setRetrying(true);
    try {
      const sent = await steer(session.id, session.agentConfig.task);
      // Messages already waiting run first: the retry then joins them (D12).
      toast.success(
        t(
          sent.queuedMessage
            ? "agentSessions.steerQueued"
            : "agentSessions.steerSuccess",
        ),
      );
      onRetried?.();
    } catch (err) {
      // Closing the ADR075 D7 payment dialog is a user choice, not a failure.
      if (!isPaymentOnboardingCancelled(err)) {
        toast.error(agentSessionErrorMessage(err, t));
      }
    } finally {
      setRetrying(false);
    }
  }

  return (
    <Alert variant="destructive">
      <AlertCircle />
      <AlertTitle>
        {capacity
          ? t("agentSessions.capacityFailureTitle")
          : setupFailed
            ? t("agentSessions.failureSetupTitle")
            : atLimit
              ? t("agentSessions.failureLimitTitle")
              : t("agentSessions.failureTitle")}
      </AlertTitle>
      <AlertDescription className="flex flex-col items-start gap-2">
        {cause ? (
          <span
            className="font-medium"
            data-testid="failure-cause"
            data-cause={cause}
          >
            {t(`agentSessions.failureCause.${cause}`)}
          </span>
        ) : null}
        <span>{reason}</span>
        {setupFailed ? (
          <span>{t("agentSessions.failureSetupHint")}</span>
        ) : null}
        {session.automationId && isModelProviderFailure(session) ? (
          <span>{t("agentSessions.failureProviderScheduleHint")}</span>
        ) : null}
        <div className="flex flex-wrap gap-2">
          {setupFailed ? (
            <Button
              type="button"
              size="sm"
              onClick={() =>
                void navigate({
                  to: "/workspace/settings",
                  hash: REPO_ENVIRONMENTS_ANCHOR,
                })
              }
            >
              <Wrench className="size-4" />
              {t("agentSessions.failureSetupAction")}
            </Button>
          ) : null}
          {repoLost ? (
            <Button
              type="button"
              size="sm"
              onClick={() =>
                void navigate({ to: "/settings", hash: "integrations" })
              }
            >
              <Wrench className="size-4" />
              {t("agentSessions.connectGitHubSettings")}
            </Button>
          ) : null}
          {capacity ? (
            <Button
              type="button"
              size="sm"
              onClick={() =>
                // Pro raises the concurrent sandboxes (ADR030).
                void navigate(upgradePlanTarget("pro"))
              }
            >
              <ArrowUpCircle className="size-4" />
              {t("agentSessions.upgradePlan")}
            </Button>
          ) : null}
          {session.isForkReview ? null : (
            <Button
              type="button"
              size="sm"
              variant="outline"
              disabled={retrying}
              onClick={() => void handleRetry()}
            >
              <RotateCcw className="size-4" />
              {retrying
                ? t("agentSessions.failureRetrying")
                : t("agentSessions.failureRetry")}
            </Button>
          )}
        </div>
      </AlertDescription>
    </Alert>
  );
}
