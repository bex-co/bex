import { useId, useState, type ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import { Info } from "lucide-react";
import { useQuery } from "@apollo/client/react";
import { Alert, AlertDescription } from "@/common/components/ui/alert";
import { EmailText } from "@/common/components/email-address";
import { useTranslations } from "@/common/hooks/use-translations";
import { isViewerEmail, useViewerEmail } from "@/common/hooks/use-viewer-email";
import { withNodes } from "@/common/lib/i18n-placeholder";
import { cn } from "@/common/lib/utils/utils";
import {
  BuildSourceBuildDocument,
  DeploysDocument,
  WorkspaceOverlappingDeployPolicyDocument,
} from "@/graphql/definitions";
import { UserAvatar } from "@/features/avatars/components/avatar";
import { useServiceBase } from "@/features/services/lib/service-base";
import type { ServiceView } from "@/features/services/types";
import {
  RESERVED_PORTS,
  deployNotices,
  inProgressDeploysVariables,
  latestDeployVariables,
  noticeReads,
  rebuildLinkedSource,
  reservedPortWarning,
  type DeployNotice,
  type OverlapPolicy,
  type RebuildSource,
} from "../lib/deploy-notices";
import type { DeployUser, DeployView } from "../hooks/use-deploy";
import { DeployFailureReason } from "./deploy-failure-reason";
import { NOTICE_LINK_CLASS } from "./deploy-page-layout";
import { RebuildLinkedNotice } from "./rebuild-linked-notice";

/** bex's pages for the docs Render's Notices link (w1/m659). */
export const TROUBLESHOOT_DOCS_URL =
  "https://bex.co/docs/platform/how-deploys-work#troubleshoot-in-order";
export const HEALTH_CHECK_DOCS_URL =
  "https://bex.co/docs/platform/health-checks";
/** No bex docs page lists the reserved ports; the free plans are priced here. */
export const FREE_PLANS_URL = "https://bex.co/pricing";

const LINK_CLASS = NOTICE_LINK_CLASS;

function ExternalLink({
  href,
  children,
}: {
  href: string;
  children: ReactNode;
}) {
  return (
    <a href={href} target="_blank" rel="noreferrer" className={LINK_CLASS}>
      {children}
    </a>
  );
}

/**
 * The facts the Notices need beyond the deploy itself: a queued deploy's
 * blocker, found in the service's deploys as Render's page finds it, the
 * workspace's Overlapping Deploy Policy, read only by a queued deploy or one a
 * newer deploy canceled, and for a failed deploy of a Build Source's build
 * (w3/177) that build and the service's latest deploy.
 */
function useNoticeFacts(
  serviceId: string,
  deploy: DeployView | null | undefined,
  ownerId: string,
  buildSourceId: string | null,
) {
  const reads = noticeReads(deploy ?? {}, buildSourceId);
  const { data: deploys } = useQuery(DeploysDocument, {
    variables: inProgressDeploysVariables(serviceId),
    fetchPolicy: "cache-and-network",
    errorPolicy: "all",
    skip: !reads.blocker,
  });
  const { data: workspace } = useQuery(
    WorkspaceOverlappingDeployPolicyDocument,
    {
      variables: { id: ownerId },
      errorPolicy: "all",
      skip: !ownerId || !reads.policy,
    },
  );
  // The read asks for in-progress deploys only, so the first other one is
  // the deploy this one waits behind.
  const inProgress = deploys?.deploys?.find(
    (d) => !!d?.id && d.id !== deploy?.id,
  );
  const saved = workspace?.workspace?.overlappingDeployPolicy;
  const policy: OverlapPolicy =
    saved === "wait" || saved === "override" ? saved : null;
  // The service's header polls this same read, so the notice follows its
  // cache entry instead of polling beside it.
  const { data: latest } = useQuery(DeploysDocument, {
    variables: latestDeployVariables(serviceId),
    fetchPolicy: "cache-first",
    errorPolicy: "all",
    skip: !reads.rebuild,
  });
  // A build of another Build Source is not found in this one. Read again on
  // mount: the cache may hold the build from while it still ran.
  const { data: built } = useQuery(BuildSourceBuildDocument, {
    variables: {
      buildSourceId: buildSourceId ?? "",
      id: deploy?.buildId ?? "",
    },
    fetchPolicy: "cache-and-network",
    errorPolicy: "all",
    skip: !reads.rebuild,
  });
  const build = built?.build;
  return {
    inProgressDeployId: inProgress?.id ?? null,
    policy,
    latestDeployId: latest?.deploys?.find((d) => !!d?.id)?.id ?? null,
    build: build
      ? {
          buildSourceId: build.buildSourceId ?? "",
          status: build.buildRun?.status ?? "",
        }
      : null,
  };
}

/** The Rebuild and deploy entry's dialog, as the Notices hold it. */
interface RebuildDialog {
  ownerId: string | null;
  open: boolean;
  onOpen: () => void;
  onClose: () => void;
}

/**
 * The Build Source the Notices offer to rebuild, and its dialog's state. Once
 * the dialog is open the entry stays for as long as it is, as Render's does:
 * the run opens this service's next deploy, after which this one is no longer
 * its latest, while the dialog still has each service's result to show.
 */
function useRebuildLinked(
  deployId: string | undefined,
  live: RebuildSource | null,
) {
  const [opened, setOpened] = useState<{
    deployId: string;
    source: RebuildSource;
  } | null>(null);
  const held =
    opened !== null && opened.deployId === deployId ? opened.source : null;
  const source = live ?? held;
  return {
    source,
    open: held !== null,
    onOpen: () => {
      if (deployId && source) setOpened({ deployId, source });
    },
    onClose: () => setOpened(null),
  };
}

export interface DeployNoticesProps {
  serviceId: string;
  deploy: DeployView | null | undefined;
  service: ServiceView | null | undefined;
  /** The service's workspace, whose Overlapping Deploy Policy is read. */
  ownerId?: string | null;
  /** The Build Source the service builds from, as the page's header reads
   *  it; null while unread and for a service with none. */
  buildSource?: RebuildSource | null;
}

/**
 * The deploy page's Notices (w1/m659): Render's list under the deploy header
 * that says why the deploy looks the way it does, in Render's order and words,
 * then Render's free-plan reserved-port warning. Nothing renders while the
 * deploy loads or when there is nothing to say, as Render hides an empty
 * list's heading.
 */
export function DeployNotices({
  serviceId,
  deploy,
  service,
  ownerId,
  buildSource,
}: DeployNoticesProps) {
  const serviceBuildSourceId = service?.buildSourceId ?? null;
  const { latestDeployId, build, ...facts } = useNoticeFacts(
    serviceId,
    deploy,
    ownerId ?? "",
    serviceBuildSourceId,
  );
  const rebuild = useRebuildLinked(
    deploy?.id,
    deploy
      ? rebuildLinkedSource(deploy, {
          serviceBuildSourceId,
          build,
          latestDeployId,
          source: buildSource,
        })
      : null,
  );
  if (!deploy) return null;
  const notices = deployNotices(deploy, {
    healthCheckPath: service?.healthCheckPath,
    port: service?.port,
    ...facts,
    rebuildSource: rebuild.source,
  });
  const reserved = reservedPortWarning(deploy, service?.plan);
  if (notices.length === 0 && reserved === null) return null;
  return (
    <div className="space-y-6">
      {notices.length > 0 ? (
        <NoticesList
          serviceId={serviceId}
          deploy={deploy}
          notices={notices}
          rebuild={{
            ownerId: ownerId ?? null,
            open: rebuild.open,
            onOpen: rebuild.onOpen,
            onClose: rebuild.onClose,
          }}
        />
      ) : null}
      {reserved !== null ? <ReservedPortWarning port={reserved} /> : null}
    </div>
  );
}

function NoticesList({
  serviceId,
  deploy,
  notices,
  rebuild,
}: {
  serviceId: string;
  deploy: DeployView;
  notices: DeployNotice[];
  rebuild: RebuildDialog;
}) {
  const { t } = useTranslations();
  const titleId = useId();
  return (
    <section
      aria-labelledby={titleId}
      className="overflow-hidden rounded-md border bg-card"
    >
      {/* Render's small-caps heading band; CJK has no capitals to carry. */}
      <h2
        id={titleId}
        className="border-b bg-muted/50 px-4 py-2.5 text-[11px] leading-4 font-medium tracking-wider text-muted-foreground uppercase [&:is(:lang(zh),:lang(ja),:lang(ko))]:text-xs [&:is(:lang(zh),:lang(ja),:lang(ko))]:tracking-normal"
      >
        {t("deploys.noticesTitle")}
      </h2>
      <ul className="divide-y">
        {notices.map((notice) => (
          <li
            key={notice.kind}
            className="space-y-1 px-4 py-2.5 text-sm leading-5 break-words text-muted-foreground"
          >
            <NoticeText
              serviceId={serviceId}
              deploy={deploy}
              notice={notice}
              rebuild={rebuild}
            />
          </li>
        ))}
      </ul>
    </section>
  );
}

function NoticeText({
  serviceId,
  deploy,
  notice,
  rebuild,
}: {
  serviceId: string;
  deploy: DeployView;
  notice: DeployNotice;
  rebuild: RebuildDialog;
}) {
  const { t } = useTranslations();
  const base = useServiceBase();
  const deployLink = (deployId: string, label: ReactNode) => (
    <Link
      to={`${base}/$serviceId/deploys/$deployId` as const}
      params={{ serviceId, deployId }}
      className={LINK_CLASS}
    >
      {label}
    </Link>
  );
  // Render's policy sentence follows its notice; here it is a line of its
  // own, so no language has to join two sentences with a period.
  const policy = (
    key: "deploys.noticeCancelPolicy" | "deploys.noticeQueuePolicy",
  ) => (
    <p>
      {withNodes(
        {
          policy: (
            <Link
              to="/workspace/settings"
              hash="overlapping-deploy-policy"
              className={LINK_CLASS}
            >
              {t("deploys.noticePolicyLink")}
            </Link>
          ),
        },
        (values) => t(key, values),
      )}
    </p>
  );

  switch (notice.kind) {
    case "failure":
      return (
        <>
          <DeployFailureReason
            reason={deploy.failureReason}
            template={deploy.failureReasonTemplate}
            className="text-sm leading-5"
          />
          {notice.troubleshoot ? (
            <p>
              {withNodes(
                {
                  link: (
                    <ExternalLink href={TROUBLESHOOT_DOCS_URL}>
                      {t("deploys.noticeTroubleshootLink")}
                    </ExternalLink>
                  ),
                },
                (values) => t("deploys.noticeTroubleshoot", values),
              )}
            </p>
          ) : null}
        </>
      );
    case "rebuildLinked":
      return (
        <RebuildLinkedNotice
          serviceId={serviceId}
          source={notice.source}
          {...rebuild}
        />
      );
    case "buildCacheCleared":
      return <p>{t("deploys.noticeBuildCacheCleared")}</p>;
    case "freePlan":
      return <p>{t("deploys.noticeFreePlan")}</p>;
    case "maintenance":
      return <p>{t("deploys.noticeMaintenance")}</p>;
    case "rolledBackTo":
      return (
        <p>
          {withNodes(
            {
              deploy: (
                <span className="font-mono">
                  {deployLink(notice.deployId, notice.deployId)}
                </span>
              ),
            },
            (values) => t("deploys.noticeRolledBackTo", values),
          )}
        </p>
      );
    case "buildGone":
      return <p>{t("deploys.noticeBuildGone")}</p>;
    case "settingsGone":
      return <p>{t("deploys.noticeSettingsGone")}</p>;
    case "syncedFrom":
      return (
        <p>
          {withNodes(
            {
              blueprint: (
                <Link
                  to="/blueprints/$blueprintId"
                  params={{ blueprintId: notice.blueprintId }}
                  className={cn(LINK_CLASS, "font-mono")}
                >
                  {notice.blueprintId}
                </Link>
              ),
            },
            (values) => t("deploys.noticeSyncedFrom", values),
          )}
        </p>
      );
    case "canceledBy":
      return <CanceledBy user={notice.user} viaApi={notice.viaApi} />;
    case "cancel":
      return (
        <>
          <DeployFailureReason
            reason={deploy.cancelReason}
            template={deploy.cancelReasonTemplate}
            tone="neutral"
            className="text-sm leading-5"
          />
          {notice.policyLink ? policy("deploys.noticeCancelPolicy") : null}
        </>
      );
    case "queued":
      return (
        <>
          <p>
            {withNodes(
              {
                deploy: deployLink(
                  notice.deployId,
                  t("deploys.noticeAnotherDeploy"),
                ),
              },
              (values) => t("deploys.noticeInProgress", values),
            )}
          </p>
          {notice.policyLink ? policy("deploys.noticeQueuePolicy") : null}
        </>
      );
    case "healthCheck": {
      const key = notice.timedOut
        ? notice.address
          ? "deploys.noticeHealthTimedOutAt"
          : "deploys.noticeHealthTimedOut"
        : notice.address
          ? "deploys.noticeHealthWaitingAt"
          : "deploys.noticeHealthWaiting";
      return (
        <p>
          {withNodes(
            {
              link: (
                <ExternalLink href={HEALTH_CHECK_DOCS_URL}>
                  {t("deploys.noticeHealthLink")}
                </ExternalLink>
              ),
              address: (
                <code className="rounded bg-muted px-1 py-0.5 font-mono text-xs break-all text-foreground">
                  {notice.address}
                </code>
              ),
            },
            (values) => t(key, values),
          )}
        </p>
      );
    }
    case "stall":
      return (
        <DeployFailureReason
          reason={deploy.stallReason}
          template={deploy.stallReasonTemplate}
          tone="neutral"
          className="text-sm leading-5"
        />
      );
  }
}

/**
 * Render's cancel entry for a deploy a person canceled (w1/m762,
 * CancelReasonText): "Canceled by you" to that person; to anyone else
 * "Canceled by", their avatar at `small` (20 px) and their email, which
 * truncates with itself as its title; then "via API" when an API key asked.
 * The line wraps as Render's `flex flex-wrap items-center gap-x-1` does, and
 * the avatar keeps its circle whichever image answers, so the entry keeps
 * its height.
 */
export function CanceledBy({ user, viaApi }: { user: DeployUser; viaApi: boolean }) {
  const { t } = useTranslations();
  const viewerEmail = useViewerEmail();
  if (isViewerEmail(user.email, viewerEmail)) {
    return (
      <p>
        {t(
          viaApi
            ? "deploys.noticeCanceledByYouViaApi"
            : "deploys.noticeCanceledByYou",
        )}
      </p>
    );
  }
  return (
    <p className="flex flex-wrap items-center gap-x-1">
      {withNodes(
        {
          user: (
            <span
              className="inline-flex max-w-full min-w-0 items-center gap-x-1"
              data-testid="deploy-canceled-by-user"
            >
              <UserAvatar
                email={user.email}
                imageURL={user.avatarURL}
                size="small"
              />
              <EmailText className="truncate" title={user.email}>
                {user.email}
              </EmailText>
            </span>
          ),
        },
        (values) =>
          t(
            viaApi
              ? "deploys.noticeCanceledByViaApi"
              : "deploys.noticeCanceledBy",
            values,
          ),
      )}
    </p>
  );
}

/**
 * Render's free-plan banner for an instance serving HTTP on a reserved port
 * (w1/m659), between the Notices and the log.
 */
function ReservedPortWarning({ port }: { port: number }) {
  const { t } = useTranslations();
  return (
    <Alert role="note" data-testid="deploy-reserved-port-warning">
      <Info aria-hidden />
      <AlertDescription className="text-foreground">
        <p>
          {withNodes(
            {
              link: (
                <ExternalLink href={FREE_PLANS_URL}>
                  {t("deploys.reservedPortWarningLink")}
                </ExternalLink>
              ),
            },
            (values) =>
              t("deploys.reservedPortWarning", {
                ...values,
                port: String(port),
                ports: RESERVED_PORTS.join(", "),
              }),
          )}
        </p>
      </AlertDescription>
    </Alert>
  );
}
