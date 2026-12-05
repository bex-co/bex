import type { ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import { CircleAlert, PauseCircle } from "lucide-react";
import { Button } from "@/common/components/ui/button";
import { Skeleton } from "@/common/components/ui/skeleton.tsx";
import {
  ReservedButton,
  ReservedText,
} from "@/common/components/reserved-skeleton";
import { useTranslations } from "@/common/hooks/use-translations";
import {
  aroundPlaceholder,
  PLACEHOLDER_SENTINEL,
} from "@/common/lib/i18n-placeholder";
import { cn } from "@/common/lib/utils/utils";
import { INLINE_NOTICE_CLASS } from "@/features/services/lib/inline-notice";
import { ResumeServiceButton } from "@/features/services/components/resume-service-button";
import { computePlanLink } from "@/features/services/lib/compute-page";
import type { ProtectedActionResult } from "@/features/services/lib/protected-confirmation";
import {
  deriveServiceType,
  isCronType,
  SERVICE_TYPE_LABEL,
} from "@/features/services/lib/service-type";
import {
  suspendedNoticeKind,
  type SuspendedNoticeKind,
} from "@/features/services/lib/status";
import type { LifecycleAction, ServiceView } from "@/features/services/types";
import { useWorkspace } from "@/features/workspaces/context/hooks";
import type { en } from "@/i18n";

type Key = keyof typeof en;

/** Render's inline banner: a title, "You are not billed for suspended
 *  services." and Resume service (`Fr`, and its fallbacks). */
const INLINE_TITLE = {
  byPlatform: "services.suspendedNoticeByPlatform",
  byYou: "services.suspendedNoticeByYou",
  manual: "services.suspendedNoticeManual",
  unknown: "services.suspendedNoticeTitle",
} as const satisfies Partial<Record<SuspendedNoticeKind, Key>>;

/** Render's stacked banners, a title over its own message and actions in
 *  place of the not-billed line (`Lr`, w3/125). `upgradesPlan` marks the Free
 *  plan's banners, whose one action is Upgrade compute plan: a paid plan is
 *  what lifts them. */
const STACKED = {
  crashLoop: {
    critical: true,
    upgradesPlan: false,
    title: "services.suspendedNoticeCrashLoop",
    body: "services.suspendedNoticeCrashLoopBody",
  },
  freeUsage: {
    critical: true,
    upgradesPlan: true,
    title: "services.suspendedNoticeFreeUsage",
    body: "services.suspendedNoticeFreeUsageBody",
  },
  highEgress: {
    critical: true,
    upgradesPlan: true,
    title: "services.suspendedNoticeHighEgress",
    body: "services.suspendedNoticeHighEgressBody",
  },
  bandwidth: {
    critical: false,
    upgradesPlan: false,
    title: "services.suspendedNoticeBandwidth",
    body: "services.suspendedNoticeBandwidthBody",
  },
} as const satisfies Partial<
  Record<
    SuspendedNoticeKind,
    { critical: boolean; upgradesPlan: boolean; title: Key; body: Key }
  >
>;

type StackedKind = keyof typeof STACKED;

function isStacked(kind: SuspendedNoticeKind): kind is StackedKind {
  return kind in STACKED;
}

/** A stacked banner's box: Render's critical status for a crash loop, the
 *  free usage limit and high egress, its informative one for the bandwidth. */
function stackedClass(kind: StackedKind) {
  return cn(
    "flex gap-2 rounded-md border px-3 py-2.5 text-sm",
    STACKED[kind].critical
      ? "border-destructive/30 bg-destructive/5"
      : "bg-muted/40",
  );
}

const STACKED_TEXT_CLASS = "min-w-0 flex-1 space-y-1";
const STACKED_ACTIONS_CLASS = "flex flex-wrap gap-2 pt-1";

/** Where bex's docs say what Clear build cache & deploy does, Render's
 *  `/deploys#manual-deploys`. */
const CLEAR_CACHE_DOCS_URL =
  "https://bex.co/docs/platform/how-deploys-work#build-cache";

/** The crash-loop message's words around its link, and the link's. */
function useCrashLoopMessage() {
  const { t } = useTranslations();
  const [before, after] = aroundPlaceholder(
    t("services.suspendedNoticeCrashLoopBody", { link: PLACEHOLDER_SENTINEL }),
  );
  return { before, after, link: t("services.deployMenuClearCache") };
}

/** "Resume Web Service": Render's crash-loop banner names the type. */
function useResumeTypeLabel(type: string | null | undefined) {
  const { t } = useTranslations();
  return t("services.suspendedNoticeResumeType", {
    type: t(SERVICE_TYPE_LABEL[deriveServiceType(type ?? "")]),
  });
}

/**
 * Render's notice under a suspended service's facts, which stands in for the
 * header's actions while it is suspended, on every type (w3/m555, w3/107),
 * chosen as Render's `Lr` chooses it (w3/125):
 *
 * - its owner's (titled in the current workspace's plan's words, w3/m643)
 *   and the fallbacks: the title, that a suspended service is not billed,
 *   and Resume service;
 * - a crash loop: Render's message on the logs, View Service Logs and Resume
 *   `<type>`;
 * - spent Free instance hours: "Free usage limit reached" and Upgrade compute
 *   plan;
 * - a Free web service's high service-initiated traffic: "Service suspended"
 *   and Upgrade compute plan (w5/m777);
 * - included bandwidth: Render's bandwidth banner, with no action.
 *
 * Every Resume is gated by the server's `resume` decision.
 */
export function ServiceSuspendedNotice({
  service,
  pending,
  onRun,
}: {
  service: ServiceView;
  pending: LifecycleAction | null;
  onRun?: (
    action: LifecycleAction,
    service: ServiceView,
    confirmation?: string,
  ) => Promise<ProtectedActionResult>;
}) {
  const { t } = useTranslations();
  const { currentWorkspace } = useWorkspace();
  const crashLoop = useCrashLoopMessage();
  const resumeType = useResumeTypeLabel(service.type);
  const kind = suspendedNoticeKind(service, currentWorkspace?.plan);

  if (!isStacked(kind)) {
    return (
      <div
        role="status"
        data-suspended-notice={kind}
        className={INLINE_NOTICE_CLASS}
      >
        <PauseCircle
          aria-hidden="true"
          className="text-muted-foreground size-4 shrink-0"
        />
        <span className="font-medium">{t(INLINE_TITLE[kind])}</span>{" "}
        <span className="text-muted-foreground">
          {t("services.suspendedNoticeBody")}
        </span>{" "}
        {onRun ? (
          <ResumeServiceButton
            service={service}
            pending={pending}
            onRun={onRun}
            size="sm"
            variant="link"
            label={t("services.suspendedNoticeResume")}
            className="h-8 px-0"
          />
        ) : null}
      </div>
    );
  }

  let message: ReactNode = t(STACKED[kind].body);
  let actions: ReactNode = null;
  if (kind === "crashLoop") {
    message = (
      <>
        {crashLoop.before}
        <a
          href={CLEAR_CACHE_DOCS_URL}
          target="_blank"
          rel="noreferrer"
          className="text-foreground font-medium underline underline-offset-4 hover:text-primary"
        >
          {crashLoop.link}
        </a>
        {crashLoop.after}
      </>
    );
    actions = (
      <>
        <Button asChild size="sm" variant="outline">
          <Link
            to="/services/$serviceId/logs"
            params={{ serviceId: service.id }}
          >
            {t("services.suspendedNoticeViewLogs")}
          </Link>
        </Button>
        {onRun ? (
          <ResumeServiceButton
            service={service}
            pending={pending}
            onRun={onRun}
            size="sm"
            variant="outline"
            label={resumeType}
          />
        ) : null}
      </>
    );
  } else if (STACKED[kind].upgradesPlan) {
    actions = (
      <Button asChild size="sm" variant="outline">
        <Link
          {...computePlanLink(isCronType(service.type))}
          params={{ serviceId: service.id }}
        >
          {t("services.suspendedNoticeUpgradePlan")}
        </Link>
      </Button>
    );
  }
  return (
    <div
      role="status"
      data-suspended-notice={kind}
      className={stackedClass(kind)}
    >
      <StackedIcon kind={kind} />
      <div className={STACKED_TEXT_CLASS}>
        <p className="font-medium">{t(STACKED[kind].title)}</p>
        <p className="text-muted-foreground">{message}</p>
        {actions ? (
          <div className={STACKED_ACTIONS_CLASS}>{actions}</div>
        ) : null}
      </div>
    </div>
  );
}

function StackedIcon({ kind }: { kind: StackedKind }) {
  return STACKED[kind].critical ? (
    <CircleAlert
      aria-hidden="true"
      className="text-destructive mt-0.5 size-4 shrink-0"
    />
  ) : (
    <PauseCircle
      aria-hidden="true"
      className="text-muted-foreground mt-0.5 size-4 shrink-0"
    />
  );
}

/**
 * The notice's loading frame: the ready notice's box with its words laid out
 * invisibly, its actions' own boxes included, so it wraps where the ready one
 * does in every language (w3/107, w3/125). `type` is the service's wire
 * type, which a crash loop's Resume names.
 */
export function ServiceSuspendedNoticeSkeleton({
  kind,
  type,
}: {
  kind: SuspendedNoticeKind;
  type?: string | null;
}) {
  const { t } = useTranslations();
  const crashLoop = useCrashLoopMessage();
  const resumeType = useResumeTypeLabel(type);

  if (!isStacked(kind)) {
    return (
      <div
        data-skeleton-item="suspended-notice"
        className={INLINE_NOTICE_CLASS}
      >
        <Skeleton className="size-4 shrink-0 rounded-full" />
        <span className="relative font-medium">
          <ReservedText>{t(INLINE_TITLE[kind])}</ReservedText>
        </span>{" "}
        <span className="relative">
          <ReservedText>{t("services.suspendedNoticeBody")}</ReservedText>
        </span>{" "}
        <span
          data-touch-spacer=""
          className="relative inline-flex h-8 items-center"
        >
          <ReservedText>{t("services.suspendedNoticeResume")}</ReservedText>
        </span>
      </div>
    );
  }

  const actions =
    kind === "crashLoop"
      ? [t("services.suspendedNoticeViewLogs"), resumeType]
      : STACKED[kind].upgradesPlan
        ? [t("services.suspendedNoticeUpgradePlan")]
        : [];
  return (
    <div data-skeleton-item="suspended-notice" className={stackedClass(kind)}>
      <Skeleton className="mt-0.5 size-4 shrink-0 rounded-full" />
      <div className={STACKED_TEXT_CLASS}>
        <p className="relative font-medium">
          <ReservedText>{t(STACKED[kind].title)}</ReservedText>
        </p>
        <p className="text-muted-foreground relative">
          <ReservedText>
            {kind === "crashLoop" ? (
              <>
                {crashLoop.before}
                <span className="font-medium">{crashLoop.link}</span>
                {crashLoop.after}
              </>
            ) : (
              t(STACKED[kind].body)
            )}
          </ReservedText>
        </p>
        {actions.length > 0 ? (
          <div className={STACKED_ACTIONS_CLASS}>
            {actions.map((label) => (
              <ReservedButton
                key={label}
                variant="outline"
                size="sm"
                data-touch-spacer=""
              >
                {label}
              </ReservedButton>
            ))}
          </div>
        ) : null}
      </div>
    </div>
  );
}
