import { safeHttpHref } from "@/common/lib/external-url";
import { cn } from "@/common/lib/utils/utils";
import type { RepoCommit } from "@/features/services/hooks/use-repo-commits";

/**
 * A listed commit's short SHA, linked to its page on the forge, or plain text
 * when its URL is not a web address.
 */
export function RepoCommitLink({
  commit,
  className,
}: {
  commit: Pick<RepoCommit, "shortId" | "url">;
  className?: string;
}) {
  const href = safeHttpHref(commit.url);
  if (!href) {
    return (
      <span className={cn("font-mono text-xs", className)}>
        {commit.shortId}
      </span>
    );
  }
  return (
    <a
      href={href}
      target="_blank"
      rel="noreferrer"
      className={cn(
        "font-mono text-xs underline-offset-2 hover:underline",
        className,
      )}
    >
      {commit.shortId}
    </a>
  );
}
