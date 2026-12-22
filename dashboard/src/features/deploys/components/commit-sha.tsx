import { ReservedLocalDateTime } from "@/common/components/local-time";
import { isInstant } from "@/common/lib/format";
import { cn } from "@/common/lib/utils/utils";
import { safeHttpHref } from "@/common/lib/external-url";

/**
 * A deploy's commit as Render shows it: the short SHA, linked to its diff on
 * the forge when the repo is browsable, plain text otherwise (an
 * image-backed service). The full SHA is the title. Shared by the Deploys
 * list rows and the deploy page's Source fact.
 */
export function CommitSha({
  commitId,
  url,
  className,
}: {
  commitId: string;
  /** The commit's diff, or null when the repo cannot be browsed. */
  url: string | null;
  className?: string;
}) {
  const short = commitId.slice(0, 7);
  const href = safeHttpHref(url);
  if (!href) {
    return (
      <span className={cn("font-mono", className)} title={commitId}>
        {short}
      </span>
    );
  }
  return (
    <a
      href={href}
      target="_blank"
      rel="noreferrer"
      title={commitId}
      // The ::after grows the tap target to 44px on a touch layout without
      // moving the line.
      className={cn(
        "relative font-mono underline decoration-muted-foreground/60 underline-offset-2 hover:decoration-foreground max-lg:after:absolute max-lg:after:-inset-x-2 max-lg:after:-inset-y-3.5 max-lg:after:content-['']",
        className,
      )}
    >
      {short}
    </a>
  );
}

/**
 * The deploy page's Source fact: the commit, then its time in the viewer's
 * zone (w4/m108 t004) in a box that holds the time's room from the server
 * render on (w1/237). The page's frame lays it out invisibly, so it reserves
 * the lines the ready fact takes.
 */
export function CommitSource({
  commitId,
  url,
  commitCreatedAt,
}: {
  commitId: string;
  url: string | null;
  commitCreatedAt: string | null;
}) {
  if (!isInstant(commitCreatedAt)) {
    return <CommitSha commitId={commitId} url={url} />;
  }
  return (
    <ReservedLocalDateTime
      value={commitCreatedAt}
      className="text-muted-foreground"
      // A real text separator, not a margin (w6/m45 t004): a screen reader
      // and a copied line keep the two apart.
      lead={
        <>
          <CommitSha commitId={commitId} url={url} />
          <span className="text-muted-foreground"> · </span>
        </>
      }
      // The short SHA's own glyphs drawn by CSS, so its room is exactly as
      // wide without repeating its text.
      leadRoom={
        <>
          <span
            className="font-mono before:content-[attr(data-sha)]"
            data-sha={commitId.slice(0, 7)}
          />
          {" · "}
        </>
      }
    />
  );
}
