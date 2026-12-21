import { Building2, ChevronRight, ExternalLink, Layers } from "lucide-react";
import { ReservedText } from "@/common/components/reserved-skeleton";
import { Input } from "@/common/components/ui/input";
import { Label } from "@/common/components/ui/label";
import { Skeleton, SkeletonSpan } from "@/common/components/ui/skeleton";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/common/components/ui/table";
import { useTranslations } from "@/common/hooks/use-translations";
import type { InboundIPLevel } from "@/common/lib/ip-allow-list";
import { cn } from "@/common/lib/utils/utils";

// The ready elements' classes, shared with the skeleton so the two keep one
// geometry (a skeleton matches its ready state).
const INBOUND_IP_HEADER_CLASS =
  "flex flex-wrap items-center gap-x-3 gap-y-1 text-sm";
const INBOUND_IP_LABEL_CLASS = "text-xs font-medium text-muted-foreground";
const INBOUND_IP_LINK_CLASS =
  "inline-flex items-center gap-1 rounded-sm font-medium underline-offset-4 hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring [&_svg]:size-3.5 [&_svg]:shrink-0";
export const INBOUND_IP_STATUS_CLASS =
  "flex items-center gap-2 text-sm text-muted-foreground";
export const INBOUND_IP_FIELD_CLASS = "w-80 max-w-full space-y-1.5";
export const INBOUND_IP_SOURCE_HEAD_CLASS = "w-1/3 whitespace-nowrap";
export const INBOUND_IP_ROW_CLASS = "hover:bg-transparent";

/**
 * The element of the view's own headings ("Affected by:", the own-rules
 * heading), one level under the heading of the panel it is mounted in: `h3`
 * directly under a card's `h2`, `h4` inside a panel's `h3` sub-section.
 */
export type InboundIPHeading = "h3" | "h4";

/**
 * The header of an "Affected by:" section: the label, Render's breadcrumb
 * (Workspace, or Workspace › Environment, the edited level a link) and a View
 * rules link that opens where the level is edited in a new tab. With no
 * `href` it is the skeleton's: the same boxes, their ink reserved.
 */
export function AffectedByHeader({
  level,
  href,
  headingId,
  headingLevel: Heading = "h3",
}: {
  level: InboundIPLevel;
  href?: string;
  headingId?: string;
  headingLevel?: InboundIPHeading;
}) {
  const { t } = useTranslations();
  const workspace = (
    <>
      <Building2 aria-hidden="true" />
      {t("common.inboundIpLevelWorkspace")}
    </>
  );
  const environment = (
    <>
      <Layers aria-hidden="true" />
      {t("common.inboundIpLevelEnvironment")}
    </>
  );
  const viewRules = (
    <>
      {t("common.inboundIpViewRules")}
      <ExternalLink aria-hidden="true" />
    </>
  );
  if (!href) {
    return (
      <div className={INBOUND_IP_HEADER_CLASS}>
        <span className={cn(INBOUND_IP_LABEL_CLASS, "relative")}>
          <ReservedText>{t("common.inboundIpAffectedBy")}</ReservedText>
        </span>
        {/* Flex boxes as in the ready header, so the icons sit in line. */}
        <span className={cn(INBOUND_IP_LINK_CLASS, "relative")}>
          <span className="invisible inline-flex items-center gap-1">
            {workspace}
            {level === "environment" ? (
              <>
                <ChevronRight aria-hidden="true" />
                {environment}
              </>
            ) : null}
          </span>
          <SkeletonSpan />
        </span>
        <span className={cn(INBOUND_IP_LINK_CLASS, "relative ml-auto")}>
          <span className="invisible inline-flex items-center gap-1">
            {viewRules}
          </span>
          <SkeletonSpan />
        </span>
      </div>
    );
  }
  return (
    <header className={INBOUND_IP_HEADER_CLASS}>
      <Heading id={headingId} className={INBOUND_IP_LABEL_CLASS}>
        {t("common.inboundIpAffectedBy")}
      </Heading>
      <ol className="flex min-w-0 items-center gap-1 [&_svg]:size-3.5 [&_svg]:shrink-0">
        <li className="flex items-center gap-1">
          {level === "workspace" ? (
            <a href={href} className={INBOUND_IP_LINK_CLASS}>
              {workspace}
            </a>
          ) : (
            <span className="inline-flex items-center gap-1 text-muted-foreground">
              {workspace}
            </span>
          )}
        </li>
        {level === "environment" ? (
          <li className="flex items-center gap-1">
            <ChevronRight
              aria-hidden="true"
              className="text-muted-foreground"
            />
            <a href={href} className={INBOUND_IP_LINK_CLASS}>
              {environment}
            </a>
          </li>
        ) : null}
      </ol>
      <a
        href={href}
        target="_blank"
        rel="noreferrer"
        className={cn(INBOUND_IP_LINK_CLASS, "ml-auto")}
      >
        {viewRules}
      </a>
    </header>
  );
}

