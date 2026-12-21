import { useId, useState } from "react";
import { AlertTriangle, Ban, CircleCheck, Info } from "lucide-react";
import { Badge } from "@/common/components/ui/badge";
import { Input } from "@/common/components/ui/input";
import { Label } from "@/common/components/ui/label";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/common/components/ui/table";
import { useInboundIPLevels } from "@/common/hooks/use-inbound-ip-levels";
import { useTranslations } from "@/common/hooks/use-translations";
import {
  checkInboundAddress,
  inboundRangesAllowedByEveryLevel,
  type InboundAddressCheck,
  type InboundIPLevel,
  type IPAllowListEntryDraft,
} from "@/common/lib/ip-allow-list";
import { cn } from "@/common/lib/utils/utils";
import {
  AffectedByHeader,
  INBOUND_IP_FIELD_CLASS,
  INBOUND_IP_ROW_CLASS,
  INBOUND_IP_SOURCE_HEAD_CLASS,
  INBOUND_IP_STATUS_CLASS,
  InboundIPLevelsSkeleton,
  OwnRulesHeading,
  type InboundIPHeading,
} from "@/common/components/inbound-ip-levels-skeleton";

/** Render's Network Access page, where the workspace's own rules are edited. */
const WORKSPACE_IP_RULES_HREF = "/network-access";

/**
 * Render's "Affected by:" section (w4/m710): one higher level of inbound IP
 * rules that also applies to the resource on this panel, read-only: its
 * Source/Description table, or Render's warning that the level blocks all
 * internet traffic when it has no rule.
 */
