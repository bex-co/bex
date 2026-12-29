import { useState } from "react";
import {
  Card,
  CardContent,
  CardHeader,
  CardTitle,
} from "@/common/components/ui/card";
import { IPAllowListEditor } from "@/common/components/ip-allow-list-editor";
import { ResourceLoadError } from "@/common/components/resource-load-error";
import { InboundIPLevels } from "@/common/components/inbound-ip-levels";
import { InboundIPLevelsSkeleton } from "@/common/components/inbound-ip-levels-skeleton";
import {
  ipAllowListEntryKey,
  type IPAllowListEntryDraft,
} from "@/common/lib/ip-allow-list";
import { useTranslations } from "@/common/hooks/use-translations";
import { useDatabaseAllowList } from "@/features/databases/hooks/use-access-control";
import type { AdminOnlyGate } from "@/features/capabilities/hooks/use-admin-only-actions";
import { useDatabaseCardGate } from "@/features/databases/hooks/use-database-card-gate";
import { NoPermissionCard } from "@/features/capabilities/components/no-permission-card";

/**
 * Render's Networking card on a Postgres's Info page (w6/m1096,
 * docs/render-artifacts/postgres-dashboard.md § Info cards): titled
 * Networking with no description, the inbound IP rules of the workspace, the
 * environment and the database itself (w4/m710), and the editable allow list
 * of the external endpoint. The list is the database's effective access, so a
 * public database with no saved rules lists 0.0.0.0/0 and ::/0 (w4/m315).
 * Render's Connect note and Connections card link here as `#networking`. A
 * member who may not change the rules gets Render's no-permission card in its
 * place, which reads no list (w6/448).
 */
export function DatabaseNetworkingCard({ databaseId }: { databaseId: string }) {
  const { t } = useTranslations();
  const gate = useDatabaseCardGate(databaseId, "update_ip_allow_list");
  return gate.refused ? (
    <NoPermissionCard
      title={t("databases.networkingTitle")}
      reason={gate.reason}
    />
  ) : (
    <InboundIPCard databaseId={databaseId} gate={gate} />
  );
}

function InboundIPCard({
  databaseId,
  gate,
}: {
  databaseId: string;
  gate: AdminOnlyGate;
}) {
  const { t } = useTranslations();
  const access = useDatabaseAllowList(databaseId);
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t("databases.networkingTitle")}</CardTitle>
      </CardHeader>
      {/* A save replaces the whole list, so an unread one offers no edit
          (w35/m1144). */}
      {access.allowList === null && !access.allowListPending ? (
        <CardContent>
          <ResourceLoadError onRetry={access.retryAllowList} />
        </CardContent>
      ) : (
        // key remounts the editable draft from the server list whenever it
        // changes (e.g. after a save), avoiding an effect-based state sync.
        <AllowListContent
          key={ipAllowListEntryKey(access.allowList)}
          access={access}
          gate={gate}
        />
      )}
    </Card>
  );
}

function AllowListContent({
  access,
  gate,
}: {
  access: ReturnType<typeof useDatabaseAllowList>;
  gate: AdminOnlyGate;
}) {
  const { t } = useTranslations();
  const [draft, setDraft] = useState<IPAllowListEntryDraft[] | null>(null);
  const allowList = access.allowList ?? [];
  const ownType = t("common.inboundIpTypePostgres");
  return (
    <CardContent className="space-y-2">
      {access.isPublic === false ? (
        <p className="text-xs text-muted-foreground">
          {t("databases.accessAllowListInternalOnly")}
        </p>
      ) : null}
      {/* Render's Networking view: the workspace's and the environment's
          rules also apply, a primary's only (w4/m710). */}
      {access.allowListPending ? (
        <InboundIPLevelsSkeleton environment={false} ownType={ownType} />
      ) : (
        <InboundIPLevels
          environmentId={access.environmentId}
          saved={allowList}
          draft={draft ?? allowList}
          ownType={ownType}
        />
      )}
      <IPAllowListEditor
        entries={allowList}
        ownType={ownType}
        phraseType="PostgreSQL"
        onDraftChange={setDraft}
        // A dashboard-created database is public by default, so its unknown
        // list previews the effective allow-all pair (0.0.0.0/0, ::/0).
        pendingRows={access.allowListPending ? 2 : undefined}
        saving={access.savingAllowList}
        onSave={access.saveAllowList}
        gate={gate}
        labels={{
          hint: t("databases.accessAllowListHint"),
          empty: t("databases.accessAllowListEmpty"),
          descriptionPlaceholder: t("databases.accessAllowListDescription"),
          cidr: t("databases.accessAllowListCIDR"),
          cidrRule: (number) =>
            t("databases.accessAllowListCIDRRule", { number }),
          description: t("databases.accessAllowListDescriptionLabel"),
          descriptionRule: (number) =>
            t("databases.accessAllowListDescriptionRule", { number }),
          add: t("databases.accessAllowListAdd"),
          save: t("databases.accessAllowListSave"),
          invalid: t("databases.accessAllowListInvalid"),
          remove: (cidr) => t("databases.accessAllowListRemove", { cidr }),
          moveUp: (cidr) => t("databases.accessAllowListMoveUp", { cidr }),
          moveDown: (cidr) => t("databases.accessAllowListMoveDown", { cidr }),
        }}
      />
    </CardContent>
  );
}
