import { Link2Off } from "lucide-react";
import { ReservedButton } from "@/common/components/reserved-skeleton";
import { Skeleton } from "@/common/components/ui/skeleton";
import { useTranslations } from "@/common/hooks/use-translations";

/** The Linked Services card's list of linked services and each row's box,
 *  which its loading frame draws too (w1/214). */
export const LINKED_SERVICES_LIST_CLASS = "divide-y rounded-md border";
export const LINKED_SERVICE_ROW_CLASS =
  "flex items-center justify-between gap-3 px-4 py-3";

/** A row's id line while the service's name is not known yet: a bar in the
 *  id's 16 px line. */
export function LinkedServiceIdPending() {
  return (
    <div className="flex h-4 items-center" data-testid="linked-row-pending">
      <Skeleton className="h-3 w-40 max-w-full" />
    </div>
  );
}

/**
 * The Linked Services card's rows before the group loads (w1/214): each as
 * the ready row lays it out, the name's 24 px line over the id's 16 px line
 * beside Unlink's box, so the card keeps its height when the group arrives.
 */
export function LinkedServiceRowsSkeleton({ count }: { count: number }) {
  const { t } = useTranslations();
  return (
    <ul className={LINKED_SERVICES_LIST_CLASS}>
      {Array.from({ length: count }, (_, index) => (
        <li key={index} className={LINKED_SERVICE_ROW_CLASS}>
          <div className="min-w-0">
            <div className="flex h-6 items-center">
              <Skeleton className="h-4 w-32 max-w-full" />
            </div>
            <LinkedServiceIdPending />
          </div>
          <ReservedButton variant="ghost" size="sm">
            <Link2Off />
            {t("envGroups.unlinkButton")}
          </ReservedButton>
        </li>
      ))}
    </ul>
  );
}