function InboundIPAffectedBy({
  level,
  entries,
  href,
  headingLevel,
}: {
  level: InboundIPLevel;
  entries: ReadonlyArray<IPAllowListEntryDraft>;
  href: string;
  headingLevel: InboundIPHeading;
}) {
  const { t } = useTranslations();
  const headingId = useId();
  return (
    <section
      aria-labelledby={headingId}
      className="space-y-2"
      data-testid={`inbound-ip-affected-by-${level}`}
    >
      <AffectedByHeader
        level={level}
        href={href}
        headingId={headingId}
        headingLevel={headingLevel}
      />
      {entries.length > 0 ? (
        <Table>
          <TableHeader>
            <TableRow className={INBOUND_IP_ROW_CLASS}>
              <TableHead className={INBOUND_IP_SOURCE_HEAD_CLASS}>
                {t("common.inboundIpSource")}
              </TableHead>
              <TableHead>{t("common.inboundIpDescription")}</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {entries.map((entry) => (
              <TableRow key={entry.cidrBlock} className={INBOUND_IP_ROW_CLASS}>
                <TableCell className="font-mono whitespace-nowrap">
                  {entry.cidrBlock}
                </TableCell>
                <TableCell className="text-muted-foreground">
                  {entry.description}
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      ) : (
        <p className="flex items-start gap-2 text-sm text-amber-700 dark:text-amber-400">
          <AlertTriangle
            aria-hidden="true"
            className="mt-0.5 size-4 shrink-0"
          />
          {t(
            level === "workspace"
              ? "common.inboundIpBlockedWorkspace"
              : "common.inboundIpBlockedEnvironment",
          )}
        </p>
      )}
    </section>
  );
}

const CHECK_ICON: Record<
  InboundAddressCheck["state"],
  { icon: typeof Info; tone: string }
> = {
  empty: { icon: Info, tone: "text-sky-600 dark:text-sky-400" },
  invalid: { icon: Ban, tone: "text-destructive" },
  refused: { icon: AlertTriangle, tone: "text-amber-700 dark:text-amber-400" },
  allowed: {
    icon: CircleCheck,
    tone: "text-emerald-700 dark:text-emerald-400",
  },
};

/**
 * Render's Validate IP address field: type an IPv4 address to learn whether
 * every level admits it and, when not, which level refuses it first. Render
 * puts the answer in the icon's tooltip and a screen-reader alert; here it is
 * the line under the field, so a touch screen reads it too.
 */
function ValidateIPAddress({
  check,
  ownType,
  value,
  onChange,
}: {
  check: InboundAddressCheck;
  ownType: string;
  value: string;
  onChange: (value: string) => void;
}) {
  const { t } = useTranslations();
  const inputId = useId();
  const messageId = useId();
  const { icon: Icon, tone } = CHECK_ICON[check.state];
  const message =
    check.state === "empty"
      ? t("common.inboundIpCheckEmpty")
      : check.state === "invalid"
        ? t("common.inboundIpCheckInvalid")
        : check.state === "allowed"
          ? t("common.inboundIpCheckAllowed")
          : check.level === "workspace"
            ? t("common.inboundIpRefusedWorkspace")
            : check.level === "environment"
              ? t("common.inboundIpRefusedEnvironment")
              : t("common.inboundIpRefusedOwn", { type: ownType });
  return (
    <div className={INBOUND_IP_FIELD_CLASS}>
      <Label htmlFor={inputId}>{t("common.inboundIpValidateLabel")}</Label>
      <div className="relative">
        <Input
          id={inputId}
          value={value}
          onChange={(event) => onChange(event.target.value)}
          placeholder="0.0.0.0"
          inputMode="decimal"
          autoComplete="off"
          spellCheck={false}
          aria-describedby={messageId}
          aria-invalid={check.state === "invalid"}
          className="pr-9 font-mono"
        />
        <Icon
          aria-hidden="true"
          data-check={check.state}
          className={cn(
            "pointer-events-none absolute top-1/2 right-2.5 size-4 -translate-y-1/2",
            tone,
          )}
        />
      </div>
      <p
        id={messageId}
        aria-live="polite"
        aria-atomic="true"
        className={cn(
          "text-xs",
          check.state === "empty" ? "text-muted-foreground" : tone,
        )}
      >
        {message}
      </p>
    </div>
  );
}

/**
 * Render's Networking view above a resource's own inbound IP rules (w4/m710):
 * how many IP ranges get through every level together, the Validate IP
 * address field, and one "Affected by:" section per higher level that also
 * applies. The workspace level applies everywhere this is mounted; the
 * environment level when the resource belongs to one (`environmentId`), and
 * never on an environment's own card, which passes none.
 *
 * The count reads the saved lists, as Render's does; the check reads the
 * editor's unsaved `draft` of the resource's own rules, so an edit changes
 * its answer at once. While a level is still being read nothing is claimed
 * about it: the view keeps its ready geometry as a skeleton.
 */
export function InboundIPLevels({
  environmentId,
  saved,
  draft,
  ownType,
  headingLevel = "h3",
}: {
  environmentId?: string | null;
  saved: ReadonlyArray<IPAllowListEntryDraft>;
  draft: ReadonlyArray<IPAllowListEntryDraft>;
  /** The resource's type as the refusal names it ("Web Service", "PostgreSQL"). */
  ownType: string;
  /** `h4` when mounted inside a panel's `h3` sub-section (Postgres). */
  headingLevel?: InboundIPHeading;
}) {
  const { t } = useTranslations();
  const levels = useInboundIPLevels(environmentId);
  const [address, setAddress] = useState("");

  if (levels.state === "loading") {
    return (
      <InboundIPLevelsSkeleton
        environment={Boolean(environmentId)}
        ownType={ownType}
      />
    );
  }
  if (levels.state === "error") {
    return (
      <p role="alert" className="text-sm text-destructive">
        {t("common.inboundIpLoadError")}
      </p>
    );
  }

  const { workspace, environment } = levels;
  const count = inboundRangesAllowedByEveryLevel([
    workspace,
    environment?.entries,
    saved,
  ]).length;
  const check = checkInboundAddress(address, {
    workspace,
    environment: environment?.entries,
    own: draft,
  });

  return (
    <div className="space-y-6" data-testid="inbound-ip-levels">
      <div className="space-y-4">
        <p role="status" aria-atomic="true" className={INBOUND_IP_STATUS_CLASS}>
          <Badge variant="secondary" className="tabular-nums">
            {count.toLocaleString()}
          </Badge>{" "}
          <span>{t("common.inboundIpAllowedRanges", { count })}</span>
        </p>
        <ValidateIPAddress
          check={check}
          ownType={ownType}
          value={address}
          onChange={setAddress}
        />
      </div>
      <InboundIPAffectedBy
        level="workspace"
        entries={workspace}
        href={WORKSPACE_IP_RULES_HREF}
        headingLevel={headingLevel}
      />
      {environment ? (
        <InboundIPAffectedBy
          level="environment"
          entries={environment.entries}
          href={environment.href}
          headingLevel={headingLevel}
        />
      ) : null}
      <OwnRulesHeading ownType={ownType} headingLevel={headingLevel} />
    </div>
  );
}
