import { ReservedText } from "@/common/components/reserved-skeleton";
import { Skeleton } from "@/common/components/ui/skeleton";
import { useTranslations } from "@/common/hooks/use-translations";
import type { en } from "@/i18n";

/** One DetailRowsFrame row: its label and the height of its value. */
export type DetailRowFrame = {
  label: keyof typeof en;
  tall?: boolean;
  twoLine?: boolean;
};

/**
 * DetailRow's box for each label: `tall` is a value with a 32 px button (a
 * copy button, Make default), `twoLine` a value over a text-xs line (a
 * timeout over its deadline).
 */
export function DetailRowsFrame({ rows }: { rows: readonly DetailRowFrame[] }) {
  const { t } = useTranslations();
  return (
    <dl className="divide-y" aria-hidden="true">
      {rows.map(({ label, tall, twoLine }) => (
        <div
          key={label}
          className="flex flex-col gap-0.5 py-2 sm:flex-row sm:items-start sm:justify-between sm:gap-4"
        >
          <dt className="text-muted-foreground relative w-fit shrink-0 text-sm">
            <ReservedText>{t(label)}</ReservedText>
          </dt>
          <dd className="flex min-w-0 flex-col text-sm sm:items-end">
            <div
              className={
                tall ? "flex h-8 items-center" : "flex h-5 items-center"
              }
            >
              <Skeleton className={tall ? "h-3 w-44" : "h-3.5 w-28"} />
            </div>
            {twoLine ? (
              <div className="flex h-4 items-center">
                <Skeleton className="h-3 w-36" />
              </div>
            ) : null}
          </dd>
        </div>
      ))}
    </dl>
  );
}
