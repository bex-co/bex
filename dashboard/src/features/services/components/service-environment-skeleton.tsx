import { Plus } from "lucide-react";
import {
  Card,
  CardAction,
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
import { useTranslations } from "@/common/hooks/use-translations";
import { TOUCH_TARGET_HEIGHT } from "@/common/lib/touch-target";
import { cn } from "@/common/lib/utils/utils";
import { EnvGroupsListSkeleton } from "@/features/services/components/env-groups-skeleton";
import {
  ENV_CARD_ACTION_CLASS,
  ENV_CARD_DESCRIPTION_CLASS,
  ENV_CARD_HEADER_CLASS,
  EnvironmentCardsSkeleton,
} from "@/features/services/components/env-rows-skeleton";
import { ServiceTabDescriptionSkeleton } from "@/features/services/components/service-tab-description";
import { useCachedEnvironmentFrame } from "@/features/services/hooks/use-cached-environment-frame";
import { ENVIRONMENT_SECTIONS } from "@/features/services/lib/environment-sections";
import {
  environmentPageDescription,
  SECRET_FILES_DESCRIPTION,
} from "@/features/services/lib/service-type";

/** The groups card: the ready card's header, its copy laid out in this
 *  language, and Create environment group, over the lists the card draws
 *  while its groups load (w1/210). */
function EnvironmentGroupsCardSkeleton() {
  const { t } = useTranslations();
  return (
    <Card>
      <CardHeader className={ENV_CARD_HEADER_CLASS}>
        <div>
          <CardTitle as="h3" className="relative w-fit max-w-full">
            <ReservedText>{t("services.envGroupsLinkedTitle")}</ReservedText>
          </CardTitle>
          <CardDescription
            className={cn(ENV_CARD_DESCRIPTION_CLASS, "relative w-fit")}
          >
            <ReservedText>{t("services.envGroupsDescription")}</ReservedText>
          </CardDescription>
        </div>
        <CardAction className={cn(ENV_CARD_ACTION_CLASS, "justify-self-start")}>
          <ReservedButton
            variant="outline"
            size="sm"
            className={TOUCH_TARGET_HEIGHT}
          >
            <Plus />
            {t("services.envCreateEnvGroup")}
          </ReservedButton>
        </CardAction>
      </CardHeader>
      <CardContent>
        <EnvGroupsListSkeleton />
      </CardContent>
    </Card>
  );
}

/** A service's Environment page while it loads, from the page's own list. */
export function ServiceEnvironmentSkeleton() {
  const { t } = useTranslations();
  const cached = useCachedEnvironmentFrame("serviceId");
  return (
    <PendingFrame route="service-environment" className="space-y-6">
      <PageSectionsSkeleton
        sections={ENVIRONMENT_SECTIONS}
        draw={{
          description: (
            <ServiceTabDescriptionSkeleton>
              {t(environmentPageDescription(cached.serviceType))}
            </ServiceTabDescriptionSkeleton>
          ),
          // Variables, then Secret Files, as the loaded cards lay them out,
          // each with the service's own rows when an earlier visit left them
          // in the cache, and the Secret Files card this service has (w1/211).
          "environment-editor": (
            <EnvironmentCardsSkeleton
              counts={cached}
              copy={{
                secretFilesDescription: t(
                  SECRET_FILES_DESCRIPTION[
                    cached.secretFilesAccess ?? "default"
                  ],
                ),
              }}
            />
          ),
          "environment-groups": <EnvironmentGroupsCardSkeleton />,
        }}
      />
    </PendingFrame>
  );
}
