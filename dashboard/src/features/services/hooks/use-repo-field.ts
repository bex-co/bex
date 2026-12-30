import { useCallback, useState } from "react";
import { parseGitHubPage } from "@/common/lib/utils/git-url";
import type { SourceTab } from "@/features/services/components/service-source-picker";
import type { RepoView } from "@/features/services/hooks/use-repos";
import { sameRepo } from "@/features/services/lib/repo";

/** Where a create form's code comes from. */
export interface FormSource {
  tab: SourceTab;
  selectedRepo: RepoView | null;
  gitUrl: string;
}

/** What a field holds, and the repository it holds it for. */
interface Draft<T> {
  /** Empty for a value set before the form had a repository. */
  repo: string;
  value: T;
  /** The customer's own, which nothing the form reads replaces. */
  typed: boolean;
}

/** One per tab: leaving a tab and coming back changes none. */
type Drafts<T> = Partial<Record<SourceTab, Draft<T>>>;

const TABS: SourceTab[] = ["github", "git", "image", "build-source"];

/** The repository a source names; empty while it names none. */
function repoOf({ tab, selectedRepo, gitUrl }: FormSource): string {
  if (tab === "github") return selectedRepo?.cloneUrl ?? "";
  // An image or a Build Source has no repository to follow: what is set beside
  // one stays with its tab.
  if (tab !== "git") return tab;
  const url = gitUrl.trim();
  return sameRepo(url, url) ? url : "";
}

/** The repository a pasted link to one of its branches or folders names. */
function linkedRepo({ tab, gitUrl }: FormSource): string {
  const page = tab === "git" ? parseGitHubPage(gitUrl) : null;
  return page?.file === false ? page.repo : "";
}

function isFor(draft: Draft<unknown>, repo: string): boolean {
  return draft.repo === "" || draft.repo === repo || sameRepo(draft.repo, repo);
}

/** The tab whose draft `tab` uses: its own, or else one set on another tab
 *  before the form had a repository, which the first source takes. */
function holderOf(drafts: Drafts<unknown>, tab: SourceTab): SourceTab {
  if (drafts[tab]) return tab;
  return TABS.find((other) => drafts[other]?.repo === "") ?? tab;
}

/** The draft a source shows. A URL that names no repository, as one being
 *  retyped, still shows the last one's. */
function shownDraft<T>(
  drafts: Drafts<T>,
  tab: SourceTab,
  repo: string,
): Draft<T> | undefined {
  const draft = drafts[holderOf(drafts, tab)];
  return draft && (repo === "" || isFor(draft, repo)) ? draft : undefined;
}

function withDraft<T>(
  drafts: Drafts<T>,
  tab: SourceTab,
  draft: Draft<T> | undefined,
): Drafts<T> {
  return { ...drafts, [holderOf(drafts, tab)]: undefined, [tab]: draft };
}

/**
 * A create form's field, or group of fields, that belongs to the chosen
 * repository. Another repository starts it afresh, as Render's forms do (it
 * keys them by repository), and what was set for this one stays while it does,
 * however its URL is spelled and whichever tab was open in between.
 */
export function useRepoField<T>(
  source: FormSource,
  {
    start,
    linked,
    namedByLink = false,
  }: {
    /** What the field holds until it is set. */
    start: T;
    /** What the page's own address gives for its `gitUrl`. */
    linked?: T;
    /** A pasted link to a branch or folder says what the field holds. */
    namedByLink?: boolean;
  },
) {
  const { tab } = source;
  const repo = repoOf(source);
  const [drafts, setDrafts] = useState<Drafts<T>>(() =>
    linked === undefined
      ? {}
      : { git: { repo: source.gitUrl, value: linked, typed: false } },
  );

  // Adjusted during render (React's "storing information from previous
  // renders"), so no commit shows one repository's value on another.
  const holder = holderOf(drafts, tab);
  const held = drafts[holder];
  const link = linkedRepo(source);
  // A link to a branch or folder starts its own repository afresh as well: the
  // key of Render's forms holds the link's branch too.
  const relinked =
    held !== undefined &&
    link !== "" &&
    (held.repo === "" ? namedByLink : sameRepo(held.repo, link));
  if (held && tab === "github" && repo !== "" && held.repo !== repo) {
    // Picking another repository drops the last one's value for good. A URL
    // only hides it: typing ".git" passes through other repositories' names.
    setDrafts({
      ...drafts,
      [holder]: undefined,
      github: held.repo === "" ? { ...held, repo } : undefined,
    });
  } else if (relinked) {
    setDrafts({ ...drafts, [holder]: undefined });
  }

  /** The customer changed the field, to nothing included. */
  const update = useCallback(
    (next: (value: T) => T) => {
      setDrafts((current) => {
        const draft = shownDraft(current, tab, repo);
        const value = next(draft ? draft.value : start);
        const owner = repo || (draft?.repo ?? "");
        return withDraft(
          current,
          tab,
          owner === "" && value === start
            ? undefined
            : { repo: owner, value, typed: true },
        );
      });
    },
    [tab, repo, start],
  );

  /** The form read a value for a repository of one of the Git tabs. */
  const fill = useCallback(
    (readRepo: string, value: T, gitTab: "github" | "git" = "git") => {
      setDrafts((current) => {
        const own = current[gitTab];
        return own?.typed && isFor(own, readRepo)
          ? current
          : withDraft(current, gitTab, { repo: readRepo, value, typed: false });
      });
    },
    [],
  );

  const shown = shownDraft(drafts, tab, repo);
  return { value: shown ? shown.value : start, update, fill };
}
