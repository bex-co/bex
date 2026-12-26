import { useState } from "react";
import { toast } from "sonner";
import { Switch } from "@/common/components/ui/switch";
import { Label } from "@/common/components/ui/label";
import { ConfirmDialog } from "@/common/components/confirm-dialog";
import { useTranslations } from "@/common/hooks/use-translations";
import type { AgentEnvironmentInput } from "@/graphql/definitions";
import {
  AGENT_OPTIONS,
  type AgentOption,
} from "@/features/agent-sessions/lib/composer";
import type { AgentEnvironmentView } from "@/features/agent-environment/lib/environment";
import {
  AgentSectionHeading,
  SwitchList,
  SwitchListRow,
} from "@/features/agent-environment/components/agent-environment-card-skeleton";
import { ToggleSaveAlert } from "@/features/agent-environment/components/toggle-save-alert";
import { PricingWithTerms } from "@/features/legal/components/agent-model-terms-link";
import { failedWriteKey } from "@/common/lib/graphql-error";

interface AvailableAgentsSectionProps {
  saved: AgentEnvironmentView;
  update: (input: AgentEnvironmentInput) => Promise<AgentEnvironmentView>;
  canManage: boolean;
}

/**
 * Settings → Agents' availability (w7/m392, Devin: "admins control which
 * agents are available"): one switch per agent profile. A profile whose model
 * provider may train on what its sessions send (agentDataUse) turns on only
 * through a confirm that records the admin's acknowledgement. Members see the
 * switches disabled.
 */
export function AvailableAgentsSection({
  saved,
  update,
  canManage,
}: AvailableAgentsSectionProps) {
  const { t } = useTranslations();
  const [busy, setBusy] = useState(false);
  const [confirm, setConfirm] = useState<AgentOption | null>(null);
  const [errorKey, setErrorKey] = useState<string | null>(null);
  const dataUse = new Map(saved.agentDataUse.map((use) => [use.agent, use]));
  const withAgent = (agent: AgentOption) => [...saved.enabledAgents, agent];

  async function write(input: AgentEnvironmentInput) {
    setBusy(true);
    setErrorKey(null);
    try {
      await update(input);
      toast.success(t("agentEnvironment.agentsSaved"));
    } catch (err) {
      setErrorKey(failedWriteKey(err, "agentEnvironment.agentsSaveFailed"));
    } finally {
      setBusy(false);
      setConfirm(null);
    }
  }

  function toggle(agent: AgentOption, on: boolean) {
    const use = dataUse.get(agent);
    if (on && use && !use.acknowledgedAt) {
      setConfirm(agent);
      return;
    }
    void write({
      enabledAgents: on
        ? withAgent(agent)
        : saved.enabledAgents.filter((id) => id !== agent),
    });
  }

  return (
    <div
      className="space-y-3 border-t pt-6"
      data-testid="available-agents-section"
    >
      <AgentSectionHeading
        title={t("agentEnvironment.agentsTitle")}
        description={t("agentEnvironment.agentsDescription")}
      />
      <SwitchList>
        {AGENT_OPTIONS.map((agent) => {
          const id = `available-agent-${agent}`;
          return (
            <SwitchListRow
              key={agent}
              label={
                <Label htmlFor={id}>{t(`agentSessions.agent.${agent}`)}</Label>
              }
              note={
                dataUse.has(agent)
                  ? t("agentEnvironment.agentsDataUseNote")
                  : null
              }
              control={
                <Switch
                  id={id}
                  checked={saved.enabledAgents.includes(agent)}
                  disabled={!canManage || busy}
                  onCheckedChange={(on) => toggle(agent, on)}
                />
              }
            />
          );
        })}
      </SwitchList>
      <ToggleSaveAlert errorKey={errorKey} />
      <ConfirmDialog
        open={confirm != null}
        onOpenChange={(open) => {
          if (!open) setConfirm(null);
        }}
        title={t("agentEnvironment.agentsDataUseTitle", {
          agent: confirm ? t(`agentSessions.agent.${confirm}`) : "",
        })}
        description={
          <PricingWithTerms
            pricing={confirm ? t("agentEnvironment.agentsDataUseBody") : ""}
          />
        }
        confirmLabel={t("agentEnvironment.agentsDataUseConfirm")}
        destructive={false}
        closeOnConfirm={false}
        pending={busy}
        onConfirm={() =>
          confirm &&
          void write({
            enabledAgents: withAgent(confirm),
            acknowledgeAgentDataUse: [confirm],
          })
        }
      />
    </div>
  );
}
