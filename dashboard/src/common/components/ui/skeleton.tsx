import { cn } from "@/common/lib/utils/utils.ts";

const skeletonClasses =
  "bg-accent animate-pulse rounded-md motion-reduce:animate-none group-data-[skeleton-frame=true]:!animate-none";

function Skeleton({ className, ...props }: React.ComponentProps<"div">) {
  return (
    <div
      data-slot="skeleton"
      className={cn(skeletonClasses, className)}
      {...props}
    />
  );
}

/**
 * A skeleton bar that is phrasing content, so it may sit inside a `<p>`,
 * `<label>` or `<span>`: a `<div>` there is moved out of the paragraph by the
 * HTML parser, so the server's markup no longer matches the client tree and
 * hydration fails (React #418, w4/686). Absolutely positioned, it lays out as a
 * block over its `relative` parent.
 */
function SkeletonSpan({ className, ...props }: React.ComponentProps<"span">) {
  return (
    <span
      data-slot="skeleton"
      className={cn(skeletonClasses, "absolute inset-0", className)}
      {...props}
    />
  );
}

/**
 * Text laid out without its ink, under a bar on each line it takes: the bars
 * wrap as the text does, for a placeholder that must take the lines the value
 * it stands for will (a local time, w1/237). Phrasing content, like
 * SkeletonSpan, and hidden from assistive technology.
 */
function SkeletonText({ className, ...props }: React.ComponentProps<"span">) {
  return (
    <span
      aria-hidden
      data-slot="skeleton"
      className={cn(
        skeletonClasses,
        "box-decoration-clone text-transparent select-none",
        className,
      )}
      {...props}
    />
  );
}

export { Skeleton, SkeletonSpan, SkeletonText };
