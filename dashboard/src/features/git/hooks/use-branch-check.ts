import { useCallback, useState } from "react";
import { useTranslations } from "@/common/hooks/use-translations";
import { useBranchLookup } from "@/features/git/hooks/use-branch-lookup";

/** The repository and branch a form is about to save. */
export interface BranchTarget {
  repo: string;
  branch: string;
}

/** A branch a form refused to save, and why. */
interface BranchRefusal extends BranchTarget {
  status: "missing" | "failed";
}

/**
 * A Branch field's save check (w2/m863) for the branch the form now holds,
 * null when there is none to check. `check` looks it up and resolves to the
 * name to save (the repository's spelling, or the typed name when the
 * repository cannot be read), or to null when the field now says why it
 * cannot. Render's sentence (`error`) shows while the field still holds the
 * refused repository and branch. `held` is for a form that turns its button off
 * then: a branch the repository lacks, while a failed lookup can be tried again.
 */
export function useBranchCheck(target: BranchTarget | null) {
  const { t } = useTranslations();
  const { checkBranch } = useBranchLookup();
  const [refusal, setRefusal] = useState<BranchRefusal | null>(null);
  const [checking, setChecking] = useState(false);
  const repo = target?.repo;
  const branch = target?.branch;

  const check = useCallback(
    async (listed?: readonly string[]): Promise<string | null> => {
      if (repo === undefined || branch === undefined) return null;
      setChecking(true);
      try {
        const answer = await checkBranch(repo, branch, listed);
        if (answer.status === "missing" || answer.status === "failed") {
          setRefusal({ repo, branch, status: answer.status });
          return null;
        }
        setRefusal(null);
        return answer.status === "found" ? answer.name : branch;
      } finally {
        setChecking(false);
      }
    },
    [checkBranch, repo, branch],
  );

  const refused =
    refusal !== null && refusal.repo === repo && refusal.branch === branch
      ? refusal.status
      : null;

  return {
    check,
    checking,
    error:
      refused === null
        ? null
        : t(
            refused === "missing"
              ? "git.branchNotFound"
              : "git.branchLookupFailed",
          ),
    held: refused === "missing",
    reset: () => setRefusal(null),
  };
}
