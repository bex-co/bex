import type { ReactNode } from "react";
import { Webhook } from "lucide-react";
import {
  PanelCenteredState,
  TableActionsHead,
} from "@/common/components/panel-states";
import { ReservedText } from "@/common/components/reserved-skeleton";
import { Skeleton } from "@/common/components/ui/skeleton";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/common/components/ui/table";
import { useTranslations } from "@/common/hooks/use-translations";
import { useWorkspace } from "@/features/workspaces/context";
import { proFeaturesPlan } from "@/features/workspaces/types";

/**
 * The webhook list's table, shared by the ready list and its loading frame so
 * the two cannot drift apart (w4/m220). Below 672 px of card, where the five
 * columns do not fit, each webhook is a block, as in the custom domains list:
 * the name and URL whole, as on Render's card, then a line for each other
 * column (w3-routine/318). The column heads stay for assistive tech.
 */
export function WebhooksTable({ children }: { children: ReactNode }) {
  const { t } = useTranslations();
  return (
    <div className="@container">
      <Table className="@max-2xl:block @max-2xl:[&_tbody]:block @max-2xl:[&_thead]:sr-only @max-2xl:[&_tr]:flex @max-2xl:[&_tr]:flex-wrap @max-2xl:[&_tr]:items-center @max-2xl:[&_tr]:py-2">
        <TableHeader>
          <TableRow>
            <TableHead>{t("webhooks.colEndpoint")}</TableHead>
            <TableHead>{t("webhooks.colEvents")}</TableHead>
            <TableHead>{t("webhooks.colLatest")}</TableHead>
            <TableHead>{t("webhooks.colEnabled")}</TableHead>
            <TableActionsHead />
          </TableRow>
        </TableHeader>
        <TableBody>{children}</TableBody>
      </Table>
    </div>
  );
}

const LABELED_CELL_CLASS =
  "whitespace-nowrap @max-2xl:order-2 @max-2xl:flex @max-2xl:min-w-0 @max-2xl:basis-full @max-2xl:items-center @max-2xl:gap-x-3 @max-2xl:py-1 @max-2xl:whitespace-normal";
const LABEL_CLASS =
  "text-muted-foreground w-24 shrink-0 text-xs font-medium @2xl:hidden";

/** One webhook's cells. Stacked, the actions stay beside the name. */
export function WebhooksTableRow({
  endpoint,
  events,
  latest,
  enabled,
  actions,
}: Record<
  "endpoint" | "events" | "latest" | "enabled" | "actions",
  ReactNode
>) {
  const { t } = useTranslations();
  return (
    <TableRow>
      <TableCell className="max-w-[14rem] @max-2xl:max-w-none @max-2xl:min-w-0 @max-2xl:flex-1 @max-2xl:py-1">
        {endpoint}
      </TableCell>
      <TableCell className="max-w-[14rem] @max-2xl:order-2 @max-2xl:max-w-none @max-2xl:basis-full @max-2xl:py-1">
        {events}
      </TableCell>
      <TableCell className={LABELED_CELL_CLASS}>
        <span className={LABEL_CLASS}>{t("webhooks.colLatest")}</span>
        <div className="flex min-w-0 flex-col items-start gap-1">{latest}</div>
      </TableCell>
      <TableCell className={LABELED_CELL_CLASS}>
        <span className={LABEL_CLASS}>{t("webhooks.colEnabled")}</span>
        <div className="flex min-w-0 items-center gap-2">{enabled}</div>
      </TableCell>
      <TableCell className="text-right whitespace-nowrap @max-2xl:order-1 @max-2xl:py-1">
        {actions}
      </TableCell>
    </TableRow>
  );
}

/**
 * The list's card body before its first answer: the search field and its help,
 * then rows shaped as a delivered webhook's, so the swap moves no search or
 * table (w4/m220 a832). A workspace known to be below Pro always settles to
 * the plan gate, so it gets that instead (w4/432).
 */
export function WebhooksListFrame() {
  const { t } = useTranslations();
  const { currentWorkspace } = useWorkspace();
  if (currentWorkspace && !proFeaturesPlan(currentWorkspace.plan)) {
    return (
      <PanelCenteredState
        icon={<Webhook />}
        title={t("webhooks.emptyTitle")}
        body={t("webhooks.planGate")}
      />
    );
  }
  return (
    <div className="space-y-4" aria-hidden="true">
      <div className="max-w-md space-y-1.5">
        <Skeleton className="h-9 w-full" />
        <div className="text-muted-foreground relative text-xs">
          <ReservedText>{t("webhooks.searchEndpointsHelp")}</ReservedText>
        </div>
      </div>
      <WebhooksTable>
        {Array.from({ length: 3 }, (_, row) => (
          <WebhooksTableRow
            key={row}
            endpoint={
              <>
                <Skeleton className="h-5 w-40" />
                <Skeleton className="h-4 w-48" />
              </>
            }
            events={<Skeleton className="h-5 w-16" />}
            latest={
              <>
                <Skeleton className="h-[22px] w-20 rounded-full" />
                <Skeleton className="h-8 w-32" />
              </>
            }
            enabled={<Skeleton className="h-5 w-9 rounded-full" />}
            actions={<Skeleton className="ml-auto size-9" />}
          />
        ))}
      </WebhooksTable>
    </div>
  );
}
