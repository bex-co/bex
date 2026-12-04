import { useMemo } from "react";
import { useQuery } from "@apollo/client/react";
import { useTranslations } from "@/common/hooks/use-translations";
import { toDatabaseInstanceTypes } from "@/features/databases/hooks/use-database-instance-types";
import { toKeyValueInstanceTypes } from "@/features/keyvalue/hooks/use-key-value-instance-types";
import type { DatabaseInstanceTypeView } from "@/features/databases/types";
import type { KeyValueInstanceTypeView } from "@/features/keyvalue/types";
import {
  DatabaseInstanceTypesDocument,
  KeyValueInstanceTypesDocument,
} from "@/graphql/definitions";

/**
 * The Postgres plans its create page's loader reads (`prefetchCreatePage`),
 * from the cache only, for the page's loading frame (w1/182): none until that
 * read lands, then the plans the form will list, so the frame reserves the
 * preselected plan's rows and sentences while the loader waits on its other
 * reads (an environment URL's environments). The frame never fetches; the
 * cache-only watch draws it again when the loader's read arrives.
 */
export function useCachedDatabasePlans(): DatabaseInstanceTypeView[] {
  const { data } = useQuery(DatabaseInstanceTypesDocument, {
    fetchPolicy: "cache-only",
  });
  return useMemo(() => toDatabaseInstanceTypes(data), [data]);
}

/** {@link useCachedDatabasePlans} for the Key Value create page. */
export function useCachedKeyValuePlans(): KeyValueInstanceTypeView[] {
  const { t } = useTranslations();
  const { data } = useQuery(KeyValueInstanceTypesDocument, {
    fetchPolicy: "cache-only",
  });
  return useMemo(() => toKeyValueInstanceTypes(data, t), [data, t]);
}
