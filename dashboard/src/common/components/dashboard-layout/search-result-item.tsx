import type { ComponentProps, ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import type { LucideIcon } from "lucide-react";
import { CommandItem } from "@/common/components/ui/command";
import { RelativeAge } from "@/common/components/relative-time";

/** Where a result leads: a page of the dashboard, or a docs page, which opens
 *  in a new tab. */
export type ResultTarget =
  | { to: string; params?: Record<string, string>; hash?: string }
  | { href: string };

/** The link to `target`. A docs page opens in a new tab. */
export function ResultLink({
  target,
  onOpen,
  onOpenHere,
  children,
  ...props
}: Omit<ComponentProps<"a">, "target" | "href" | "onClick"> & {
  target: ResultTarget;
  /** It opens, in this tab or another. */
  onOpen: () => void;
  /** It opens in this tab. A modified click, a middle click or a docs page
   *  opens another and leaves the search as it is, as on Render. */
  onOpenHere: () => void;
}) {
  if ("href" in target) {
    return (
      <a
        {...props}
        href={target.href}
        target="_blank"
        rel="noopener noreferrer"
        onClick={onOpen}
      >
        {children}
      </a>
    );
  }
  return (
    <Link
      {...props}
      {...target}
      // The pointer crosses many rows on its way to one, and each would
      // run its route's loaders.
      preload={false}
      // "/" is otherwise the current page everywhere.
      activeOptions={{ exact: true, includeHash: true }}
      onClick={(event) => {
        onOpen();
        if (!(event.metaKey || event.ctrlKey || event.shiftKey || event.altKey))
          onOpenHere();
      }}
    >
      {children}
    </Link>
  );
}

/**
 * One result, which is the link itself: Render nests its link in the option,
 * which leaves a control inside a control (axe's `nested-interactive`).
 *
 * It has no `onSelect`. The router's own click navigates, and cmdk's would
 * navigate a second time. Enter reaches it as a click (`Command`).
 */
export function SearchResultItem({
  value,
  className,
  ...link
}: Pick<
  ComponentProps<typeof ResultLink>,
  "target" | "onOpen" | "onOpenHere" | "children"
> & {
  value: string;
  className?: string;
}) {
  return (
    <CommandItem asChild value={value} className={className}>
      <ResultLink
        {...link}
        // The search field keeps focus; the arrow keys move the selection.
        tabIndex={-1}
        onMouseDown={(event) => event.preventDefault()}
      />
    </CommandItem>
  );
}

/** What a resource's row shows. A part it has none of, or that is not read
 *  yet, is left out and stays blank. */
export interface ResultRow {
  icon: LucideIcon;
  name: string;
  /** What it is called here when that is more than the name it is found by:
   *  an environment's "project / environment". */
  label?: string;
  /** The original name of a renamed service, which it still answers to. */
  aka?: string;
  kind: string;
  /** Where it lives, or how much a project holds. */
  place?: string;
  /** When it last changed, or what to say when it never did. */
  changedAt: string | null | undefined;
  neverChanged?: string;
  status?: ReactNode;
}

/**
 * The row: name, kind, place, time and status in columns. Up to 768px it is
 * two lines, name and status above the rest, as on Render. The name gives way
 * first. Real spaces keep the parts apart in the accessible name (w21/018).
 */
export function ResourceResult({
  icon: Icon,
  name,
  label = name,
  aka,
  kind,
  place,
  changedAt,
  neverChanged,
  status,
}: ResultRow) {
  return (
    <>
      <Icon />
      <span className="grid min-w-0 flex-1 grid-cols-[minmax(0,1fr)_auto] items-center gap-x-3 gap-y-1 min-[769px]:grid-cols-[minmax(0,1fr)_7.5rem_10rem_3.5rem_11rem]">
        <span className="truncate" title={label}>
          {label}
          {aka ? (
            <>
              {" "}
              <span className="ml-1 text-xs text-muted-foreground">{aka}</span>
            </>
          ) : null}
        </span>{" "}
        <span className="col-span-2 row-start-2 flex min-w-0 gap-x-3 text-xs text-muted-foreground min-[769px]:contents">
          <span className="shrink-0 min-[769px]:truncate">{kind}</span>{" "}
          <span
            title={place}
            className="min-w-0 truncate empty:hidden min-[769px]:empty:block"
          >
            {place}
          </span>{" "}
          <span className="shrink-0 empty:hidden min-[769px]:empty:block">
            <RelativeAge value={changedAt} fallback={neverChanged ?? null} />
          </span>
        </span>{" "}
        <span className="col-start-2 row-start-1 flex justify-end text-xs min-[769px]:col-start-auto min-[769px]:row-start-auto [&_svg]:size-4!">
          {status}
        </span>
      </span>
    </>
  );
}
