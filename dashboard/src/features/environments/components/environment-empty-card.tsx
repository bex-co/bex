import type { ReactNode } from "react";
import { ArrowRightLeft, Plus } from "lucide-react";
import { ReservedButton } from "@/common/components/reserved-skeleton";
import { SkeletonText } from "@/common/components/ui/skeleton";
import { useTranslations } from "@/common/hooks/use-translations";

/** The empty environment and the space it needs before its name is read. */
export function EnvironmentEmptyCard({
  name,
  offerMove,
  children,
}: {
  name?: string;
  offerMove: boolean;
  children: ReactNode;
}) {
  const { t } = useTranslations();
  const pending = name === undefined;
  const title = t("environments.emptyTitle", { name: name ?? "" });
  const body = t(
    offerMove
      ? "environments.emptyBodyCreateOrMove"
      : "environments.emptyBodyCreate",
  );
  return (
    <div
      className="space-y-4 rounded-lg border border-dashed px-6 py-10 text-center"
      inert={pending || undefined}
      aria-hidden={pending || undefined}
      data-skeleton-item={pending ? "empty-environment" : undefined}
    >
      <div className="space-y-1">
        <h3 className="font-semibold">
          {pending ? <SkeletonText>{title}</SkeletonText> : title}
        </h3>
        <p className="text-sm text-muted-foreground">
          {pending ? <SkeletonText>{body}</SkeletonText> : body}
        </p>
      </div>
      <div className="flex flex-col justify-center gap-2 sm:flex-row sm:gap-4">
        {children}
      </div>
    </div>
  );
}

export function EnvironmentEmptyCardSkeleton({
  offerMove,
}: {
  offerMove: boolean;
}) {
  const { t } = useTranslations();
  return (
    <EnvironmentEmptyCard offerMove={offerMove}>
      <ReservedButton variant="default" size="sm" data-touch-spacer>
        <Plus />
        {t("environments.createNewService")}
      </ReservedButton>
      {offerMove ? (
        <ReservedButton variant="outline" size="sm" data-touch-spacer>
          <ArrowRightLeft />
          {t("environments.moveExistingServices")}
        </ReservedButton>
      ) : null}
    </EnvironmentEmptyCard>
  );
}
