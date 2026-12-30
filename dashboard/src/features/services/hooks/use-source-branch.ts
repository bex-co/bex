import { useCallback, useState } from "react";
import { type GitHubPage, parseGitHubPage } from "@/common/lib/utils/git-url";
import type { SourceTab } from "@/features/services/components/service-source-picker";
import type { RepoView } from "@/features/services/hooks/use-repos";
import { sameRepo } from "@/features/services/lib/repo";

/** Where a create form's code comes from. */
interface FormSource {
  tab: SourceTab;
  selectedRepo: RepoView | null;
  gitUrl: string;
}

/** What a field holds, and the repository it holds it for. */
interface Draft {
  /** The clone URL; empty for a value typed before a repository was named. */
  repo: string;
  value: string;
  /** The customer's own, which nothing the form reads replaces. */
  typed: boolean;
}

function isFor(draft: Draft, repo: string): boolean {
  return draft.repo === "" || draft.repo === repo || sameRepo(draft.repo, repo);
}

/**
 * A create form's field that belongs to the chosen repository. Another
 * repository starts it afresh, as Render's forms do (it keys them by
 * repository), and a value typed for this one stays while it does, however its
 * URL is spelled and whichever tab was open in between.
 */
function useRepoField(
  { tab, selectedRepo, gitUrl }: FormSource,
  /** What a picked repository gives, and what the page's address gives `gitUrl`. */
  { picked = "", linked = "" }: { picked?: string; linked?: string } = {},
) {
  // One per Git tab: leaving a tab and coming back changes neither.
  const [drafts, setDrafts] = useState<{
    github: Draft | null;
    git: Draft | null;
  }>(() => ({
    github: null,
    git: linked ? { repo: gitUrl, value: linked, typed: false } : null,
  }));

  const gitTab = tab === "github" || tab === "git" ? tab : null;
  const draft = gitTab && drafts[gitTab];
  const repo =
    tab === "github" ? (selectedRepo?.cloneUrl ?? "") : gitUrl.trim();

  // Adjusted during render (React's "storing information from previous
  // renders"), so no commit shows one repository's value on another.
  if (draft && tab === "github" && repo !== "" && draft.repo !== repo) {
    // Picking another repository drops the last one's value for good. A URL
    // only hides it: typing ".git" passes through other repositories' names.
    setDrafts({
      ...drafts,
      github: isFor(draft, repo) ? { ...draft, repo } : null,
    });
  } else if (draft && tab === "git" && parseGitHubPage(repo)?.file === false) {
    // A link to a branch or folder says which, whatever was there before.
    setDrafts({ ...drafts, git: null });
  }

  /** The customer set the field, to nothing included. */
  function set(value: string) {
    if (!gitTab) return;
    // A URL still being typed names no repository.
    const owner = sameRepo(repo, repo) ? repo : "";
    setDrafts((current) => ({
      ...current,
      [gitTab]:
        owner === "" && value === ""
          ? null
          : { repo: owner, value, typed: true },
    }));
  }

  /** The form read a value for the Public Git URL. */
  const fill = useCallback((filledRepo: string, value: string) => {
    setDrafts((current) =>
      current.git?.typed && isFor(current.git, filledRepo)
        ? current
        : { ...current, git: { repo: filledRepo, value, typed: false } },
    );
  }, []);

  const start = tab === "github" ? picked : "";
  return {
    value: draft && isFor(draft, repo) ? draft.value : start,
    set,
    fill,
  };
}

/**
 * A create form's Branch, kept with its repository (w3-routine/323).
 *
 * A picked repository names its default branch. A Public Git URL names none,
 * so Branch is blank until the form learns one: from a link to a branch, or
 * from the Blueprint's review (`fillBranch`).
 */
export function useSourceBranch({
  linkedBranch,
  ...source
}: FormSource & {
  /** The branch the page's own address gives for its `gitUrl`. */
  linkedBranch?: string;
}) {
  const { value, set, fill } = useRepoField(source, {
    picked: source.selectedRepo?.defaultBranch,
    linked: linkedBranch,
  });
  return { branch: value, setBranch: set, fillBranch: fill };
}

/**
 * Branch and Root Directory of a form that builds from its source
 * (w3-routine/329). A folder is the repository's own as much as a branch is:
 * blank until the customer types one or a link names it (`fillFromPage`).
 */
export function useSourceBranchAndFolder(source: FormSource) {
  const { branch, setBranch, fillBranch } = useSourceBranch(source);
  const {
    value: rootDir,
    set: setRootDir,
    fill: fillRootDir,
  } = useRepoField(source);

  function fillFromPage(page: GitHubPage) {
    fillBranch(page.repo, page.branch);
    fillRootDir(page.repo, page.rootDir);
  }

  return { branch, setBranch, rootDir, setRootDir, fillFromPage };
}
