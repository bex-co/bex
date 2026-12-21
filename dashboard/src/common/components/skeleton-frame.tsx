import type * as React from "react";
import { cn } from "@/common/lib/utils/utils";

/**
 * Shared pending-frame wrapper and region marker for route skeletons.
 * A leaf module, so a skeleton outside `route-skeletons.tsx` (such as
 * `auth-route-skeletons.tsx`) draws its frame without importing every route's
 * skeleton.
 */
export function PendingFrame({
  route,
  className,
  children,
}: {
  route: string;
  className?: string;
  children: React.ReactNode;
}) {
  return (
    <div
      aria-hidden="true"
      data-skeleton-frame="true"
      data-route-skeleton={route}
      className={cn(
        "group animate-pulse motion-reduce:animate-none",
        className,
      )}
    >
      {children}
    </div>
  );
}

/** A pending frame's named region, which the skeleton manifest lists. */
export function Region({
  name,
  className,
  children,
  ...rest
}: {
  name: string;
  className?: string;
  children: React.ReactNode;
} & Omit<React.ComponentProps<"div">, "className" | "children">) {
  return (
    <div data-skeleton-region={name} className={className} {...rest}>
      {children}
    </div>
  );
}
