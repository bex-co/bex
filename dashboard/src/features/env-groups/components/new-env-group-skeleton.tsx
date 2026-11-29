import { FileUp, Plus, WandSparkles } from "lucide-react";
import { PageFrame, PageHeader } from "@/common/components/page-frame";
import {
  ReservedButton,
  ReservedText,
} from "@/common/components/reserved-skeleton";
import { Label } from "@/common/components/ui/label";
import { Skeleton } from "@/common/components/ui/skeleton";
import { useTranslations } from "@/common/hooks/use-translations";

/**
 * Render's New Environment Group page before it loads (w1/m684): the ready
 * page's heading, the name field, Environment Variables with its one empty
 * row, Secret Files and the submit button, each at its ready box. It lives
 * apart from the page, which stays in its lazy chunk (w3/066).
 */
export function NewEnvGroupPageSkeleton() {
  const { t } = useTranslations();
  return (
    <PageFrame
      width="form"
      pending="env-group-create"
      header={<PageHeader title={t("envGroups.newButton")} />}
    >
      <div className="space-y-6">
        <div className="space-y-2" data-skeleton-region="name">
          <FieldLabel>{t("envGroups.nameLabel")}</FieldLabel>
          <Skeleton className="h-9 w-full" />
        </div>
        <section
          className="space-y-3 rounded-md border p-4"
          data-skeleton-region="environment-variables"
        >
          <SectionCopy
            title={t("envGroups.createVarsTitle")}
            description={t("envGroups.createVarsDescription")}
          />
          <div className="grid gap-2 sm:grid-cols-[1fr_1fr_auto_auto]">
            <div className="space-y-1">
              <FieldLabel>{t("envGroups.varKeyLabel")}</FieldLabel>
              <Skeleton className="h-9 w-full" />
            </div>
            <div className="space-y-1">
              <FieldLabel>{t("envGroups.varValueLabel")}</FieldLabel>
              <Skeleton className="h-9 w-full" />
            </div>
            <ReservedButton variant="outline" className="w-full">
              <WandSparkles />
              {t("envGroups.generateValue")}
            </ReservedButton>
            <Skeleton className="size-9 self-end" />
          </div>
          <div className="flex flex-wrap gap-2">
            <ReservedButton variant="outline" size="sm">
              <Plus />
              {t("envGroups.addInitialVar")}
            </ReservedButton>
            <ReservedButton variant="outline" size="sm">
              <FileUp /> {t("envGroups.importEnv")}
            </ReservedButton>
          </div>
        </section>
        <section
          className="space-y-3 rounded-md border p-4"
          data-skeleton-region="secret-files"
        >
          <SectionCopy
            title={t("envGroups.createFilesTitle")}
            description={t("envGroups.createFilesDescription")}
          />
          <ReservedButton variant="outline" size="sm">
            <Plus />
            {t("envGroups.addInitialFile")}
          </ReservedButton>
        </section>
        <div data-skeleton-region="submit">
          <ReservedButton variant="default">
            {t("envGroups.createSubmit")}
          </ReservedButton>
        </div>
      </div>
    </PageFrame>
  );
}

function FieldLabel({ children }: { children: string }) {
  return (
    <Label className="relative w-fit">
      <ReservedText>{children}</ReservedText>
    </Label>
  );
}

function SectionCopy({
  title,
  description,
}: {
  title: string;
  description: string;
}) {
  return (
    <div>
      <div className="relative w-fit font-medium">
        <ReservedText>{title}</ReservedText>
      </div>
      <p className="relative w-fit text-sm">
        <ReservedText>{description}</ReservedText>
      </p>
    </div>
  );
}
