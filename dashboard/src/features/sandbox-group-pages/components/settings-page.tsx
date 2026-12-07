import { useState } from "react";
import { useNavigate } from "@tanstack/react-router";
import { useMutation } from "@apollo/client/react";
import { toast } from "sonner";
import { Button } from "@/common/components/ui/button";
import {
  Card,
  CardContent,
  CardHeader,
  CardTitle,
} from "@/common/components/ui/card";
import { ConfirmDialog } from "@/common/components/confirm-dialog";
import { refusalReason } from "@/common/lib/graphql-error";
import { regionLabel } from "@/common/lib/region-label";
import { useTranslations } from "@/common/hooks/use-translations";
import {
  DeleteSandboxGroupDocument,
  SandboxGroupsDocument,
  SetDefaultSandboxGroupDocument,
} from "@/graphql/definitions";
import { SandboxGroupCredentialsPanel } from "@/features/sandbox-groups/components/sandbox-group-credentials-panel";
import { useSandboxGroupDetail } from "@/features/sandbox-group-pages/lib/group-detail";
import { useCapabilityGate } from "@/features/capabilities/hooks/use-capability-gate";
import { SandboxGroupLimitRow } from "./group-limit-row";
import { SandboxGroupNameRow } from "./group-name-row";
import { DetailRow } from "./parts";

/**
 * A sandbox group's Settings page (w1/m658), as Render's holds the group's
 * settings and its delete: the group's name, edited in place as Render's is
 * (w1/m760), then its concurrency limit, read-only as Render's is (w1/229),
 * its region and default flag, its brokered credentials, and Delete sandbox
 * group with Render's list of what goes with it. A member who cannot change
 * the group sees the name row's reason and the other changes held.
 */
export function SandboxGroupSettingsPage() {
  const { t } = useTranslations();
  const { group, refetch } = useSandboxGroupDetail();
  const navigate = useNavigate();
  const [confirming, setConfirming] = useState(false);
  const { denied } = useCapabilityGate("canCreate");
  // errorPolicy "all": a refusal resolves as { error } for its toast, where
  // the default would reject the call.
  const [makeDefault, defaulting] = useMutation(
    SetDefaultSandboxGroupDocument,
    {
      errorPolicy: "all",
      refetchQueries: [SandboxGroupsDocument],
    },
  );
  const [deleteGroup, deleting] = useMutation(DeleteSandboxGroupDocument, {
    errorPolicy: "all",
    refetchQueries: [SandboxGroupsDocument],
  });

  const onMakeDefault = async () => {
    const { error } = await makeDefault({
      variables: { id: group.id, ownerId: group.ownerId },
    });
    if (error) {
      toast.error(refusalReason(error));
      return;
    }
    toast.success(t("sandboxGroupPages.madeDefault", { name: group.name }));
    refetch();
  };

  const onDelete = async () => {
    const { error } = await deleteGroup({
      variables: { id: group.id, ownerId: group.ownerId },
    });
    setConfirming(false);
    if (error) {
      toast.error(refusalReason(error));
      return;
    }
    toast.success(t("sandboxGroupPages.groupDeleted", { name: group.name }));
    void navigate({ to: "/sandbox-groups" });
  };

  const goes = [
    t("sandboxGroupPages.navSandboxes"),
    t("sandboxGroupPages.navSnapshots"),
    t("sandboxGroupPages.navImages"),
    t("sandboxGroupPages.brokeredCredentials"),
  ];

  return (
    <div className="space-y-6">
      <Card data-skeleton-region="group-general" className="gap-3 py-4">
        <CardHeader className="px-4">
          <CardTitle className="text-base">
            {t("sandboxGroupPages.general")}
          </CardTitle>
        </CardHeader>
        <CardContent className="px-4">
          <div className="border-b pb-3">
            <SandboxGroupNameRow
              id={group.id}
              ownerId={group.ownerId}
              name={group.name}
            />
          </div>
          <div className="border-b py-3">
            <SandboxGroupLimitRow limit={group.concurrencyLimit} />
          </div>
          <dl className="divide-y">
            <DetailRow label={t("sandboxGroups.fieldRegion")}>
              {regionLabel(group.region, t)}
            </DetailRow>
            <DetailRow label={t("sandboxGroups.fieldDefault")}>
              <span className="inline-flex items-center gap-2">
                {group.isDefault
                  ? t("sandboxGroups.defaultYes")
                  : t("sandboxGroups.defaultNo")}
                {!group.isDefault ? (
                  <Button
                    size="sm"
                    variant="outline"
                    disabled={denied || defaulting.loading}
                    onClick={() => void onMakeDefault()}
                  >
                    {t("sandboxGroupPages.makeDefault")}
                  </Button>
                ) : null}
              </span>
            </DetailRow>
          </dl>
        </CardContent>
      </Card>

      <div data-skeleton-region="credentials-panel">
        <SandboxGroupCredentialsPanel
          sandboxGroupId={group.id}
          ownerId={group.ownerId}
          credentialCount={group.credentialCount}
        />
      </div>

      <Card
        data-skeleton-region="danger-zone"
        className="border-destructive/40 gap-3 py-4"
      >
        <CardHeader className="px-4">
          <CardTitle className="text-base">
            {t("sandboxGroupPages.deleteGroup")}
          </CardTitle>
        </CardHeader>
        <CardContent className="space-y-3 px-4">
          <p className="text-muted-foreground text-sm">
            {group.isDefault
              ? t("sandboxGroupPages.deleteGroupDefault")
              : t("sandboxGroupPages.deleteGroupHelp")}
          </p>
          <Button
            variant="destructive"
            size="sm"
            disabled={group.isDefault}
            onClick={() => setConfirming(true)}
          >
            {t("sandboxGroupPages.deleteGroup")}
          </Button>
        </CardContent>
      </Card>

      <ConfirmDialog
        open={confirming}
        onOpenChange={setConfirming}
        title={t("sandboxGroupPages.deleteGroupTitle")}
        description={
          <span className="block space-y-2">
            <span className="block">
              {t("sandboxGroupPages.deleteGroupDescription", {
                name: group.name,
              })}
            </span>
            <span className="block">
              {goes.map((item) => (
                <span key={item} className="block">
                  • {item}
                </span>
              ))}
            </span>
            <span className="block">
              {t("sandboxGroupPages.deleteGroupStops")}
            </span>
          </span>
        }
        confirmLabel={t("sandboxGroupPages.deleteGroup")}
        destructive
        phrase={`sudo delete sandbox group ${group.name}`}
        pending={deleting.loading}
        closeOnConfirm={false}
        onConfirm={() => void onDelete()}
      />
    </div>
  );
}
