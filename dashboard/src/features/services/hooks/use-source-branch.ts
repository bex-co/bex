import type { GitHubPage } from "@/common/lib/utils/git-url";
import {
  useRepoField,
  type FormSource,
} from "@/features/services/hooks/use-repo-field";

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
  const { value, update, fill } = useRepoField(source, {
    start:
      (source.tab === "github" && source.selectedRepo?.defaultBranch) || "",
    linked: linkedBranch || undefined,
    namedByLink: true,
  });
  return {
    branch: value,
    setBranch: (branch: string) => update(() => branch),
    fillBranch: fill,
  };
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
    update: updateRootDir,
    fill: fillRootDir,
  } = useRepoField(source, { start: "", namedByLink: true });

  function fillFromPage(page: GitHubPage) {
    fillBranch(page.repo, page.branch);
    fillRootDir(page.repo, page.rootDir);
  }

  return {
    branch,
    setBranch,
    rootDir,
    setRootDir: (folder: string) => updateRootDir(() => folder),
    fillFromPage,
  };
}
