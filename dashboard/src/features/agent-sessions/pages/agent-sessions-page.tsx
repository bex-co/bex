import { useRef } from "react";
import { useNavigate } from "@tanstack/react-router";
import { DashboardLayout } from "@/common/components/dashboard-layout";
import { LoadMore } from "@/common/components/load-more";
import { PageFrame, PageHeader } from "@/common/components/page-frame";
import { useTranslations } from "@/common/hooks/use-translations";
import { useAgentSessions } from "@/features/agent-sessions/hooks/use-agent-sessions";
import { NewSessionComposer } from "@/features/agent-sessions/components/new-session-composer";
import { SessionList } from "@/features/agent-sessions/components/session-list";
import {
  SESSION_LIST_HEADING_ROW_CLASS,
  SessionPrStateFilter,
} from "@/features/agent-sessions/components/session-pr-state-filter";
import { agentSessionsPageMode } from "@/features/agent-sessions/lib/client-chunks";
import type { AgentSessionListSearch } from "@/features/agent-sessions/types";

export function AgentSessionsPageContent({
  archived,
  phase,
  tag,
  prState,
}: AgentSessionListSearch) {
  const { t } = useTranslations();
  const listMode =
    agentSessionsPageMode({ archived, phase, tag, prState }) === "list";

  return (
    <DashboardLayout>
      <PageFrame
        header={
          listMode ? <PageHeader title={t("agentSessions.pageTitle")} /> : null
        }
      >
        {listMode ? (
          <SessionListSection
            archived={archived}
            phase={phase}
            tag={tag}
            prState={prState}
          />
        ) : (
          <ComposerSection />
        )}
      </PageFrame>
    </DashboardLayout>
  );
}

function ComposerSection() {
  const { t } = useTranslations();
  return (
    <section
      className="mx-auto w-full max-w-[40rem] space-y-3"
      aria-label={t("agentSessions.taskLabel")}
    >
      {/* The default page has no visible title; give assistive technology the
          one h1 list mode shows (w4/m249). */}
      <h1 className="sr-only">{t("agentSessions.pageTitle")}</h1>
      <NewSessionComposer />
    </section>
  );
}

function SessionListSection({
  archived,
  phase,
  tag,
  prState,
}: AgentSessionListSearch) {
  const { t } = useTranslations();
  const navigate = useNavigate();
  const rows = useRef<HTMLElement>(null);
  const { sessions, loading, error, refetch, loadMore, loadingMore, hasMore } =
    useAgentSessions({
      poll: false,
      archived,
      phases: phase ? [phase] : undefined,
      tag,
      prStates: prState ? [prState] : undefined,
    });

  const heading = tag
    ? t("agentSessions.filterTagged", { tag })
    : archived === "archived"
      ? t("agentSessions.filterArchived")
      : archived === "all"
        ? t("agentSessions.filterAll")
        : t("agentSessions.filterActive");

  return (
    <section className="w-full space-y-3" aria-labelledby="session-list-title">
      {/* One row at every width: the heading truncates rather than wrapping
          the filter onto a second line, so the pending skeleton (which draws
          this row at the same height) never shifts on load. */}
      <div className={SESSION_LIST_HEADING_ROW_CLASS}>
        <h2
          id="session-list-title"
          className="min-w-0 truncate text-base font-semibold"
        >
          {heading}
        </h2>
        <SessionPrStateFilter search={{ archived, phase, tag, prState }} />
      </div>
      <SessionList
        rowsRef={(element) => {
          rows.current = element;
        }}
        sessions={sessions}
        loading={loading}
        error={error}
        archiveFilter={archived}
        phase={phase}
        tag={tag}
        prState={prState}
        onChanged={() => refetch()}
        onRetry={() => void refetch()}
        onClearFilters={() => void navigate({ to: "/agents", search: {} })}
      />
      {hasMore ? (
        <div className="flex justify-center pt-1">
          <LoadMore
            list={rows}
            loading={loadingMore}
            loadingLabel={t("agentSessions.loadingMore")}
            onLoad={loadMore}
          >
            {t("agentSessions.loadMore")}
          </LoadMore>
        </div>
      ) : null}
    </section>
  );
}
