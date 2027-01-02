import { useEffect } from "react";
import { useTranslations } from "@/common/hooks/use-translations";
import { goToField } from "@/common/lib/go-to-field";
import { hasGraphQLErrorCode } from "@/common/lib/graphql-error";
import { isGitHubRepo } from "@/features/services/lib/repo";

/**
 * Whether bex-api refused the repository a form sent: a missing one, or a
 * private one the workspace may not read. Its code does not say which, and no
 * form may either (w3-routine/401).
 */
export function isRepoRefusal(err: unknown): boolean {
  return hasGraphQLErrorCode(err, "REPOSITORY_NOT_ACCESSIBLE");
}

/** What a form sent and bex-api refused. A new object for each refusal: the
 *  same repository refused twice takes the focus twice. */
export interface RefusedRepo {
  repo: string;
}

/**
 * Why bex-api refused the repository of the last submit, in the page's
 * language, while the form still holds that one; else null. It holds no
 * button: the next press asks again, since the workspace may have connected
 * the repository's owner meanwhile.
 *
 * Each refusal goes to what names `errorId` as its reason: the URL field, or
 * the row or Edit button of a repository picked from the list.
 */
export function useRepoRefusal({
  refusedRepo,
  repo,
  errorId,
}: {
  /** Null from the next submit on. */
  refusedRepo: RefusedRepo | null;
  /** What the form would send now. */
  repo: string | null | undefined;
  errorId: string;
}): string | null {
  const { t } = useTranslations();
  useEffect(() => {
    if (!refusedRepo) return;
    goToField(
      document.querySelector<HTMLElement>(`[aria-describedby~="${errorId}"]`),
    );
  }, [refusedRepo, errorId]);
  if (!refusedRepo || refusedRepo.repo !== repo) return null;
  // New Blueprint's words for the same answer.
  return t(
    isGitHubRepo(refusedRepo.repo)
      ? "blueprints.previewRepoNotFoundBody"
      : "services.createPublicRepoNotFound",
  );
}
