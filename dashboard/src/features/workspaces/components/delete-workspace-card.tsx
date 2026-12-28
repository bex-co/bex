import { useState } from "react";
import { useNavigate } from "@tanstack/react-router";
import { Loader2 } from "lucide-react";
import {
  Card,
  CardHeader,
  CardTitle,
  CardDescription,
  CardContent,
} from "@/common/components/ui/card";
import { Button } from "@/common/components/ui/button";
import { SudoCommandField } from "@/common/components/sudo-command-field";
import {
  Alert,
  AlertTitle,
  AlertDescription,
} from "@/common/components/ui/alert";
import { BalanceDueAlert } from "@/common/components/balance-due-alert";
import { BillingSettlingAlert } from "@/common/components/billing-settling-alert";
import { useTranslations } from "@/common/hooks/use-translations";
import { sudoCommandMatches } from "@/common/lib/sudo-command";
import { PermissionTooltip } from "@/features/capabilities/components/permission-tooltip";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { useDeleteWorkspace } from "@/features/workspaces/hooks/use-delete-workspace";
import { useWorkspace } from "@/features/workspaces/context/hooks";
import {
  workspaceDeleteConfirmation,
  type WorkspaceView,
} from "@/features/workspaces/types";
import { failureTitle } from "@/common/lib/graphql-error";

export interface DeleteWorkspaceCardProps {
  workspace: WorkspaceView;
}

/**
 * The danger zone (w6/m3/t004, phrase-aligned in w6/m5/t002): typing Render's
 * "sudo delete workspace <name>" phrase arms the delete button — a typo is a
 * no-op, not a destroyed workspace (mirrors the backend's own confirmation
 * check, backend/internal/workspaces/service.go Delete). On success, lands the
 * caller in a remaining workspace (chosen from the pre-delete list — the deleted
 * one is already gone from any list a refetch would return) or `/new/workspace`
 * if none is left.
 *
 * Every caller sees it, as on Render (w10/074): where Render's Delete
 * Workspace is disabled, so are the field and the button, and the button's
 * tooltip gives Render's reason.
 */
export function DeleteWorkspaceCard({ workspace }: DeleteWorkspaceCardProps) {
  const { t } = useTranslations();
  const navigate = useNavigate();
  const { remove, busy, error, balanceDue, settling } = useDeleteWorkspace();
  const { workspaces, setCurrentWorkspaceId, refetch } = useWorkspace();
  const { canManage } = useCapabilities();

  // Render's WorkspaceSettings chunk (read 2026-12-14): the permission first,
  // then an organization's primary workspace, then the caller's only
  // workspace on Hobby. An only workspace on a paid plan can be deleted.
  const blockedReason = !canManage
    ? t("workspaces.deleteNoPermission")
    : workspace.primary
      ? t("workspaces.deletePrimaryWorkspace")
      : workspaces.length < 2 && workspace.plan === "hobby"
        ? t("workspaces.deleteOnlyWorkspace")
        : undefined;

  const confirmPhrase = workspaceDeleteConfirmation(workspace.name);
  const [confirmation, setConfirmation] = useState("");
  const matches = sudoCommandMatches(confirmation, confirmPhrase);

  async function handleDelete() {
    if (blockedReason || !matches || busy) return;
    const ok = await remove(workspace.id, workspace.name, confirmPhrase);
    if (!ok) return;
    const fallback = workspaces.find((w) => w.id !== workspace.id);
    void refetch();
    // An edit to a workspace that is gone has nothing left to keep.
    if (fallback) {
      setCurrentWorkspaceId(fallback.id);
      void navigate({ to: "/", replace: true, ignoreBlocker: true });
    } else {
      void navigate({
        to: "/new/workspace",
        search: { attempt: undefined },
        replace: true,
        ignoreBlocker: true,
      });
    }
  }

  return (
    <Card className="border-destructive/50">
      <CardHeader>
        <CardTitle className="text-destructive">
          {t("workspaces.dangerZoneTitle")}
        </CardTitle>
        <CardDescription>
          {t("workspaces.dangerZoneDescription")}
        </CardDescription>
      </CardHeader>
      <CardContent className="space-y-4">
        <SudoCommandField
          id="delete-workspace-confirm"
          promptKey="workspaces.deleteConfirmLabel"
          phrase={confirmPhrase}
          value={confirmation}
          onValueChange={setConfirmation}
          inputClassName="max-w-sm"
          disabled={Boolean(blockedReason)}
          onEnter={() => void handleDelete()}
        />

        {settling ? <BillingSettlingAlert /> : null}

        {balanceDue ? <BalanceDueAlert due={balanceDue} /> : null}

        {error ? (
          <Alert variant="destructive">
            <AlertTitle>
              {failureTitle(t("workspaces.deleteErrorTitle"), error)}
            </AlertTitle>
            <AlertDescription>{error}</AlertDescription>
          </Alert>
        ) : null}

        <PermissionTooltip reason={blockedReason}>
          <Button
            variant="destructive"
            onClick={() => void handleDelete()}
            disabled={Boolean(blockedReason) || !matches || busy}
          >
            {busy ? <Loader2 className="animate-spin" /> : null}
            {t("workspaces.deleteSubmit")}
          </Button>
        </PermissionTooltip>
      </CardContent>
    </Card>
  );
}
