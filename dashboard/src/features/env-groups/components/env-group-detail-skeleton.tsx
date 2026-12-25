import { ChevronDown, Copy, Trash2 } from "lucide-react";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/common/components/ui/card";
import { PageSectionsSkeleton } from "@/common/components/page-sections";
import {
  ReservedButton,
  ReservedText,
} from "@/common/components/reserved-skeleton";
import { PendingFrame } from "@/common/components/skeleton-frame";
import { Skeleton } from "@/common/components/ui/skeleton";
import { useTranslations } from "@/common/hooks/use-translations";
import { LinkedServiceRowsSkeleton } from "@/features/env-groups/components/linked-service-rows-skeleton";
import { ENV_GROUP_SECTIONS } from "@/features/env-groups/lib/detail-sections";
import { envGroupEditorCopy } from "@/features/env-groups/lib/editor-copy";
import type { EnvGroupView } from "@/features/env-groups/types";
import { EnvironmentCardsSkeleton } from "@/features/services/components/env-rows-skeleton";

const METADATA_LABELS = [
  "envGroups.ownerLabel",
  "envGroups.environmentLabel",
  "envGroups.createdAtLabel",
  "envGroups.updatedAtLabel",
] as const;

/** Group Metadata: one row of four fields at `sm+`, stacked below. */
function MetadataCardSkeleton() {
  const { t } = useTranslations();
  return (
    <Card>
      <CardHeader>
        <CardTitle className="relative w-fit">
          <ReservedText>{t("envGroups.metadataTitle")}</ReservedText>
        </CardTitle>
      </CardHeader>
      <CardContent>
        <dl className="grid gap-3 text-sm sm:grid-cols-4">
          {METADATA_LABELS.map((labelKey) => (
            <div key={labelKey} className="min-w-0">
              <dt className="text-muted-foreground relative w-fit max-w-full text-xs font-medium">
                <ReservedText>{t(labelKey)}</ReservedText>
              </dt>
              <dd className="flex h-4 items-center font-mono text-xs">
                <Skeleton className="h-3 w-24 max-w-full" />
              </dd>
            </div>
          ))}
        </dl>
      </CardContent>
    </Card>
  );
}

/** Linked Services: description, picker and Link Service, then the group's
 *  linked rows, or the empty state's box when it links none (w1/214). */
function LinkedServicesCardSkeleton({ links }: { links: number }) {
  const { t } = useTranslations();
  return (
    <Card>
      <CardHeader>
        <CardTitle className="relative w-fit max-w-full">
          <ReservedText>{t("envGroups.servicesTitle")}</ReservedText>
        </CardTitle>
        <CardDescription className="relative">
          <ReservedText>{t("envGroups.servicesDescription")}</ReservedText>
        </CardDescription>
      </CardHeader>
      <CardContent className="space-y-4">
        <div className="flex flex-wrap items-center gap-2">
          <span className="relative inline-flex h-9 min-w-56 items-center justify-between gap-2 rounded-md border px-3 py-2 text-sm whitespace-nowrap">
            <ReservedText>{t("envGroups.selectService")}</ReservedText>
            <ChevronDown className="invisible size-4 shrink-0" />
          </span>
          <ReservedButton variant="default" size="sm">
            {t("envGroups.linkButton")}
          </ReservedButton>
        </div>
        {links === 0 ? (
          <div className="flex items-center gap-3 rounded-md border border-dashed p-4 text-sm">
            <Skeleton className="size-5 shrink-0" />
            <span className="relative min-w-0">
              <ReservedText>{t("envGroups.noLinkedServices")}</ReservedText>
            </span>
          </div>
        ) : (
          <LinkedServiceRowsSkeleton count={links} />
        )}
      </CardContent>
    </Card>
  );
}

/**
 * An environment group's page under its header while it loads, from the page's
 * own list. A group the browser already read (its Environment Groups row) has
 * its own number of variables, secret files and linked services; any other
 * draws one variable, no secret file and one linked service.
 */
export function EnvGroupDetailContentSkeleton({
  group,
}: {
  group?: Pick<
    EnvGroupView,
    "envVarKeys" | "secretFileNames" | "serviceLinks"
  > | null;
}) {
  const { t } = useTranslations();
  return (
    <PendingFrame route="env-group-detail" className="space-y-6">
      <PageSectionsSkeleton
        sections={ENV_GROUP_SECTIONS}
        draw={{
          metadata: <MetadataCardSkeleton />,
          "environment-editor": (
            <EnvironmentCardsSkeleton
              counts={{
                env: group?.envVarKeys.length ?? 1,
                files: group?.secretFileNames.length ?? 0,
              }}
              headingLevel="h2"
              copy={envGroupEditorCopy(t)}
            />
          ),
          "linked-services": (
            <LinkedServicesCardSkeleton
              links={group?.serviceLinks.length ?? 1}
            />
          ),
          "footer-actions": (
            <div className="flex flex-wrap items-center gap-3">
              <ReservedButton variant="destructive">
                <Trash2 />
                {t("envGroups.deleteConfirm")}
              </ReservedButton>
              <ReservedButton variant="outline">
                <Copy />
                {t("envGroups.cloneEnvGroupButton")}
              </ReservedButton>
            </div>
          ),
        }}
      />
    </PendingFrame>
  );
}
