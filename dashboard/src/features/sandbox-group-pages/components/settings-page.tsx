import { useState } from "react";
import { useNavigate } from "@tanstack/react-router";
import { useMutation, useQuery } from "@apollo/client/react";
import { toast } from "sonner";
import { Button } from "@/common/components/ui/button";
import {
  Card,
  CardContent,
  CardHeader,
  CardTitle,
} from "@/common/components/ui/card";
import { ConfirmDialog } from "@/common/components/confirm-dialog";
import { mutationErrorMessage } from "@/common/lib/graphql-error";
import { dataCenterLabel } from "@/common/lib/data-center";
import { useTranslations } from "@/common/hooks/use-translations";
import {
  DeleteSandboxGroupDocument,
  SandboxGroupDeletionSummaryDocument,
  SandboxGroupsDocument,
  SetDefaultSandboxGroupDocument,
} from "@/graphql/definitions";
import { useSandboxGroupDetail } from "@/features/sandbox-group-pages/lib/group-detail";
import { useCapabilityGate } from "@/features/capabilities/hooks/use-capability-gate";
import { SandboxGroupLimitRow } from "./group-limit-row";
import { SandboxGroupNameRow } from "./group-name-row";
import { DetailRow } from "./parts";

/**
 * A sandbox group's Settings page (w1/m658), as Render's holds the group's
 * settings and its delete: the group's name, edited in place as Render's is
 * (w1/m760), then its concurrency limit, read-only as Render's is (w1/229),
 * its data center and default flag, and Delete sandbox group with Render's list of
 * what goes with it. Its brokered credentials have their own page since
 * w6/m865, as Render's do. A member who cannot change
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
      toast.error(
        mutationErrorMessage(
          error,
          t("sandboxGroupPages.makeDefaultError", { name: group.name }),
        ),
      );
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
      toast.error(
        mutationErrorMessage(error, t("sandboxGroupPages.deleteGroupError")),
      );
      return;
    }
    toast.success(t("sandboxGroupPages.groupDeleted", { name: group.name }));
    void navigate({ to: "/sandbox-groups" });
  };

  // Render's confirmation reads the counts as it opens (w6/281); until they
  // land, or when the read is refused, each row is its name alone.
  const { data: summaryData } = useQuery(SandboxGroupDeletionSummaryDocument, {
    variables: { id: group.id, ownerId: group.ownerId },
    skip: !confirming,
    fetchPolicy: "network-only",
  });
  const counts = summaryData?.sandboxGroup?.deletionSummary;
  const row = (label: string, count: string | null | undefined) =>
    count == null
      ? label
      : t("sandboxGroupPages.deleteRow", { label, n: count });
  const goes = [
    row(
      t("sandboxGroupPages.navSandboxes"),
      counts &&
        (counts.suspendedSandboxCount > 0
          ? t("sandboxGroupPages.deleteCountActiveSuspended", {
              active: counts.activeSandboxCount,
              suspended: counts.suspendedSandboxCount,
            })
          : t("sandboxGroupPages.deleteCountActive", {
              active: counts.activeSandboxCount,
            })),
    ),
    row(
      t("sandboxGroupPages.navSnapshots"),
      counts &&
        t("sandboxGroupPages.deleteCountAvailable", {
          n: counts.snapshotCount,
        }),
    ),
    row(
      t("sandboxGroupPages.customImages"),
      counts &&
        t("sandboxGroupPages.deleteCountImages", { n: counts.imageCount }),
    ),
    row(
      t("sandboxGroupPages.brokeredCredentials"),
      counts &&
        t("sandboxGroupPages.deleteCountCredentials", {
          n: counts.credentialCount,
        }),
    ),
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
            {/* Where its sandboxes run, in place of Render's Region (ADR128,
            w10/m1021). */}
            <DetailRow label={t("common.dataCenterLabel")}>
              {dataCenterLabel(group.dataCenter, t)}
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
            disabled={denied || group.isDefault}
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
