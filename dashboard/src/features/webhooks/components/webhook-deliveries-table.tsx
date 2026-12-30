import type { ReactNode, Ref } from "react";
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
import { cn } from "@/common/lib/utils/utils";

/**
 * The deliveries table, shared by the ready card and its loading frame. Below
 * 768 px of card, where Render's own deliveries table stacks too (its
 * DataTable's `small`, read 2026-12-29), each attempt is a block: its event
 * and status, then a line for each other column (w3-routine/318). The column
 * heads stay for assistive tech.
 */
export function WebhookDeliveriesTable({
  rows,
  children,
}: {
  rows?: Ref<HTMLTableSectionElement>;
  children: ReactNode;
}) {
  const { t } = useTranslations();
  return (
    <div className="@container">
      <Table className="@max-3xl:block @max-3xl:[&_tbody]:block @max-3xl:[&_thead]:sr-only @max-3xl:[&_tr]:flex @max-3xl:[&_tr]:flex-wrap @max-3xl:[&_tr]:items-center @max-3xl:[&_tr]:py-2">
        <TableHeader>
          <TableRow>
            <TableHead>{t("webhooks.colEvent")}</TableHead>
            <TableHead>{t("webhooks.colService")}</TableHead>
            <TableHead>{t("webhooks.colStatus")}</TableHead>
            <TableHead>{t("webhooks.colAttempts")}</TableHead>
            <TableHead>{t("webhooks.colResponse")}</TableHead>
            <TableHead>{t("webhooks.colWhen")}</TableHead>
            <TableHead>
              <span className="sr-only">{t("webhooks.colActions")}</span>
            </TableHead>
          </TableRow>
        </TableHeader>
        <TableBody ref={rows}>{children}</TableBody>
      </Table>
    </div>
  );
}

/** A column that takes a line of its own, named by its head, once stacked. */
function LabeledCell({
  label,
  className,
  children,
}: {
  label: string;
  className?: string;
  children: ReactNode;
}) {
  return (
    <TableCell
      className={cn(
        "text-sm @max-3xl:order-2 @max-3xl:flex @max-3xl:max-w-none @max-3xl:min-w-0 @max-3xl:basis-full @max-3xl:items-center @max-3xl:gap-x-3 @max-3xl:py-1 @max-3xl:whitespace-normal",
        className,
      )}
    >
      <span className="text-muted-foreground w-24 shrink-0 text-xs font-medium @3xl:hidden">
        {label}
      </span>
      <div className="min-w-0">{children}</div>
    </TableCell>
  );
}

/** One attempt's cells. Stacked, the status stays beside the event. */
export function WebhookDeliveryCells({
  event,
  service,
  status,
  attempt,
  response,
  when,
  actions,
}: Record<
  "event" | "service" | "status" | "attempt" | "response" | "when" | "actions",
  ReactNode
>) {
  const { t } = useTranslations();
  return (
    <TableRow>
      <TableCell className="text-sm @max-3xl:min-w-0 @max-3xl:flex-1 @max-3xl:py-1">
        {event}
      </TableCell>
      <LabeledCell label={t("webhooks.colService")} className="max-w-[10rem]">
        {service}
      </LabeledCell>
      <TableCell className="@max-3xl:order-1 @max-3xl:py-1">{status}</TableCell>
      <LabeledCell label={t("webhooks.colAttempts")} className="tabular-nums">
        {attempt}
      </LabeledCell>
      <LabeledCell label={t("webhooks.colResponse")}>{response}</LabeledCell>
      <LabeledCell
        label={t("webhooks.colWhen")}
        className="text-muted-foreground whitespace-nowrap"
      >
        {when}
      </LabeledCell>
      <TableCell className="text-right @max-3xl:order-3 @max-3xl:basis-full @max-3xl:py-1 @max-3xl:text-left @max-3xl:empty:hidden">
        {actions}
      </TableCell>
    </TableRow>
  );
}

/**
 * An opened attempt's evidence, under its row: as wide as the card's column
 * and held there, however wide the table is and however far it is scrolled.
 * It has no say in the columns' widths, so opening one moves nothing above it.
 */
export function WebhookDeliveryEvidence({
  id,
  children,
}: {
  id: string;
  children: ReactNode;
}) {
  return (
    <TableRow>
      <TableCell colSpan={7} className="@max-3xl:basis-full">
        <div className="contain-inline-size">
          <div
            id={id}
            className="sticky left-2 grid w-[calc(100cqi-1rem)] grid-cols-1 gap-4 @2xl:grid-cols-2"
          >
            {children}
          </div>
        </div>
      </TableCell>
    </TableRow>
  );
}

/** The table before its first answer, its rows shaped as a sent attempt's. */
export function WebhookDeliveriesFrame() {
  return (
    <div aria-hidden="true">
      <WebhookDeliveriesTable>
        {Array.from({ length: 3 }, (_, row) => (
          <WebhookDeliveryCells
            key={row}
            event={<Skeleton className="h-5 w-28" />}
            service={
              <>
                <Skeleton className="h-5 w-24" />
                <Skeleton className="h-4 w-36" />
              </>
            }
            status={<Skeleton className="h-[22px] w-16 rounded-full" />}
            attempt={<Skeleton className="h-5 w-4" />}
            response={<Skeleton className="h-7 w-24" />}
            when={
              <>
                <Skeleton className="h-5 w-12" />
                <Skeleton className="h-4 w-36" />
              </>
            }
            actions={null}
          />
        ))}
      </WebhookDeliveriesTable>
    </div>
  );
}
