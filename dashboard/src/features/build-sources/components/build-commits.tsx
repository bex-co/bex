import { useState } from "react";
import { GitCommitHorizontal, RotateCcw, SearchX, XCircle } from "lucide-react";
import { PanelCenteredState } from "@/common/components/panel-states";
import { Button } from "@/common/components/ui/button";
import {
  Card,
  CardContent,
  CardHeader,
  CardTitle,
} from "@/common/components/ui/card";
import { Input } from "@/common/components/ui/input";
import { Skeleton } from "@/common/components/ui/skeleton";
import { useNow } from "@/common/hooks/use-now";
import { useTranslations } from "@/common/hooks/use-translations";
import { formatTimeAgo } from "@/common/lib/format";
import {
  useLatestCommits,
  type RepoCommit,
} from "@/features/services/hooks/use-repo-commits";

/** How many of the branch's commits a build's Commits shows, as on Render. */
export const BUILD_COMMITS = 25;

/**
 * Render's Commits tab in a Build Source build's drawer (w2/m862, its
 * ArtifactDrawer chunk): the source branch's latest 25 commits, newest first,
 * each linking to the commit, with a search over their SHAs and messages.
 * Read-only, as Render's is. bex's build is a page with sections, so the tab
 * is its last section.
 */
export function BuildCommits({
  buildSourceId,
  branch,
}: {
  buildSourceId: string;
  branch: string;
}) {
  const { t } = useTranslations();
  const { commits, loading, error, unlistable, refetch } = useLatestCommits(
    { kind: "buildSource", id: buildSourceId },
    branch,
    BUILD_COMMITS,
  );

  let body;
  if (commits === undefined && loading) {
    body = <CommitsSkeleton />;
  } else if (commits === undefined) {
    // A repository bex cannot list is the git provider's answer, as is a
    // list the server could not read; anything else went wrong on the way.
    const fromProvider = unlistable || !error;
    body = (
      <PanelCenteredState
        icon={<XCircle aria-hidden="true" />}
        title={t("buildSources.commitsLoadErrorTitle")}
        body={
          fromProvider
            ? t("buildSources.commitsProviderErrorBody", { branch })
            : t("buildSources.commitsLoadErrorBody")
        }
        action={
          <Button type="button" variant="outline" size="sm" onClick={refetch}>
            {t("common.tryAgain")}
          </Button>
        }
      />
    );
  } else if (commits.length === 0) {
    body = (
      <PanelCenteredState
        icon={<GitCommitHorizontal aria-hidden="true" />}
        title={t("buildSources.commitsEmptyTitle")}
        body={t("buildSources.commitsEmptyBody", { branch })}
      />
    );
  } else {
    body = <CommitList commits={commits} />;
  }

  return (
    <Card data-region="build-commits" className="gap-3 py-4">
      <CardHeader className="px-4 py-0">
        <CardTitle as="h3" className="text-sm font-medium">
          {t("buildSources.commitsTitle")}
        </CardTitle>
      </CardHeader>
      <CardContent className="px-4">{body}</CardContent>
    </Card>
  );
}

/** A row's height, which the loading frame's rows keep. */
const ROW = "flex min-h-[3.75rem] flex-col justify-center gap-1 py-3";

function CommitList({ commits }: { commits: RepoCommit[] }) {
  const { t, i18n } = useTranslations();
  const now = useNow();
  const justNow = t("common.justNow");
  const [search, setSearch] = useState("");
  const needle = search.trim().toLowerCase();
  const shown = needle
    ? commits.filter(
        (commit) =>
          commit.id.startsWith(needle) ||
          commit.message.toLowerCase().includes(needle),
      )
    : commits;
  return (
    <div className="flex flex-col gap-4">
      <Input
        type="search"
        aria-label={t("buildSources.commitsSearchPlaceholder")}
        placeholder={t("buildSources.commitsSearchPlaceholder")}
        value={search}
        onChange={(event) => setSearch(event.target.value)}
        autoComplete="off"
        spellCheck={false}
      />
      {shown.length > 0 ? (
        <ul className="flex flex-col divide-y">
          {shown.map((commit) => {
            const firstLine = commit.message.split("\n", 1)[0];
            return (
              <li key={commit.id} className={ROW}>
                <span className="flex min-w-0 items-center gap-2">
                  <a
                    href={commit.url}
                    target="_blank"
                    rel="noreferrer"
                    className="shrink-0 font-mono text-xs underline-offset-2 hover:underline"
                  >
                    {commit.shortId}
                  </a>
                  <span className="truncate text-sm" title={commit.message}>
                    {firstLine}
                  </span>
                </span>
                <span className="text-muted-foreground text-xs">
                  {formatTimeAgo(commit.createdAt, {
                    now,
                    language: i18n.language,
                    justNow,
                  }) ?? "—"}
                </span>
              </li>
            );
          })}
        </ul>
      ) : (
        <PanelCenteredState
          icon={<SearchX aria-hidden="true" />}
          title={t("services.cronRunsNoMatchTitle")}
          body={t("services.cronRunsNoMatchBody")}
          action={
            <Button
              type="button"
              variant="outline"
              size="sm"
              onClick={() => setSearch("")}
            >
              <RotateCcw className="size-3.5" aria-hidden="true" />
              {t("services.cronRunsResetSearch")}
            </Button>
          }
        />
      )}
    </div>
  );
}

/** Render's loading frame: the search and three rows, at the list's sizes. */
function CommitsSkeleton() {
  const { t } = useTranslations();
  return (
    <div
      className="flex flex-col gap-4"
      role="status"
      aria-label={t("buildSources.commitsLoading")}
      aria-busy="true"
    >
      <Skeleton className="h-9 w-full" />
      <div className="flex flex-col divide-y">
        {Array.from({ length: 3 }, (_, i) => (
          <div key={i} className={ROW}>
            <span className="flex items-center gap-2">
              <Skeleton className="h-4 w-14" />
              <Skeleton className="h-4 w-1/2" />
            </span>
            <Skeleton className="h-3 w-20" />
          </div>
        ))}
      </div>
    </div>
  );
}