/** Render's heading over the resource's own rules ("Web Service Inbound IP Rules"). */
export function OwnRulesHeading({
  ownType,
  reserved = false,
  headingLevel: Heading = "h3",
}: {
  ownType: string;
  reserved?: boolean;
  headingLevel?: InboundIPHeading;
}) {
  const { t } = useTranslations();
  const text = t("common.inboundIpOwnRules", { type: ownType });
  return reserved ? (
    <p className={cn(INBOUND_IP_LABEL_CLASS, "relative w-fit")}>
      <ReservedText>{text}</ReservedText>
    </p>
  ) : (
    <Heading className={INBOUND_IP_LABEL_CLASS}>{text}</Heading>
  );
}

/**
 * A level's section at its ready geometry for Render's seeded allow-all pair
 * (two rows), the list most workspaces and environments read.
 */
function AffectedBySkeleton({ level }: { level: InboundIPLevel }) {
  const { t } = useTranslations();
  return (
    <div className="space-y-2" data-preview="inbound-ip-affected-by">
      <AffectedByHeader level={level} />
      <Table>
        <TableHeader>
          <TableRow className={INBOUND_IP_ROW_CLASS}>
            <TableHead className={INBOUND_IP_SOURCE_HEAD_CLASS}>
              <span className="relative">
                <ReservedText>{t("common.inboundIpSource")}</ReservedText>
              </span>
            </TableHead>
            <TableHead>
              <span className="relative">
                <ReservedText>{t("common.inboundIpDescription")}</ReservedText>
              </span>
            </TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {[0, 1].map((row) => (
            <TableRow key={row} className={INBOUND_IP_ROW_CLASS}>
              <TableCell>
                <Skeleton className="h-5 w-24" />
              </TableCell>
              <TableCell>
                <Skeleton className="h-5 w-32 max-w-full" />
              </TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
    </div>
  );
}

/**
 * `InboundIPLevels` before its levels are read, at the ready view's geometry:
 * the count line, the field (a real disabled input, so it takes the touch
 * height the ready one does) with its message line, the workspace section
 * and, in an environment, the environment's, then the own-rules heading.
 * Static copy is reserved with its own translated text, so it wraps as the
 * ready copy does in every language.
 */
export function InboundIPLevelsSkeleton({
  environment,
  ownType,
}: {
  environment: boolean;
  ownType: string;
}) {
  const { t } = useTranslations();
  return (
    <div
      className="space-y-6"
      inert
      aria-hidden="true"
      data-preview="inbound-ip-levels"
    >
      <div className="space-y-4">
        <div className={INBOUND_IP_STATUS_CLASS}>
          <Skeleton className="h-[22px] w-6 shrink-0 rounded-md" />
          <span className="relative">
            <ReservedText>
              {t("common.inboundIpAllowedRanges", { count: 1 })}
            </ReservedText>
          </span>
        </div>
        <div className={INBOUND_IP_FIELD_CLASS}>
          <Label className="relative w-fit">
            <ReservedText>{t("common.inboundIpValidateLabel")}</ReservedText>
          </Label>
          <Input
            disabled
            aria-label={t("common.inboundIpValidateLabel")}
            placeholder="0.0.0.0"
            className="pr-9 font-mono"
          />
          <p className="relative w-fit text-xs">
            <ReservedText>{t("common.inboundIpCheckEmpty")}</ReservedText>
          </p>
        </div>
      </div>
      <AffectedBySkeleton level="workspace" />
      {environment ? <AffectedBySkeleton level="environment" /> : null}
      <OwnRulesHeading ownType={ownType} reserved />
    </div>
  );
}
