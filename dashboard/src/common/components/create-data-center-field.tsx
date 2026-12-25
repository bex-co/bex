import { useQuery } from "@apollo/client/react";
import { Skeleton } from "@/common/components/ui/skeleton";
import {
  CreateField,
  CreateFieldSkeleton,
} from "@/common/components/create-form";
import { useTranslations } from "@/common/hooks/use-translations";
import { dataCenterLabel } from "@/common/lib/data-center";
import { DefaultDataCenterDocument } from "@/graphql/definitions";

/**
 * The create pages' Data center row (w10/m1021), where Render's create forms
 * have a Region picker: bex runs every resource in one data center and a
 * region partitions nothing (ADR128), so a create page offers no region and
 * says where the new resource will run, as the API's catalog names it. A
 * region a Blueprint, the API or the CLI sends is still accepted and maps to
 * it.
 */
export function CreateDataCenterField() {
  const { t } = useTranslations();
  const { data, loading } = useQuery(DefaultDataCenterDocument, {
    fetchPolicy: "cache-first",
    errorPolicy: "all",
  });
  const dataCenter = data?.defaultDataCenter;
  return (
    <CreateField
      label={t("common.dataCenterLabel")}
      description={t("common.dataCenterCreateDescription")}
    >
      {dataCenter ? (
        <p
          className="text-sm leading-5 font-medium"
          data-testid="create-data-center"
        >
          {dataCenterLabel(dataCenter, t)}
        </p>
      ) : loading ? (
        <DataCenterValueSkeleton />
      ) : (
        <p className="text-muted-foreground text-sm leading-5">—</p>
      )}
    </CreateField>
  );
}

export function DataCenterValueSkeleton() {
  return (
    <div className="flex h-5 items-center">
      <Skeleton className="h-3.5 w-40" />
    </div>
  );
}

/** The row as a create page's loading frame reserves it. */
export function CreateDataCenterFieldSkeleton() {
  const { t } = useTranslations();
  return (
    <CreateFieldSkeleton
      label={t("common.dataCenterLabel")}
      description={t("common.dataCenterCreateDescription")}
    >
      <DataCenterValueSkeleton />
    </CreateFieldSkeleton>
  );
}
