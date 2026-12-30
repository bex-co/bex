import { useCallback, useState } from "react";
import { parseGitHubPage } from "@/common/lib/utils/git-url";
import type { SourceTab } from "@/features/services/components/service-source-picker";
import type { RepoView } from "@/features/services/hooks/use-repos";
import { sameRepo } from "@/features/services/lib/repo";

/** What a Branch field holds, and the repository it holds it for. */
interface BranchDraft {
  /** The clone URL; empty for a branch typed before a repository was named. */
  repo: string;
  branch: string;
  /** The customer's own, which nothing the form reads replaces. */
  typed: boolean;
}

function isFor(draft: BranchDraft, repo: string): boolean {
  return draft.repo === "" || draft.repo === repo || sameRepo(draft.repo, repo);
}

/**
 * A create form's Branch, which belongs to the chosen repository
 * (w3-routine/323): another repository starts on its own default branch, as
 * Render's forms do, and a branch typed for this one stays while it does,
 * however its URL is spelled and whichever tab was open in between.
 *
 * A picked repository names its default branch. A Public Git URL names none,
 * so Branch is blank until the form learns one: from a link to a branch, or
 * from the Blueprint's review (`fillBranch`).
 */
export function useSourceBranch({
  tab,
  selectedRepo,
  gitUrl,
  linkedBranch = "",
}: {
  tab: SourceTab;
  selectedRepo: RepoView | null;
  gitUrl: string;
  /** The branch the page's own address gives for its `gitUrl`. */
  linkedBranch?: string;
}) {
  // One per Git tab: leaving a tab and coming back changes neither.
  const [drafts, setDrafts] = useState<{
    github: BranchDraft | null;
    git: BranchDraft | null;
  }>(() => ({
    github: null,
    git: linkedBranch
      ? { repo: gitUrl, branch: linkedBranch, typed: false }
      : null,
  }));

  const gitTab = tab === "github" || tab === "git" ? tab : null;
  const draft = gitTab && drafts[gitTab];
  const defaultBranch =
    tab === "github" ? (selectedRepo?.defaultBranch ?? "") : "";
  const repo =
    tab === "github" ? (selectedRepo?.cloneUrl ?? "") : gitUrl.trim();

  // Adjusted during render (React's "storing information from previous
  // renders"), so no commit shows one repository's branch on another.
  if (draft && tab === "github" && repo !== "" && draft.repo !== repo) {
    // Picking another repository drops the last one's branch for good. A URL
    // only hides it: typing ".git" passes through other repositories' names.
    setDrafts({
      ...drafts,
      github: isFor(draft, repo) ? { ...draft, repo } : null,
    });
  } else if (draft && tab === "git" && parseGitHubPage(repo)?.file === false) {
    // A link to a branch says which one, whatever was there before.
    setDrafts({ ...drafts, git: null });
  }

  /** The customer set Branch, to nothing included. */
  function setBranch(branch: string) {
    if (!gitTab) return;
    // A URL still being typed names no repository.
    const owner = sameRepo(repo, repo) ? repo : "";
    setDrafts((current) => ({
      ...current,
      [gitTab]:
        owner === "" && branch === ""
          ? null
          : { repo: owner, branch, typed: true },
    }));
  }

  /** The form read a branch for the Public Git URL. */
  const fillBranch = useCallback((filledRepo: string, branch: string) => {
    setDrafts((current) =>
      current.git?.typed && isFor(current.git, filledRepo)
        ? current
        : { ...current, git: { repo: filledRepo, branch, typed: false } },
    );
  }, []);

  return {
    branch: draft && isFor(draft, repo) ? draft.branch : defaultBranch,
    setBranch,
    fillBranch,
  };
}
