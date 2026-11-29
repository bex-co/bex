import { useState } from "react";
import { Link, useParams } from "@tanstack/react-router";
import { ArrowRight } from "lucide-react";
import { Badge } from "@/common/components/ui/badge";
import { PageFrame, PageHeader } from "@/common/components/page-frame";
import { useTranslations } from "@/common/hooks/use-translations";
import { cn } from "@/common/lib/utils/utils";
import {
  PLACEHOLDER_SENTINEL,
  aroundPlaceholder,
} from "@/common/lib/i18n-placeholder";
import { environmentCreateLink } from "@/features/environments/lib/environment-create-links";
import {
  CHOOSER_CARDS,
  CHOOSER_CLASS,
} from "@/features/environments/lib/service-chooser";
import type { EnvironmentScope } from "@/features/environments/lib/environment-path";

/**
 * Render's service-type chooser inside an environment,
 * `/project/<id>/environment/<envId>/new` (w1/m684), where an empty
 * environment's Create new service leads: "Create a new Service" over a card
 * per type, each with Render's description and a link to its create page in
 * this environment. The heading names the type the pointer is on.
 */
export function EnvironmentNewServicePage() {
  const { t } = useTranslations();
  const scope = useParams({
    from: "/project/$projectId_/environment/$environmentId/new/",
  }) satisfies EnvironmentScope;
  const [hovered, setHovered] = useState<string | null>(null);
  const [before, after] = aroundPlaceholder(
    t("environments.chooserTitle", { type: PLACEHOLDER_SENTINEL }),
  );

  return (
    <PageFrame
      width="wide"
      header={
        <PageHeader
          title={
            <>
              {before}
              {hovered ? (
                <span className="text-primary">{hovered}</span>
              ) : (
                <span className="text-muted-foreground underline decoration-dashed underline-offset-4">
                  {t("environments.chooserTypeService")}
                </span>
              )}
              {after}
            </>
          }
          description={t("environments.chooserDescription")}
        />
      }
    >
      <ul className={CHOOSER_CLASS.grid} onMouseLeave={() => setHovered(null)}>
        {CHOOSER_CARDS.map(({ kind, icon: Icon, typeKey, buttonKey, beta }) => (
          <li
            key={kind}
            className="flex"
            onMouseEnter={() => setHovered(t(typeKey))}
          >
            <div className={CHOOSER_CLASS.card}>
              <div className="space-y-3">
                <div className={CHOOSER_CLASS.title}>
                  <Icon aria-hidden="true" className="mt-0.5 size-5 shrink-0" />
                  <h2 className="font-semibold">
                    {t(`environments.chooserCard.${kind}.title`)}
                  </h2>
                  {beta ? (
                    <Badge variant="secondary">{t("common.betaBadge")}</Badge>
                  ) : null}
                </div>
                <p className={CHOOSER_CLASS.description}>
                  {t(`environments.chooserCard.${kind}.description`)}
                </p>
              </div>
              <Link
                {...environmentCreateLink(kind, scope)}
                className={cn(
                  CHOOSER_CLASS.link,
                  "text-primary hover:underline",
                )}
              >
                {t(buttonKey)}
                <ArrowRight aria-hidden="true" className="size-4" />
              </Link>
            </div>
          </li>
        ))}
      </ul>
    </PageFrame>
  );
}
