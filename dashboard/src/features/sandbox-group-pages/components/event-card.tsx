import type { ReactNode } from "react";
import { LocalMonthDayTimeWithZone } from "@/common/components/local-time";
import { useTranslations } from "@/common/hooks/use-translations";
import { cn } from "@/common/lib/utils/utils";

export interface EventCardRow {
  label: string;
  value: ReactNode;
}

/**
 * The card an event opens into, as Render's drawer draws every kind (`kV`,
 * bundle `index-D8BgFBVb.js`, read 2026-12-25, w8-routine/523): a notice
 * above the card, then in it a code block, the rows and Time, and an action.
 * A row is one line at every width: its label in an `auto` column, so it is
 * never squeezed, and its value cut with an ellipsis.
 */
export function EventCard({
  notice,
  codeBlock,
  rows,
  action,
  timestamp,
}: {
  notice?: ReactNode;
  codeBlock?: ReactNode;
  rows: EventCardRow[];
  action?: ReactNode;
  timestamp: string;
}) {
  const { t } = useTranslations();
  const card = (
    <div className="group/event-card flex min-w-0 flex-col overflow-hidden rounded-md border">
      {codeBlock}
      <div className={cn("flex flex-col gap-3 p-4", codeBlock && "border-t")}>
        <div className="grid gap-3">
          {[
            ...rows,
            {
              label: t("sandboxGroupPages.eventTime"),
              value: <LocalMonthDayTimeWithZone value={timestamp} />,
            },
          ].map((row) => (
            <dl
              key={row.label}
              className="grid min-h-6 grid-cols-[auto_minmax(0,1fr)] items-center gap-4 text-sm"
            >
              <dt className="text-muted-foreground">{row.label}</dt>
              <dd className="-my-1 min-w-0 truncate py-1 text-right">
                {row.value}
              </dd>
            </dl>
          ))}
        </div>
        {action}
      </div>
    </div>
  );
  return notice ? (
    <div className="flex min-w-0 flex-col gap-3">
      {notice}
      {card}
    </div>
  ) : (
    card
  );
}
